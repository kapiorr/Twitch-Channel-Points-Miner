package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sync"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

type Login struct {
	ClientID  string
	DeviceID  string
	Token     string
	Username  string
	UserAgent string

	client *http.Client
	twitch twitchSide
	userID string
	mu     sync.Mutex
}

// twitchSide is everything a login reaches outside the process: where Twitch
// answers, the clock it waits on, and where the activation code is shown.
type twitchSide struct {
	gqlURL      string
	deviceURL   string
	tokenURL    string
	validateURL string
	now         func() time.Time
	// wait reports whether it was stopped before the time was up.
	wait   func(time.Duration) (stopped bool)
	prompt io.Writer
}

// NewLogin returns the login of an account. Closing stop ends a wait for
// someone to enter the activation code.
func NewLogin(clientID, deviceID, username, userAgent string, stop <-chan struct{}) (*Login, error) {
	return newLogin(clientID, deviceID, username, userAgent, twitchSide{
		gqlURL:      twitchapi.GQLOperations.URL,
		deviceURL:   "https://id.twitch.tv/oauth2/device",
		tokenURL:    "https://id.twitch.tv/oauth2/token",
		validateURL: "https://id.twitch.tv/oauth2/validate",
		now:         time.Now,
		wait:        func(d time.Duration) bool { return stoppable.Wait(d, stop) },
		prompt:      os.Stdout,
	}), nil
}

func newLogin(clientID, deviceID, username, userAgent string, twitch twitchSide) *Login {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	return &Login{
		ClientID:  clientID,
		DeviceID:  deviceID,
		Username:  username,
		UserAgent: userAgent,
		client:    client,
		twitch:    twitch,
	}
}

func (t *Login) Client() *http.Client { return t.client }

// Login uses the saved login when Twitch accepts it, and asks for a new one
// when there is none or Twitch refuses it. A saved login that could not be
// checked is an error, and is kept: the next try may reach Twitch.
func (t *Login) Login(cookiesPath string) error {
	err := t.loadCookies(cookiesPath)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("could not read the saved login: %w", err)
	}
	if err == nil && t.Token != "" {
		err := t.checkLogin()
		if err == nil {
			t.warnOtherAccount()
			return nil
		}
		if !errors.Is(err, errLoginRefused) {
			return fmt.Errorf("could not check the saved login: %w", err)
		}
	}
	if err := t.runDeviceFlow(); err != nil {
		return err
	}
	if err := t.saveCookies(cookiesPath); err != nil {
		return err
	}
	t.warnOtherAccount()
	return nil
}

func (t *Login) setToken(token string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Token = token
	t.ensureSessionCookiesLocked()
}

func (t *Login) AuthToken() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Token
}

func (t *Login) UserID() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.userID != "" {
		return t.userID
	}
	t.mu.Unlock()
	_ = t.checkLogin()
	t.mu.Lock()
	return t.userID
}

// errLoginRefused is Twitch no longer accepting a login, as opposed to not
// being able to say.
var errLoginRefused = errors.New("Twitch refused the login")

// checkLogin asks Twitch for the account's user ID with the login. It returns
// errLoginRefused when Twitch refuses the login, and another error when it is
// not known whether the login still works.
func (t *Login) checkLogin() error {
	payload := twitchapi.GQLOperations.GetIDFromLogin.With(map[string]interface{}{"login": t.Username})
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, t.twitch.gqlURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("OAuth %s", t.Token))
	req.Header.Set("Client-Id", t.ClientID)
	req.Header.Set("X-Device-Id", t.DeviceID)
	req.Header.Set("User-Agent", t.UserAgent)
	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return errLoginRefused
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Twitch answered with status %d", resp.StatusCode)
	}
	var res struct {
		Data struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return err
	}
	if res.Data.User.ID == "" {
		if len(res.Errors) > 0 {
			return errors.New(res.Errors[0].Message)
		}
		return errLoginRefused
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.userID = res.Data.User.ID
	t.ensureSessionCookiesLocked()
	return nil
}
