package cmdutil

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/keeperhub/cli/internal/version"
	keeperhub "github.com/keeperhub/keeperhub-go"
)

// APIClient is the KeeperHub API client the commands use. It refuses a
// request for another host than the one it was built for with an error that
// names both, before the SDK sees it.
type APIClient struct {
	client  *keeperhub.Client
	baseURL string
	scheme  string
	host    string
}

// NewAPIClient returns an APIClient that identifies itself as kh/<appVersion>,
// sends the KH-CLI-Version header and, when errOut is non-nil, writes there
// when the server requires a newer CLI or a Retry-After makes it wait.
func NewAPIClient(opts keeperhub.ClientOptions, appVersion string, errOut io.Writer) (*APIClient, error) {
	host := opts.Host
	if host == "" {
		host = keeperhub.DefaultHost
	}
	base, err := keeperhub.ParseBaseURL(host)
	if err != nil {
		return nil, err
	}
	client, err := keeperhub.NewClient(apiClientOptions(opts, appVersion, errOut))
	if err != nil {
		return nil, err
	}
	return &APIClient{client: client, baseURL: base.String(), scheme: base.Scheme, host: base.Host}, nil
}

// apiClientOptions adds the CLI's identity, version header, hooks and
// timeouts to opts. Headers in opts take precedence over the version header.
func apiClientOptions(opts keeperhub.ClientOptions, appVersion string, errOut io.Writer) keeperhub.ClientOptions {
	opts.UserAgent = "kh/" + appVersion
	// Transfers, contract calls and MCP action runs answer only once the chain
	// confirms, which can take longer than the SDK's 60s default.
	opts.ResponseHeaderTimeout = -1
	opts.Headers = keeperhub.MergeHeaders(map[string]string{version.CLIHeader: appVersion}, opts.Headers)
	opts.RedirectSafeHeaders = append(opts.RedirectSafeHeaders, version.CLIHeader)
	if errOut != nil {
		opts.OnResponse = version.OutdatedWarning(appVersion, errOut)
		opts.OnRetryWait = func(_ context.Context, wait time.Duration) {
			fmt.Fprintf(errOut, "server asked to wait, retrying in %s\n", wait.Round(time.Second))
		}
	}
	return opts
}

// Do sends req through the SDK client. The caller closes the response body.
func (c *APIClient) Do(req *http.Request) (*http.Response, error) {
	if req.URL != nil && (req.URL.Scheme != c.scheme || !strings.EqualFold(req.URL.Host, c.host)) {
		return nil, fmt.Errorf("request host %s://%s differs from the API client host %s; set --host or KH_HOST to the host you mean", req.URL.Scheme, req.URL.Host, c.baseURL)
	}
	return c.client.Do(req)
}
