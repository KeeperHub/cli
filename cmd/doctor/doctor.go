package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/keeperhub/cli/internal/agentic"
	internalauth "github.com/keeperhub/cli/internal/auth"
	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/version"
	"github.com/keeperhub/cli/pkg/cmdutil"
	"github.com/keeperhub/cli/pkg/iostreams"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/spf13/cobra"
)

// CheckResult holds the outcome of a single health check.
type CheckResult struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

type checkFunc func(ctx context.Context, f *cmdutil.Factory, t target) CheckResult

// target is the host every check talks to, resolved once per run.
type target struct {
	host    string
	baseURL string
	err     error
}

type namedCheck struct {
	name string
	fn   checkFunc
}

// NewDoctorCmd creates the doctor subcommand. The --json flag is NOT defined
// locally here -- it is inherited from root's persistent flags.
func NewDoctorCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "doctor",
		Short:   "Check CLI health",
		Aliases: []string{"doc"},
		Args:    cobra.NoArgs,
		Long: `Run diagnostic checks against your KeeperHub configuration and API
connectivity. Checks auth validity, API reachability, organization wallet
status, agentic wallet status and credit, spend cap, chain availability,
and CLI version.

The agentic wallet check signs its request with the HMAC secret in
~/.keeperhub/wallet.json, so it reports only the wallet held on this machine.
The secret is never printed.

See also: kh auth status, kh version`,
		Example: `  # Run all health checks
  kh doctor

  # Output results as JSON
  kh doctor --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDoctor(cmd, f)
		},
	}

	// NOTE: --json is intentionally NOT defined here. It is a persistent flag
	// on the root command and is inherited by all subcommands automatically.
	// Adding it here would cause a cobra flag redefinition panic.

	return cmd
}

func runDoctor(cmd *cobra.Command, f *cmdutil.Factory) error {
	jsonMode, _ := cmd.Flags().GetBool("json")

	// A host or hosts.yml entry the client refuses would fail every check the
	// same way, so it is reported once, with the error the API client gives.
	t := resolveTarget(cmd, f)
	if t.err != nil {
		if errors.Is(t.err, keeperhub.ErrInvalidHost) {
			return t.err
		}
	} else if _, err := config.HostHeaders(t.host); err != nil {
		return err
	}

	checks := []namedCheck{
		{name: "Auth", fn: checkAuth},
		{name: "API", fn: checkAPI},
		{name: "Wallet", fn: checkWallet},
		{name: "Agentic Wallet", fn: checkAgenticWallet},
		{name: "Spend Cap", fn: checkSpendCap},
		{name: "Chains", fn: checkChains},
		{name: "CLI Version", fn: checkCLIVersion},
	}

	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	results := make([]CheckResult, len(checks))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i, c := range checks {
		wg.Add(1)
		go func(idx int, nc namedCheck) {
			defer wg.Done()
			checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
			defer checkCancel()

			result := nc.fn(checkCtx, f, t)
			result.Name = nc.name

			mu.Lock()
			results[idx] = result
			if !jsonMode {
				fmt.Fprintf(f.IOStreams.Out, "[%s] %s: %s\n", result.Status, result.Name, result.Message)
			}
			mu.Unlock()
		}(i, c)
	}

	wg.Wait()

	if jsonMode {
		data, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(f.IOStreams.Out, string(data))
	}

	for _, r := range results {
		if r.Status == "fail" {
			return cmdutil.SilentError{Err: errors.New("one or more health checks failed")}
		}
	}

	return nil
}

// getHTTPClient returns a plain *http.Client for diagnostic health checks.
// Doctor needs strict context cancellation semantics; we use a plain client
// with no retry so timeouts are respected immediately.
func getHTTPClient(_ *cmdutil.Factory) (*http.Client, error) {
	return &http.Client{CheckRedirect: keeperhub.RedirectPolicy(version.CLIHeader)}, nil
}

// resolveTarget resolves the host through the same chain as every other
// command, including the root --host flag, and its base URL.
func resolveTarget(cmd *cobra.Command, f *cmdutil.Factory) target {
	cfg, err := f.Config()
	if err != nil {
		return target{err: err}
	}
	host := cmdutil.ResolveHost(cmd, cfg)
	baseURL, err := config.BaseURL(host)
	if err != nil {
		return target{err: err}
	}
	return target{host: host, baseURL: baseURL}
}

// doGet performs a GET request against url with the given context, returning
// the response. The caller is responsible for closing resp.Body.
//
// host is used to look up per-host headers (hosts.yml + Cloudflare Access env)
// so doctor can reach environments behind CF Access.
func doGet(ctx context.Context, client *http.Client, host, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if err := config.ApplyHostHeaders(req, host); err != nil {
		return nil, err
	}
	// Every doctor check runs through here, and none of them used to send a
	// credential. The auth check only appeared to pass because it probed an
	// endpoint that answers 200 to anonymous callers; the wallet and spend-cap
	// checks reported "requires authentication" even for a valid key, because
	// they genuinely were anonymous.
	if resolved, resolveErr := internalauth.ResolveToken(host); resolveErr == nil && resolved.Token != "" {
		req.Header.Set("Authorization", "Bearer "+resolved.Token)
	}
	return client.Do(req)
}

// isContextTimeout reports whether err resulted from a context timeout.
func isContextTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	return strings.Contains(err.Error(), "context deadline exceeded")
}

// checkAuth checks whether a valid auth token is available for the configured host.
func checkAuth(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not read config"}
	}

	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not create HTTP client"}
	}

	// This previously probed /api/auth/get-session, which answers 200 with a
	// null session for unauthenticated callers instead of 401. Switching on the
	// status code therefore reported every caller as authenticated, including
	// callers with no credential stored at all.
	url := baseURL + internalauth.CredentialProbePath
	resp, err := doGet(ctx, client, host, url)
	if err != nil {
		if isContextTimeout(err) {
			return CheckResult{Status: "warn", Message: "auth check timed out"}
		}
		return CheckResult{Status: "warn", Message: "not authenticated. Run: kh auth login"}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return CheckResult{Status: "warn", Message: "not authenticated. Run: kh auth login"}
	case http.StatusOK:
		return CheckResult{Status: "pass", Message: "authenticated"}
	default:
		return CheckResult{Status: "warn", Message: "could not verify auth status"}
	}
}

// checkAPI checks whether the KeeperHub API host is reachable, measuring latency.
func checkAPI(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "fail", Message: "could not read config"}
	}

	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "fail", Message: "could not create HTTP client"}
	}

	url := baseURL + "/api/health"
	start := time.Now()
	resp, err := doGet(ctx, client, host, url)
	latency := time.Since(start)

	if err != nil {
		if isContextTimeout(err) {
			return CheckResult{Status: "fail", Message: "unreachable (timeout after 5s)"}
		}
		return CheckResult{Status: "fail", Message: fmt.Sprintf("unreachable (%s)", stripURL(err.Error(), baseURL))}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 500 {
		return CheckResult{Status: "fail", Message: fmt.Sprintf("server error (HTTP %d)", resp.StatusCode)}
	}

	return CheckResult{Status: "pass", Message: fmt.Sprintf("reachable (%dms)", latency.Milliseconds())}
}

// checkWallet reports whether the organization has a wallet configured.
//
// It reads GET /api/user, which answers with walletAddress set or null and
// authenticates with either a session or an API key. The balances endpoint
// also carries the address, but only alongside a balance sweep of every
// enabled chain, which is far more work than this question needs and answers
// 404 rather than a null when no wallet exists.
func checkWallet(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check wallet"}
	}

	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check wallet"}
	}

	url := baseURL + "/api/user"
	resp, err := doGet(ctx, client, host, url)
	if err != nil {
		if isContextTimeout(err) {
			return CheckResult{Status: "warn", Message: "wallet check timed out"}
		}
		return CheckResult{Status: "warn", Message: "could not check wallet"}
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return CheckResult{Status: "warn", Message: "requires authentication"}
	case http.StatusOK:
		// Field name must stay in step with the API: an unknown key decodes to
		// the zero value, which reads here as "no wallet".
		var payload struct {
			Address string `json:"walletAddress"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return CheckResult{Status: "warn", Message: "could not parse wallet response"}
		}
		if payload.Address == "" {
			// Direct Execution answers 422 WALLET_NOT_CONFIGURED without one,
			// so say where it comes from rather than only that it is absent.
			return CheckResult{
				Status: "warn",
				// Provisioning is session-only, so there is no endpoint worth
				// naming here: an agent cannot call it.
				Message: "no wallet configured (create one in Settings)",
			}
		}
		short := abbreviateAddr(payload.Address)
		return CheckResult{Status: "pass", Message: fmt.Sprintf("connected (%s)", short)}
	default:
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "warn", Message: "could not check wallet"}
	}
}

