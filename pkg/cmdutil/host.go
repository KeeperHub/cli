package cmdutil

import (
	"os"

	"github.com/keeperhub/cli/internal/config"
	"github.com/spf13/cobra"
)

// ResolveHost returns the host for cmd, reading the root --host flag and
// KH_HOST and applying config.ResolveHost, the one chain both the API client
// and command URLs use.
func ResolveHost(cmd *cobra.Command, cfg config.Config) string {
	var flagHost string
	if cmd != nil {
		if root := cmd.Root(); root != nil {
			if fl := root.PersistentFlags().Lookup("host"); fl != nil {
				flagHost = fl.Value.String()
			}
		}
	}
	return config.ResolveHost(flagHost, os.Getenv("KH_HOST"), cfg)
}
