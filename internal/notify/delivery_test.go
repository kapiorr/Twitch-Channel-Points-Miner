package notify

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestDelivery_warn(t *testing.T) {
	for _, tc := range []struct {
		name    string
		service string
		reasons []string
		want    []string
	}{
		{
			"discord unreachable",
			"discord",
			[]string{requestFailed},
			[]string{"discord: notification not delivered: request failed (network error or timeout) (further failures are not logged)"},
		},
		{
			"telegram refusing the chat",
			"telegram",
			[]string{"Bad Request: chat not found"},
			[]string{"telegram: notification not delivered: Bad Request: chat not found (further failures are not logged)"},
		},
		{
			"a second failure for another reason",
			"telegram",
			[]string{"Unauthorized", requestFailed},
			[]string{"telegram: notification not delivered: Unauthorized (further failures are not logged)"},
		},
		{"no failure", "discord", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := &fakeLog{}
			warning := &delivery{service: tc.service, logf: log.Printf}

			for _, reason := range tc.reasons {
				warning.warn(reason)
			}

			if !reflect.DeepEqual(log.Lines, tc.want) {
				t.Errorf("logged %q, want %q", log.Lines, tc.want)
			}
		})
	}
}

func TestDelivery_deliver(t *testing.T) {
	type answer struct {
		status int
		body   string
	}
	for _, tc := range []struct {
		name         string
		answers      []answer
		wantAttempts int
		wantSleeps   []time.Duration
		wantLogged   []string
	}{
		{"delivered at once", []answer{{204, ""}}, 1, nil, nil},
		{"too many requests, then delivered", []answer{{429, `{"retry_after":7}`}, {200, ""}}, 2, []time.Duration{7 * time.Second}, nil},
		{"failing, then delivered", []answer{{500, ""}, {503, ""}, {200, ""}}, 3, []time.Duration{2 * time.Second, 10 * time.Second}, nil},
		{"failing every time", []answer{{500, ""}, {500, ""}, {502, ""}}, 3, []time.Duration{2 * time.Second, 10 * time.Second},
			[]string{"test: notification not delivered: 502 Bad Gateway (further failures are not logged)"}},
		{"refused for good", []answer{{400, ""}}, 1, nil,
			[]string{"test: notification not delivered: 400 Bad Request (further failures are not logged)"}},
		{"told to wait for an hour", []answer{{429, `{"retry_after":3600}`}}, 1, nil,
			[]string{"test: notification not delivered: 429 Too Many Requests (further failures are not logged)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				next := tc.answers[attempts]
				attempts++
				w.WriteHeader(next.status)
				_, _ = w.Write([]byte(next.body))
			}))
			defer server.Close()
			log := &fakeLog{}
			var slept []time.Duration
			delivery := newDelivery("test", func(status string, _ []byte) string { return status }, log.Printf)
			delivery.sleep = func(d time.Duration) { slept = append(slept, d) }

			delivery.deliver(func() (*http.Request, error) { return http.NewRequest(http.MethodPost, server.URL, nil) })

			if attempts != tc.wantAttempts || !reflect.DeepEqual(slept, tc.wantSleeps) || !reflect.DeepEqual(log.Lines, tc.wantLogged) {
				t.Errorf("attempts %d, slept %v, logged %q; want %d, %v, %q", attempts, slept, log.Lines, tc.wantAttempts, tc.wantSleeps, tc.wantLogged)
			}
		})
	}

	t.Run("a request that timed out is not sent twice", func(t *testing.T) {
		attempts, release := make(chan struct{}, 5), make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			attempts <- struct{}{}
			<-release
		}))
		defer server.Close()
		defer close(release)
		log := &fakeLog{}
		delivery := newDelivery("test", nil, log.Printf)
		delivery.client.Timeout = 50 * time.Millisecond
		delivery.sleep = func(time.Duration) {}

		delivery.deliver(func() (*http.Request, error) { return http.NewRequest(http.MethodPost, server.URL, nil) })

		if len(attempts) != 1 || len(log.Lines) != 1 {
			t.Errorf("attempts %d, logged %q; want one of each", len(attempts), log.Lines)
		}
	})
}
