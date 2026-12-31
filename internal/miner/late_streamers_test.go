package miner

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

func TestMiner_loadStreamers_oneChannelOnce(t *testing.T) {
	t.Run("a login in other capitals and spaces", func(t *testing.T) {
		h := setup(t, Options{})
		h.twitch.Channels["alice"] = &fakeChannel{ID: "1"}
		h.twitch.Channels["bob"] = &fakeChannel{ID: "2"}

		got := h.miner.loadStreamers([]string{"alice", "Alice", " alice ", "", "bob"})

		if want := []string{"alice", "bob"}; !reflect.DeepEqual(logins(got), want) {
			t.Errorf("loaded %q, want %q", logins(got), want)
		}
	})

	t.Run("two logins of one channel", func(t *testing.T) {
		h := setup(t, Options{})
		h.twitch.Channels["alice"] = &fakeChannel{ID: "1"}
		h.cache.UpdateFromStreamer(&domain.Streamer{Username: "oldalice", ChannelID: "1"}, testNow.Add(-time.Hour))

		got := h.miner.loadStreamers([]string{"alice", "oldalice"})

		if want := []string{"alice"}; !reflect.DeepEqual(logins(got), want) {
			t.Errorf("loaded %q, want %q", logins(got), want)
		}
	})
}

func TestMiner_lookUpLate(t *testing.T) {
	h := setup(t, Options{})
	h.miner.initialPoints = map[string]int{}
	h.twitch.Channels["alice"] = &fakeChannel{ID: "1", Points: 250}
	h.twitch.Channels["bob"] = &fakeChannel{ID: "2"}
	h.twitch.Fail["GetChannelID"] = errors.New("503")
	if got := h.miner.loadStreamers([]string{"alice", "ghost", "bob"}); len(got) != 0 {
		t.Fatalf("loaded %q during the outage, want nobody", logins(got))
	}
	wantLog := []string{
		"[ERROR] could not look up alice, trying again later: 503",
		"[ERROR] could not look up ghost, trying again later: 503",
		"[ERROR] could not look up bob, trying again later: 503",
	}
	if got := h.logLines(t); !reflect.DeepEqual(got, wantLog) {
		t.Errorf("log = %q, want %q", got, wantLog)
	}

	if got := h.miner.lookUpLate(); len(got) != 0 {
		t.Errorf("found %q while the outage lasts, want nobody", logins(got))
	}
	delete(h.twitch.Fail, "GetChannelID")
	got := h.miner.lookUpLate()

	want := []string{"alice", "bob"}
	if !reflect.DeepEqual(logins(got), want) {
		t.Errorf("found %q, want %q", logins(got), want)
	}
	if mined := logins(h.miner.roster.all()); !reflect.DeepEqual(mined, want) {
		t.Errorf("mining %q, want %q", mined, want)
	}
	if len(h.miner.late) != 0 {
		t.Errorf("still looking for %v, want nobody", h.miner.late)
	}
	if gained := h.miner.gainOf(got[0]); gained != 0 {
		t.Errorf("alice counts as having gained %d, want 0", gained)
	}
}

func TestMiner_findLateStreamers_stops(t *testing.T) {
	h := setup(t, Options{})
	h.miner.late = []target{{0, "alice"}}
	stop := make(chan struct{})
	close(stop)

	h.miner.findLateStreamers(func([]*domain.Streamer) { t.Error("followed someone after the end") }, stop)
}

func TestMiner_refreshContexts_firstBalance(t *testing.T) {
	h := setup(t, Options{})
	h.twitch.Channels["alice"] = &fakeChannel{ID: "1", Points: 250}
	h.twitch.Fail["LoadChannelPointsContext"] = errors.New("503")
	streamers := h.miner.loadStreamers([]string{"alice"})
	delete(h.twitch.Fail, "LoadChannelPointsContext")

	h.miner.refreshContexts(streamers)

	if gained := h.miner.gainOf(streamers[0]); gained != 0 {
		t.Errorf("alice counts as having gained %d, want 0: the balance was only unknown", gained)
	}
}

func TestMiner_loadStreamers_stopped(t *testing.T) {
	h := setup(t, Options{})
	h.twitch.Channels["alice"] = &fakeChannel{ID: "1"}
	h.miner.stop = make(chan struct{})
	h.miner.halt()

	if got := h.miner.loadStreamers([]string{"alice"}); len(got) != 0 {
		t.Errorf("loaded %q after the session ended, want nobody", logins(got))
	}
}

func TestMiner_lookUpLate_stopped(t *testing.T) {
	h := setup(t, Options{})
	h.twitch.Channels["alice"] = &fakeChannel{ID: "1"}
	h.miner.late = []target{{0, "alice"}}
	h.miner.stop = make(chan struct{})
	h.miner.halt()

	if got := h.miner.lookUpLate(); len(got) != 0 {
		t.Errorf("found %q after the session ended, want nobody", logins(got))
	}
}
