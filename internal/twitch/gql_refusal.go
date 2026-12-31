package twitch

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/kWAYTV/twitch-points-miner/internal/jsonvalue"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// Twitch answers a request it refuses with status 200 as well, and puts the
// reason in the body: under "errors" when the request itself failed, and in
// the operation's own "error" field when what it asked for was turned down.

// refusedError is an operation Twitch understood and turned down.
type refusedError struct{ reason string }

func (e refusedError) Error() string { return "Twitch refused: " + e.reason }

// mutate sends an operation that changes something on Twitch. field is where
// its result sits under "data". An answer that carries an error is an error:
// a refusedError when Twitch turned the operation down.
func (t *Client) mutate(op twitchapi.GQLPersistedOperation, field string) error {
	resp, err := t.PostGQL(op)
	if err != nil {
		return err
	}
	if reason := gqlErrors(resp["errors"]); reason != "" {
		return fmt.Errorf("GQL %s: %s", op.OperationName, reason)
	}
	if reason := refusalReason(jsonvalue.At(resp, "data."+field+".error")); reason != "" {
		return refusedError{reason}
	}
	return nil
}

// gqlErrors words the "errors" of a GQL answer, or returns "" when it has none.
func gqlErrors(raw interface{}) string {
	list, _ := raw.([]interface{})
	var messages []string
	for _, raw := range list {
		entry, _ := raw.(map[string]interface{})
		message := jsonvalue.FirstString(entry, "message")
		if message == "" {
			message = "unknown error"
		}
		messages = append(messages, message)
	}
	return strings.Join(messages, ", ")
}

// refusalReason words an operation's "error" field, or returns "" when there
// is no error in it.
func refusalReason(refusal interface{}) string {
	switch refusal := refusal.(type) {
	case nil:
		return ""
	case string:
		return refusal
	case map[string]interface{}:
		if reason := jsonvalue.FirstString(refusal, "code", "message"); reason != "" {
			return reason
		}
	}
	return fmt.Sprint(refusal)
}

// statusError is an HTTP status in place of an answer.
type statusError struct {
	operation string
	status    int
}

func (e statusError) Error() string {
	return fmt.Sprintf("GQL %s: Twitch answered with status %d", e.operation, e.status)
}

// notCarriedOut reports whether an operation that failed certainly changed
// nothing: Twitch turned it down, or was never reached. After an outage or a
// timeout nobody knows.
func notCarriedOut(err error) bool {
	if errors.As(err, new(refusedError)) {
		return true
	}
	var answer statusError
	if errors.As(err, &answer) {
		return answer.status >= 400 && answer.status < 500 && answer.status != http.StatusRequestTimeout
	}
	var network *net.OpError
	return errors.As(err, &network) && network.Op == "dial"
}
