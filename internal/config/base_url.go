package config

import keeperhub "github.com/keeperhub/keeperhub-go"

// BaseURL returns host as a KeeperHub base URL without a trailing slash. A
// host the SDK rejects is returned unchanged, so a request built from it fails
// in the transport rather than reaching a guessed address.
func BaseURL(host string) string {
	u, err := keeperhub.ParseBaseURL(host)
	if err != nil {
		return host
	}
	return u.String()
}
