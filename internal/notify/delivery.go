package notify

import (
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// requestFailed is the reason given when a service could not be reached. The
	// error itself is never printed: it holds the address, and with it the secret.
	requestFailed = "request failed (network error or timeout)"
	// deliveryAttempts is how often one message is tried.
	deliveryAttempts = 3
	// firstRetryWait is the wait after a first failure that names no wait of its
	// own. It is longer after the next one.
	firstRetryWait = 2 * time.Second
	// longestRetryWait is the longest a service may ask to wait. Beyond it the
	// message is given up on.
	longestRetryWait = 5 * time.Minute
	// answerLimit is how much of a refusal is read, in bytes.
	answerLimit = 4096
)

// delivery sends requests to one service, and tries again when the service is
// too busy or failing. It reports the first problem of the service only, so a
// bad token or address is visible without flooding the log.
type delivery struct {
	service string
	// stated picks the reason for a refusal out of the answer.
	stated func(status string, answer []byte) string
	client *http.Client
	logf   func(format string, args ...any)
	sleep  func(time.Duration)
	once   sync.Once
}

func newDelivery(service string, stated func(status string, answer []byte) string, logf func(format string, args ...any)) *delivery {
	return &delivery{
		service: service,
		stated:  stated,
		client:  &http.Client{Timeout: 5 * time.Second},
		logf:    logf,
		sleep:   time.Sleep,
	}
}

// deliver sends what newRequest makes, once for every attempt.
func (d *delivery) deliver(newRequest func() (*http.Request, error)) {
	wait := firstRetryWait
	for attempt := 1; ; attempt++ {
		req, err := newRequest()
		if err != nil {
			return
		}
		failure := d.attempt(req)
		if failure == nil {
			return
		}
		pause := max(wait, failure.wait)
		if !failure.temporary || attempt == deliveryAttempts || pause > longestRetryWait {
			d.warn(failure.reason)
			return
		}
		d.sleep(pause)
		wait *= 5
	}
}

// deliveryFailure is why one attempt did not work.
type deliveryFailure struct {
	reason string
	// temporary is set when trying again can help.
	temporary bool
	// wait is how long the service asked to wait, zero when it did not.
	wait time.Duration
}

func (d *delivery) attempt(req *http.Request) *deliveryFailure {
	resp, err := d.client.Do(req)
	if err != nil {
		// A message that timed out may have arrived, so it is not sent twice.
		var netErr net.Error
		timedOut := errors.As(err, &netErr) && netErr.Timeout()
		return &deliveryFailure{reason: requestFailed, temporary: !timedOut}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, answerLimit))
	failure := &deliveryFailure{
		reason:    d.stated(resp.Status, answer),
		temporary: resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		failure.wait = retryAfter(resp.Header, answer)
	}
	return failure
}

func (d *delivery) warn(reason string) {
	d.once.Do(func() {
		d.logf("%s: notification not delivered: %s (further failures are not logged)", d.service, reason)
	})
}
