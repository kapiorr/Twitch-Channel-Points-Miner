package twitch

import (
	"testing"
	"time"
)

const (
	// A stream that started two days before the test clock (12:00 on 26 November)...
	overlayTwoDayStream = `{"data":{"user":{"stream":{"id":"broadcast-1","createdAt":"2026-11-24T12:00:00Z","viewersCount":42,"tags":[]},"broadcastSettings":{"title":"Marathon","game":{"id":"game-1","name":"Tanks","displayName":"Tanks!"}}}}}`
	// ...whose streak was earned during it, but more than a day ago.
	streakDayAndHalfAgo = `{"data":{"channel":{"self":{"watchStreakMilestone":{"watchStreakMilestone":{"value":"3","achievementTimestamp":"2026-11-25T00:00:00Z"}}}}}}`
	streakVariables     = `{"channelID":"123456"}`
	notOptedOut         = `{"data":{"channelViewerMilestoneSettings":{"isWatchStreakOptOut":false}}}`
	optedOut            = `{"data":{"channelViewerMilestoneSettings":{"isWatchStreakOptOut":true}}}`
	noOptOutSetting     = `{"data":{"channelViewerMilestoneSettings":null}}`
)

func TestClient_UpdateStreamRewatchesLongStreams(t *testing.T) {
	tests := []struct {
		name        string
		streakSet   bool
		reward      string
		experiment  reply
		wantMissing bool
		wantAsked   int
	}{
		{"streak earned over a day ago", true, streakDayAndHalfAgo, ok(notOptedOut), true, 1},
		{"channel opted out of watch streaks", true, streakDayAndHalfAgo, ok(optedOut), false, 1},
		{"Twitch does not say", true, streakDayAndHalfAgo, ok(noOptOutSetting), false, 1},
		{"opt-out lookup down", true, streakDayAndHalfAgo, down("connection refused"), false, 1},
		{"streak earned recently", true, streakAtSixPastTen, ok(notOptedOut), false, 0},
		{"watch streak setting off", false, streakDayAndHalfAgo, ok(notOptedOut), false, 0},
		{"streak still missing on a new stream", true, "newStream", ok(notOptedOut), true, 0},
		{"no achievement time", true, `{"data":{"channel":{"self":{"watchStreakMilestone":null}}}}`, ok(notOptedOut), false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, fake := setup(t)
			overlay := overlayTwoDayStream
			reward := tt.reward
			if reward == streakAtSixPastTen {
				overlay = overlayLive
			}
			if reward == "newStream" {
				// Started at ten today; the streak was last earned the day before, so it is
				// missing on this stream and watched for without asking about the opt-out.
				overlay, reward = overlayLive, streakDayAndHalfAgo
			}
			fake.twitch.answer("VideoPlayerStreamInfoOverlayChannel", overlayVariables, ok(overlay))
			fake.twitch.answer("RewardList", rewardListVariables, ok(reward))
			fake.twitch.answer("WatchStreakExperiment", streakVariables, tt.experiment)
			streamer := newStreamer()
			streamer.Settings.WatchStreak = tt.streakSet

			if err := client.UpdateStream(streamer); err != nil {
				t.Fatalf("UpdateStream error = %v, want none", err)
			}

			if tt.wantMissing {
				if streamer.CompletedWatchStreak || !streamer.Stream.WatchStreakMissing {
					t.Errorf("completed = %t, missing = %t, want the streak to be watched for again", streamer.CompletedWatchStreak, streamer.Stream.WatchStreakMissing)
				}
			} else if tt.streakSet && tt.reward != `{"data":{"channel":{"self":{"watchStreakMilestone":null}}}}` {
				// Without a rewatch the streak earned during this stream counts as completed.
				if !streamer.CompletedWatchStreak || streamer.Stream.WatchStreakMissing {
					t.Errorf("completed = %t, missing = %t, want the streak completed", streamer.CompletedWatchStreak, streamer.Stream.WatchStreakMissing)
				}
			}
			if got := len(fake.twitch.sent("WatchStreakExperiment")); got != tt.wantAsked {
				t.Errorf("asked WatchStreakExperiment %d times, want %d", got, tt.wantAsked)
			}
		})
	}
}

func TestClient_watchStreakOptOutIsCached(t *testing.T) {
	client, fake := setup(t)
	fake.twitch.answer("WatchStreakExperiment", streakVariables, ok(notOptedOut), ok(optedOut))

	for i := 0; i < 3; i++ {
		if optedOut, known := client.watchStreakOptedOut("123456", client.timeNow()); optedOut || !known {
			t.Fatalf("lookup %d: opted out = %t, known = %t, want false, true", i, optedOut, known)
		}
	}
	if got := len(fake.twitch.sent("WatchStreakExperiment")); got != 1 {
		t.Fatalf("asked %d times, want 1: the answer is cached", got)
	}

	later := client.timeNow().Add(streakOptOutTTL + time.Minute)
	if optedOut, known := client.watchStreakOptedOut("123456", later); !optedOut || !known {
		t.Errorf("after the cache ran out: opted out = %t, known = %t, want true, true", optedOut, known)
	}
	if got := len(fake.twitch.sent("WatchStreakExperiment")); got != 2 {
		t.Errorf("asked %d times, want 2", got)
	}
}

func TestClient_watchStreakOptOutFailureIsRetriedLater(t *testing.T) {
	client, fake := setup(t)
	fake.twitch.answer("WatchStreakExperiment", streakVariables, down("connection refused"), ok(notOptedOut))
	start := client.timeNow()

	if _, known := client.watchStreakOptedOut("123456", start); known {
		t.Fatalf("a failed lookup should not be known")
	}
	if _, known := client.watchStreakOptedOut("123456", start.Add(time.Minute)); known {
		t.Fatalf("a failed lookup should not be retried at once")
	}
	if got := len(fake.twitch.sent("WatchStreakExperiment")); got != 1 {
		t.Fatalf("asked %d times, want 1", got)
	}
	if _, known := client.watchStreakOptedOut("123456", start.Add(streakOptOutRetry+time.Minute)); !known {
		t.Errorf("the lookup should be retried after %s", streakOptOutRetry)
	}
}
