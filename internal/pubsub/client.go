package pubsub

import (
	"errors"
	"sync"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/humanize"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
	"github.com/kWAYTV/twitch-points-miner/internal/privacy"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
)

type Logger interface {
	Printf(format string, args ...interface{})
	Errorf(format string, args ...interface{})
	EmojiPrintf(emoji, format string, args ...interface{})
	Eventf(event events.Event, format string, args ...interface{})
	EmojiEventf(emoji string, event events.Event, format string, args ...interface{})
	ErrorEventf(event events.Event, format string, args ...interface{})
	Debugf(format string, args ...interface{})
	DebugEnabled() bool
}

var ErrReconnectRequested = errors.New("pubsub reconnect requested")

// Account is what the PubSub client does on Twitch for the logged-in account.
type Account interface {
	UserID() string
	AuthToken() string
	LoginName() string
	IsStreamLive(channelID string) (bool, error)
	LoadChannelPointsContext(streamer *domain.Streamer) (int, error)
	ClaimBonus(streamer *domain.Streamer, claimID string) error
	ClaimMoment(streamer *domain.Streamer, momentID string) error
	JoinRaid(streamer *domain.Streamer, raidID string) error
	MakePrediction(event *prediction.Event) error
	ContributeToCommunityGoals(streamer *domain.Streamer)
}

type Client struct {
	account    Account
	logger     Logger
	anonymizer *privacy.Anonymizer
	env        environment
	following  following
	// reacting holds what is being answered after a human pause, so a
	// message Twitch repeats meanwhile is not answered twice.
	reacting   map[string]struct{}
	reactingMu sync.Mutex

	// stop ends the client's work once it is closed; nil until Start.
	stop <-chan struct{}
	// work is everything the client has under way.
	work stoppable.Group

	// bets remembers what was bet on across sessions. predictions are the
	// events being followed, whose contents change only under predMu.
	bets        *prediction.Ledger
	predictions map[string]*prediction.Event
	// seenPredictions holds every event that was scheduled, or that the
	// account bet on from elsewhere, so none is scheduled a second time.
	seenPredictions map[string]struct{}
	predMu          sync.Mutex
	onGain          func(streamer *domain.Streamer, earned int, reason string, balance int)
	onPresence      func(streamer *domain.Streamer, online bool, reason string)
	onBetSettled    func(bet prediction.SettledBet)
}

// Handlers are what the client tells its owner about. Any of them may be nil.
type Handlers struct {
	// Gain is called when points are earned or spent on a channel.
	Gain func(streamer *domain.Streamer, earned int, reason string, balance int)
	// Presence is called when a channel goes online or offline.
	Presence func(streamer *domain.Streamer, online bool, reason string)
	// BetSettled is called once for each bet when its result is known.
	BetSettled func(bet prediction.SettledBet)
}

func (p *Client) debugf(format string, args ...interface{}) {
	if p.logger != nil && p.logger.DebugEnabled() {
		p.logger.Debugf(format, args...)
	}
}

// deepDebugLogger is the optional extra a Logger may offer.
type deepDebugLogger interface {
	DeepDebugf(format string, args ...interface{})
	DeepDebugEnabled() bool
}

func (p *Client) deepDebugf(format string, args ...interface{}) {
	if p == nil || p.anonymizer.Enabled() {
		return
	}
	if p.logger == nil {
		return
	}
	deep, ok := p.logger.(deepDebugLogger)
	if !ok || !deep.DeepDebugEnabled() {
		return
	}
	deep.DeepDebugf(format, args...)
}

func NewClient(
	account Account,
	logger Logger,
	anonymizer *privacy.Anonymizer,
	streamers []*domain.Streamer,
	handlers Handlers,
	human *humanize.Timing,
	bets *prediction.Ledger,
) *Client {
	env := twitchEnvironment()
	env.human = human
	return newClient(env, account, logger, anonymizer, streamers, handlers, bets)
}

func newClient(
	env environment,
	account Account,
	logger Logger,
	anonymizer *privacy.Anonymizer,
	streamers []*domain.Streamer,
	handlers Handlers,
	bets *prediction.Ledger,
) *Client {
	client := &Client{
		account:         account,
		logger:          logger,
		anonymizer:      anonymizer,
		env:             env,
		reacting:        make(map[string]struct{}),
		predictions:     make(map[string]*prediction.Event),
		seenPredictions: make(map[string]struct{}),
		onGain:          handlers.Gain,
		onPresence:      handlers.Presence,
		onBetSettled:    handlers.BetSettled,
		bets:            bets,
	}
	client.following.add(streamers)
	client.followAwaitedBets()
	return client
}

// Start connects to PubSub and answers what it says until stop is closed.
func (p *Client) Start(stop <-chan struct{}) {
	p.stop = stop
	topics, err := p.buildTopics()
	if err != nil {
		p.logger.Errorf("PubSub topic error: %v", err)
		return
	}
	p.listenTo(topics)
	p.work.Go(func() { p.pollPendingClaims(stop) })
	p.work.Go(func() { p.watchOverdueBets(stop) })
}

// Follow adds streamers to a client that was started, on connections of their own.
func (p *Client) Follow(streamers []*domain.Streamer) {
	p.following.add(streamers)
	topics, err := p.buildTopics()
	if err != nil {
		p.logger.Errorf("PubSub topic error: %v", err)
		return
	}
	p.listenTo(topics)
}

// listenTo opens connections for the topics that have none yet.
func (p *Client) listenTo(topics []string) {
	for _, connection := range p.following.connect(topics) {
		p.work.Go(func() { p.run(connection.index, connection.topics, p.stop) })
	}
}

// Finish waits up to limit for what the client still has under way after stop
// was closed, such as a bet that was just sent. Nothing new starts after it.
func (p *Client) Finish(limit time.Duration) bool {
	return p.work.End(limit)
}

func (p *Client) stopped() bool {
	select {
	case <-p.stop:
		return true
	default:
		return false
	}
}

// later does something once d has passed, unless the client is stopped by then.
func (p *Client) later(d time.Duration, act func()) {
	p.env.after(d, func() {
		if !p.stopped() {
			p.work.Do(act)
		}
	})
}

func (p *Client) run(connIndex int, topics []string, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
		}

		if err := p.connectAndListen(connIndex, topics, stop); err != nil {
			if errors.Is(err, ErrReconnectRequested) {
				p.logger.Printf("PubSub[%d] reconnect requested; waiting ~60 seconds", connIndex)
				p.env.wait(60*time.Second, stop)
				continue
			}
			if errors.As(err, new(droppedError)) {
				p.debugf("PubSub[%d] connection dropped: %v", connIndex, err)
			} else {
				p.logger.Errorf("PubSub[%d] connection error: %v", connIndex, err)
			}
			p.env.wait(10*time.Second, stop)
		}
	}
}
