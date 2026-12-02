package version_test

// Updates are manual and unprompted, so the KH-Minimum-CLI-Version warning is
// the only signal an out-of-date CLI ever gets. It has to name the remedy, not
// just state the mismatch.

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/keeperhub/cli/internal/version"
	"github.com/stretchr/testify/assert"
)

func warningFor(appVersion, minimum string) string {
	resp := &http.Response{Header: http.Header{}}
	if minimum != "" {
		resp.Header.Set(version.MinimumHeader, minimum)
	}
	var errOut bytes.Buffer
	version.OutdatedWarning(appVersion, &errOut)(resp)
	return errOut.String()
}

func TestOutdatedWarning_NamesTheRemedy(t *testing.T) {
	out := warningFor("0.3.0", "0.11.1")

	assert.Contains(t, out, "outdated")
	assert.Contains(t, out, "0.11.1")
	// Stating the mismatch without the remedy leaves the user to guess.
	assert.Contains(t, out, "kh update")
}

func TestOutdatedWarning_SilentWhenCurrent(t *testing.T) {
	assert.Empty(t, warningFor("0.12.0", "0.11.1"))
	assert.Empty(t, warningFor("1.0.0", "1.0.0"))
}

func TestOutdatedWarning_SilentWhenServerAdvertisesNothing(t *testing.T) {
	assert.Empty(t, warningFor("0.3.0", ""))
}

func TestOutdatedWarning_SilentForDevVersion(t *testing.T) {
	assert.Empty(t, warningFor("dev", "99.0.0"))
}

func TestSemverLessThan(t *testing.T) {
	tests := []struct {
		current  string
		minimum  string
		expected bool
	}{
		{"0.1.0", "1.0.0", true},
		{"1.0.0", "0.9.0", false},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.1.0", true},
		{"1.1.0", "1.0.0", false},
		{"dev", "1.0.0", false},
		{"dev", "99.0.0", false},
		{"unparseable", "1.0.0", false},
		{"2.0.0", "1.9.9", false},
	}

	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s_vs_%s", tc.current, tc.minimum), func(t *testing.T) {
			assert.Equal(t, tc.expected, version.SemverLessThan(tc.current, tc.minimum))
		})
	}
}
