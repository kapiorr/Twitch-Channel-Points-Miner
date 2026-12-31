package miner

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/drops"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/project"
	"github.com/kWAYTV/twitch-points-miner/internal/pubsub"
	"github.com/kWAYTV/twitch-points-miner/internal/twitch"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

func (m *Miner) run(streamers []string, useFollowers bool, order domain.FollowersOrder) error {
	m.startedAt = m.now()
	m.stop = make(chan struct{})
	m.initialPoints = make(map[string]int)
	m.logger.Printf("%s | %s", project.Name, project.VersionLabel())
	m.logger.Println(project.URL)
	m.work.Go(m.stopOnRestart)

	tw, targets, err := m.logIn(streamers, useFollowers, order)
	if m.stopped() {
		return nil
	}
	if err != nil {
		m.halt()
		return err
	}
	sessionID := newSessionID()
	m.logger.EmojiEventf(":green_circle:", events.EventStartup, "Start session: '%s'", sessionID)
	m.loadWarmStartCache()

	targets, excludedCount := m.filterExcludedTargets(targets)
	if excludedCount > 0 {
		m.logger.EmojiPrintf(":no_entry_sign:", "Excluded %d streamer(s) via streamers_exclude", excludedCount)
	}

	loadStartedAt := m.now()
	m.logger.EmojiPrintf(":hourglass_flowing_sand:", "Loading data for %d streamer(s). Please wait...", len(targets))
	streamerObjs := m.loadStreamers(targets)
	if m.stopped() {
		m.endSession(sessionID)
		return nil
	}
	m.saveWarmStartCacheSnapshot(streamerObjs)
	m.logLoadSummary(streamerObjs, m.now().Sub(loadStartedAt))

	// background loops
	if m.shouldClaimDrops(streamerObjs) {
		tw.ExcludeGamesFromDropClaims(m.gameExclusions)
		dropClaimer := drops.NewClaimer(tw, m.logger, m.showDropsProgress)
		m.work.Go(func() {
			dropClaimer.Claim("startup drop claim failed")
			dropClaimer.Run(m.stop, m.human)
		})
	}
	mined := m.roster.all
	m.work.Go(func() { m.contextRefresher(mined, m.stop) })
	m.work.Go(func() { m.minuteWatcher(mined, m.stop) })
	m.work.Go(func() { m.runPubSub(tw, streamerObjs, m.stop) })
	m.work.Go(func() { m.streakRecovery(mined, m.stop) })
	m.work.Go(func() { m.analyticsSnapshotter(mined, m.stop) })

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sigCh:
		m.shutdown(sessionID)
	case <-m.stop:
		signal.Stop(sigCh)
		m.endSession(sessionID)
	}
	return nil
}

// logIn opens the account and lists who to mine: the streamers given, or the
// channels the account follows.
func (m *Miner) logIn(streamers []string, useFollowers bool, order domain.FollowersOrder) (*twitch.Client, []string, error) {
	tw, err := twitch.NewClient(m.Username, twitchapi.AndroidTVUserAgent, m.logger, m.anonymizer, m.stop)
	if err != nil {
		return nil, nil, fmt.Errorf("create twitch client: %w", err)
	}
	tw.SetGameChangeHandler(m.handleGameChange)
	m.twitch = tw
	if err := tw.Login(m.Username); err != nil {
		return nil, nil, fmt.Errorf("login: %w", m.anonymizer.WithoutPaths(err))
	}
	if !useFollowers {
		return tw, streamers, nil
	}
	follows, err := tw.GetFollowers(100, order)
	if err != nil {
		return nil, nil, fmt.Errorf("load followers: %w", err)
	}
	return tw, follows, nil
}

// stopOnRestart ends the session's work as soon as a restart is asked for,
// also while the session is still starting.
func (m *Miner) stopOnRestart() {
	select {
	case <-m.restart:
		m.halt()
	case <-m.stop:
	}
}

// halt tells everything the session started to stop.
func (m *Miner) halt() {
	m.stopOnce.Do(func() {
		if !m.stopped() {
			close(m.stop)
		}
	})
}

