package config

import (
	"net/http"
	"os"

	"github.com/keeperhub/cli/pkg/khapi"
)

// ApplyHostHeaders sets the headers for a request targeting host on req:
// per-host entries from hosts.yml with Cloudflare Access env vars merged on
// top. Used by code paths that build their own *http.Client and bypass the
// shared khapi.Client (auth token validation, doctor checks).
func ApplyHostHeaders(req *http.Request, host string) {
	var base map[string]string
	if hosts, err := ReadHosts(); err == nil {
		entry, _ := hosts.HostEntry(host)
		base = entry.Headers
	}
	for k, v := range khapi.MergeCloudflareAccessEnv(os.Getenv, base) {
		req.Header.Set(k, v)
	}
}
