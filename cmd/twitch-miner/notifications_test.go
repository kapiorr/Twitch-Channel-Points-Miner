package main

import (
	"io"
	"reflect"
	"sync"
	"testing"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
	"github.com/kWAYTV/twitch-points-miner/internal/notify"
)

// fakeNotifier keeps the headline of every message it is sent.
type fakeNotifier struct {
	mu        sync.Mutex
	headlines []string
}

func (n *fakeNotifier) Wants(events.Event) bool { return true }

func (n *fakeNotifier) Send(message notify.Message, _ events.Event) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.headlines = append(n.headlines, message.Headline)
}

func TestFinishNotifying(t *testing.T) {
	notifier := &fakeNotifier{}
	logger := logging.NewLoggerTo(io.Discard, logging.LoggerSettings{})
	queues := map[string]*notify.Queue{"fake": startNotifying("fake", notifier), "off": nil}
	logger.Eventf(events.EventStreamerOnline, "Alice is Online!")

	finishNotifying(logger, queues)
	logger.Eventf(events.EventStreamerOnline, "Bob is Online!")

	if want := []string{"Alice is online"}; !reflect.DeepEqual(notifier.headlines, want) {
		t.Errorf("sent %q, want %q", notifier.headlines, want)
	}
}
