package pubsub

import (
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

// followAwaitedBets picks up the bets an earlier session made, so that this
// one records their results.
func (p *Client) followAwaitedBets() {
	p.dropOverdueBets()
	for _, bet := range p.bets.Awaited() {
		streamer := p.streamer(bet.ChannelID)
		if streamer == nil {
			// The channel is not mined any more; the bet still has a result.
			streamer = &domain.Streamer{Username: bet.Streamer, ChannelID: bet.ChannelID}
		}
		p.predictions[bet.EventID] = bet.Event(streamer)
	}
}

func (p *Client) watchOverdueBets(stop <-chan struct{}) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			p.dropOverdueBets()
		}
	}
}

// dropOverdueBets gives up on bets whose result should have come long ago,
// for example because the connection was down when it was announced.
func (p *Client) dropOverdueBets() {
	for _, bet := range p.bets.DropOverdue(p.env.now()) {
		p.forget(bet.EventID)
		if !bet.Placed {
			continue
		}
		label := prediction.Label(p.anonymizer.Name(bet.Streamer), bet.Title)
		p.logger.Eventf(events.EventBetGeneral, "%s - Result: unknown, Twitch never sent it", label)
	}
}
