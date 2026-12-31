package main

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/dashboard"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

// clock is the time the store stamps its records with: wherever seed has
// moved it to, and the real time once seed is done.
type clock struct {
	at   time.Time
	live bool
}

func (c *clock) now() time.Time {
	if c.live {
		return time.Now()
	}
	return c.at
}

// channel is one made-up streamer: what the account holds there, and the
// hours they stream. The hours are counted on a clock whose midnight is the
// moment the preview starts, so the same channels are live on every run.
type channel struct {
	name       string
	points     int
	from, to   int
	online     bool
	watchedFor int
	// decidedOn is the day it was last decided whether they stream; off is
	// what was decided.
	decidedOn int
	off       bool
}

const (
	seedDays = 30
	seedStep = 5 * time.Minute
)

var questions = []string{
	"Will the boss go down on the first try?",
	"Top five this match?",
	"Does the run finish under two hours?",
	"Who takes the next round?",
	"More than ten kills this game?",
}

// seed fills the store with a month of history: streams going live and
// ending, points for watching, bonus claims, streaks, and bets won and lost.
// The same history is made on every run.
func seed(store *dashboard.Store, c *clock) {
	rng := rand.New(rand.NewSource(1))
	channels := []*channel{
		{name: "nightowl_tv", points: 48200, from: 21, to: 27},
		{name: "speedrun_sam", points: 12950, from: 14, to: 19},
		{name: "cozy_crafts", points: 3400, from: 9, to: 13},
		{name: "ranked_grind", points: 87120, from: 19, to: 25},
		{name: "retro_arcade", points: 640, from: 11, to: 15},
		{name: "chess_and_chill", points: 21780, from: 23, to: 26},
		{name: "weekend_irl", points: 150, from: 12, to: 16},
	}
	end := time.Now()
	c.at = end.Add(-seedDays * 24 * time.Hour)
	for _, ch := range channels {
		store.RecordSnapshot(ch.name, ch.points, false)
	}
	for ; c.at.Before(end); c.at = c.at.Add(seedStep) {
		ago := end.Sub(c.at)
		hour := (24 - int(ago.Hours())%24) % 24
		for _, ch := range channels {
			tick(store, rng, ch, c.at.YearDay(), hour, ago < 24*time.Hour)
		}
	}
	c.live = true
	// The miner watches two channels at a time.
	var watched []string
	for _, ch := range channels {
		store.RecordSnapshot(ch.name, ch.points, ch.online)
		if ch.online && len(watched) < 2 {
			watched = append(watched, ch.name)
		}
	}
	store.RecordWatching(watched)
}

// tick moves one channel on by one step. Now and then a stream is skipped
// for the day, but never on the last day, which is the one the page opens on.
func tick(store *dashboard.Store, rng *rand.Rand, ch *channel, day, hour int, lastDay bool) {
	live := (hour >= ch.from && hour < ch.to) || hour+24 < ch.to
	if live && !ch.online && ch.decidedOn != day {
		ch.decidedOn, ch.off = day, !lastDay && rng.Intn(6) == 0
	}
	switch {
	case live && !ch.online && !ch.off:
		ch.online, ch.watchedFor = true, 0
		store.RecordEvent("STREAMER_ONLINE", fmt.Sprintf("%s is online", ch.name))
	case !live && ch.online:
		ch.online = false
		store.RecordEvent("STREAMER_OFFLINE", fmt.Sprintf("%s is offline", ch.name))
	}
	if !ch.online {
		return
	}
	ch.watchedFor++
	gain(store, ch, 10, "WATCH")
	if ch.watchedFor == 2 {
		gain(store, ch, 450, "WATCH_STREAK")
	}
	if ch.watchedFor%3 == 0 {
		gain(store, ch, 50, "CLAIM")
	}
	if rng.Intn(60) == 0 {
		bet(store, rng, ch)
	}
}

func gain(store *dashboard.Store, ch *channel, amount int, reason string) {
	ch.points += amount
	store.RecordPoint(ch.name, ch.points, amount, reason)
}

// bet settles one prediction on the channel.
func bet(store *dashboard.Store, rng *rand.Rand, ch *channel) {
	stake := ch.points / 20 / 10 * 10
	if stake < 10 {
		return
	}
	settled := prediction.SettledBet{
		Streamer:    ch.name,
		Title:       questions[rng.Intn(len(questions))],
		Strategy:    []string{"KELLY", "KELLY", "SMART"}[rng.Intn(3)],
		Outcome:     []string{"Yes", "No"}[rng.Intn(2)],
		Stake:       stake,
		Voters:      40 + rng.Intn(400),
		TotalVoters: 600 + rng.Intn(900),
		Pool:        20000 + rng.Intn(80000),
		TotalPool:   150000 + rng.Intn(200000),
	}
	switch roll := rng.Intn(20); {
	case roll == 0:
		settled.Result = "REFUND"
	case roll < 11:
		settled.Result, settled.Gained = "WIN", stake*(60+rng.Intn(120))/100
	default:
		settled.Result, settled.Gained = "LOSE", -stake
	}
	store.RecordBet(settled)
	if settled.Gained != 0 {
		ch.points += settled.Gained
		store.RecordPoint(ch.name, ch.points, settled.Gained, "PREDICTION")
	}
	store.RecordEvent("BET_"+settled.Result, fmt.Sprintf("%s: %s %d points on %s", ch.name, settled.Result, settled.Gained, settled.Title))
}
