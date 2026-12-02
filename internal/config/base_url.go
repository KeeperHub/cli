package config

import keeperhub "github.com/keeperhub/keeperhub-go"

// BaseURL returns host as a KeeperHub base URL without a trailing slash, or
// the SDK's error (wrapping keeperhub.ErrInvalidHost) for a host it refuses.
func BaseURL(host string) (string, error) {
	u, err := keeperhub.ParseBaseURL(host)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
