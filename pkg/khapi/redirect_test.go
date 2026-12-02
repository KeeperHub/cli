package khapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// redirectTarget records the headers of the request that reaches it.
func redirectTarget(t *testing.T) (*httptest.Server, *http.Header) {
	t.Helper()
	got := &http.Header{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

// redirectingClient returns a client whose host answers every request with a
// 302 to location.
func redirectingClient(t *testing.T, location string) *khapi.Client {
	t.Helper()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, location, http.StatusFound)
	}))
	t.Cleanup(origin.Close)
	return khapi.NewClient(khapi.ClientOptions{
		Host:      origin.URL,
		Token:     "kh_secret",
		UserAgent: "test-agent/1",
		Headers: map[string]string{
			"CF-Access-Client-Id":     "id",
			"CF-Access-Client-Secret": "secret",
			"Cookie":                  "CF_Authorization=jwt",
			"X-Custom":                "custom",
			"KeeperHub-Version":       "1",
			"KH-CLI-Version":          "1.2.3",
		},
	})
}

func TestRedirect_SameOriginKeepsHeaders(t *testing.T) {
	got := &http.Header{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/next" {
			http.Redirect(w, r, "/next", http.StatusFound)
			return
		}
		*got = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	client := khapi.NewClient(khapi.ClientOptions{
		Host:    srv.URL,
		Token:   "kh_secret",
		Headers: map[string]string{"CF-Access-Client-Id": "id", "X-Custom": "custom"},
	})

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)
	require.NoError(t, err)

	assert.Equal(t, "Bearer kh_secret", got.Get("Authorization"))
	assert.Equal(t, "id", got.Get("CF-Access-Client-Id"))
	assert.Equal(t, "custom", got.Get("X-Custom"))
}

func TestRedirect_PortChangeStripsHeaders(t *testing.T) {
	target, got := redirectTarget(t)
	client := redirectingClient(t, target.URL+"/next")

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)
	require.NoError(t, err)

	assert.Empty(t, got.Get("Authorization"))
	assert.Empty(t, got.Get("CF-Access-Client-Id"))
	assert.Equal(t, "1.2.3", got.Get("KH-CLI-Version"))
}

func TestRedirect_CrossHostStripsCredentialsAndProxyHeaders(t *testing.T) {
	target, got := redirectTarget(t)
	otherHost := strings.Replace(target.URL, "127.0.0.1", "localhost", 1)
	client := redirectingClient(t, otherHost+"/next")

	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)
	require.NoError(t, err, "a cross-host redirect is still followed")

	for _, name := range []string{"Authorization", "CF-Access-Client-Id", "CF-Access-Client-Secret", "Cookie", "X-Custom"} {
		assert.Empty(t, got.Get(name), "%s must not reach another host", name)
	}
	assert.Equal(t, "application/json", got.Get("Accept"))
	assert.Equal(t, "test-agent/1", got.Get("User-Agent"))
	assert.Equal(t, "1", got.Get("KeeperHub-Version"))
	assert.Equal(t, "1.2.3", got.Get("KH-CLI-Version"))
}

func TestRedirect_StopsAfterTenHops(t *testing.T) {
	hops := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hops++
		http.Redirect(w, r, srv.URL+"/again", http.StatusFound)
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)

	require.ErrorContains(t, err, "stopped after 10 redirects")
	assert.Equal(t, 10, hops)
}

// policyHeaders runs CheckRedirect for a redirect from one URL to another and
// returns the headers left on the redirected request.
func policyHeaders(t *testing.T, from, to string) http.Header {
	t.Helper()
	orig, err := http.NewRequest(http.MethodGet, from, nil)
	require.NoError(t, err)
	next, err := http.NewRequest(http.MethodGet, to, nil)
	require.NoError(t, err)
	next.Header = http.Header{
		"Authorization":       {"Bearer kh_secret"},
		"Cf-Access-Client-Id": {"id"},
		"x-secret":            {"set directly on the map"},
		"Accept":              {"application/json"},
		"Kh-Cli-Version":      {"1.2.3"},
	}
	require.NoError(t, khapi.CheckRedirect(next, []*http.Request{orig}))
	return next.Header
}

func TestCheckRedirect_Origins(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		kept bool
	}{
		{"same origin", "https://app.example.com/a", "https://app.example.com/b", true},
		{"host case and trailing dot", "https://app.example.com/a", "https://APP.example.com./b", true},
		{"explicit default port", "https://app.example.com/a", "https://app.example.com:443/b", true},
		{"upgrade from 80 to 443", "http://app.example.com/a", "https://app.example.com/b", true},
		{"upgrade from a custom port", "http://app.example.com:8080/a", "https://app.example.com/b", false},
		{"downgrade to http", "https://app.example.com/a", "http://app.example.com/b", false},
		{"port change", "https://app.example.com/a", "https://app.example.com:8443/b", false},
		{"subdomain", "https://example.com/a", "https://app.example.com/b", false},
		{"parent domain", "https://app.example.com/a", "https://example.com/b", false},
		{"other host", "https://app.example.com/a", "https://elsewhere.test/b", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := policyHeaders(t, tc.from, tc.to)

			assert.Equal(t, "application/json", h.Get("Accept"))
			assert.Equal(t, "1.2.3", h.Get("KH-CLI-Version"))
			if tc.kept {
				assert.Len(t, h, 5)
				return
			}
			assert.Len(t, h, 2, "only allowlisted headers cross origins, whatever their key case")
			assert.NotContains(t, h, "x-secret")
			assert.Empty(t, h.Get("Authorization"))
			assert.Empty(t, h.Get("CF-Access-Client-Id"))
		})
	}
}
