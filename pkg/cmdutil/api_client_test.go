package cmdutil_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keeperhub/cli/internal/version"
	"github.com/keeperhub/cli/pkg/cmdutil"
	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// apiClientRoundTrip sends one GET through NewAPIClient against a server that
// advertises minimum (empty omits the header) and returns the request headers
// the server saw.
func apiClientRoundTrip(t *testing.T, opts khapi.ClientOptions, appVersion, minimum string, errOut io.Writer) http.Header {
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
	client := cmdutil.NewAPIClient(opts, appVersion, errOut)
	req, err := client.NewRequest(http.MethodGet, srv.URL+"/test", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	return got
}

func TestNewAPIClient_SendsVersionHeader(t *testing.T) {
	got := apiClientRoundTrip(t, khapi.ClientOptions{}, "1.2.3", "", nil)

	assert.Equal(t, "1.2.3", got.Get("KH-CLI-Version"))
}

func TestNewAPIClient_HostHeadersOverrideVersionHeader(t *testing.T) {
	got := apiClientRoundTrip(t, khapi.ClientOptions{
		Headers: map[string]string{"kh-cli-version": "pinned", "CF-Access-Client-Id": "id"},
	}, "1.2.3", "", nil)

	assert.Equal(t, "pinned", got.Get("KH-CLI-Version"))
	assert.Equal(t, "id", got.Get("CF-Access-Client-Id"))
}

func TestNewAPIClient_WarnsWhenOutdated(t *testing.T) {
	var errOut bytes.Buffer
	apiClientRoundTrip(t, khapi.ClientOptions{}, "1.0.0", "2.0.0", &errOut)

	assert.Equal(t, "warning: your CLI version (1.0.0) is outdated; minimum required is 2.0.0. Run: kh update\n", errOut.String())
}

func TestNewAPIClient_SilentWhenCurrent(t *testing.T) {
	var errOut bytes.Buffer
	apiClientRoundTrip(t, khapi.ClientOptions{}, "2.0.0", "2.0.0", &errOut)

	assert.Empty(t, errOut.String())
}

func TestNewAPIClient_NoWarningWithoutErrOut(t *testing.T) {
	assert.NotPanics(t, func() {
		apiClientRoundTrip(t, khapi.ClientOptions{}, "1.0.0", "2.0.0", nil)
	})
}

func TestNewAPIClient_ReportsRateLimitWait(t *testing.T) {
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
	client := cmdutil.NewAPIClient(khapi.ClientOptions{Host: srv.URL}, "1.0.0", &errOut)
	req, err := client.NewRequest(http.MethodGet, srv.URL+"/test", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "rate limited, retrying in 1s\n", errOut.String())
}
