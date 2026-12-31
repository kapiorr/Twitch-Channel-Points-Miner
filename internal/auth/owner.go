package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// warnOtherAccount says so when the login is not the configured account's.
// Nothing else shows it: Twitch accepts the login and no points arrive.
func (t *Login) warnOtherAccount() {
	owner := t.owner()
	if owner == "" || strings.EqualFold(owner, strings.TrimSpace(t.Username)) {
		return
	}
	fmt.Fprintln(t.twitch.prompt, "Warning: this login belongs to another Twitch account than the username in config.json. To log in again, delete the miner's file in the cookies folder and restart.")
}

// owner is the login name of the account the token belongs to, or "" when
// Twitch does not say.
func (t *Login) owner() string {
	req, err := http.NewRequest(http.MethodGet, t.twitch.validateURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "OAuth "+t.AuthToken())
	req.Header.Set("User-Agent", t.UserAgent)
	resp, err := t.client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var token struct {
		Login string `json:"login"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&token) != nil {
		return ""
	}
	return token.Login
}
