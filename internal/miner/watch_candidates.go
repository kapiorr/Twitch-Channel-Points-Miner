package miner

import (
	"errors"
	"sort"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/twitch"
)

// watchCandidate is one online streamer that may be watched this round.
type watchCandidate struct {
	idx           int
	rank          int
	game          string
	position      int
	priorityGame  bool
	isStreakReady bool
}

// watchCandidates lists the streamers that can be watched right now, in list order.
// It refreshes each one's stream first, so game preferences and streak state are current.
func (m *Miner) watchCandidates(streamers []*domain.Streamer, now time.Time) []watchCandidate {
	candidates := make([]watchCandidate, 0, len(streamers))
	for idx, s := range streamers {
		if m.stopped() {
			break
		}
		if s == nil || !s.IsOnline {
			continue
		}
		if streamerWatchBackedOff(s, now) {
			continue
		}
		if !s.OnlineAt.IsZero() && now.Sub(s.OnlineAt) < 30*time.Second {
			continue
		}
		m.refreshStreamForPreference(s)
		if s == nil || !s.IsOnline {
			continue
		}
		if m.resolveTimedOutStreak(s, now) {
			m.syncWarmStartCacheFromStreamer(s)
		}
		rank, excluded := m.gamePreference(s)
		if excluded {
			continue
		}
		rank -= streakRiskBoost(s, now)
		game := ""
		if s.Stream != nil {
			game = domain.GameKey(s.Stream.GameName())
		}
		_, priorityGame := m.gamePriorityIndex[game]
		candidates = append(candidates, watchCandidate{
			idx:           idx,
			rank:          rank,
			game:          game,
			position:      len(candidates),
			priorityGame:  priorityGame,
			isStreakReady: m.shouldPrioritizeStreak(s, now),
		})
	}
	return candidates
}

func streakReadyCandidates(candidates []watchCandidate) []watchCandidate {
	ready := make([]watchCandidate, 0, len(candidates))
	for _, c := range candidates {
		if c.isStreakReady {
			ready = append(ready, c)
		}
	}
	return ready
}

func anyPriorityGame(candidates []watchCandidate) bool {
	for _, c := range candidates {
		if c.priorityGame {
			return true
		}
	}
	return false
}

// sortWatchCandidates orders a copy of list by less, then by game rank when asked,
// then by position in the streamer list.
func sortWatchCandidates(list []watchCandidate, less func(a, b watchCandidate) bool, includeGameRank bool) []watchCandidate {
	out := append([]watchCandidate(nil), list...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if less != nil {
			ai := less(a, b)
			aj := less(b, a)
			if ai && !aj {
				return true
			}
			if aj && !ai {
				return false
			}
		}
		if includeGameRank && a.rank != b.rank {
			return a.rank < b.rank
		}
		return a.position < b.position
	})
	return out
}

func (m *Miner) refreshStreamForPreference(streamer *domain.Streamer) {
	if streamer == nil || !streamer.IsOnline || m.twitch == nil {
		return
	}
	if streamer.Stream != nil {
		if streamer.Stream.GameName() != "" && !streamer.Stream.UpdateRequired() {
			return
		}
	}
	before := markStream(streamer)
	if err := m.updateStreamWithIdentityRepair(streamer); err != nil {
		if errors.Is(err, twitch.ErrStreamerOffline) {
			m.setPresence(streamer, false, "stream-info")
		} else {
			m.logger.Debugf("stream info %s: %v", m.styledStreamerName(streamer), err)
		}
		return
	}
	m.syncStreakSince(streamer, before)
}

// streakAtRiskAge is how long without points from watching makes a streak worth
// a boost: Twitch seems to end it about 30 days after the last such points.
const streakAtRiskAge = 20 * 24 * time.Hour

// streakRiskBoost is how far up the watch ranking a streamer moves because the
// streak still to earn on the current stream is at risk; it lowers the rank,
// and so beats game_priority. Only a stream whose streak is not earned yet
// gets one. The weights follow mpforce1/0x8fv's PR 70.
func streakRiskBoost(s *domain.Streamer, now time.Time) int {
	if s == nil || s.Stream == nil || s.CompletedWatchStreak || !s.Stream.WatchStreakMissing {
		return 0
	}
	switch {
	case s.WatchStreakLength >= 2:
		boost := 0
		if !s.WatchStreakExpiresAt.IsZero() {
			// The streak is expiring.
			boost += 8
		}
		if !s.WatchStreakAchievementAt.IsZero() && now.Sub(s.WatchStreakAchievementAt) > streakAtRiskAge {
			// Not extended in a long time.
			boost += 4
		} else if !s.WatchPointsLastEarned.IsZero() && now.Sub(s.WatchPointsLastEarned) > streakAtRiskAge {
			// The achievement time moves to the end of a missed stream when a
			// streak is saved, so the last points from watching are what Twitch
			// goes by.
			boost += 4
		}
		if s.Stream.IsMissingClipsAndVods {
			// A miss on this stream could not be saved later.
			boost += 2
		}
		return boost
	case s.WatchStreakLength == 1:
		// One more stream makes it long enough to be saved when missed.
		return 1
	}
	return 0
}
