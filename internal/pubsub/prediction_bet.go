package pubsub

import (
	"errors"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/points"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

// placePrediction bets on a followed prediction, or stops following it when
// the bet is skipped or refused.
func (p *Client) placePrediction(eventID string) {
	event, skipped, due := p.takeDueBet(eventID)
	if !due {
		return
	}
	if skipped != nil {
		p.logSkippedBet(event.Streamer, *skipped)
		return
	}
	// The bet is noted before it is sent: a session or a program that starts
	// while the answer is under way must not send it again.
	if err := p.bets.Send(event.Sent(p.env.now())); err != nil {
		p.logger.Errorf("could not save the bet for %s, so a restart may repeat it: %v", p.anonymizer.Shown(event.Streamer), p.anonymizer.WithoutPaths(err))
	}
	if p.stopped() {
		p.bets.Withdraw(eventID)
		return
	}
	err := p.account.MakePrediction(event)
	refused := errors.As(err, new(prediction.RefusedError))
	switch {
	case err == nil || (!refused && p.confirmedMeanwhile(eventID)):
		p.betPlaced(event)
	case refused:
		p.betFailed(event, err)
		p.forget(eventID)
		p.bets.Close(eventID, p.env.now())
	default:
		// Twitch may have taken the bet although its answer never came. The
		// event stays followed, so that a result still counts.
		p.betFailed(event, err)
	}
}

// takeDueBet decides the bet of an event whose time has come and marks it as
// being sent. It returns a copy of the event, which messages arriving from now
// on don't change. due is false when there is no bet to make any more.
func (p *Client) takeDueBet(eventID string) (due *prediction.Event, skipped *skippedBet, ok bool) {
	p.predMu.Lock()
	defer p.predMu.Unlock()
	event := p.predictions[eventID]
	if event == nil || event.Streamer == nil || event.Bet != prediction.BetWaiting || p.stopped() {
		return nil, nil, false
	}
	decision, skipped := decideBet(event)
	if skipped != nil {
		delete(p.predictions, eventID)
		return event, skipped, true
	}
	// A viewer types a round number. Rounded down, the stake stays within
	// every limit it passed.
	event.Decision.Amount = p.env.human.Stake(decision.Amount)
	event.Bet = prediction.BetSending
	taken := *event
	return &taken, nil, true
}

// confirmedMeanwhile reports whether Twitch announced a bet whose own answer
// got lost. Until it does, the bet counts as unanswered.
func (p *Client) confirmedMeanwhile(eventID string) bool {
	p.predMu.Lock()
	defer p.predMu.Unlock()
	event := p.predictions[eventID]
	if event == nil {
		return false
	}
	if event.Bet == prediction.BetPlaced {
		return true
	}
	event.Bet = prediction.BetUnanswered
	return false
}

// betPlaced records that Twitch took a bet. After a reload both the session that
// sent it and the next one can hear so; the first to hear records it.
func (p *Client) betPlaced(event *prediction.Event) {
	p.predMu.Lock()
	if followed := p.predictions[event.EventID]; followed != nil {
		followed.Bet = prediction.BetPlaced
	}
	p.predMu.Unlock()
	if !p.bets.Placed(event.EventID) {
		return
	}
	p.deductStake(event.Streamer, event.Decision.Amount)
	p.logPlacedBet(event)
}

func (p *Client) betFailed(event *prediction.Event, err error) {
	p.logger.ErrorEventf(events.EventBetFailed, "prediction %s: %v", p.anonymizer.Shown(event.Streamer), err)
}

// forget stops following a prediction.
func (p *Client) forget(eventID string) {
	p.predMu.Lock()
	delete(p.predictions, eventID)
	p.predMu.Unlock()
}

// logSkippedBet logs the skip. The two "general" reasons always use the display
// name; the filter reasons show the real name and figures unless logs are anonymised.
func (p *Client) logSkippedBet(streamer *domain.Streamer, skipped skippedBet) {
	if p.anonymizer.Enabled() || skipped.event == events.EventBetGeneral {
		p.logger.Eventf(skipped.event, "Skip bet for %s: %s", p.anonymizer.Shown(streamer), skipped.public)
		return
	}
	p.logger.Eventf(skipped.event, "Skip bet for %s: %s", p.anonymizer.Shown(streamer), skipped.detail)
}

// deductStake takes the stake off the balance right away. The payout or refund
// arrives later as a points event.
func (p *Client) deductStake(streamer *domain.Streamer, stake int) {
	if stake <= 0 || p.streamer(streamer.ChannelID) != streamer {
		return
	}
	if p.onGain != nil {
		p.onGain(streamer, -stake, "PREDICTION", 0)
		return
	}
	streamer.Spend(stake)
}

func (p *Client) logPlacedBet(event *prediction.Event) {
	outcome := event.DecisionOutcomeString() + chanceNote(event.Basis)
	if p.anonymizer.Enabled() {
		p.logger.EmojiEventf(":four_leaf_clover:", events.EventBetGeneral, "Place bet on: %s for %s", outcome, p.anonymizer.Shown(event.Streamer))
		return
	}
	p.logger.EmojiEventf(":four_leaf_clover:", events.EventBetGeneral, "Place %s points on: %s for %s", points.Format(event.Decision.Amount), outcome, p.anonymizer.Shown(event.Streamer))
}