// stopped reports whether the session is over or ending.
func (m *Miner) stopped() bool {
	select {
	case <-m.stop:
		return true
	default:
		return false
	}
}

// sessionEndLimit is how long the end of a session waits for what is still
// under way, such as a bet that was just sent. Docker kills a container ten
// seconds after asking it to stop.
const sessionEndLimit = 5 * time.Second

// runPubSub answers what Twitch announces until the session ends.
func (m *Miner) runPubSub(tw *twitch.Client, streamers []*domain.Streamer, stop <-chan struct{}) {
	bets, err := betLedger(betLedgerPathFor(m.Username))
	if err != nil {
		m.logger.Errorf("could not read the bets of the last run, so their results will be missed: %v", m.anonymizer.WithoutPaths(err))
	}
	client := pubsub.NewClient(
		tw,
		m.logger,
		m.anonymizer,
		streamers,
		pubsub.Handlers{
			Gain:       m.handlePubSubGain,
			Presence:   m.handlePubSubPresence,
			BetSettled: recordSettledBet,
		},
		m.human,
		bets,
	)
	client.Start(stop)
	m.work.Go(func() { m.findLateStreamers(client.Follow, stop) })
	<-stop
	client.Finish(sessionEndLimit)
}

// shutdown ends the session and the program.
func (m *Miner) shutdown(sessionID string) {
	m.endSession(sessionID)
	if m.beforeExit != nil {
		m.beforeExit()
	}
	os.Exit(0)
}

// endSession stops everything the session started, waits a little for what is
// under way, reports how it went and leaves the chats. The program keeps
// running.
func (m *Miner) endSession(sessionID string) {
	m.halt()
	m.work.End(sessionEndLimit)
	fmt.Println()
	fmt.Println()
	fmt.Println()
	m.logSessionEnd(sessionID, m.roster.all(), m.now().Sub(m.startedAt))
	if m.chat != nil {
		m.chat.LeaveAll()
	}
}

// logSessionEnd reports how long the session ran and what each streamer's balance gained.
func (m *Miner) logSessionEnd(sessionID string, streamers []*domain.Streamer, ran time.Duration) {
	m.logger.EmojiEventf(":stop_sign:", events.EventShutdown, "Ending session: '%s'", sessionID)
	duration := formatDuration(ran)
	m.logger.EmojiPrintf(":hourglass:", "Duration %s", duration)
	totalPointsChange := 0
	for _, s := range streamers {
		totalPointsChange += m.gainOf(s)
	}
	if m.anonymizer.Enabled() {
		m.logger.EmojiPrintf(":chart_with_upwards_trend:", "Total Points gained: [hidden]")
	} else {
		totalColor, totalSign, total := signedChange(totalPointsChange)
		m.logger.EmojiPrintf(":chart_with_upwards_trend:", "Total Points gained: %s%s%d%s", totalColor, totalSign, total, colorReset)
	}
	for _, s := range streamers {
		change := m.gainOf(s)
		gains := s.GainsByReason()
		if change == 0 && len(gains) == 0 {
			continue
		}
		signColor, sign, total := signedChange(change)
		who := m.nameWithPoints(s)
		if m.anonymizer.Enabled() {
			m.logger.EmojiPrintf(":moneybag:", "%s, Total Points [hidden]", who)
			for reason, entry := range gains {
				m.logger.Printf("                         %s (%d times, [hidden])", reason, entry.Count)
			}
		} else {
			m.logger.EmojiPrintf(":moneybag:", "%s, Total Points %s%s%d%s", who, signColor, sign, total, colorReset)
			for reason, entry := range gains {
				m.logger.Printf("                         %s (%d times, %d gained)", reason, entry.Count, entry.Amount)
			}
		}
	}
}

// gainOf is how much a streamer's balance changed in this session.
func (m *Miner) gainOf(s *domain.Streamer) int {
	m.initialPointsMu.Lock()
	defer m.initialPointsMu.Unlock()
	return s.Points() - m.initialPoints[streamerKey(s)]
}

// newSessionID creates a UUID-like string for session logging.
func newSessionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	// variant and version bits per RFC 4122
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
