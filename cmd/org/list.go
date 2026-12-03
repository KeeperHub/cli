package org

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/output"
	"github.com/keeperhub/cli/pkg/cmdutil"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/spf13/cobra"
)

// Organization is the API response shape for a single organization.
type Organization struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Slug      string                 `json:"slug"`
	Role      string                 `json:"role"`
	CreatedAt string                 `json:"createdAt"`
	Metadata  map[string]interface{} `json:"metadata"`
}

func NewListCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List organizations",
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		Long: `List organizations.

Requires a browser session. The underlying endpoint resolves a session cookie
and does not inspect the Authorization header, so this command returns 401
under an API key regardless of the key's scope - even while 'kh workflow list'
and the rest of the CLI work normally with that same key. A 401 here is not a
sign that your key is broken. See 'kh auth-scope'.`,
		Example: `  # List all organizations
  kh o ls

  # List as JSON
  kh o ls --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := f.HTTPClient()
			if err != nil {
				return fmt.Errorf("creating HTTP client: %w", err)
			}

			cfg, err := f.Config()
			if err != nil {
				return fmt.Errorf("reading config: %w", err)
			}

			apiBase, err := config.BaseURL(cmdutil.ResolveHost(cmd, cfg))
			if err != nil {
				return err
			}
			url := apiBase + "/api/organizations"

			req, err := http.NewRequestWithContext(cmd.Context(), http.MethodGet, url, nil)
			if err != nil {
				return fmt.Errorf("building request: %w", err)
			}

			resp, err := client.Do(req)
			if err != nil {
				return fmt.Errorf("executing request: %w", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				return keeperhub.NewAPIError(resp)
			}

			var orgs []Organization
			if err := json.NewDecoder(resp.Body).Decode(&orgs); err != nil {
				return fmt.Errorf("decoding response: %w", err)
			}

			p := output.NewPrinter(f.IOStreams, cmd)
			if len(orgs) == 0 && !p.IsJSON() {
				fmt.Fprintln(f.IOStreams.Out, "No organizations found.")
				return nil
			}

			return p.PrintData(orgs, func(tw table.Writer) {
				tw.AppendHeader(table.Row{"NAME", "SLUG", "ROLE", "CREATED"})
				for _, o := range orgs {
					tw.AppendRow(table.Row{o.Name, o.Slug, o.Role, o.CreatedAt})
				}
				tw.Render()
			})
		},
	}

	return cmd
}
