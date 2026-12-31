package pubsub

import (
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/jsonvalue"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

func (p *Client) processPredictionUser(payload map[string]interface{}) error {
	data, _ := payload["data"].(map[string]interface{})
	if data == nil {
		return nil
	}
	predictionData, _ := data["prediction"].(map[string]interface{})
	if predictionData == nil {
		return nil
	}
	eventID := jsonvalue.Text(predictionData["event_id"])
	switch payloadType(payload) {
	case "prediction-made":
		p.betAnnounced(eventID)
	case "prediction-result":
		result, _ := predictionData["result"].(map[string]interface{})
		if result == nil {
			return nil
		}
		p.settleBet(eventID, result)
	}
	return nil
}

// betAnnounced handles Twitch saying that the account bet on an event, which
// can be the miner's own bet or one made by hand.
func (p *Client) betAnnounced(eventID string) {
	if eventID == "" {
		return
	}
	p.predMu.Lock()
	p.seenPredictions[eventID] = struct{}{}
	event := p.predictions[eventID]
	if event == nil {
		p.predMu.Unlock()
		if !p.bets.Knows(eventID) {
			p.bets.Close(eventID, p.env.now())
		}
		return
	}
	bet := event.Bet
	if bet == prediction.BetWaiting {
		delete(p.predictions, eventID)
	} else {
		event.Bet = prediction.BetPlaced
	}
	announced := *event
	p.predMu.Unlock()

	switch bet {
	case prediction.BetWaiting:
		p.bets.Close(eventID, p.env.now())
		reason := "a bet was already made on it"
		p.logSkippedBet(event.Streamer, skippedBet{events.EventBetGeneral, reason, reason})
	case prediction.BetUnanswered:
		p.betPlaced(&announced)
	}
}

// settleBet records the result of a bet the miner made. The channel and the
// account are both told a result; whichever comes first counts.
func (p *Client) settleBet(eventID string, result map[string]interface{}) {
	p.predMu.Lock()
	event := p.predictions[eventID]
	delete(p.predictions, eventID)
	p.predMu.Unlock()
	if event != nil && p.bets.Close(eventID, p.env.now()) {
		p.logPredictionResult(event, result)
	}
}
