package main

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/logging"
)

func TestKeepTrying(t *testing.T) {
	outage := errors.New("login: could not check the saved login: Twitch answered with status 503")

	run := func(failures int, stopAfter int) (tries int, waited []time.Duration, logged string) {
		log := &bytes.Buffer{}
		session := func() error {
			tries++
			if tries <= failures {
				return outage
			}
			return nil
		}
		wait := func(d time.Duration) bool {
			waited = append(waited, d)
			return len(waited) == stopAfter
		}
		keepTrying(session, logging.NewLoggerTo(log, logging.LoggerSettings{}), wait)
		return tries, waited, watchLogTime.ReplaceAllString(log.String(), "$1 ")
	}

	t.Run("a session that starts", func(t *testing.T) {
		if tries, waited, logged := run(0, 0); tries != 1 || waited != nil || logged != "" {
			t.Errorf("%d tries, waited %v, logged %q, want one quiet try", tries, waited, logged)
		}
	})

	t.Run("an outage of one try", func(t *testing.T) {
		tries, _, logged := run(1, 0)

		if tries != 2 {
			t.Errorf("%d tries, want 2", tries)
		}
		if want := "[ERROR] Could not start: login: could not check the saved login: Twitch answered with status 503. Trying again in 30s.\n"; logged != want {
			t.Errorf("logged %q, want %q", logged, want)
		}
	})

	t.Run("a long outage", func(t *testing.T) {
		_, waited, _ := run(7, 0)

		want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 10 * time.Minute, 10 * time.Minute}
		if !reflect.DeepEqual(waited, want) {
			t.Errorf("waited %v, want %v", waited, want)
		}
	})

	t.Run("the settings changing during an outage", func(t *testing.T) {
		if tries, _, _ := run(9, 2); tries != 2 {
			t.Errorf("%d tries, want 2: the new settings start their own session", tries)
		}
	})
}
