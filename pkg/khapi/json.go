package khapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/hashicorp/go-retryablehttp"
)

// RequestOption adjusts a single DoJSON request.
type RequestOption func(*http.Request)

// WithHeader sets a request header, such as If-Match, on one request.
func WithHeader(key, value string) RequestOption {
	return func(r *http.Request) {
		r.Header.Set(key, value)
	}
}

// DoJSON sends in as a JSON body (when non-nil) to path on the client's base
// URL and decodes a 2xx JSON response into out (when non-nil). A non-2xx
// response is returned as *APIError. The response is returned in both cases
// so callers can read headers such as ETag or Deprecation; its body is
// already closed.
func (c *Client) DoJSON(ctx context.Context, method, path string, in, out any, opts ...RequestOption) (*http.Response, error) {
	var body io.Reader
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("encoding request body: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	req, err := retryablehttp.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.do(req, opts)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp, NewAPIError(resp)
	}
	defer resp.Body.Close()

	if out == nil {
		// A little is drained so the connection can be reused; the rest is dropped.
		_, _ = io.CopyN(io.Discard, resp.Body, maxDrain)
		return resp, nil
	}

	raw, err := readBody(resp.Body)
	if err != nil {
		return resp, err
	}
	// An empty 2xx body is no content, whatever the status.
	if len(raw) == 0 {
		return resp, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp, fmt.Errorf("decoding response: %w", err)
	}
	return resp, nil
}

// maxResponseBody bounds how much of a response body is read.
const maxResponseBody = 10 << 20

// maxDrain bounds how much of an unread body is drained before closing.
const maxDrain = 4 << 10

// readBody reads at most maxResponseBody bytes and fails when the body is larger.
func readBody(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxResponseBody+1))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if len(raw) > maxResponseBody {
		return nil, fmt.Errorf("response body exceeds %d MiB", maxResponseBody>>20)
	}
	return raw, nil
}
