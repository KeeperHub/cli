package config

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	keeperhub "github.com/keeperhub/keeperhub-go"
)

// HostHeaders returns host's hosts.yml headers. A header the API client
// refuses, such as Authorization, is reported as an error naming hosts.yml;
// an unreadable hosts.yml yields no headers.
func HostHeaders(host string) (map[string]string, error) {
	hosts, err := ReadHosts()
	if err != nil {
		return nil, nil
	}
	entry, _ := hosts.HostEntry(host)
	if err := checkHostHeaders(host, entry.Headers); err != nil {
		return nil, err
	}
	return entry.Headers, nil
}

// checkHostHeaders lets the SDK judge the headers, so the CLI follows the
// same rules as the client that sends them.
func checkHostHeaders(host string, headers map[string]string) error {
	if len(headers) == 0 {
		return nil
	}
	_, err := keeperhub.NewClient(keeperhub.ClientOptions{Headers: headers})
	var headerErr *keeperhub.HeaderError
	if !errors.As(err, &headerErr) {
		return nil
	}
	// The SDK documents these two reasons but does not export names for them.
	switch headerErr.Reason {
	case "reserved":
		return fmt.Errorf("hosts.yml sets the %s header for %s; remove it, the CLI sends that header itself", headerErr.Name, host)
	case "duplicate":
		return fmt.Errorf("hosts.yml sets the same header for %s more than once (%s); keep one spelling", host, headerErr.Name)
	default:
		return fmt.Errorf("hosts.yml header %s for %s is refused: %w", headerErr.Name, host, headerErr)
	}
}

// ApplyHostHeaders sets the headers for a request targeting host on req:
// per-host entries from hosts.yml with Cloudflare Access env vars merged on
// top. Used by code paths that build their own *http.Client and bypass the
// shared keeperhub.Client (auth token validation, doctor checks).
func ApplyHostHeaders(req *http.Request, host string) error {
	base, err := HostHeaders(host)
	if err != nil {
		return err
	}
	for k, v := range keeperhub.MergeCloudflareAccessEnv(os.Getenv, base) {
		req.Header.Set(k, v)
	}
	return nil
}
