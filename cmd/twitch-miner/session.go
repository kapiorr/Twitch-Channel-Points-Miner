package main

import (
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/logging"
)

// How long the miner waits before it starts a session again that could not
// start, for example because Twitch was down. The wait doubles every time.
const (
	firstSessionRetry = 30 * time.Second
	lastSessionRetry  = 10 * time.Minute
)

// keepTrying runs session until it starts, and returns once it has ended. wait
// reports whether it was cut short, which means the settings have changed.
func keepTrying(session func() error, logger *logging.Logger, wait func(time.Duration) (stopped bool)) {
	for delay := firstSessionRetry; ; delay = min(2*delay, lastSessionRetry) {
		err := session()
		if err == nil {
			return
		}
		logger.Errorf("Could not start: %v. Trying again in %s.", err, delay)
		if wait(delay) {
			return
		}
	}
}
