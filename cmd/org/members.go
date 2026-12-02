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

// Member is the Better Auth member shape returned by list-members.
type Member struct {
	ID        string                 `json:"id"`
	Email     string                 `json:"email"`
	Role      string                 `json:"role"`
	CreatedAt string                 `json:"createdAt"`
	User      map[string]interface{} `json:"user"`
}

// memberName extracts a display name from the member, falling back to email.
func memberName(m Member) string {
	if m.User != nil {
		if name, ok := m.User["name"].(string); ok && name != "" {
			return name
		}
	}
	return ""
}

// listMembersResponse wraps the Better Auth list-members response.
type listMembersResponse struct {
	Members []Member `json:"members"`
}

func NewMembersCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "members",
		Short:   "List organization members",
		Aliases: []string{"m"},
		Args:    cobra.NoArgs,
		Long: `List organization members.

Requires a browser session. This calls a Better Auth endpoint that resolves a
session cookie and does not inspect the Authorization header, so it returns 401
under an API key regardless of the key's scope - even while the rest of the CLI
works normally with that same key. A 401 here is not a sign that your key is
broken. See 'kh auth-scope'.`,
		Example: `  # List members in the current organization
  kh o m

  # List as JSON
  kh o m --json`,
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
			url := apiBase + "/api/auth/organization/list-members"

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

			var wrapper listMembersResponse
			if err := json.NewDecoder(resp.Body).Decode(&wrapper); err != nil {
				return fmt.Errorf("unexpected response from organization endpoint: %w", err)
			}

			members := wrapper.Members

			p := output.NewPrinter(f.IOStreams, cmd)
			if len(members) == 0 && !p.IsJSON() {
				fmt.Fprintln(f.IOStreams.Out, "No members found.")
				return nil
			}

			return p.PrintData(members, func(tw table.Writer) {
				tw.AppendHeader(table.Row{"NAME", "EMAIL", "ROLE"})
				for _, m := range members {
					name := memberName(m)
					tw.AppendRow(table.Row{name, m.Email, m.Role})
				}
				tw.Render()
			})
		},
	}

	return cmd
}
