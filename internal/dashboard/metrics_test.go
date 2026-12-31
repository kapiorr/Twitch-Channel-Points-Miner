package dashboard

import (
	"net/http"
	"testing"

	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

func TestGET_metrics(t *testing.T) {
	t.Run("200: two streamers and three bets", func(t *testing.T) {
		own := startEmptyApp(t)
		own.store.RecordPoint("alice", 1000, 0, "")
		own.store.RecordPoint("alice", 990, -10, "PREDICTION")
		own.store.RecordSnapshot("bob", 500, true)
		own.store.RecordWatching([]string{"bob"})
		for _, bet := range []prediction.SettledBet{
			{Streamer: "alice", Strategy: "SMART", Stake: 50, Result: "WIN", Gained: 25},
			{Streamer: "alice", Strategy: "SMART", Stake: 60, Result: "LOSE", Gained: -60},
			{Streamer: "bob", Strategy: "SMART", Stake: 10, Result: "REFUND"},
		} {
			own.store.RecordBet(bet)
		}

		req, _ := http.NewRequest(http.MethodGet, own.url+"/metrics", nil)
		resp, body := send(t, req)

		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		if got, want := resp.Header.Get("Content-Type"), "text/plain; version=0.0.4; charset=utf-8"; got != want {
			t.Errorf("Content-Type = %q, want %q", got, want)
		}
		want := `# HELP twitch_miner_channel_points Channel points balance.
# TYPE twitch_miner_channel_points gauge
twitch_miner_channel_points{channel="alice"} 990
twitch_miner_channel_points{channel="bob"} 500
# HELP twitch_miner_channel_session_points Change of the balance since the miner started.
# TYPE twitch_miner_channel_session_points gauge
twitch_miner_channel_session_points{channel="alice"} -10
twitch_miner_channel_session_points{channel="bob"} 0
# HELP twitch_miner_channel_online Whether the channel is live (1) or not (0).
# TYPE twitch_miner_channel_online gauge
twitch_miner_channel_online{channel="alice"} 0
twitch_miner_channel_online{channel="bob"} 1
# HELP twitch_miner_channel_watching Whether the miner is watching the channel (1) or not (0).
# TYPE twitch_miner_channel_watching gauge
twitch_miner_channel_watching{channel="alice"} 0
twitch_miner_channel_watching{channel="bob"} 1
# HELP twitch_miner_bets_total Settled bets by strategy and result.
# TYPE twitch_miner_bets_total counter
twitch_miner_bets_total{strategy="SMART",result="win"} 1
twitch_miner_bets_total{strategy="SMART",result="lose"} 1
twitch_miner_bets_total{strategy="SMART",result="refund"} 1
# HELP twitch_miner_bets_staked_points_total Points staked on settled bets.
# TYPE twitch_miner_bets_staked_points_total counter
twitch_miner_bets_staked_points_total{strategy="SMART"} 120
# HELP twitch_miner_bets_net_points Points won minus points lost on settled bets.
# TYPE twitch_miner_bets_net_points gauge
twitch_miner_bets_net_points{strategy="SMART"} -35
`
		if got := string(body); got != want {
			t.Errorf("body = %s, want %s", got, want)
		}
	})

	t.Run("200: nothing recorded", func(t *testing.T) {
		own := startEmptyApp(t)

		req, _ := http.NewRequest(http.MethodGet, own.url+"/metrics", nil)
		resp, body := send(t, req)

		if resp.StatusCode != http.StatusOK || len(body) != 0 {
			t.Errorf("status = %d, body = %q, want 200 and nothing", resp.StatusCode, body)
		}
	})
}

func TestLabelValue(t *testing.T) {
	if got, want := labelValue("a\"b\\c\nd"), `"a\"b\\c\nd"`; got != want {
		t.Errorf("labelValue = %s, want %s", got, want)
	}
}
