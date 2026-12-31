package miner

import (
	"fmt"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/streak"
)

func (m *Miner) handlePointsUpdate(streamer *domain.Streamer, previous int, reason string) {
	if !streamer.PointsInit {
		streamer.PointsInit = true
		m.startCountingFrom(streamer)
		m.analyticsRecordPoint(streamer, 0, "")
		return
	}
	delta := streamer.Points() - previous
	m.logPointsDelta(streamer, delta, reason)
}

// startCountingFrom makes the balance, now that it is known, the one the
// session's gain is counted from.
func (m *Miner) startCountingFrom(streamer *domain.Streamer) {
	m.initialPointsMu.Lock()
	defer m.initialPointsMu.Unlock()
	if m.initialPoints != nil {
		m.initialPoints[streamerKey(streamer)] = streamer.Points()
	}
}

func (m *Miner) logPointsDelta(streamer *domain.Streamer, delta int, reason string) {
	if delta == 0 {
		return
	}
	m.analyticsRecordPoint(streamer, delta, reason)
	who := m.nameWithPoints(streamer)
	valueColor, sign, amount := signedChange(delta)
	if reason == "" {
		return
	}
	reasonDisplay := reason
	if reason == "WATCH" {
		if ctx := m.watchContext(streamer); ctx != "" {
			reasonDisplay = fmt.Sprintf("%s %s", reason, ctx)
		}
	}
	line := fmt.Sprintf("%s%s%d%s → %s - Reason: %s", valueColor, sign, amount, colorReset, who, reasonDisplay)
	if event := events.EventFromGainReason(reason); event != "" {
		m.logger.EmojiEventf(":rocket:", event, "%s", line)
		return
	}
	mark := "➕"
	if sign == "-" {
		mark = "➖"
	}
	m.logger.EmojiPrintf(mark, "%s", line)
}

func (m *Miner) handlePubSubGain(streamer *domain.Streamer, earned int, reason string, balance int) {
	prevWatchStreakMissing := true
	if streamer != nil && streamer.Stream != nil {
		prevWatchStreakMissing = streamer.Stream.WatchStreakMissing
	}

	before, after := streamer.ChangePoints(func(points int) int { return balanceAfterGain(points, earned, balance) })
	if !streamer.PointsInit {
		streamer.PointsInit = true
	}
	delta := earned
	if delta == 0 {
		delta = after - before
	}
	m.logPointsDelta(streamer, delta, reason)
	m.updateHistory(streamer, reason, earned)
	if streamer != nil && streamer.Stream != nil && prevWatchStreakMissing != streamer.Stream.WatchStreakMissing {
		m.syncWarmStartCacheFromStreamer(streamer)
	}
}

func (m *Miner) updateHistory(streamer *domain.Streamer, reason string, amount int) {
	if reason == "" {
		return
	}
	streamer.HistoryMu.Lock()
	if streamer.History == nil {
		streamer.History = make(map[string]*domain.HistoryEntry)
	}
	entry, ok := streamer.History[reason]
	if !ok {
		entry = &domain.HistoryEntry{}
		streamer.History[reason] = entry
	}
	entry.Count++
	entry.Amount += amount
	streamer.HistoryMu.Unlock()
	if streamer.Stream == nil {
		return
	}
	if reason == "WATCH" || reason == "WATCH_STREAK" {
		m.noteWatchPointsEarned(streamer)
	}
	if reason == "WATCH" {
		streamer.Stream.WatchCount++
		if streamer.Stream.WatchStreakMissing && streamer.Stream.WatchCount >= 2 {
			streak.MarkCompleted(streamer)
		}
		m.syncActiveStreakWatch(streamer, m.now())
		return
	}
	if reason == "WATCH_STREAK" {
		streak.MarkCompleted(streamer)
	}
	m.syncActiveStreakWatch(streamer, m.now())
}

func (m *Miner) contextRefresher(streamers func() []*domain.Streamer, stop <-chan struct{}) {
	ticks := m.human.Every(20*time.Minute, periodSpread, stop)
	for {
		select {
		case <-ticks:
			m.refreshContexts(streamers())
		case <-stop:
			return
		}
	}
}

// refreshContexts reloads every streamer's balance, a few at a time.
func (m *Miner) refreshContexts(streamers []*domain.Streamer) {
	forEachIndex(len(streamers), streamerConcurrency, func(i int) {
		if m.stopped() {
			return
		}
		s := streamers[i]
		prev := s.Points()
		if _, err := m.loadChannelPointsContextWithIdentityRepair(s); err != nil {
			m.logger.Printf("refresh %s: %v", m.styledStreamerName(s), err)
		} else {
			m.handlePointsUpdate(s, prev, "")
		}
		m.checkStreakRecoverable(s)
	})
}

// checkStreakRecoverable looks, for an online stream whose streak of two or
// more is not extended yet, whether a clip or vod of it exists. Without one, a
// streak missed on this stream could not be saved later, so the stream is
// worth a little more of the watch. Missed streams other than this one could
// still be recoverable, but Twitch lists those only about 30 minutes after a
// stream ends.
func (m *Miner) checkStreakRecoverable(s *domain.Streamer) {
	if m.twitch == nil || s == nil || s.Stream == nil {
		return
	}
	if !s.IsOnline || s.CompletedWatchStreak || s.WatchStreakLength < 2 || s.Stream.BroadcastID == "" {
		s.Stream.IsMissingClipsAndVods = false
		return
	}
	found, err := m.twitch.HasClipOrVodFor(s, s.Stream.BroadcastID)
	s.Stream.IsMissingClipsAndVods = err == nil && !found
}

// noteWatchPointsEarned records that watching the streamer just earned points.
// The warm-start cache keeps it across restarts; it is written at most hourly
// for this, since only days matter.
func (m *Miner) noteWatchPointsEarned(streamer *domain.Streamer) {
	now := m.now()
	prev := streamer.WatchPointsLastEarned
	streamer.WatchPointsLastEarned = now
	if prev.IsZero() || now.Sub(prev) >= time.Hour {
		m.syncWarmStartCacheFromStreamer(streamer)
	}
}
