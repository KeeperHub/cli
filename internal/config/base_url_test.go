package config_test

import (
	"testing"

	"github.com/keeperhub/cli/internal/config"
	"github.com/stretchr/testify/assert"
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
		{"rejected host returned unchanged", "ftp://example.com", "ftp://example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, config.BaseURL(tt.input))
		})
	}
}
