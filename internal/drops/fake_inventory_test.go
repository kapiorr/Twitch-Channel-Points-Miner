package drops

import "github.com/kWAYTV/twitch-points-miner/internal/twitch"

// fakeInventory hands back the drops, statuses and error it holds, and keeps
// the claims asked of it. Twitch too can hand over some drops and fail another.
type fakeInventory struct {
	Claimed  []twitch.ClaimedDrop
	Statuses []twitch.DropStatus
	Err      error
	Calls    []string
}

func (i *fakeInventory) ClaimAllDropsFromInventoryWithStatuses() ([]twitch.ClaimedDrop, []twitch.DropStatus, error) {
	i.Calls = append(i.Calls, "claim")
	return i.Claimed, i.Statuses, i.Err
}
