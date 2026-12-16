package twitch

import (
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// Port of 0x8fv/Twitch-Channel-Points-Miner#69 (Tony Kelman): since November 2026
// Twitch has reset the watch streak on very long streams even when they should
// count as warm-started, without the streak ever going into the expiring state.
// So a stream whose streak was last earned more than a day ago is watched for the
// streak again.
const (
	rewatchStreakAfter = 24 * time.Hour
	// A channel's opt-out rarely changes, so it is asked for at most this often.
	streakOptOutTTL = 6 * time.Hour
	// After a failed lookup the channel is left alone this long, so a broken
	// lookup does not cost a request on every stream update.
	streakOptOutRetry = 30 * time.Minute
)

type streakOptOut struct {
	optedOut  bool
	known     bool
	checkedAt time.Time
}

type gqlWatchStreakExperimentResponse struct {
	Data struct {
		Settings *struct {
			IsWatchStreakOptOut *bool `json:"isWatchStreakOptOut"`
		} `json:"channelViewerMilestoneSettings"`
	} `json:"data"`
}

// shouldRewatchStream reports whether a stream's watch streak should be earned
// again: the streak setting is on, the streak counts as earned on this stream,
// it was last earned more than a day ago, and the channel has not opted out of
// watch streaks. A channel that opted out never updates its achievement time, so
// without that check it would be rewatched for good. A streak that is still
// missing is watched for anyway, so the opt-out is not asked then (as in the
// updated #69). Anything unknown (no achievement time, a failed lookup) means no.
func (t *Client) shouldRewatchStream(streamer *domain.Streamer, completeNow bool, achievementAt time.Time) bool {
	if streamer == nil || !streamer.Settings.WatchStreak || streamer.ChannelID == "" || achievementAt.IsZero() {
		return false
	}
	countsAsEarned := completeNow || streamer.CompletedWatchStreak || (streamer.Stream != nil && !streamer.Stream.WatchStreakMissing)
	if !countsAsEarned {
		return false
	}
	now := t.timeNow()
	if now.Sub(achievementAt) <= rewatchStreakAfter {
		return false
	}
	optedOut, known := t.watchStreakOptedOut(streamer.ChannelID, now)
	if !known || optedOut {
		return false
	}
	if !streamer.Stream.WatchStreakMissing {
		t.debugf("watch streak on %s last earned %s ago, watching for it again", t.anonymizer.Shown(streamer), now.Sub(achievementAt).Round(time.Minute))
	}
	return true
}

// watchStreakOptedOut reports whether the channel opted out of watch streaks;
// known is false when Twitch could not tell.
func (t *Client) watchStreakOptedOut(channelID string, now time.Time) (optedOut, known bool) {
	t.streakOptOutMu.Lock()
	cached, found := t.streakOptOuts[channelID]
	t.streakOptOutMu.Unlock()
	if found {
		ttl := streakOptOutTTL
		if !cached.known {
			ttl = streakOptOutRetry
		}
		if now.Sub(cached.checkedAt) < ttl {
			return cached.optedOut, cached.known
		}
	}

	entry := streakOptOut{checkedAt: now}
	op := twitchapi.GQLOperations.WatchStreakExperiment.With(map[string]interface{}{"channelID": channelID})
	var resp gqlWatchStreakExperimentResponse
	if err := t.PostGQLDecode(op, &resp); err != nil {
		t.debugf("WatchStreakExperiment lookup failed for channel %s: %v", channelID, err)
	} else if resp.Data.Settings == nil || resp.Data.Settings.IsWatchStreakOptOut == nil {
		t.debugf("WatchStreakExperiment for channel %s has no opt-out setting", channelID)
	} else {
		entry.optedOut = *resp.Data.Settings.IsWatchStreakOptOut
		entry.known = true
	}

	t.streakOptOutMu.Lock()
	if t.streakOptOuts == nil {
		t.streakOptOuts = make(map[string]streakOptOut)
	}
	t.streakOptOuts[channelID] = entry
	t.streakOptOutMu.Unlock()
	return entry.optedOut, entry.known
}
