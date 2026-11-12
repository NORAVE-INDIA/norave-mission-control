package outbox

import (
	"net/http"
	"strconv"
	"time"
)

// MaxAttempts is how many tries a row gets. The tenth failure makes it a dead letter.
const MaxAttempts = 10

// backoffMinutes is the wait after attempt 1, 2, ... 9.
var backoffMinutes = [MaxAttempts - 1]int{1, 2, 5, 15, 30, 60, 120, 240, 480}

// Wait returns how long to wait before the next try, given how many tries have failed so far (including the
// one that just failed). dead is true when there are no tries left. jitter is a number from 0 to 1 that adds
// up to 20 percent to the wait.
func Wait(failed int, jitter float64) (wait time.Duration, dead bool) {
	if failed >= MaxAttempts {
		return 0, true
	}
	if failed < 1 {
		failed = 1
	}
	base := time.Duration(backoffMinutes[failed-1]) * time.Minute
	if jitter < 0 {
		jitter = 0
	}
	if jitter > 1 {
		jitter = 1
	}
	return base + time.Duration(float64(base)*0.2*jitter), false
}

// Verdict is what to do with a row after a call.
type Verdict int

// Verdicts.
const (
	Sent Verdict = iota
	Retry
	Dead
)

// Classify decides from the store's answer (status 0 with an error means no answer). The reason is a short
// fixed text, never the body of the answer.
func Classify(status int, err error) (Verdict, string) {
	if err != nil {
		return Retry, "timeout or network error"
	}
	switch {
	case status >= 200 && status < 300:
		return Sent, ""
	case status == 400, status == 404, status == 405, status == 413, status == 415, status == 422:
		return Dead, "store said " + strconv.Itoa(status)
	case status >= 300 && status < 400:
		return Retry, "store sent a redirect (" + strconv.Itoa(status) + ")"
	case status == http.StatusRequestTimeout, status == 425, status == http.StatusTooManyRequests, status == http.StatusUnauthorized, status == http.StatusForbidden, status >= 500:
		return Retry, "store said " + strconv.Itoa(status)
	}
	return Retry, "store said " + strconv.Itoa(status)
}
