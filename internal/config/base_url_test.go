package config_test

import (
	"testing"

	"github.com/keeperhub/cli/internal/config"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBaseURL(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"bare host gets https", "app.keeperhub.com", "https://app.keeperhub.com"},
		{"bare host with port", "localhost:3000", "https://localhost:3000"},
		{"http kept", "http://127.0.0.1:54321", "http://127.0.0.1:54321"},
		{"https kept", "https://app.keeperhub.com", "https://app.keeperhub.com"},
		{"trailing slash stripped", "http://localhost:3000/", "http://localhost:3000"},
		{"bare host trailing slash stripped", "localhost:3000/", "https://localhost:3000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.BaseURL(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBaseURL_RefusesInvalidHost(t *testing.T) {
	for _, host := range []string{"ftp://example.com", "https://user:secret@example.com", ""} {
		_, err := config.BaseURL(host)
		assert.ErrorIs(t, err, keeperhub.ErrInvalidHost, host)
	}
}
