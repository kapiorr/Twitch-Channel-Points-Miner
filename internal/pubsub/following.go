package pubsub

import (
	"sync"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

// topicsPerConnection is how many topics Twitch takes on one connection.
const topicsPerConnection = 50

// following is which streamers a client follows and which topics it already
// listens to. Both grow while the client runs.
type following struct {
	mu          sync.RWMutex
	streamers   []*domain.Streamer
	byChannel   map[string]*domain.Streamer
	listening   map[string]struct{}
	connections int
}

// connection is the topics one connection listens to.
type connection struct {
	index  int
	topics []string
}

func (f *following) add(streamers []*domain.Streamer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byChannel == nil {
		f.byChannel = make(map[string]*domain.Streamer)
	}
	for _, s := range streamers {
		f.streamers = append(f.streamers, s)
		if s != nil && s.ChannelID != "" {
			f.byChannel[s.ChannelID] = s
		}
	}
}

// connect divides the topics nobody listens to yet over new connections.
func (f *following) connect(topics []string) []connection {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listening == nil {
		f.listening = make(map[string]struct{})
	}
	var fresh []string
	for _, topic := range topics {
		if _, listening := f.listening[topic]; !listening {
			f.listening[topic] = struct{}{}
			fresh = append(fresh, topic)
		}
	}
	var connections []connection
	for _, batch := range chunkTopics(fresh, topicsPerConnection) {
		f.connections++
		connections = append(connections, connection{f.connections, batch})
	}
	return connections
}

// streamer is the followed streamer of a channel, or nil.
func (p *Client) streamer(channelID string) *domain.Streamer {
	p.following.mu.RLock()
	defer p.following.mu.RUnlock()
	return p.following.byChannel[channelID]
}

// followed is every streamer the client follows.
func (p *Client) followed() []*domain.Streamer {
	p.following.mu.RLock()
	defer p.following.mu.RUnlock()
	return append([]*domain.Streamer(nil), p.following.streamers...)
}
