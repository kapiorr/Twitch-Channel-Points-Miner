package twitch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

func (t *Client) PostGQL(payload interface{}) (map[string]interface{}, error) {
	if payload == nil {
		return map[string]interface{}{}, nil
	}
	var result map[string]interface{}
	if err := t.PostGQLDecode(payload, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (t *Client) PostGQLDecode(payload interface{}, out interface{}) error {
	if payload == nil {
		return nil
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, twitchapi.GQLOperations.URL, bytes.NewReader(body))
	req.Header.Set("Authorization", fmt.Sprintf("OAuth %s", t.twitchLogin.AuthToken()))
	req.Header.Set("Client-Id", twitchapi.ClientID)
	req.Header.Set("Client-Session-Id", t.clientSession)
	req.Header.Set("Client-Version", t.UpdateClientVersion())
	req.Header.Set("User-Agent", t.userAgent)
	req.Header.Set("X-Device-Id", t.deviceID)
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		t.debugf("GQL request failed: %v", err)
		return err
	}
	defer resp.Body.Close()

	t.debugf("GQL %s | Status %d", operationLabel(payload, true), resp.StatusCode)
	// A refusal or an outage answers in JSON too, and read as a result it
	// would look like an answer with nothing in it.
	t.noteLogin(resp.StatusCode)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return statusError{operationLabel(payload, false), resp.StatusCode}
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if t.deepDebugEnabled() {
		t.deepDebugf(
			"GQL %s | Status %d | Headers: %v | Request: %s | Response: %s",
			operationLabel(payload, false),
			resp.StatusCode,
			loggedHeaders(req.Header),
			strings.TrimSpace(string(body)),
			strings.TrimSpace(string(respBody)),
		)
	}
	if reason := failedAltogether(respBody); reason != "" {
		return fmt.Errorf("GQL %s: %s", operationLabel(payload, false), reason)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(bytes.NewReader(respBody)).Decode(out)
}

// failedAltogether words the errors of an answer that has nothing else in it,
// or returns "". An answer can carry an error about one part and still hold
// the rest, which is left to whoever asked.
func failedAltogether(answer []byte) string {
	var envelope struct {
		Data   map[string]interface{} `json:"data"`
		Errors interface{}            `json:"errors"`
	}
	if json.Unmarshal(answer, &envelope) != nil {
		return ""
	}
	for _, part := range envelope.Data {
		if part != nil {
			return ""
		}
	}
	return gqlErrors(envelope.Errors)
}

// loggedHeaders is a copy of a request's headers that is safe to log: the ones
// that hold the login token are there, without what they hold.
func loggedHeaders(headers http.Header) http.Header {
	logged := headers.Clone()
	for _, name := range []string{"Authorization", "Cookie"} {
		if logged.Get(name) != "" {
			logged.Set(name, "hidden")
		}
	}
	return logged
}
