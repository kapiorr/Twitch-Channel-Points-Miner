package pubsub

import (
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/jsonvalue"
)

func (p *Client) processClaimAvailable(payload map[string]interface{}, channelID string) error {
	data, _ := payload["data"].(map[string]interface{})
	if data == nil {
		return nil
	}
	claim, _ := data["claim"].(map[string]interface{})
	claimID := jsonvalue.String(claim["id"])

	streamer := p.streamer(channelID)
	if followed := p.followed(); channelID == "" && len(followed) == 1 {
		streamer = followed[0]
		channelID = streamer.ChannelID
	}
	if streamer == nil {
		// A bonus on a channel this session doesn't mine, such as one another
		// session of the account is watching: nothing is wrong.
		p.debugf("claim-available ignored: not a mined channel")
		return nil
	}
	if claimID == "" {
		if p.anonymizer.Enabled() {
			p.logger.Errorf("claim-available ignored: [redacted]")
		} else {
			p.logger.Errorf("claim-available ignored: channel=%s claim=%s streamer=true", channelID, claimID)
			p.deepDebugf("claim-available payload: %v", payload)
		}
		return nil
	}
	p.react("bonus:"+claimID, func() {
		if err := p.account.ClaimBonus(streamer, claimID); err != nil {
			if p.anonymizer.Enabled() {
				p.logger.Errorf("claim bonus %s: %v", p.anonymizer.Shown(streamer), err)
			} else {
				p.logger.Errorf("claim bonus %s (channel %s): %v", p.anonymizer.Shown(streamer), channelID, err)
			}
		}
	})
	return nil
}

// pollPendingClaims proactively checks each streamer for any outstanding community-point bonuses.
func (p *Client) pollPendingClaims(stop <-chan struct{}) {
	ticks := p.env.human.Every(5*time.Hour, 0.2, stop)
	p.checkPendingClaims()
	for {
		select {
		case <-stop:
			return
		case <-ticks:
			p.checkPendingClaims()
		}
	}
}

func (p *Client) checkPendingClaims() {
	for _, streamer := range p.followed() {
		if p.stopped() {
			return
		}
		if streamer == nil || streamer.Username == "" || streamer.ChannelID == "" {
			continue
		}
		if p.anonymizer.Enabled() {
			p.debugf("Checking pending bonus for %s", p.anonymizer.Shown(streamer))
		} else {
			p.debugf("Checking pending bonus for %s (%s)", p.anonymizer.Shown(streamer), streamer.ChannelID)
		}
		if _, err := p.account.LoadChannelPointsContext(streamer); err != nil {
			p.logger.Errorf("pending bonus check %s: %v", p.anonymizer.Shown(streamer), err)
		}
	}
}
