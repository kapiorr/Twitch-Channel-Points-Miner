package twitch

import (
	"errors"

	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
	"github.com/kWAYTV/twitch-points-miner/internal/random"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// MakePrediction places a bet for the provided event. The error is a
// prediction.RefusedError when the bet was certainly not placed.
func (t *Client) MakePrediction(event *prediction.Event) error {
	if event == nil || event.Streamer == nil {
		return prediction.RefusedError{Err: errors.New("nil prediction event")}
	}
	if event.Decision.Amount < prediction.MinimumStake || event.Decision.OutcomeID == "" || event.EventID == "" {
		return prediction.RefusedError{Err: errors.New("invalid prediction decision")}
	}
	op := twitchapi.GQLOperations.MakePrediction.With(map[string]interface{}{
		"input": map[string]interface{}{
			"eventID":       event.EventID,
			"outcomeID":     event.Decision.OutcomeID,
			"points":        event.Decision.Amount,
			"transactionID": random.Hex(16),
		},
	})
	err := t.mutate(op, "makePrediction")
	if notCarriedOut(err) {
		return prediction.RefusedError{Err: err}
	}
	return err
}
