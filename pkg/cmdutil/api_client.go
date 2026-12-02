package cmdutil

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/keeperhub/cli/internal/version"
	"github.com/keeperhub/cli/pkg/khapi"
)

// NewAPIClient returns a khapi.Client that sends the KH-CLI-Version header and,
// when errOut is non-nil, writes there when the server requires a newer CLI or
// a rate limit makes the client wait. Headers in opts take precedence over the
// version header.
func NewAPIClient(opts khapi.ClientOptions, appVersion string, errOut io.Writer) *khapi.Client {
	headers := map[string]string{http.CanonicalHeaderKey("KH-CLI-Version"): appVersion}
	for k, v := range opts.Headers {
		headers[http.CanonicalHeaderKey(k)] = v
	}
	opts.Headers = headers
	if errOut != nil {
		opts.OnResponse = version.OutdatedWarning(appVersion, errOut)
		opts.OnRetryWait = func(wait time.Duration) {
			fmt.Fprintf(errOut, "rate limited, retrying in %s\n", wait.Round(time.Second))
		}
	}
	return khapi.NewClient(opts)
}
