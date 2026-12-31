package main

import (
	"sync"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
	"github.com/kWAYTV/twitch-points-miner/internal/notify"
)

// notifyLimit is how long the end of a pass waits for notifications that are
// still to be sent.
const notifyLimit = 3 * time.Second

// startNotifying queues every logged event for a service.
func startNotifying(service string, notifier notify.Notifier) *notify.Queue {
	queue := notify.NewQueue(service, notifier)
	logging.Subscribe(service, func(event events.Event, message notify.Message) {
		queue.Send(message, event)
	})
	return queue
}

// finishNotifying sends what is still waiting for any service, and closes the
// logger. A service that a reloaded config turned off gets nothing more.
func finishNotifying(logger *logging.Logger, queues map[string]*notify.Queue) {
	var closing sync.WaitGroup
	for service, queue := range queues {
		logging.Subscribe(service, nil)
		closing.Add(1)
		go func() {
			defer closing.Done()
			queue.Close(notifyLimit)
		}()
	}
	logger.Close()
	closing.Wait()
}
