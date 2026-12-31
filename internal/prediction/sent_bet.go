package prediction

import (
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

// BetState is how far a followed event's bet has come.
type BetState int

const (
	// BetWaiting is an event whose bet is not due yet.
	BetWaiting BetState = iota
	// BetSending is a bet on its way to Twitch.
	BetSending
	// BetUnanswered is a bet that was sent and got no clear answer.
	BetUnanswered
	// BetPlaced is a bet Twitch took.
	BetPlaced
)

// SentBet is what has to be kept of a bet to record its result later, even
// from another session.
type SentBet struct {
	EventID   string          `json:"event_id"`
	Streamer  string          `json:"streamer"`
	ChannelID string          `json:"channel_id"`
	Title     string          `json:"title"`
	Strategy  domain.Strategy `json:"strategy"`
	Outcomes  []Outcome       `json:"outcomes"`
	Decision  Decision        `json:"decision"`
	Basis     Basis           `json:"basis"`
	SentAt    time.Time       `json:"sent_at"`
	// Placed is false until Twitch says it took the bet.
	Placed bool `json:"placed"`
}

// Sent describes the event's bet at the moment it is sent.
func (p *Event) Sent(now time.Time) SentBet {
	bet := SentBet{
		EventID:  p.EventID,
		Title:    p.Title,
		Strategy: p.strategy(),
		Outcomes: p.Outcomes,
		Decision: p.Decision,
		Basis:    p.Basis,
		SentAt:   now,
	}
	if p.Streamer != nil {
		bet.Streamer = p.Streamer.Username
		bet.ChannelID = p.Streamer.ChannelID
	}
	return bet
}

// Event returns the event the bet was made on, to follow it again.
func (b SentBet) Event(streamer *domain.Streamer) *Event {
	event := &Event{
		Streamer: streamer,
		EventID:  b.EventID,
		Title:    b.Title,
		Strategy: b.Strategy,
		Outcomes: b.Outcomes,
		Decision: b.Decision,
		Basis:    b.Basis,
		Bet:      BetUnanswered,
	}
	if b.Placed {
		event.Bet = BetPlaced
	}
	return event
}
