package miner

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/ansi"
	"github.com/kWAYTV/twitch-points-miner/internal/chat"
	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/humanize"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
	"github.com/kWAYTV/twitch-points-miner/internal/privacy"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
	"github.com/kWAYTV/twitch-points-miner/internal/streak"
)

const (
	colorGreen       = ansi.ColorGreen
	colorRed         = ansi.ColorRed
	colorCyan        = ansi.ColorCyan
	colorGameLabel   = ansi.ColorPurple
	colorDropsAccent = ansi.ColorYellow
	colorReset       = ansi.ColorReset
)

type Miner struct {
	Username          string
	StreamerSettings  domain.StreamerSettings
	StreamerOverrides map[string]domain.StreamerSettings
	logger            *logging.Logger
	startedAt         time.Time
	twitch            twitchAPI
	clock             func() time.Time
	roster            *roster
	// late is the streamers that could not be looked up yet.
	late            []target
	initialPoints   map[string]int
	initialPointsMu sync.Mutex
	startingUp      atomic.Bool
	// stop ends the session's loops once it is closed; work counts them.
	stop     chan struct{}
	stopOnce sync.Once
	work     stoppable.Group
	// restart ends the session when it is closed; nil never does.
	restart             <-chan struct{}
	watchPriorities     []watchPriority
	streamerExclusions  map[string]struct{}
	gamePriority        []string
	gamePriorityIndex   map[string]int
	gameExclusions      map[string]struct{}
	chat                chatRooms
	disableAtInNickname bool
	showGameInfo        bool
	showDropsProgress   bool
	// dropsWatchAlone gives a stream whose drops can still gain minutes the
	// whole watch, without a second stream beside it.
	dropsWatchAlone bool
	// dropsAloneFor is the stream watched alone for drops last round, so the
	// switch into and out of that is logged once.
	dropsAloneFor      string
	logWatchQueue      bool
	anonymizer         *privacy.Anonymizer
	human              *humanize.Timing
	warmStartCache     *streak.WarmStartCache
	warmStartCachePath string
	// heartbeatPath is the file the time of each watch round is written to;
	// empty when no heartbeat is kept.
	heartbeatPath       string
	beforeExit          func()
	activeStreakWatches map[string]streak.ActiveWatch
	activeStreakMu      sync.Mutex
}

// Options is everything a Miner is configured with.
type Options struct {
	Username            string
	HeartbeatPath       string
	Logger              logging.LoggerSettings
	StreamerSettings    domain.StreamerSettings
	StreamerOverrides   map[string]domain.StreamerSettings
	WatchPriority       []string
	StreamersExclude    []string
	GamePriority        []string
	GameExclude         []string
	DisableAtInNickname bool
	ShowGame            bool
	WatchQueueLogging   bool
	ShowDropsProgress   bool
	// DropsWatchAlone watches a stream with drops still to earn on its own.
	// Off by default: Twitch counts drop minutes beside a second stream too.
	DropsWatchAlone bool
	// Humanize varies timings the way a viewer's vary.
	Humanize bool
	// Restart ends the session without ending the program: Mine and
	// MineFollowers return once it is closed, so that the caller can start
	// another session, for example with changed settings. Nil never does.
	Restart <-chan struct{}
	// BeforeExit runs right before the session ends the program, for example to
	// send the notifications that are still waiting. Nil does nothing.
	BeforeExit func()
}

// New returns a Miner that is ready to Mine and writes to logger. It does not
// contact Twitch yet.
func New(options Options, logger *logging.Logger) *Miner {
	options.StreamerSettings.Default()
	gamePriority := normalizeNames(options.GamePriority)
	m := &Miner{
		Username:            options.Username,
		StreamerSettings:    options.StreamerSettings,
		StreamerOverrides:   options.StreamerOverrides,
		logger:              logger,
		initialPoints:       make(map[string]int),
		watchPriorities:     parseWatchPriorities(options.WatchPriority),
		streamerExclusions:  nameSet(normalizeNames(options.StreamersExclude)),
		gamePriority:        gamePriority,
		gamePriorityIndex:   positions(gamePriority),
		gameExclusions:      nameSet(normalizeNames(options.GameExclude)),
		disableAtInNickname: options.DisableAtInNickname,
		showGameInfo:        options.ShowGame,
		showDropsProgress:   options.ShowDropsProgress,
		dropsWatchAlone:     options.DropsWatchAlone,
		logWatchQueue:       options.WatchQueueLogging,
		anonymizer:          privacy.New(options.Logger.AnonymizeLogs),
		human:               humanize.New(options.Humanize),
		warmStartCachePath:  warmStartCachePathFor(options.Username),
		heartbeatPath:       options.HeartbeatPath,
		beforeExit:          options.BeforeExit,
		restart:             options.Restart,
		activeStreakWatches: make(map[string]streak.ActiveWatch),
	}
	m.chat = chat.NewPresence(options.Username, m.chatToken, m.logger, options.DisableAtInNickname, m.anonymizer, m.styledStreamerName)
	return m
}

// now is the miner's clock: the wall clock unless another was given.
func (m *Miner) now() time.Time {
	if m == nil || m.clock == nil {
		return time.Now()
	}
	return m.clock()
}

// chatToken is empty until the miner has logged in.
func (m *Miner) chatToken() string {
	if m.twitch == nil {
		return ""
	}
	return m.twitch.ChatToken()
}

// Mine runs the miner for an explicit list of streamers. It returns an error
// when the session could not start, and otherwise only once Options.Restart
// ends the session; a signal ends the program. A Miner runs one session.
func (m *Miner) Mine(streamers []string) error {
	return m.run(streamers, false, domain.FollowersOrderASC)
}

// MineFollowers runs the miner using the follower list.
func (m *Miner) MineFollowers(order domain.FollowersOrder) error {
	return m.run(nil, true, order)
}

func (m *Miner) filterExcludedTargets(targets []string) ([]string, int) {
	if len(targets) == 0 || len(m.streamerExclusions) == 0 {
		return targets, 0
	}
	filtered := make([]string, 0, len(targets))
	excluded := 0
	for _, name := range targets {
		key := domain.LoginKey(name)
		if key == "" {
			continue
		}
		if _, ok := m.streamerExclusions[key]; ok {
			excluded++
			continue
		}
		filtered = append(filtered, name)
	}
	return filtered, excluded
}
