package miner

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
	"github.com/kWAYTV/twitch-points-miner/internal/twitch"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// maxNamesInSummary keeps the load summary to one readable line.
const maxNamesInSummary = 10

// loadStreamers looks up every target a few at a time and returns the ones it
// found, in the order they were asked for. Those Twitch could not answer for
// are kept in m.late. Nobody's presence is announced while this runs;
// logLoadSummary reports everyone at once.
func (m *Miner) loadStreamers(names []string) []*domain.Streamer {
	m.startingUp.Store(true)
	defer m.startingUp.Store(false)

	names = uniqueLogins(names)
	loaded := make([]*domain.Streamer, len(names))
	failed := make([]error, len(names))
	forEachIndex(len(names), streamerConcurrency, func(i int) {
		if stoppable.Wait(m.human.Between(0, loadStagger), m.stop) || m.stopped() {
			return
		}
		loaded[i], failed[i] = m.loadStreamer(names[i])
	})

	m.roster, m.late = newRoster(len(names)), nil
	for i, s := range loaded {
		if failed[i] != nil {
			m.logger.Errorf("could not look up %s, trying again later: %v", m.anonymizer.Name(names[i]), failed[i])
			m.late = append(m.late, target{i, names[i]})
		}
		if s != nil {
			m.add(i, s)
		}
	}
	return m.roster.all()
}

// uniqueLogins leaves out blank names and every repeat of a login, whatever
// its capitals and spaces.
func uniqueLogins(names []string) []string {
	unique := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		key := domain.LoginKey(name)
		if _, repeated := seen[key]; repeated || key == "" {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, name)
	}
	return unique
}

// loadStreamer builds one streamer with its channel id, points and presence.
// It returns nil when Twitch does not know the channel, and an error when it is
// not known whether it does.
func (m *Miner) loadStreamer(name string) (*domain.Streamer, error) {
	if name == "" {
		return nil, nil
	}
	settings := m.StreamerSettings
	if override, ok := m.StreamerOverrides[domain.LoginKey(name)]; ok {
		settings = override
	}
	s := &domain.Streamer{
		Username:    name,
		Settings:    settings,
		Stream:      domain.NewStream(),
		StreamerURL: twitchapi.ChannelURL(name),
	}
	id, err := m.twitch.GetChannelID(name)
	if err != nil {
		// if channel id can't be gotten from twitch, try checking warm start cache
		// in case streamer has changed names recently
		id = ""
		if m.warmStartCache != nil {
			entry, ok := m.warmStartCache.Get(name)
			if ok {
				id = strings.TrimSpace(entry.ChannelID)
			}
		}
		if id == "" && !errors.Is(err, twitch.ErrChannelNotFound) {
			return nil, err
		}
		if id == "" {
			m.logger.Printf("skip %s: %v", m.anonymizer.Name(name), err)
			return nil, nil
		}
	}
	s.ChannelID = id
	if m.warmStartCache != nil {
		if entry, ok := m.warmStartCache.Get(name); ok && entry.WatchPointsLastEarned != nil {
			s.WatchPointsLastEarned = *entry.WatchPointsLastEarned
		}
	}
	prev := s.Points()
	if _, err := m.loadChannelPointsContextWithIdentityRepair(s); err != nil {
		m.logger.Printf("context for %s: %v", m.anonymizer.Name(name), err)
	} else {
		m.handlePointsUpdate(s, prev, "")
	}
	m.updatePresence(s)
	return s, nil
}

// logLoadSummary reports the loaded streamers in one line instead of one per streamer.
func (m *Miner) logLoadSummary(streamers []*domain.Streamer, took time.Duration) {
	if len(streamers) == 0 {
		return
	}
	m.logger.EmojiEventf(":white_check_mark:", events.EventStartup, "%s", m.loadSummary(streamers, took))
}

func (m *Miner) loadSummary(streamers []*domain.Streamer, took time.Duration) string {
	var online []string
	for _, s := range streamers {
		if s.IsOnline {
			online = append(online, m.styledStreamerName(s))
		}
	}
	noun := "streamers"
	if len(streamers) == 1 {
		noun = "streamer"
	}
	summary := fmt.Sprintf("%d %s loaded in %s: %d online", len(streamers), noun, formatLoadDuration(took), len(online))
	if len(online) > 0 {
		shown := online
		if len(shown) > maxNamesInSummary {
			shown = shown[:maxNamesInSummary]
		}
		names := strings.Join(shown, ", ")
		if hidden := len(online) - len(shown); hidden > 0 {
			names += fmt.Sprintf(" and %d more", hidden)
		}
		summary += " (" + names + ")"
	}
	return summary + fmt.Sprintf(", %d offline", len(streamers)-len(online))
}

func formatLoadDuration(d time.Duration) string {
	if d >= time.Minute {
		return fmt.Sprintf("%.1f minutes", d.Minutes())
	}
	return fmt.Sprintf("%.1f seconds", d.Seconds())
}
