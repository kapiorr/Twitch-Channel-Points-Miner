package twitch

import (
	"strings"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/jsonvalue"
)

func campaignNameFromInventory(campaign map[string]interface{}) string {
	if campaign == nil {
		return ""
	}
	if name := jsonvalue.FirstString(campaign, "name", "displayName", "gameDisplayName"); name != "" {
		return name
	}
	if name, _ := jsonvalue.At(campaign, "game.displayName").(string); name != "" {
		return name
	}
	if name, _ := jsonvalue.At(campaign, "game.name").(string); name != "" {
		return name
	}
	return ""
}

func rewardNameFromInventory(drop map[string]interface{}) string {
	if drop == nil {
		return ""
	}
	if benefit, ok := drop["benefit"].(map[string]interface{}); ok {
		if name := jsonvalue.FirstString(benefit, "name", "displayName"); name != "" {
			return name
		}
	}
	if name := jsonvalue.FirstString(drop, "name", "displayName"); name != "" {
		return name
	}
	if name, _ := jsonvalue.At(drop, "benefit.edges.0.node.name").(string); name != "" {
		return name
	}
	return ""
}

func dropStatusesFromInventory(inv map[string]interface{}) []DropStatus {
	if inv == nil {
		return nil
	}
	active, _ := inv["dropCampaignsInProgress"].([]interface{})
	statuses := make([]DropStatus, 0)
	for _, c := range active {
		campaign, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		campaignName := campaignNameFromInventory(campaign)
		gameName := gameNameFromInventory(campaign)
		channelName := channelNameFromInventory(campaign)
		connected, said := jsonvalue.At(campaign, "self.isAccountConnected").(bool)
		linkURL := jsonvalue.String(campaign["accountLinkURL"])
		campaignEnds := timeFromInventory(campaign["endAt"])
		td, _ := campaign["timeBasedDrops"].([]interface{})
		for _, d := range td {
			inner, ok := d.(map[string]interface{})
			if !ok {
				continue
			}
			self, _ := inner["self"].(map[string]interface{})
			if self == nil {
				continue
			}
			claimed, _ := self["isClaimed"].(bool)
			current, required := dropProgress(inner, self)
			endsAt := timeFromInventory(inner["endAt"])
			if endsAt.IsZero() {
				endsAt = campaignEnds
			}
			statuses = append(statuses, DropStatus{
				DropInstanceID: jsonvalue.FirstString(self, "dropInstanceID"),
				RewardName:     rewardNameFromInventory(inner),
				CampaignName:   campaignName,
				GameName:       gameName,
				ChannelName:    channelName,
				CurrentValue:   current,
				RequiredValue:  required,
				Claimable:      dropClaimable(inner, self, current, required, claimed),
				Claimed:        claimed,

				AccountNotConnected: said && !connected,
				AccountLinkURL:      linkURL,
				EndsAt:              endsAt,
			})
		}
	}
	return statuses
}

func gameNameFromInventory(campaign map[string]interface{}) string {
	if campaign == nil {
		return ""
	}
	if game, ok := campaign["game"].(map[string]interface{}); ok {
		if name := jsonvalue.FirstString(game, "displayName", "name"); name != "" {
			return name
		}
	}
	return jsonvalue.FirstString(campaign, "gameDisplayName", "gameName")
}

func channelNameFromInventory(campaign map[string]interface{}) string {
	if campaign == nil {
		return ""
	}
	if name := jsonvalue.FirstString(campaign, "channelLogin", "channelName", "channelDisplayName"); name != "" {
		return name
	}
	if name := nestedChannelName(campaign); name != "" {
		return name
	}
	for _, key := range []string{"channels", "eligibleChannels", "allowChannels", "allowedChannels"} {
		if name := channelNameFromList(campaign[key]); name != "" {
			return name
		}
	}
	return ""
}

func channelNameFromList(raw interface{}) string {
	channels, ok := raw.([]interface{})
	if !ok {
		return ""
	}
	for _, item := range channels {
		channel, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if name := jsonvalue.FirstString(channel, "login", "name", "displayName"); name != "" {
			return name
		}
		if name := nestedChannelName(channel); name != "" {
			return name
		}
	}
	return ""
}

// nestedChannelName is the name of the channel described under "channel".
func nestedChannelName(node map[string]interface{}) string {
	for _, path := range []string{"channel.login", "channel.name", "channel.displayName"} {
		if name, _ := jsonvalue.At(node, path).(string); strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return ""
}

func dropClaimable(drop map[string]interface{}, self map[string]interface{}, current, required int, claimed bool) bool {
	if claimed {
		return false
	}
	for _, data := range []map[string]interface{}{self, drop} {
		for _, key := range []string{"isClaimable", "claimable", "canClaim", "isClaimAvailable", "isClaimReady"} {
			if val, ok := data[key].(bool); ok {
				return val
			}
		}
	}
	return required > 0 && current >= required
}

func dropProgress(drop map[string]interface{}, self map[string]interface{}) (int, int) {
	current := jsonvalue.FirstInt(self, "currentMinutesWatched", "currentSecondsWatched", "currentProgress", "currentAmount")
	required := jsonvalue.FirstInt(drop, "requiredMinutesWatched", "requiredSecondsWatched", "requiredProgress", "requiredAmount")
	if required == 0 {
		required = jsonvalue.FirstInt(self, "requiredMinutesWatched", "requiredSecondsWatched")
	}
	return current, required
}

// timeFromInventory reads a time Twitch gives as an RFC 3339 string; anything
// else is the zero time.
func timeFromInventory(v interface{}) time.Time {
	at, err := time.Parse(time.RFC3339, jsonvalue.String(v))
	if err != nil {
		return time.Time{}
	}
	return at.UTC()
}
