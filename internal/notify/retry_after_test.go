package notify

import (
	"net/http"
	"testing"
	"time"
)

func TestRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		answer string
		want   time.Duration
	}{
		{"discord", "", `{"message":"You are being rate limited.","retry_after":1.5}`, 1500 * time.Millisecond},
		{"telegram", "", `{"ok":false,"error_code":429,"parameters":{"retry_after":7}}`, 7 * time.Second},
		{"matrix", "", `{"errcode":"M_LIMIT_EXCEEDED","retry_after_ms":2500}`, 2500 * time.Millisecond},
		{"a header", "3", "slow down", 3 * time.Second},
		{"a header that is a date", "Wed, 21 Oct 2026 07:28:00 GMT", "", 0},
		{"nothing said", "", "", 0},
		{"absurdly long", "1e300", "", 10 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := http.Header{}
			header.Set("Retry-After", tc.header)
			if got := retryAfter(header, []byte(tc.answer)); got != tc.want {
				t.Errorf("retryAfter = %v, want %v", got, tc.want)
			}
		})
	}
}
