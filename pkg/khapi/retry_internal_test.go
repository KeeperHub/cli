package khapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name   string
		header string
		want   time.Duration
		ok     bool
	}{
		{"absent", "", 0, false},
		{"seconds", "7", 7 * time.Second, true},
		{"zero seconds", "0", 0, true},
		{"seconds at cap", "30", 30 * time.Second, true},
		{"seconds over cap", "31", 30 * time.Second, true},
		{"seconds capped", "3600", maxRetryAfter, true},
		{"huge seconds capped", "99999999999999", maxRetryAfter, true},
		{"negative seconds", "-1", 0, false},
		{"http date", now.Add(20 * time.Second).Format(http.TimeFormat), 20 * time.Second, true},
		{"http date capped", now.Add(time.Hour).Format(http.TimeFormat), maxRetryAfter, true},
		{"http date in the past", now.Add(-time.Minute).Format(http.TimeFormat), 0, true},
		{"garbage", "soon", 0, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			if tc.header != "" {
				h.Set("Retry-After", tc.header)
			}
			got, ok := retryAfter(h, now)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestBackoffUsesRetryAfterOnlyFor429(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "5")
	var told []time.Duration
	c := &Client{onRetryWait: func(wait time.Duration) { told = append(told, wait) }}

	assert.Equal(t, 5*time.Second, c.backoff(time.Second, 30*time.Second, 0, &http.Response{StatusCode: http.StatusTooManyRequests, Header: h}))
	assert.Equal(t, time.Second, c.backoff(time.Second, 30*time.Second, 0, &http.Response{StatusCode: http.StatusInternalServerError, Header: http.Header{}}))
	assert.Equal(t, []time.Duration{5 * time.Second}, told, "OnRetryWait hears only Retry-After waits")
}
