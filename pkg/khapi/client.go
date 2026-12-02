// Package khapi is the KeeperHub REST API client shared by the kh CLI and
// other Go programs that talk to KeeperHub.
package khapi

import (
	"context"
	"net/http"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

// ClientOptions configures a new Client.
type ClientOptions struct {
	// Host is the KeeperHub host or base URL that DoJSON resolves paths against.
	Host string

	// Token is the Bearer token sent in the Authorization header.
	// If empty, no Authorization header is added.
	Token string

	// UserAgent, when non-empty, is sent as the User-Agent header.
	UserAgent string

	// Headers are additional headers sent on every request (e.g. access proxy
	// credentials or a client version). They override any header except a
	// DoJSON RequestOption.
	Headers map[string]string

	// OrgOverride is an organization ID sent as X-Organization-Id on every
	// request that does not already set one.
	OrgOverride string

	// OnResponse, when set, is called with every final response before it is
	// returned to the caller. It must not read or close the body.
	OnResponse func(*http.Response)

	// OnRetryWait, when set, is called before each wait a 429's Retry-After asks for.
	OnRetryWait func(wait time.Duration)
}

// Client is a retryable HTTP client that injects auth and configured headers
// on every outgoing request.
type Client struct {
	inner       *retryablehttp.Client
	baseURL     string
	token       string
	userAgent   string
	headers     map[string]string
	orgOverride string
	onResponse  func(*http.Response)
	onRetryWait func(time.Duration)
}

// maxRetries is the retry budget shared by server errors and rate limits.
const maxRetries = 3

// NewClient creates a Client wrapping hashicorp/go-retryablehttp with
// 3 retries, exponential backoff between 1s and 30s, and suppressed logging.
// A 429 is retried only when it carries a Retry-After header. When retries
// run out on a response, that response is returned rather than an error.
// A redirect to another origin carries no credentials or configured headers.
func NewClient(opts ClientOptions) *Client {
	rc := retryablehttp.NewClient()
	rc.RetryMax = maxRetries
	rc.RetryWaitMin = 1 * time.Second
	rc.RetryWaitMax = 30 * time.Second
	rc.Logger = nil
	rc.CheckRetry = checkRetry
	rc.ErrorHandler = errorHandler
	rc.HTTPClient.CheckRedirect = CheckRedirect

	c := &Client{
		inner:       rc,
		baseURL:     BuildBaseURL(opts.Host),
		token:       opts.Token,
		userAgent:   opts.UserAgent,
		headers:     opts.Headers,
		orgOverride: opts.OrgOverride,
		onResponse:  opts.OnResponse,
		onRetryWait: opts.OnRetryWait,
	}
	rc.Backoff = c.backoff
	return c
}

// Do executes a retryablehttp.Request, injecting auth and configured headers
// before the first attempt and passing the final response to OnResponse.
func (c *Client) Do(req *retryablehttp.Request) (*http.Response, error) {
	return c.do(req, nil)
}

// do is Do with per-request options applied last, so they win over Headers.
func (c *Client) do(req *retryablehttp.Request, opts []RequestOption) (*http.Response, error) {
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	if c.orgOverride != "" && req.Header.Get("X-Organization-Id") == "" {
		req.Header.Set("X-Organization-Id", c.orgOverride)
	}

	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	for _, opt := range opts {
		opt(req.Request)
	}

	attempts := 0
	req = req.WithContext(context.WithValue(req.Context(), attemptsKey{}, &attempts))

	resp, err := c.inner.Do(req)
	if err != nil {
		return nil, err
	}

	if c.onResponse != nil {
		c.onResponse(resp)
	}

	return resp, nil
}

// NewRequest is a convenience wrapper around retryablehttp.NewRequest.
func (c *Client) NewRequest(method, url string, body interface{}) (*retryablehttp.Request, error) {
	return retryablehttp.NewRequest(method, url, body)
}
