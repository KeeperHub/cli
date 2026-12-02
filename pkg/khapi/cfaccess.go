package khapi

import "os"

// Cloudflare Access env vars. CF_ACCESS_CLIENT_ID + CF_ACCESS_CLIENT_SECRET
// is the service-token pair used by CI; CF_AUTHORIZATION carries the
// cf_authorization JWT minted by `cloudflared access login` for interactive
// devs. Both are sent when set; CF Access accepts either.
const (
	envCFAccessClientID     = "CF_ACCESS_CLIENT_ID"
	envCFAccessClientSecret = "CF_ACCESS_CLIENT_SECRET"
	envCFAuthorization      = "CF_AUTHORIZATION"
)

// MergeCloudflareAccessEnv returns base with Cloudflare Access headers added
// from the environment. Env values take precedence over base entries with the
// same key (matching the KH_API_KEY > hosts.yml precedence used elsewhere).
//
// Service-token headers are only added when both ID and secret are set, to
// avoid sending half a credential pair.
func MergeCloudflareAccessEnv(base map[string]string) map[string]string {
	id := os.Getenv(envCFAccessClientID)
	secret := os.Getenv(envCFAccessClientSecret)
	cookie := os.Getenv(envCFAuthorization)

	if id == "" && secret == "" && cookie == "" {
		return base
	}

	out := make(map[string]string, len(base)+3)
	for k, v := range base {
		out[k] = v
	}
	if id != "" && secret != "" {
		out["CF-Access-Client-Id"] = id
		out["CF-Access-Client-Secret"] = secret
	}
	if cookie != "" {
		pair := "CF_Authorization=" + cookie
		if existing, ok := out["Cookie"]; ok && existing != "" {
			out["Cookie"] = existing + "; " + pair
		} else {
			out["Cookie"] = pair
		}
	}
	return out
}
