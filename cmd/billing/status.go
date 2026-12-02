package billing

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/output"
	"github.com/keeperhub/cli/pkg/cmdutil"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/spf13/cobra"
)

// SubscriptionResponse is the API response shape for GET /api/billing/subscription.
type SubscriptionResponse struct {
	Subscription struct {
		Plan   string `json:"plan"`
		Status string `json:"status"`
	} `json:"subscription"`
	Usage struct {
		Executions int `json:"executionsUsed"`
		Limit      int `json:"executionLimit"`
	} `json:"usage"`
	OverageCharges []OverageCharge        `json:"overageCharges"`
	Limits         map[string]interface{} `json:"limits"`
}

// OverageCharge is one recent overage billing line-item returned in the
// overageCharges array of GET /api/billing/subscription.
type OverageCharge struct {
	PeriodStart       string  `json:"periodStart"`
	PeriodEnd         string  `json:"periodEnd"`
	OverageCount      int     `json:"overageCount"`
	TotalChargeCents  int     `json:"totalChargeCents"`
	Status            string  `json:"status"`
	CreatedAt         string  `json:"createdAt"`
	ProviderInvoiceID *string `json:"providerInvoiceId"`
}

// TotalOverageDollars sums the overage charges that will be added to the next
// invoice, in dollars: pending line-items not yet pushed to a provider invoice.
// Records already invoiced (providerInvoiceId set) or in any non-pending status
// are excluded, matching the billing UI, so the figure reflects what is
// currently owed rather than a rolling sum that re-bills settled charges.
func (s SubscriptionResponse) TotalOverageDollars() float64 {
	cents := 0
	for _, c := range s.OverageCharges {
		if c.ProviderInvoiceID == nil && c.Status == "pending" {
			cents += c.TotalChargeCents
		}
	}
	return float64(cents) / 100
}

func NewStatusCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "status",
		Short:   "Show billing status",
		Aliases: []string{"st"},
		Args:    cobra.NoArgs,
		Example: `  # Show billing plan and usage
  kh b st

  # Show as JSON
  kh b st --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := f.HTTPClient()
			if err != nil {
				return fmt.Errorf("creating HTTP client: %w", err)
			}

			cfg, err := f.Config()
			if err != nil {
				return fmt.Errorf("reading config: %w", err)
			}

			host := cmdutil.ResolveHost(cmd, cfg)
			apiBase, err := config.BaseURL(host)
			if err != nil {
				return err
			}
			url := apiBase + "/api/billing/subscription"

			req, err := http.NewRequestWithContext(cmd.Context(), http.MethodGet, url, nil)
			if err != nil {
				return fmt.Errorf("building request: %w", err)
			}

			resp, err := client.Do(req)
			if err != nil {
				return fmt.Errorf("executing request: %w", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode == http.StatusNotFound {
				fmt.Fprintln(f.IOStreams.Out, "Billing is not enabled for this instance.")
				return nil
			}
			if resp.StatusCode != http.StatusOK {
				return keeperhub.NewAPIError(resp)
			}

			var sub SubscriptionResponse
			if err := json.NewDecoder(resp.Body).Decode(&sub); err != nil {
				return fmt.Errorf("decoding response: %w", err)
			}

			p := output.NewPrinter(f.IOStreams, cmd)
			if p.IsJSON() {
				return p.PrintJSON(sub)
			}

			fmt.Fprintf(f.IOStreams.Out, "Plan:        %s\n", sub.Subscription.Plan)
			fmt.Fprintf(f.IOStreams.Out, "Status:      %s\n", sub.Subscription.Status)
			fmt.Fprintf(f.IOStreams.Out, "Executions:  %d / %d\n", sub.Usage.Executions, sub.Usage.Limit)
			fmt.Fprintf(f.IOStreams.Out, "Overage:     $%.2f\n", sub.TotalOverageDollars())
			return nil
		},
	}

	return cmd
}
