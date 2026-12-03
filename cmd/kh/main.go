package main

import (
	"fmt"
	"os"

	"github.com/keeperhub/cli/cmd"
	"github.com/keeperhub/cli/internal/auth"
	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/version"
	"github.com/keeperhub/cli/pkg/cmdutil"
	"github.com/keeperhub/cli/pkg/iostreams"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/spf13/cobra"
)

func main() {
	ios := iostreams.System()

	// rootCmd is created first so the HTTPClient closure can read --host after flag parsing.
	var rootCmd *cobra.Command

	// resolveActiveHost returns the host through the same chain commands use
	// for their URLs, so the client and the requests cannot disagree.
	resolveActiveHost := func() string {
		// A config.yml that cannot be read leaves only its default_host out.
		cfg, _ := config.ReadConfig()
		return cmdutil.ResolveHost(rootCmd, cfg)
	}

	// resolveOrgFlag returns the --org flag value if set, or empty string.
	resolveOrgFlag := func() string {
		if rootCmd != nil {
			if f := rootCmd.PersistentFlags().Lookup("org"); f != nil {
				return f.Value.String()
			}
		}
		return ""
	}

	f := &cmdutil.Factory{
		AppVersion: version.Version,
		IOStreams:  ios,
		OrgID:      resolveOrgFlag,
		Config: func() (config.Config, error) {
			return config.ReadConfig()
		},
		BaseURL: func() (string, error) {
			return config.BaseURL(resolveActiveHost())
		},
		HTTPClient: func() (*cmdutil.APIClient, error) {
			activeHost := resolveActiveHost()

			// Resolve token using the auth chain: KH_API_KEY > keyring > hosts.yml.
			// If resolution fails (e.g. keyring unavailable on fresh install),
			// proceed with an empty token; the HTTP client already skips the
			// Authorization header when token is empty.
			resolved, err := auth.ResolveToken(activeHost)
			if err != nil {
				resolved = auth.ResolvedToken{Token: "", Host: activeHost}
			}

			// An unreadable hosts.yml yields no headers, so public endpoints
			// (chains, protocols, templates) work on a fresh install without login.
			hostHeaders, err := config.HostHeaders(activeHost)
			if err != nil {
				return nil, err
			}

			return cmdutil.NewAPIClient(keeperhub.ClientOptions{
				Host:        activeHost,
				Token:       resolved.Token,
				Headers:     keeperhub.MergeCloudflareAccessEnv(os.Getenv, hostHeaders),
				OrgOverride: resolveOrgFlag(),
			}, version.Version, ios.ErrOut)
		},
	}

	rootCmd = cmd.NewRootCmd(f)

	if err := rootCmd.Execute(); err != nil {
		exitCode := cmdutil.ExitCodeForError(err)
		if exitCode != 0 {
			fmt.Fprintf(ios.ErrOut, "X %s\n", err.Error())
		}
		os.Exit(exitCode)
	}
}
