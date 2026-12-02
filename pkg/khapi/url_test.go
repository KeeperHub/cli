package khapi_test

import (
	"testing"

	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
)

func TestBuildBaseURL(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "bare hostname adds https scheme",
			input: "localhost:3000",
			want:  "https://localhost:3000",
		},
		{
			name:  "http scheme preserved unchanged",
			input: "http://127.0.0.1:54321",
			want:  "http://127.0.0.1:54321",
		},
		{
			name:  "https scheme preserved unchanged",
			input: "https://app.keeperhub.com",
			want:  "https://app.keeperhub.com",
		},
		{
			name:  "bare domain adds https scheme",
			input: "app.keeperhub.com",
			want:  "https://app.keeperhub.com",
		},
		{
			name:  "bare hostname trailing slash stripped",
			input: "localhost:3000/",
			want:  "https://localhost:3000",
		},
		{
			name:  "http scheme with trailing slash stripped",
			input: "http://localhost:3000/",
			want:  "http://localhost:3000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := khapi.BuildBaseURL(tt.input)
			assert.Equal(t, tt.want, got)
		})
	}
}
