package twitch

import (
	"errors"
	"fmt"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/jsonvalue"
	"github.com/kWAYTV/twitch-points-miner/internal/random"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// ContributeToCommunityGoals mirrors the site behavior by spending points into
// active community goals. A second call for a streamer waits for the first, and
// then asks Twitch anew what was already given.
func (t *Client) ContributeToCommunityGoals(streamer *domain.Streamer) {
	if streamer == nil || !streamer.Settings.CommunityGoals || !streamer.HasOpenGoal() {
		return
	}
	streamer.Contributing.Lock()
	defer streamer.Contributing.Unlock()

	op := twitchapi.GQLOperations.UserPointsContribution.With(map[string]interface{}{"channelLogin": streamer.Username})
	resp, err := t.PostGQL(op)
	if err != nil {
		t.goalFailed(streamer, err)
		return
	}
	contribs := jsonvalue.At(resp, "data.user.channel.self.communityPoints.goalContributions")
	arr, ok := contribs.([]interface{})
	if !ok {
		return
	}
	for _, raw := range arr {
		goalContribution, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		goalData, _ := goalContribution["goal"].(map[string]interface{})
		goalID, _ := goalData["id"].(string)
		if goalID == "" {
			continue
		}
		goal := streamer.Goal(goalID)
		if !goal.Open() {
			continue
		}
		userPoints := jsonvalue.Int(goalContribution["userPointsContributedThisStream"])
		userLeft := goal.PerStreamUserMaximumContribution - userPoints
		amount := min(goal.AmountLeft(), userLeft, streamer.Points())
		if amount > 0 {
			if err := t.ContributeToCommunityGoal(streamer, goalID, goal.Title, amount); err != nil {
				t.goalFailed(streamer, err)
			}
		}
	}
}

func (t *Client) goalFailed(streamer *domain.Streamer, err error) {
	if t.logger != nil {
		t.logger.Errorf("community goal %s: %v", t.anonymizer.Shown(streamer), err)
	}
}

// ContributeToCommunityGoal sends a single contribution transaction.
func (t *Client) ContributeToCommunityGoal(streamer *domain.Streamer, goalID, title string, amount int) error {
	if amount <= 0 || goalID == "" {
		return nil
	}
	op := twitchapi.GQLOperations.ContributeCommunityPointsCommunityGoal.With(map[string]interface{}{
		"input": map[string]interface{}{
			"amount":        amount,
			"channelID":     streamer.ChannelID,
			"goalID":        goalID,
			"transactionID": random.Hex(16),
		},
	})
	err := t.mutate(op, "contributeCommunityPointsCommunityGoal")
	var refused refusedError
	if errors.As(err, &refused) {
		if t.anonymizer.Enabled() {
			return fmt.Errorf("unable to contribute: %s", refused.reason)
		}
		return fmt.Errorf("unable to contribute to %s: %s", title, refused.reason)
	}
	if err != nil {
		return err
	}
	streamer.Spend(amount)
	return nil
}