// checkSpendCap checks whether a spending cap is configured.
func checkSpendCap(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check spend cap"}
	}

	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check spend cap"}
	}

	url := baseURL + "/api/billing/subscription"
	resp, err := doGet(ctx, client, host, url)
	if err != nil {
		if isContextTimeout(err) {
			return CheckResult{Status: "warn", Message: "spend cap check timed out"}
		}
		return CheckResult{Status: "warn", Message: "could not check spend cap"}
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound:
		return CheckResult{Status: "pass", Message: "billing not enabled (no cap needed)"}
	case http.StatusUnauthorized, http.StatusForbidden:
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "warn", Message: "requires authentication"}
	case http.StatusOK:
		var payload struct {
			Limits struct {
				SpendCap *float64 `json:"spendCap"`
			} `json:"limits"`
			SpendCap *float64 `json:"spendCap"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return CheckResult{Status: "warn", Message: "could not parse billing response"}
		}
		cap := payload.SpendCap
		if cap == nil {
			cap = payload.Limits.SpendCap
		}
		if cap == nil || *cap == 0 {
			return CheckResult{Status: "warn", Message: "no spending cap set"}
		}
		return CheckResult{Status: "pass", Message: fmt.Sprintf("set ($%.0f)", *cap)}
	default:
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "warn", Message: "could not check spend cap"}
	}
}

// checkChains checks whether the chain service is reachable.
func checkChains(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "fail", Message: "could not check chain service"}
	}

	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "fail", Message: "could not check chain service"}
	}

	url := baseURL + "/api/chains"
	resp, err := doGet(ctx, client, host, url)
	if err != nil {
		if isContextTimeout(err) {
			return CheckResult{Status: "fail", Message: "could not reach chain service (timeout after 5s)"}
		}
		return CheckResult{Status: "fail", Message: fmt.Sprintf("could not reach chain service (%s)", stripURL(err.Error(), baseURL))}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "fail", Message: fmt.Sprintf("could not reach chain service (HTTP %d)", resp.StatusCode)}
	}

	var chains []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&chains); err != nil {
		return CheckResult{Status: "pass", Message: "reachable"}
	}

	return CheckResult{Status: "pass", Message: fmt.Sprintf("%d chains available", len(chains))}
}

// checkCLIVersion reports the current CLI version, and warns if it is older
// than the floor the server advertises via the KH-Minimum-CLI-Version
// response header (see version.MinimumHeader).
func checkCLIVersion(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	v := f.AppVersion
	if v == "" || v == "dev" || strings.HasPrefix(v, "v0.0.0") {
		return CheckResult{Status: "warn", Message: "development build"}
	}
	current := strings.TrimPrefix(v, "v")
	localVersion := "v" + current

	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "pass", Message: localVersion}
	}
	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "pass", Message: localVersion}
	}

	url := baseURL + "/api/health"
	resp, err := doGet(ctx, client, host, url)
	if err != nil {
		// No server to compare against -- report the local version rather
		// than failing a check whose job is reachability elsewhere (checkAPI).
		return CheckResult{Status: "pass", Message: localVersion}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	minimum := resp.Header.Get(version.MinimumHeader)
	if minimum == "" {
		return CheckResult{Status: "pass", Message: localVersion}
	}
	if version.SemverLessThan(current, minimum) {
		return CheckResult{
			Status:  "warn",
			Message: fmt.Sprintf("%s is outdated; minimum required is %s. Run: kh update", localVersion, minimum),
		}
	}
	return CheckResult{Status: "pass", Message: localVersion}
}

// abbreviateAddr shortens a long address like 0xABCD...1234.
func abbreviateAddr(addr string) string {
	if len(addr) <= 10 {
		return addr
	}
	return addr[:6] + "..." + addr[len(addr)-4:]
}

// stripURL removes the raw URL from an error message to avoid leaking test server addresses.
func stripURL(msg, baseURL string) string {
	return strings.ReplaceAll(msg, baseURL, "<host>")
}

// TestableCmd wraps the doctor command with a parent that carries root persistent
// flags (--json, --jq, --yes, --no-color, --host) so tests can exercise --json
// without spinning up a full root command.
type TestableCmd struct {
	f   *cmdutil.Factory
	ios *iostreams.IOStreams
}

// NewTestableCmd creates a TestableCmd for use in tests.
func NewTestableCmd(f *cmdutil.Factory) *TestableCmd {
	return &TestableCmd{f: f, ios: f.IOStreams}
}

// Execute runs the doctor command with the given args via a minimal parent
// that exposes root persistent flags.
func (tc *TestableCmd) Execute(args []string) error {
	parent := &cobra.Command{Use: "kh", SilenceErrors: true, SilenceUsage: true}
	parent.PersistentFlags().Bool("json", false, "Output as JSON")
	parent.PersistentFlags().String("jq", "", "Filter JSON output with a jq expression")
	parent.PersistentFlags().BoolP("yes", "y", false, "Skip confirmation prompts")
	parent.PersistentFlags().Bool("no-color", false, "Disable color output")
	parent.PersistentFlags().StringP("host", "H", "", "KeeperHub host")

	doctorCmd := NewDoctorCmd(tc.f)
	parent.AddCommand(doctorCmd)
	parent.SetArgs(append([]string{"doctor"}, args...))
	parent.SetOut(tc.ios.Out)
	parent.SetErr(tc.ios.ErrOut)
	return parent.Execute()
}

// agenticCreditPath is the only readable agentic-wallet endpoint. It answers
// the two things an agent needs: whether the platform still accepts this
// wallet, and how much credit is left.
const agenticCreditPath = "/api/agentic-wallet/credit"

// checkAgenticWallet reports the agentic wallet, which is a separate object
// from the organization wallet and invisible to every other check.
//
// It authenticates as the wallet with the HMAC secret in
// ~/.keeperhub/wallet.json rather than the user's bearer token. The signature
// proves possession of that specific wallet, so this can only ever report the
// wallet held locally. The secret is never printed, logged, or sent.
func checkAgenticWallet(ctx context.Context, f *cmdutil.Factory, t target) CheckResult {
	cfg, err := agentic.Load()
	switch {
	case errors.Is(err, agentic.ErrNotConfigured):
		// Most installs never provision one. Reporting warn here would put a
		// permanent warning on nearly every run and devalue the level for the
		// checks that mean something, so this follows checkSpendCap's handling
		// of billing-not-enabled.
		return CheckResult{Status: "pass", Message: "not configured (kh wallet add)"}
	case errors.Is(err, agentic.ErrIncompleteConfig):
		return CheckResult{Status: "warn", Message: "~/.keeperhub/wallet.json is present but incomplete"}
	case err != nil:
		return CheckResult{Status: "warn", Message: "could not read local wallet config"}
	}

	host, baseURL, err := t.host, t.baseURL, t.err
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check agentic wallet"}
	}
	client, err := getHTTPClient(f)
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check agentic wallet"}
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, baseURL+agenticCreditPath, nil,
	)
	if err != nil {
		return CheckResult{Status: "warn", Message: "could not check agentic wallet"}
	}
	if err := config.ApplyHostHeaders(req, host); err != nil {
		return CheckResult{Status: "warn", Message: "could not check agentic wallet"}
	}
	// A GET signs over an empty body. The platform rejects a timestamp more
	// than five minutes from its own clock.
	agentic.SignRequest(req, cfg, "", time.Now())

	resp, err := client.Do(req)
	if err != nil {
		if isContextTimeout(err) {
			return CheckResult{Status: "warn", Message: "agentic wallet check timed out"}
		}
		return CheckResult{Status: "warn", Message: "could not check agentic wallet"}
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return agenticCreditResult(resp, cfg)
	case http.StatusUnauthorized:
		// The signature did not verify against any active secret.
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "warn", Message: "rejected by the platform (secret may have been rotated)"}
	case http.StatusNotFound:
		// The platform has no secrets for this sub-org at all: the wallet was
		// deleted, rotated past its grace window, or belongs to another host.
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "warn", Message: "unknown to this host (check --host, or run kh wallet add)"}
	default:
		_, _ = io.Copy(io.Discard, resp.Body)
		return CheckResult{Status: "warn", Message: fmt.Sprintf("could not check agentic wallet (HTTP %d)", resp.StatusCode)}
	}
}

// agenticCreditResult renders a 200 from the credit endpoint.
//
// `amount` is a decimal string, not a number: the platform builds it with
// toFixed(2). Decoding it as a float silently fails on every real response.
func agenticCreditResult(resp *http.Response, cfg agentic.Config) CheckResult {
	var payload struct {
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return CheckResult{Status: "warn", Message: "could not parse credit response"}
	}
	// A 200 carrying neither field is not this endpoint: a proxy default
	// handler or an SSO interstitial would otherwise render as a healthy
	// wallet with zero credit, which reads as "out of funds" rather than
	// "that was not the credit endpoint".
	if payload.Amount == "" || payload.Currency == "" {
		return CheckResult{Status: "warn", Message: "unexpected credit response shape"}
	}

	where := abbreviateAddr(cfg.WalletAddress)
	if where == "" {
		where = cfg.SubOrgID
	}
	return CheckResult{
		Status:  "pass",
		Message: fmt.Sprintf("%s, %s %s credit", where, payload.Amount, payload.Currency),
	}
}
