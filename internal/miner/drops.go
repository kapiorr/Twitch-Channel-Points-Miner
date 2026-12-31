package miner

import (
	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

func (m *Miner) shouldClaimDrops(streamers []*domain.Streamer) bool {
	if m.StreamerSettings.ClaimDrops {
		return true
	}
	for _, streamer := range streamers {
		if streamer != nil && streamer.Settings.ClaimDrops {
			return true
		}
	}
	// Those still being looked up will want it once they are found.
	for _, missing := range m.late {
		if m.StreamerOverrides[domain.LoginKey(missing.name)].ClaimDrops {
			return true
		}
	}
	return false
}
