// Package clientretry interprets HTTP retry metadata at SDK client edges.
package clientretry

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// Header gives the minimum delay before the next status read.
const Header = "Retry-After"

// Advice retains parsed timing without the untrusted header text.
type Advice struct {
	delay    time.Duration
	deadline time.Time
}

// Parse parses an HTTP date or an unsigned decimal delay in seconds.
func Parse(value string) Advice {
	value = strings.TrimSpace(value)
	if value == "" {
		return Advice{}
	}
	decimal := true
	for _, character := range value {
		if character < '0' || character > '9' {
			decimal = false
			break
		}
	}
	if decimal {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil || seconds > math.MaxInt64/uint64(time.Second) {
			return Advice{delay: time.Duration(math.MaxInt64)}
		}
		return Advice{delay: time.Duration(seconds) * time.Second}
	}
	deadline, err := http.ParseTime(value)
	if err != nil {
		return Advice{}
	}
	return Advice{deadline: deadline}
}

// At resolves a future retry deadline relative to now, or zero when absent.
func (advice Advice) At(now time.Time) time.Time {
	if advice.delay > 0 {
		return now.Add(advice.delay)
	}
	if advice.deadline.After(now) {
		return advice.deadline
	}
	return time.Time{}
}

// RetryableStatus reports whether a response leaves a status read unconfirmed.
// An absent structured request can be observed again while admission is in flight.
func RetryableStatus(status int, code string, structured bool) bool {
	switch code {
	case llmproxycontract.ErrorCodeStructuredRequestFailed, llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown, llmproxycontract.ErrorCodeHostedResultExpired:
		return false
	}
	switch status {
	case http.StatusNotFound:
		return structured && code == llmproxycontract.ErrorCodeStructuredRequestNotFound
	case http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	default:
		return status >= http.StatusInternalServerError && status < 600
	}
}
