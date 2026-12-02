package cmdutil

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/keeperhub/cli/internal/version"
	keeperhub "github.com/keeperhub/keeperhub-go"
)

// NewAPIClient returns a keeperhub.Client that identifies itself as
// kh/<appVersion>, sends the KH-CLI-Version header and, when errOut is
// non-nil, writes there when the server requires a newer CLI or a Retry-After
// makes the client wait. Headers in opts take precedence over the version header.
func NewAPIClient(opts keeperhub.ClientOptions, appVersion string, errOut io.Writer) (*keeperhub.Client, error) {
	opts.UserAgent = "kh/" + appVersion
	opts.Headers = keeperhub.MergeHeaders(map[string]string{version.CLIHeader: appVersion}, opts.Headers)
	opts.RedirectSafeHeaders = append(opts.RedirectSafeHeaders, version.CLIHeader)
	if errOut != nil {
		opts.OnResponse = version.OutdatedWarning(appVersion, errOut)
		opts.OnRetryWait = func(_ context.Context, wait time.Duration) {
			fmt.Fprintf(errOut, "server asked to wait, retrying in %s\n", wait.Round(time.Second))
		}
	}
	return keeperhub.NewClient(opts)
}
