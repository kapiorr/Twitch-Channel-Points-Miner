package twitch

import (
	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// ClaimMoment redeems a community moment callout.
func (t *Client) ClaimMoment(streamer *domain.Streamer, momentID string) error {
	if momentID == "" {
		return nil
	}
	op := twitchapi.GQLOperations.CommunityMomentCalloutClaim.With(map[string]interface{}{"input": map[string]interface{}{"momentID": momentID}})
	return t.mutate(op, "claimCommunityMoment")
}
