package notify

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
)

// queueLimit is how many notifications may wait for one service.
const queueLimit = 100

// A Notifier sends messages to one service. Send returns once the message is
// delivered or given up on, which can take minutes.
type Notifier interface {
	Wants(event events.Event) bool
	Send(message Message, event events.Event)
}

// Queue hands messages to a service in the background, in order, so that a slow
// service holds up nothing else. A nil Queue takes no messages.
type Queue struct {
	service  string
	notifier Notifier
	logf     func(format string, args ...any)
	full     sync.Once

	mu      sync.Mutex
	closed  bool
	waiting chan notification

	givenUp atomic.Bool
	done    chan struct{}
}

type notification struct {
	message Message
	event   events.Event
}

// NewQueue starts sending to notifier. service is its name in the log.
func NewQueue(service string, notifier Notifier) *Queue {
	return newQueue(service, notifier, queueLimit, log.Printf)
}

func newQueue(service string, notifier Notifier, limit int, logf func(format string, args ...any)) *Queue {
	q := &Queue{
		service:  service,
		notifier: notifier,
		logf:     logf,
		waiting:  make(chan notification, limit),
		done:     make(chan struct{}),
	}
	go q.run()
	return q
}

func (q *Queue) run() {
	defer close(q.done)
	for next := range q.waiting {
		if q.givenUp.Load() {
			return
		}
		q.notifier.Send(next.message, next.event)
	}
}

// Send queues a message if the service wants the event, and returns at once.
func (q *Queue) Send(message Message, event events.Event) {
	if q == nil || !q.notifier.Wants(event) {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	select {
	case q.waiting <- notification{message, event}:
	default:
		q.full.Do(func() {
			q.logf("%s: too many notifications are waiting, so new ones are dropped (this is logged once)", q.service)
		})
	}
}

// Close takes no more messages and waits up to limit for the ones still
// waiting to be sent. What is left after that is dropped.
func (q *Queue) Close(limit time.Duration) {
	if q == nil {
		return
	}
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		close(q.waiting)
	}
	q.mu.Unlock()
	if !stoppable.Wait(limit, q.done) {
		q.givenUp.Store(true)
		if left := len(q.waiting); left > 0 {
			q.logf("%s: %d notifications were not sent in time", q.service, left)
		}
	}
}
