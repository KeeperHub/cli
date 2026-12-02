package khapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// maxRedirects matches net/http's default limit.
const maxRedirects = 10

// crossOriginHeaders are the only headers kept on a redirect to another origin;
// credentials and proxy headers stay with the origin they were configured for.
var crossOriginHeaders = map[string]bool{
	"Accept":            true,
	"Content-Type":      true,
	"User-Agent":        true,
	"Keeperhub-Version": true,
	"Kh-Cli-Version":    true,
}

// CheckRedirect is an http.Client redirect policy that follows up to 10
// redirects and, on a redirect to another origin than the original request,
// drops every header outside a small allowlist of non-secret headers.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after 10 redirects")
	}
	if sameOrigin(via[0].URL, req.URL) {
		return nil
	}
	for key := range req.Header {
		if !crossOriginHeaders[http.CanonicalHeaderKey(key)] {
			delete(req.Header, key)
		}
	}
	return nil
}

// sameOrigin reports whether to is on the same origin as from: the same
// scheme, host name and port, or an upgrade from http on 80 to https on 443.
func sameOrigin(from, to *url.URL) bool {
	if originHost(from) != originHost(to) {
		return false
	}
	if from.Scheme == to.Scheme {
		return originPort(from) == originPort(to)
	}
	return from.Scheme == "http" && to.Scheme == "https" &&
		originPort(from) == "80" && originPort(to) == "443"
}

func originHost(u *url.URL) string {
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

func originPort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch u.Scheme {
	case "http":
		return "80"
	case "https":
		return "443"
	}
	return ""
}
