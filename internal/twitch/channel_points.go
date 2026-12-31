package twitch

import (
	"fmt"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// LoadChannelPointsContext fetches points and claims any bonuses.
func (t *Client) LoadChannelPointsContext(streamer *domain.Streamer) (int, error) {
	op := twitchapi.GQLOperations.ChannelPointsContext.With(map[string]interface{}{"channelLogin": streamer.Username})
	var resp gqlChannelPointsContextResponse
	if err := t.PostGQLDecode(op, &resp); err != nil {
		return 0, err
	}
	name := t.anonymizer.Shown(streamer)
	channel := resp.Data.Community.Channel
	if reason := gqlErrors(resp.Errors); reason != "" && (channel == nil || channel.Self == nil) {
		return 0, fmt.Errorf("no balance for %s: %s", name, reason)
	}
	if channel == nil {
		return 0, fmt.Errorf("channel missing for %s: %w", name, ErrChannelNotFound)
	}
	enabled := channel.CommunityPointsSettings.IsEnabled
	if channel.Self != nil {
		// Only an explicit isEnabled=false counts: a missing field must not switch streaks off everywhere.
		disabled := enabled != nil && !*enabled
		if disabled != streamer.ChannelPointsDisabled {
			if disabled {
				t.debugf("channel points are disabled on %s", name)
			} else {
				t.debugf("channel points are enabled on %s", name)
			}
		}
		streamer.ChannelPointsDisabled = disabled
	}
	if channel.Self == nil || (channel.Self.CommunityPoints == nil && enabled != nil && *enabled) {
		return 0, fmt.Errorf("no balance for %s in Twitch's answer", name)
	}
	pointsData := channel.Self.CommunityPoints
	if pointsData == nil {
		// Channel points are off on this channel.
		streamer.SetPoints(0)
		streamer.SetMultipliers(nil)
		return 0, nil
	}
	balance := pointsData.Balance
	streamer.SetPoints(balance)
	if len(pointsData.ActiveMultipliers) > 0 {
		streamer.SetMultipliers(pointsData.ActiveMultipliers)
	} else {
		streamer.SetMultipliers(nil)
	}
	if streamer.Settings.CommunityGoals {
		streamer.SetGoals(parseCommunityGoalsJSON(channel.CommunityPointsSettings.Goals))
		t.ContributeToCommunityGoals(streamer)
	}
	if pointsData.AvailableClaim != nil {
		claimID := pointsData.AvailableClaim.ID
		if claimID == "" {
			t.debugf("availableClaim present but missing id for %s", name)
			return balance, nil
		}
		if t.logger != nil {
			if t.anonymizer.Enabled() {
				t.logger.EmojiPrintf(":gift:", "Pending bonus detected for %s", name)
			} else {
				t.logger.EmojiPrintf(":gift:", "Pending bonus detected for %s (claim %s, channel %s)", name, claimID, streamer.ChannelID)
			}
		}
		if err := t.ClaimBonus(streamer, claimID); err != nil {
			if t.logger != nil {
				t.logger.Errorf("claim bonus on context load for %s failed: %v", name, err)
			}
		} else if t.logger != nil {
			if t.anonymizer.Enabled() {
				t.logger.Printf("Claim bonus success for %s", name)
			} else {
				t.logger.Printf("Claim bonus success for %s (claim %s)", name, claimID)
			}
		}
	}
	return balance, nil
}
