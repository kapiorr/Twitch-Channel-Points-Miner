package pubsub

import (
	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/jsonvalue"
)

func (p *Client) processCommunityPointChannel(topic string, payload map[string]interface{}) error {
	channelID := topicChannelID(topic, communityPointsChannelTopic)
	streamer := p.streamer(channelID)
	if streamer == nil || !streamer.Settings.CommunityGoals {
		return nil
	}
	msgType := payloadType(payload)
	switch msgType {
	case "community-goal-created", "community-goal-updated":
		data, _ := payload["data"].(map[string]interface{})
		goalData, _ := data["community_goal"].(map[string]interface{})
		if goal := domain.NewCommunityGoalFromPubSub(goalData); goal != nil && goal.ID != "" {
			streamer.SetGoal(goal)
		}
		p.account.ContributeToCommunityGoals(streamer)
	case "community-goal-deleted":
		data, _ := payload["data"].(map[string]interface{})
		goalData, _ := data["community_goal"].(map[string]interface{})
		id := jsonvalue.String(goalData["id"])
		if id != "" {
			streamer.DeleteGoal(id)
		}
	}
	return nil
}
