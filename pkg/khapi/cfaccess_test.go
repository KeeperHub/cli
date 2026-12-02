package khapi_test

import (
	"testing"

	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
)

// envOf returns a getenv that reads vars instead of the process environment.
func envOf(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestMergeCloudflareAccessEnv_NoEnv(t *testing.T) {
	getenv := envOf(nil)

	base := map[string]string{"X-Existing": "v"}
	out := khapi.MergeCloudflareAccessEnv(getenv, base)

	assert.Equal(t, base, out, "with no env vars, base should pass through unchanged")
}

func TestMergeCloudflareAccessEnv_ServiceToken(t *testing.T) {
	getenv := envOf(map[string]string{"CF_ACCESS_CLIENT_ID": "id-123", "CF_ACCESS_CLIENT_SECRET": "secret-abc"})

	out := khapi.MergeCloudflareAccessEnv(getenv, nil)

	assert.Equal(t, "id-123", out["CF-Access-Client-Id"])
	assert.Equal(t, "secret-abc", out["CF-Access-Client-Secret"])
	assert.NotContains(t, out, "Cookie")
}

func TestMergeCloudflareAccessEnv_PartialServiceTokenIgnored(t *testing.T) {
	// Only ID set, no secret -> nothing added (would 403 anyway and is misleading).
	getenv := envOf(map[string]string{"CF_ACCESS_CLIENT_ID": "id-only"})

	out := khapi.MergeCloudflareAccessEnv(getenv, nil)

	assert.NotContains(t, out, "CF-Access-Client-Id")
	assert.NotContains(t, out, "CF-Access-Client-Secret")
}

func TestMergeCloudflareAccessEnv_Cookie(t *testing.T) {
	getenv := envOf(map[string]string{"CF_AUTHORIZATION": "jwt-token"})

	out := khapi.MergeCloudflareAccessEnv(getenv, nil)

	assert.Equal(t, "CF_Authorization=jwt-token", out["Cookie"])
}

func TestMergeCloudflareAccessEnv_EnvWinsOverBase(t *testing.T) {
	getenv := envOf(map[string]string{"CF_ACCESS_CLIENT_ID": "env-id", "CF_ACCESS_CLIENT_SECRET": "env-secret"})

	base := map[string]string{
		"CF-Access-Client-Id":     "yaml-id",
		"CF-Access-Client-Secret": "yaml-secret",
		"X-Other":                 "preserved",
	}
	out := khapi.MergeCloudflareAccessEnv(getenv, base)

	assert.Equal(t, "env-id", out["CF-Access-Client-Id"])
	assert.Equal(t, "env-secret", out["CF-Access-Client-Secret"])
	assert.Equal(t, "preserved", out["X-Other"])
}

func TestMergeCloudflareAccessEnv_CookieAppendsToExisting(t *testing.T) {
	getenv := envOf(map[string]string{"CF_AUTHORIZATION": "jwt-token"})

	base := map[string]string{"Cookie": "session=abc"}
	out := khapi.MergeCloudflareAccessEnv(getenv, base)

	assert.Equal(t, "session=abc; CF_Authorization=jwt-token", out["Cookie"],
		"existing Cookie value should be preserved and CF_Authorization appended")
}

func TestMergeCloudflareAccessEnv_ServiceTokenAndCookieCombined(t *testing.T) {
	getenv := envOf(map[string]string{"CF_ACCESS_CLIENT_ID": "id-1", "CF_ACCESS_CLIENT_SECRET": "secret-1", "CF_AUTHORIZATION": "jwt-1"})

	out := khapi.MergeCloudflareAccessEnv(getenv, nil)

	assert.Equal(t, "id-1", out["CF-Access-Client-Id"])
	assert.Equal(t, "secret-1", out["CF-Access-Client-Secret"])
	assert.Equal(t, "CF_Authorization=jwt-1", out["Cookie"])
}

func TestMergeCloudflareAccessEnv_DoesNotMutateBase(t *testing.T) {
	getenv := envOf(map[string]string{"CF_ACCESS_CLIENT_ID": "id", "CF_ACCESS_CLIENT_SECRET": "secret"})

	base := map[string]string{"K": "v"}
	_ = khapi.MergeCloudflareAccessEnv(getenv, base)

	assert.Equal(t, map[string]string{"K": "v"}, base, "base map should not be mutated")
}
