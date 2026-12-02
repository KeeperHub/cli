package khapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

// maxRetryAfter caps how long a single Retry-After is honoured.
const maxRetryAfter = 30 * time.Second

// attemptsKey holds the per-request attempt counter checkRetry reads.
type attemptsKey struct{}

// checkRetry retries a 429 only when it names a Retry-After and the budget has
// a retry left, so an exhausted rate limit still reaches the caller as a 429.
// Everything else follows the retryablehttp default policy.
func checkRetry(ctx context.Context, resp *http.Response, err error) (bool, error) {
	attempt := 0
	if n, ok := ctx.Value(attemptsKey{}).(*int); ok {
		attempt = *n
		*n++
	}

	if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		_, ok := retryAfter(resp.Header, time.Now())
		return ok && attempt < maxRetries, nil
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
}

// backoff waits for a 429's Retry-After, telling OnRetryWait first, and uses
// the default exponential backoff otherwise.
func (c *Client) backoff(minWait, maxWait time.Duration, attempt int, resp *http.Response) time.Duration {
	if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
		if wait, ok := retryAfter(resp.Header, time.Now()); ok {
			if c.onRetryWait != nil {
				c.onRetryWait(wait)
			}
			return wait
		}
	}
	return retryablehttp.DefaultBackoff(minWait, maxWait, attempt, resp)
}

// retryAfter parses a Retry-After header given in seconds or as an HTTP date,
// capped at maxRetryAfter. It reports false when the header is absent or invalid.
func retryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	value := h.Get("Retry-After")
	if value == "" {
		return 0, false
	}

	var wait time.Duration
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds < 0 {
			return 0, false
		}
		if seconds > int64(maxRetryAfter/time.Second) {
			return maxRetryAfter, true
		}
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = max(at.Sub(now), 0)
	} else {
		return 0, false
	}

	return min(wait, maxRetryAfter), true
}

// errorHandler hands the last response to the caller when retries run out on
// one, so it surfaces as a normal *APIError. A transport or policy error is
// returned with the attempt count, and any response that came with it is closed.
func errorHandler(resp *http.Response, err error, attempts int) (*http.Response, error) {
	if err == nil {
		return resp, nil
	}
	if resp != nil {
		resp.Body.Close()
	}
	return nil, fmt.Errorf("giving up after %d attempt(s): %w", attempts, err)
}
