package config_test

import (
	"net/http"
	"testing"

	"github.com/keeperhub/cli/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeHostHeaders stores headers for host in a fresh hosts.yml.
func writeHostHeaders(t *testing.T, host string, headers map[string]string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, config.WriteHosts(config.HostsConfig{
		Hosts: map[string]config.HostConfig{host: {Headers: headers}},
	}))
}

func TestHostHeaders_ReturnsHostsYMLHeaders(t *testing.T) {
	writeHostHeaders(t, "app.example.com", map[string]string{"CF-Access-Client-Id": "id"})

	got, err := config.HostHeaders("app.example.com")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"CF-Access-Client-Id": "id"}, got)
}

func TestHostHeaders_RefusesReservedHeaders(t *testing.T) {
	for _, name := range []string{"Authorization", "user-agent", "KeeperHub-Version"} {
		t.Run(name, func(t *testing.T) {
			writeHostHeaders(t, "app.example.com", map[string]string{name: "x"})

			_, err := config.HostHeaders("app.example.com")

			require.EqualError(t, err, "hosts.yml sets the "+name+" header for app.example.com; remove it, the CLI sends that header itself")
		})
	}
}

func TestHostHeaders_RefusesCaseVariants(t *testing.T) {
	writeHostHeaders(t, "app.example.com", map[string]string{"X-Team": "a", "x-team": "b"})

	_, err := config.HostHeaders("app.example.com")

	require.ErrorContains(t, err, "hosts.yml sets the same header for app.example.com more than once")
}

func TestApplyHostHeaders_RefusesReservedHeaders(t *testing.T) {
	writeHostHeaders(t, "app.example.com", map[string]string{"Authorization": "Bearer other"})
	req, err := http.NewRequest(http.MethodGet, "https://app.example.com/api/x", nil)
	require.NoError(t, err)

	err = config.ApplyHostHeaders(req, "app.example.com")

	require.ErrorContains(t, err, "hosts.yml sets the Authorization header")
	assert.Empty(t, req.Header.Get("Authorization"))
}
