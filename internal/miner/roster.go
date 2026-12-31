package miner

import (
	"sync"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

// roster is the streamers being mined, in the order they were asked for. A
// place stays empty while its streamer could not be looked up yet.
type roster struct {
	mu     sync.Mutex
	places []*domain.Streamer
}

func newRoster(size int) *roster {
	return &roster{places: make([]*domain.Streamer, size)}
}

// put gives a streamer its place, unless another place holds the same channel.
func (r *roster) put(place int, streamer *domain.Streamer) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, other := range r.places {
		if other != nil && other.ChannelID == streamer.ChannelID {
			return false
		}
	}
	r.places[place] = streamer
	return true
}

// all is every streamer found so far.
func (r *roster) all() []*domain.Streamer {
	streamers := make([]*domain.Streamer, 0)
	if r == nil {
		return streamers
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, streamer := range r.places {
		if streamer != nil {
			streamers = append(streamers, streamer)
		}
	}
	return streamers
}
