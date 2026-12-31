package twitch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

// With anonymous logs, neither a log line nor an error that ends up in one
// says who a streamer is.
func TestClient_anonymousLogs(t *testing.T) {
	const (
		login     = "secretlogin"
		channelID = "987654321"
		clipSlug  = "SecretClipSlug"
		expiring  = `{"data":{"channel":{"self":{"watchStreakMilestone":{"expiresAt":"2026-11-27T12:00:00Z","missedStreams":[{"broadcastIdentifiers":[{"id":"b-1"}]}],"watchStreakMilestone":{"value":"5"}}}}}}`
		clips     = `{"data":{"user":{"clips":{"edges":[{"cursor":"c1","node":{"id":"clip-1","slug":"` + clipSlug + `","url":"https://clips.twitch.tv/` + clipSlug + `","broadcastIdentifier":{"id":"b-1"}}}],"pageInfo":{"hasNextPage":false}}}}}`
	)
	secrets := []string{login, channelID, clipSlug}

	calls := map[string]func(*Client, *domain.Streamer) error{
		"GetChannelID": func(c *Client, s *domain.Streamer) error { _, err := c.GetChannelID(s.Username); return err },
		"GetUserByID":  func(c *Client, s *domain.Streamer) error { _, err := c.GetUserByID(s.ChannelID); return err },
		"LoadChannelPointsContext": func(c *Client, s *domain.Streamer) error {
			_, err := c.LoadChannelPointsContext(s)
			return err
		},
		"CheckStreamerOnline": func(c *Client, s *domain.Streamer) error { _, err := c.CheckStreamerOnline(s); return err },
		"IsStreamLive":        func(c *Client, s *domain.Streamer) error { _, err := c.IsStreamLive(s.ChannelID); return err },
		"UpdateStream":        func(c *Client, s *domain.Streamer) error { return c.UpdateStream(s) },
		"GetSpadeURL":         func(c *Client, s *domain.Streamer) error { return c.GetSpadeURL(s) },
		"SendMinuteWatched":   func(c *Client, s *domain.Streamer) error { return c.SendMinuteWatched(s) },
		"RecoverStreak":       func(c *Client, s *domain.Streamer) error { _, err := c.RecoverStreak(s); return err },
		"LogExtraInfo":        func(c *Client, s *domain.Streamer) error { c.LogExtraInfo(s.ChannelID, true); return nil },
		"ClaimBonus":          func(c *Client, s *domain.Streamer) error { return c.ClaimBonus(s, "claim-1") },
		"JoinRaid":            func(c *Client, s *domain.Streamer) error { return c.JoinRaid(s, "raid-1") },
	}
	worlds := map[string]func(*fakeTwitch){
		"nothing answers": func(*fakeTwitch) {},
		"empty answers": func(f *fakeTwitch) {
			for _, op := range []string{"GetIDFromLogin", "ChannelPointsContext", "VideoPlayerStreamInfoOverlayChannel", "WithIsStreamLiveQuery", "RewardList", "JoinRaid"} {
				f.answer(op, "", ok(`{"data":{"user":null}}`))
			}
			f.serve("GET https://api.twitch.tv/helix/users?id="+channelID, ok(`{"data":[]}`))
			f.serve("GET https://www.twitch.tv/"+login, ok(`<html></html>`))
		},
		"a streak without its missed streams": func(f *fakeTwitch) {
			f.answer("RewardList", "", ok(strings.Replace(expiring, "missedStreams", "other", 1)))
		},
		"a streak and no clips": func(f *fakeTwitch) {
			f.answer("RewardList", "", ok(expiring))
			f.answer("ClipsCards__User", "", ok(`{"data":{"user":null}}`))
		},
		"a streak and a clip that can't be reported": func(f *fakeTwitch) {
			f.answer("RewardList", "", ok(expiring))
			f.answer("ClipsCards__User", "", ok(clips))
		},
	}
	for worldName, world := range worlds {
		for callName, call := range calls {
			t.Run(callName+", "+worldName, func(t *testing.T) {
				client, fake := setupAnonymized(t)
				fake.logger.Debug = true
				fake.twitch.serve("GET https://api.twitch.tv/helix/users?id="+channelID, down("connection refused"))
				fake.twitch.serve("GET https://www.twitch.tv/"+login, down("connection refused"))
				world(fake.twitch)
				streamer := newStreamer()
				streamer.Username, streamer.ChannelID = login, channelID
				streamer.Settings.WatchStreak = true

				err := call(client, streamer)

				for _, shown := range append(fake.logger.Lines, fmt.Sprint(err)) {
					for _, secret := range secrets {
						if strings.Contains(shown, secret) {
							t.Errorf("%q shows %q", shown, secret)
						}
					}
				}
			})
		}
	}
}
