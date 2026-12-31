package chat

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/privacy"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

type Logger interface {
	Printf(format string, args ...interface{})
	Errorf(format string, args ...interface{})
	EmojiPrintf(emoji, format string, args ...interface{})
	EmojiEventf(emoji string, event events.Event, format string, args ...interface{})
}

type Client struct {
	username            string
	channel             string
	token               string
	logger              Logger
	anonymizer          *privacy.Anonymizer
	disableAtInNickname bool
	// session is over once Stop is called.
	session context.Context
	end     context.CancelFunc
	stopped chan struct{}
	started atomic.Bool
	conn    net.Conn
	connMu  sync.Mutex
	link    link
	// refused is whether Twitch turned the login down on the last connection.
	// Only run and what it calls use it.
	refused bool
}

const (
	// retryPause is how long a chat waits before it connects again. While
	// Twitch refuses the login the pause doubles each time, up to
	// longestRetryPause.
	retryPause        = 5 * time.Second
	longestRetryPause = 10 * time.Minute
	// quietLimit is how long a connection may say nothing before it is asked
	// for a sign of life, and how long it then has to give one.
	quietLimit = 90 * time.Second
)

// link is how a chat reaches Twitch, how it waits before trying again, and
// how long it lets a connection be quiet. dial gives up when its context ends,
// and wait returns early when stop is closed.
type link struct {
	dial  func(ctx context.Context) (net.Conn, error)
	wait  func(d time.Duration, stop <-chan struct{})
	quiet time.Duration
}

func twitchLink() link {
	return link{
		dial:  func(ctx context.Context) (net.Conn, error) { return dialTLS(ctx, twitchAddress) },
		wait:  func(d time.Duration, stop <-chan struct{}) { stoppable.Wait(d, stop) },
		quiet: quietLimit,
	}
}

var twitchAddress = net.JoinHostPort(twitchapi.IRC, strconv.Itoa(twitchapi.IRCPort))

// dialTLS connects to a server whose certificate this computer trusts. The
// first line sent is the account's token, so it never travels in the clear.
func dialTLS(ctx context.Context, address string) (net.Conn, error) {
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}}
	return dialer.DialContext(ctx, "tcp", address)
}

var errNoAnswer = errors.New("the connection stopped answering")

func NewClient(username, token, channel string, logger Logger, disableAtInNickname bool, anonymizer *privacy.Anonymizer) *Client {
	return newClient(username, token, channel, logger, disableAtInNickname, anonymizer, twitchLink())
}

func newClient(username, token, channel string, logger Logger, disableAtInNickname bool, anonymizer *privacy.Anonymizer, link link) *Client {
	session, end := context.WithCancel(context.Background())
	return &Client{
		username:            domain.LoginKey(username),
		channel:             domain.LoginKey(channel),
		token:               strings.TrimSpace(token),
		logger:              logger,
		anonymizer:          anonymizer,
		disableAtInNickname: disableAtInNickname,
		session:             session,
		end:                 end,
		stopped:             make(chan struct{}),
		link:                link,
	}
}

// Start joins the chat and keeps it joined until Stop. Without a name, a
// channel and a token there is nothing to try, so it reports that once and
// starts nothing.
func (c *Client) Start() {
	if c.username == "" || c.channel == "" || c.token == "" {
		c.logError(errors.New("missing chat credentials"))
		return
	}
	if c.started.Swap(true) {
		return
	}
	go c.run()
}

func (c *Client) logError(err error) {
	if c.logger == nil {
		return
	}
	if c.anonymizer.Enabled() {
		c.logger.Errorf("chat error: %v", err)
	} else {
		c.logger.Errorf("chat #%s error: %v", c.channel, err)
	}
}

// Stop ends the chat and returns once it has. A client that was never started
// has nothing to wait for.
func (c *Client) Stop() {
	c.signalStop()
	if c.started.Load() {
		<-c.stopped
	}
}

// signalStop tells the chat to end without waiting for it.
func (c *Client) signalStop() {
	c.end()
	c.closeConn()
}

func (c *Client) run() {
	defer close(c.stopped)
	pause := retryPause
	for !c.isStopped() {
		c.refused = false
		if err := c.connectAndListen(); err != nil && !c.isStopped() {
			c.logError(err)
		}
		if !c.refused {
			pause = retryPause
		}
		c.link.wait(pause, c.session.Done())
		pause = min(2*pause, longestRetryPause)
	}
}

func (c *Client) connectAndListen() error {
	conn, err := c.link.dial(c.session)
	if err != nil {
		return err
	}
	c.setConn(conn)
	defer c.closeConn()
	// Stop closes the connection it finds. One opened while it was looking
	// would otherwise be read until its deadline.
	if c.isStopped() {
		return nil
	}

	if err := c.write(fmt.Sprintf("PASS oauth:%s\r\n", c.token)); err != nil {
		return err
	}
	if err := c.write(fmt.Sprintf("NICK %s\r\n", c.username)); err != nil {
		return err
	}
	if err := c.write(fmt.Sprintf("JOIN #%s\r\n", c.channel)); err != nil {
		return err
	}

	reader := bufio.NewReader(conn)
	asked := false
	for {
		if err := conn.SetReadDeadline(time.Now().Add(c.link.quiet)); err != nil {
			return err
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				if c.isStopped() {
					return nil
				}
				if asked {
					return errNoAnswer
				}
				// A quiet channel and a dead connection look the same.
				asked = true
				if err := c.write("PING :alive\r\n"); err != nil {
					return err
				}
				continue
			}
			return err
		}
		asked = false
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "PING") {
			payload := strings.TrimPrefix(line, "PING")
			_ = c.write("PONG" + payload + "\r\n")
			continue
		}
		c.handleLine(line)
		if c.isStopped() {
			return nil
		}
	}
}

func (c *Client) handleLine(line string) {
	if isAuthFailure(line) {
		c.refused = true
		if c.logger != nil {
			if c.anonymizer.Enabled() {
				c.logger.Printf("chat authentication failed")
			} else {
				c.logger.Printf("chat #%s authentication failed", c.channel)
			}
		}
		c.closeConn()
		return
	}
	nick, msg, ok := parsePrivmsg(line)
	if !ok {
		return
	}
	if !mentions(msg, c.username, c.disableAtInNickname) {
		return
	}
	if c.logger != nil {
		if c.anonymizer.Enabled() {
			c.logger.EmojiEventf(":speech_balloon:", events.EventChatMention, "Chat mention in %s", c.anonymizer.Name(c.channel))
		} else {
			c.logger.EmojiEventf(":speech_balloon:", events.EventChatMention, "%s", mentionLine(nick, c.channel, msg))
		}
	}
}

func (c *Client) write(msg string) error {
	c.connMu.Lock()
	conn := c.conn
	c.connMu.Unlock()
	if conn == nil {
		return fmt.Errorf("no active chat connection")
	}
	_, err := conn.Write([]byte(msg))
	return err
}

func (c *Client) closeConn() {
	c.connMu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.connMu.Unlock()
}

func (c *Client) setConn(conn net.Conn) {
	c.connMu.Lock()
	c.conn = conn
	c.connMu.Unlock()
}

func (c *Client) isStopped() bool {
	return c.session.Err() != nil
}
