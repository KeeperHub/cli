package cmdutil_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keeperhub/cli/internal/version"
	"github.com/keeperhub/cli/pkg/cmdutil"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// apiClientRoundTrip sends one GET through NewAPIClient against a server that
// advertises minimum (empty omits the header) and returns the request headers
// the server saw.
func apiClientRoundTrip(t *testing.T, opts keeperhub.ClientOptions, appVersion, minimum string, errOut io.Writer) http.Header {
	t.Helper()
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		if minimum != "" {
			w.Header().Set(version.MinimumHeader, minimum)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	opts.Host = srv.URL
	client, err := cmdutil.NewAPIClient(opts, appVersion, errOut)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/test", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	return got
}

func TestNewAPIClient_SendsVersionHeaderAndUserAgent(t *testing.T) {
	got := apiClientRoundTrip(t, keeperhub.ClientOptions{}, "1.2.3", "", nil)

	assert.Equal(t, "1.2.3", got.Get("KH-CLI-Version"))
	assert.Equal(t, "kh/1.2.3", got.Get("User-Agent"))
}

func TestNewAPIClient_HostHeadersOverrideVersionHeader(t *testing.T) {
	got := apiClientRoundTrip(t, keeperhub.ClientOptions{
		Headers: map[string]string{"kh-cli-version": "pinned", "CF-Access-Client-Id": "id"},
	}, "1.2.3", "", nil)

	assert.Equal(t, "pinned", got.Get("KH-CLI-Version"))
	assert.Equal(t, "id", got.Get("CF-Access-Client-Id"))
}

func TestNewAPIClient_VersionHeaderCrossesOriginsCredentialsDoNot(t *testing.T) {
	var got http.Header
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(target.URL, "127.0.0.1", "localhost", 1)+"/next", http.StatusFound)
	}))
	defer origin.Close()

	client, err := cmdutil.NewAPIClient(keeperhub.ClientOptions{
		Host:    origin.URL,
		Token:   "kh_secret",
		Headers: map[string]string{"CF-Access-Client-Secret": "secret"},
	}, "1.2.3", nil)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, origin.URL+"/test", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, "1.2.3", got.Get("KH-CLI-Version"))
	assert.Empty(t, got.Get("Authorization"))
	assert.Empty(t, got.Get("CF-Access-Client-Secret"))
}

func TestNewAPIClient_RejectsInvalidHost(t *testing.T) {
	_, err := cmdutil.NewAPIClient(keeperhub.ClientOptions{Host: "ftp://example.com"}, "1.2.3", nil)

	require.Error(t, err)
}

func TestNewAPIClient_WarnsWhenOutdated(t *testing.T) {
	var errOut bytes.Buffer
	apiClientRoundTrip(t, keeperhub.ClientOptions{}, "1.0.0", "2.0.0", &errOut)

	assert.Equal(t, "warning: your CLI version (1.0.0) is outdated; minimum required is 2.0.0. Run: kh update\n", errOut.String())
}

func TestNewAPIClient_SilentWhenCurrent(t *testing.T) {
	var errOut bytes.Buffer
	apiClientRoundTrip(t, keeperhub.ClientOptions{}, "2.0.0", "2.0.0", &errOut)

	assert.Empty(t, errOut.String())
}

func TestNewAPIClient_NoWarningWithoutErrOut(t *testing.T) {
	assert.NotPanics(t, func() {
		apiClientRoundTrip(t, keeperhub.ClientOptions{}, "1.0.0", "2.0.0", nil)
	})
}

func TestNewAPIClient_ReportsRetryWait(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	var errOut bytes.Buffer
	client, err := cmdutil.NewAPIClient(keeperhub.ClientOptions{Host: srv.URL}, "1.0.0", &errOut)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/test", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "server asked to wait, retrying in 1s\n", errOut.String())
}

func TestAPIClient_RefusesAnotherHostNamingBoth(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()

	client, err := cmdutil.NewAPIClient(keeperhub.ClientOptions{Host: "https://app.example.com"}, "1.0.0", nil)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/x", nil)
	require.NoError(t, err)

	_, err = client.Do(req)

	require.Error(t, err)
	assert.Contains(t, err.Error(), srv.URL)
	assert.Contains(t, err.Error(), "https://app.example.com")
	assert.Contains(t, err.Error(), "--host")
	assert.False(t, called)
}
