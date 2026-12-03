package auth

// API-key validation used to probe /api/workflows, which resolves auth with
// required:false and answers 200 with an empty list to anonymous callers. Every
// string beginning with kh_ therefore validated, including revoked and
// fabricated keys - and `kh auth login` reads this to decide whether a stored
// credential is still good, so a revoked key made the login skip unrecoverable
// without --force. These tests pin that an unaccepted key is now rejected.

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keeperhub/cli/internal/config"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchTokenInfo_RejectsAPIKeyTheServerDoesNotAccept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, err := FetchTokenInfo(srv.URL, "kh_revokedOrFabricated")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid or revoked")
}

func TestFetchTokenInfo_AcceptsAPIKeyTheServerAccepts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	info, err := FetchTokenInfo(srv.URL, "kh_valid")

	require.NoError(t, err)
	assert.Equal(t, AuthMethodAPIKey, info.Method)
	assert.Equal(t, "api-key", info.Role)
}

func TestFetchTokenInfo_ProbesAnAuthRequiredEndpoint(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	_, err := FetchTokenInfo(srv.URL, "kh_valid")
	require.NoError(t, err)

	// Guards against regressing onto an endpoint that tolerates anonymous
	// callers - the defect this replaced.
	assert.Equal(t, CredentialProbePath, gotPath)
	assert.NotEqual(t, "/api/workflows", gotPath)
	assert.Equal(t, "Bearer kh_valid", gotAuth)
}

func TestFetchTokenInfo_TreatsOtherFailuresAsInvalid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := FetchTokenInfo(srv.URL, "kh_valid")

	require.Error(t, err)
}

func TestFetchTokenInfo_CredentialsDoNotFollowCrossOriginRedirect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CF_ACCESS_CLIENT_ID", "cf-id")
	t.Setenv("CF_ACCESS_CLIENT_SECRET", "cf-secret")
	var gotAuth, gotCF string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCF = r.Header.Get("CF-Access-Client-Secret")
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusFound)
	}))
	defer origin.Close()

	_, err := FetchTokenInfo(origin.URL, "kh_valid")
	require.NoError(t, err)

	assert.Empty(t, gotAuth, "the API key must not reach another origin")
	assert.Empty(t, gotCF, "access proxy credentials must not reach another origin")
}

func TestFetchTokenInfo_RefusesInvalidHost(t *testing.T) {
	_, err := FetchTokenInfo("ftp://example.com", "kh_valid")

	require.ErrorIs(t, err, keeperhub.ErrInvalidHost)
}

func TestFetchTokenInfo_RefusesReservedHostsYMLHeader(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	require.NoError(t, config.WriteHosts(config.HostsConfig{
		Hosts: map[string]config.HostConfig{srv.URL: {Headers: map[string]string{"User-Agent": "custom"}}},
	}))

	_, err := FetchTokenInfo(srv.URL, "kh_valid")

	require.ErrorContains(t, err, "hosts.yml sets the User-Agent header")
	assert.False(t, called, "nothing is sent when hosts.yml is refused")
}
