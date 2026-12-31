package notify

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// retryAfter is how long a service that is asked too much says to wait, or zero
// when it does not say. Discord and Telegram answer in seconds and Matrix in
// milliseconds; the header is in seconds.
func retryAfter(header http.Header, answer []byte) time.Duration {
	var stated struct {
		RetryAfter   float64 `json:"retry_after"`
		RetryAfterMS float64 `json:"retry_after_ms"`
		Parameters   struct {
			RetryAfter float64 `json:"retry_after"`
		} `json:"parameters"`
	}
	_ = json.Unmarshal(answer, &stated)
	inHeader, _ := strconv.ParseFloat(header.Get("Retry-After"), 64)
	seconds := max(stated.RetryAfter, stated.RetryAfterMS/1000, stated.Parameters.RetryAfter, inHeader)
	// A wait beyond the longest accepted one is all the same, however long.
	return time.Duration(min(seconds, 2*longestRetryWait.Seconds()) * float64(time.Second))
}
