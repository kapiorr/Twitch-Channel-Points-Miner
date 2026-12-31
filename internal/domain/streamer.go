package domain

import (
	"sync"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/textcase"
)

type Streamer struct {
	Username  string `json:"username"`
	ChannelID string `json:"channel_id"`
	// ChannelPoints, ActiveMultipliers and CommunityGoals are shared by
	// everything that works on a streamer at once. A streamer in use is read
	// and changed through the methods for them.
	ChannelPoints                int                `json:"channel_points"`
	Settings                     StreamerSettings   `json:"settings"`
	StreamerURL                  string             `json:"-"`
	IsOnline                     bool               `json:"-"`
	PresenceKnown                bool               `json:"-"`
	OnlineAt                     time.Time          `json:"-"`
	OfflineAt                    time.Time          `json:"-"`
	CompletedWatchStreak         bool               `json:"-"`
	ResolvedStreakCarryover      bool               `json:"-"`
	ResolvedStreakCarryoverUntil time.Time          `json:"-"`
	WatchFailureCount            int                `json:"-"`
	WatchBackoffUntil            time.Time          `json:"-"`
	Stream                       *Stream            `json:"-"`
	PointsInit                   bool               `json:"-"`
	ActiveMultipliers            []ActiveMultiplier `json:"-"`
	LastRaidID                   string             `json:"-"`
	History                      map[string]*HistoryEntry
	HistoryMu                    sync.Mutex
	CommunityGoals               map[string]*CommunityGoal `json:"-"`
	sharedMu                     sync.Mutex
	// Contributing is held while points go into the streamer's community
	// goals, so that two updates at once don't both give.
	Contributing sync.Mutex `json:"-"`

	// ChannelPointsDisabled is set when the channel has channel points turned off,
	// so watching it for a watch streak earns nothing.
	ChannelPointsDisabled bool `json:"-"`

	// The watch streak as the channel's reward list last gave it. The length is
	// zero when unknown or when there is no streak.
	WatchStreakLength        int       `json:"-"`
	WatchStreakExpiresAt     time.Time `json:"-"`
	WatchStreakAchievementAt time.Time `json:"-"`
	// WatchPointsLastEarned is when watching the channel last earned points
	// (WATCH or WATCH_STREAK). Twitch seems to end a streak about 30 days
	// after it.
	WatchPointsLastEarned time.Time `json:"-"`
}

type ActiveMultiplier struct {
	Factor float64 `json:"factor"`
}

type HistoryEntry struct {
	Count  int
	Amount int
}

// DisplayName is the streamer's login with its first letter in upper case, as
// it is shown in logs.
func (s *Streamer) DisplayName() string {
	return textcase.UpperFirst(s.Username)
}

// GainsByReason is a copy of what was gained so far, by reason.
func (s *Streamer) GainsByReason() map[string]HistoryEntry {
	s.HistoryMu.Lock()
	defer s.HistoryMu.Unlock()
	gains := make(map[string]HistoryEntry, len(s.History))
	for reason, entry := range s.History {
		gains[reason] = *entry
	}
	return gains
}

func (s *Streamer) PredictionWindowSeconds(predictionWindow float64) float64 {
	delay := DefaultBetDelay
	if s.Settings.Bet.Delay != nil {
		delay = *s.Settings.Bet.Delay
	}
	switch s.Settings.Bet.DelayMode {
	case DelayModeFromStart:
		if delay < predictionWindow {
			return delay
		}
		return predictionWindow
	case DelayModeFromEnd:
		if predictionWindow-delay > 0 {
			return predictionWindow - delay
		}
		return 0
	case DelayModePercentage:
		return min(predictionWindow*delay, predictionWindow)
	default:
		return predictionWindow
	}
}
