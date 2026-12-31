package notify

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
)

// slowNotifier holds every message until it is released.
type slowNotifier struct {
	started chan string
	release chan struct{}
}

func (n *slowNotifier) Wants(event events.Event) bool { return event != events.EventGainForWatch }

func (n *slowNotifier) Send(message Message, _ events.Event) {
	n.started <- message.Headline
	<-n.release
}

func setupQueue(limit int) (*Queue, *slowNotifier, *fakeLog) {
	notifier := &slowNotifier{started: make(chan string, 100), release: make(chan struct{})}
	log := &fakeLog{}
	return newQueue("test", notifier, limit, log.Printf), notifier, log
}

func (n *slowNotifier) received() []string {
	var got []string
	for {
		select {
		case headline := <-n.started:
			got = append(got, headline)
		default:
			return got
		}
	}
}

func TestQueue(t *testing.T) {
	t.Run("a slow service does not hold the caller, and gets everything in order", func(t *testing.T) {
		queue, notifier, _ := setupQueue(10)

		for i := 1; i <= 3; i++ {
			queue.Send(Message{Headline: strconv.Itoa(i)}, events.EventStreamerOnline)
		}
		close(notifier.release)
		queue.Close(time.Minute)

		if got, want := notifier.received(), []string{"1", "2", "3"}; !reflect.DeepEqual(got, want) {
			t.Errorf("sent %q, want %q", got, want)
		}
	})

	t.Run("an event the service does not want takes no place", func(t *testing.T) {
		queue, notifier, _ := setupQueue(10)

		queue.Send(Message{Headline: "+10"}, events.EventGainForWatch)
		close(notifier.release)
		queue.Close(time.Minute)

		if got := notifier.received(); got != nil {
			t.Errorf("sent %q, want nothing", got)
		}
	})

	t.Run("a full queue drops the newest and says so once", func(t *testing.T) {
		queue, notifier, log := setupQueue(1)
		queue.Send(Message{Headline: "1"}, events.EventStreamerOnline)
		first := <-notifier.started

		for i := 2; i <= 4; i++ {
			queue.Send(Message{Headline: strconv.Itoa(i)}, events.EventStreamerOnline)
		}
		close(notifier.release)
		queue.Close(time.Minute)

		if got, want := append([]string{first}, notifier.received()...), []string{"1", "2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("sent %q, want %q", got, want)
		}
		if want := []string{"test: too many notifications are waiting, so new ones are dropped (this is logged once)"}; !reflect.DeepEqual(log.Lines, want) {
			t.Errorf("logged %q, want %q", log.Lines, want)
		}
	})

	t.Run("closing gives up on a service that hangs", func(t *testing.T) {
		queue, notifier, log := setupQueue(10)
		queue.Send(Message{Headline: "1"}, events.EventStreamerOnline)
		queue.Send(Message{Headline: "2"}, events.EventStreamerOnline)
		<-notifier.started

		queue.Close(time.Millisecond)
		close(notifier.release)
		<-queue.done

		if got := notifier.received(); got != nil {
			t.Errorf("sent %q after giving up, want nothing", got)
		}
		if want := []string{"test: 1 notifications were not sent in time"}; !reflect.DeepEqual(log.Lines, want) {
			t.Errorf("logged %q, want %q", log.Lines, want)
		}
	})

	t.Run("a closed queue takes nothing more", func(t *testing.T) {
		queue, notifier, _ := setupQueue(10)
		queue.Close(time.Minute)
		queue.Close(time.Minute)

		queue.Send(Message{Headline: "1"}, events.EventStreamerOnline)

		if got := notifier.received(); got != nil {
			t.Errorf("sent %q, want nothing", got)
		}
	})

	t.Run("no service", func(t *testing.T) {
		var queue *Queue
		queue.Send(Message{Headline: "1"}, events.EventStreamerOnline)
		queue.Close(time.Minute)
	})
}
