package khapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rateLimitedServer answers 429 with retryAfter (empty omits the header) for
// the first limited requests and 200 afterwards, counting every request.
func rateLimitedServer(t *testing.T, retryAfter string, limited int32) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= limited {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestRateLimitWithoutRetryAfterIsNotRetried(t *testing.T) {
	srv, calls := rateLimitedServer(t, "", 10)
	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)

	var apiErr *khapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
	assert.Equal(t, int32(1), calls.Load())
}

func TestRateLimitWithRetryAfterSecondsIsRetried(t *testing.T) {
	srv, calls := rateLimitedServer(t, "1", 1)
	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})

	start := time.Now()
	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, int32(2), calls.Load())
	assert.GreaterOrEqual(t, time.Since(start), time.Second, "the client must wait the Retry-After it was given")
}

func TestRateLimitWithRetryAfterDateIsRetried(t *testing.T) {
	srv, calls := rateLimitedServer(t, time.Now().Add(-time.Second).UTC().Format(http.TimeFormat), 1)
	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, int32(2), calls.Load())
}

func TestRateLimitRetriesStayWithinBudget(t *testing.T) {
	srv, calls := rateLimitedServer(t, "0", 100)
	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)

	var apiErr *khapi.APIError
	require.ErrorAs(t, err, &apiErr, "an exhausted rate limit still reaches the caller as a 429")
	assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
	assert.Equal(t, "rate limited", apiErr.Message)
	assert.Equal(t, int32(4), calls.Load(), "one attempt plus three retries")
}

func TestRateLimitWaitHonoursContextCancellation(t *testing.T) {
	srv, calls := rateLimitedServer(t, "30", 100)
	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := client.DoJSON(ctx, http.MethodGet, "/api/x", nil, nil)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, int32(1), calls.Load())
}

func TestRateLimitRetryWaitIsReported(t *testing.T) {
	srv, _ := rateLimitedServer(t, "1", 1)
	var waits []time.Duration
	client := khapi.NewClient(khapi.ClientOptions{
		Host:        srv.URL,
		OnRetryWait: func(wait time.Duration) { waits = append(waits, wait) },
	})

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, []time.Duration{time.Second}, waits)
}
