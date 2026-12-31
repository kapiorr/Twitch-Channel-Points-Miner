package twitch

import (
	"errors"
	"testing"

	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

// Twitch answers a refusal with status 200 and the reason in the body.
func TestClient_refusals(t *testing.T) {
	calls := []struct {
		name, operation, field string
		send                   func(*Client) error
	}{
		{"a bet", "MakePrediction", "makePrediction", func(c *Client) error { return c.MakePrediction(newBet(10)) }},
		{"a raid", "JoinRaid", "joinRaid", func(c *Client) error { return c.JoinRaid(newStreamer(), "raid-1") }},
		{"a moment", "CommunityMomentCallout_Claim", "claimCommunityMoment", func(c *Client) error { return c.ClaimMoment(newStreamer(), "moment-1") }},
	}
	for _, call := range calls {
		answers := []struct{ name, body, want string }{
			{"turned down with a code", `{"data":{"` + call.field + `":{"error":{"code":"NOT_ENOUGH_POINTS"}}}}`, "Twitch refused: NOT_ENOUGH_POINTS"},
			{"turned down in words", `{"data":{"` + call.field + `":{"error":"too late"}}}`, "Twitch refused: too late"},
			{"turned down without a reason it knows", `{"data":{"` + call.field + `":{"error":{"id":1}}}}`, "Twitch refused: map[id:1]"},
			{"failed as a request", `{"errors":[{"message":"service error"},{}],"data":{"` + call.field + `":null}}`, "GQL " + call.operation + ": service error, unknown error"},
		}
		for _, answer := range answers {
			t.Run(call.name+" "+answer.name, func(t *testing.T) {
				client, fake := setup(t)
				fake.twitch.answer(call.operation, "", ok(answer.body))

				if err := call.send(client); errorText(err) != answer.want {
					t.Errorf("error = %v, want %s", err, answer.want)
				}
			})
		}
	}

	t.Run("a bet turned down is known not to be placed", func(t *testing.T) {
		client, fake := setup(t)
		fake.twitch.answer("MakePrediction", "", ok(`{"data":{"makePrediction":{"error":{"code":"EVENT_NOT_ACTIVE"}}}}`))

		if err := client.MakePrediction(newBet(10)); !errors.As(err, new(prediction.RefusedError)) {
			t.Errorf("error = %#v, want a RefusedError", err)
		}
	})

	t.Run("a bet whose answer never came may be placed", func(t *testing.T) {
		client, fake := setup(t)
		fake.twitch.answer("MakePrediction", "", down("timeout awaiting response headers"))

		if err := client.MakePrediction(newBet(10)); err == nil || errors.As(err, new(prediction.RefusedError)) {
			t.Errorf("error = %#v, want one that is no RefusedError", err)
		}
	})
}
