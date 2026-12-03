package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keeperhub/cli/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolate points the config directory at an empty temp dir.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestResolveHost_FlagWinsOverEverything(t *testing.T) {
	isolate(t)
	require.NoError(t, config.WriteHosts(config.HostsConfig{DefaultHost: "hosts.example.com"}))

	got := config.ResolveHost("flag.example.com", "env.example.com", config.Config{DefaultHost: "config.example.com"})

	assert.Equal(t, "flag.example.com", got)
}

func TestResolveHost_EnvWinsOverFiles(t *testing.T) {
	isolate(t)
	require.NoError(t, config.WriteHosts(config.HostsConfig{DefaultHost: "hosts.example.com"}))

	got := config.ResolveHost("", "env.example.com", config.Config{DefaultHost: "config.example.com"})

	assert.Equal(t, "env.example.com", got)
}

func TestResolveHost_HostsYMLDefaultWinsOverConfig(t *testing.T) {
	isolate(t)
	require.NoError(t, config.WriteHosts(config.HostsConfig{DefaultHost: "hosts.example.com"}))

	got := config.ResolveHost("", "", config.Config{DefaultHost: "config.example.com"})

	assert.Equal(t, "hosts.example.com", got)
}

func TestResolveHost_ConfigDefaultWithoutHostsYML(t *testing.T) {
	isolate(t)

	got := config.ResolveHost("", "", config.Config{DefaultHost: "config.example.com"})

	assert.Equal(t, "config.example.com", got)
}

func TestResolveHost_ConfigDefaultWithCorruptHostsYML(t *testing.T) {
	isolate(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(config.HostsFile()), 0o700))
	require.NoError(t, os.WriteFile(config.HostsFile(), []byte("hosts: [not, a, map"), 0o600))
	_, err := config.ReadHosts()
	require.Error(t, err, "the fixture must be unreadable")

	got := config.ResolveHost("", "", config.Config{DefaultHost: "config.example.com"})

	assert.Equal(t, "config.example.com", got)
}

func TestResolveHost_BuiltInDefault(t *testing.T) {
	isolate(t)

	assert.Equal(t, "app.keeperhub.com", config.ResolveHost("", "", config.Config{}))
}
