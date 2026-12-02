package khapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// doCapture sends one GET through a client built from opts, with header set on
// the request, and returns the headers the server received.
func doCapture(t *testing.T, opts khapi.ClientOptions, header http.Header) http.Header {
	t.Helper()
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	opts.Host = srv.URL
	client := khapi.NewClient(opts)

	req, err := client.NewRequest(http.MethodGet, srv.URL+"/test", nil)
	require.NoError(t, err)
	for k, v := range header {
		req.Header[k] = v
	}

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	return got
}

func TestClientSetsCustomHeaders(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{
		Headers: map[string]string{"CF-Access-Client-Id": "my-client-id", "KeeperHub-Version": "1"},
	}, nil)

	assert.Equal(t, "my-client-id", got.Get("CF-Access-Client-Id"))
	assert.Equal(t, "1", got.Get("KeeperHub-Version"))
}

func TestClientSetsUserAgent(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{UserAgent: "terraform-provider-keeperhub/1.0.0"}, nil)

	assert.Equal(t, "terraform-provider-keeperhub/1.0.0", got.Get("User-Agent"))
}

func TestClientHeadersOverrideUserAgent(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{
		UserAgent: "default",
		Headers:   map[string]string{"User-Agent": "from-headers"},
	}, nil)

	assert.Equal(t, "from-headers", got.Get("User-Agent"))
}

func TestClientSetsAuthorizationHeader(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{Token: "my-secret-token"}, nil)

	assert.Equal(t, "Bearer my-secret-token", got.Get("Authorization"))
}

func TestClientNoAuthorizationHeaderWhenTokenEmpty(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{}, nil)

	assert.Empty(t, got.Get("Authorization"))
}

func TestClientSetsOrgOverrideHeader(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{OrgOverride: "org_abc123"}, nil)

	assert.Equal(t, "org_abc123", got.Get("X-Organization-Id"))
}

func TestClientNoOrgHeaderWhenOrgOverrideEmpty(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{}, nil)

	assert.Empty(t, got.Get("X-Organization-Id"))
}

func TestClientOrgOverride_DoesNotOverwriteExistingHeader(t *testing.T) {
	got := doCapture(t, khapi.ClientOptions{OrgOverride: "flag-org"}, http.Header{
		"X-Organization-Id": {"tool-arg-org"},
	})

	assert.Equal(t, "tool-arg-org", got.Get("X-Organization-Id"), "per-request X-Organization-Id must not be overwritten by OrgOverride")
}

func TestClientCallsOnResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Deprecation", "true")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	var seen []string
	client := khapi.NewClient(khapi.ClientOptions{
		Host:       srv.URL,
		OnResponse: func(resp *http.Response) { seen = append(seen, resp.Header.Get("Deprecation")) },
	})

	req, err := retryablehttp.NewRequest(http.MethodGet, srv.URL+"/test", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, []string{"true"}, seen)
}

func TestAPIErrorFormatsMessage(t *testing.T) {
	body := io.NopCloser(strings.NewReader(`{"error":"not found"}`))
	resp := &http.Response{
		StatusCode: 404,
		Body:       body,
	}

	apiErr := khapi.NewAPIError(resp)
	assert.Equal(t, 404, apiErr.StatusCode)
	assert.Contains(t, apiErr.Error(), "404")
	assert.Contains(t, apiErr.Error(), "not found")
}

func TestAPIErrorNonJSONBody(t *testing.T) {
	body := io.NopCloser(strings.NewReader("plain text error"))
	resp := &http.Response{
		StatusCode: 500,
		Body:       body,
	}

	apiErr := khapi.NewAPIError(resp)
	assert.Equal(t, 500, apiErr.StatusCode)
	assert.Contains(t, apiErr.Error(), "500")
}
