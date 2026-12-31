package miner

import (
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
)

// How long a streamer who could not be looked up waits for the next try. The
// wait doubles after every round that leaves someone out.
const (
	firstLookUpRetry = time.Minute
	lastLookUpRetry  = 10 * time.Minute
)

// target is a streamer the miner was asked to mine, and their place in the list.
type target struct {
	place int
	name  string
}

// findLateStreamers keeps looking up the streamers Twitch could not answer
// for, and hands those it finds to follow, until none are left or stop is closed.
func (m *Miner) findLateStreamers(follow func([]*domain.Streamer), stop <-chan struct{}) {
	for delay := firstLookUpRetry; len(m.late) > 0; delay = min(2*delay, lastLookUpRetry) {
		if stoppable.Wait(m.human.Around(delay, periodSpread), stop) {
			return
		}
		if found := m.lookUpLate(); len(found) > 0 {
			follow(found)
		}
	}
}

// lookUpLate tries every streamer that is still missing once.
func (m *Miner) lookUpLate() []*domain.Streamer {
	var found []*domain.Streamer
	var late []target
	for _, missing := range m.late {
		if m.stopped() {
			return found
		}
		streamer, err := m.loadStreamer(missing.name)
		if err != nil {
			m.logger.Debugf("look up %s: %v", m.anonymizer.Name(missing.name), err)
			late = append(late, missing)
			continue
		}
		if streamer != nil && m.add(missing.place, streamer) {
			found = append(found, streamer)
		}
	}
	m.late = late
	return found
}

// add starts mining a streamer, and remembers the balance they started with.
// It reports false when the channel is already being mined under another name.
func (m *Miner) add(place int, streamer *domain.Streamer) bool {
	if !m.roster.put(place, streamer) {
		return false
	}
	m.initialPointsMu.Lock()
	m.initialPoints[streamerKey(streamer)] = streamer.Points()
	m.initialPointsMu.Unlock()
	return true
}
