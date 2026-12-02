package run

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/output"
	"github.com/keeperhub/cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// RunStatusResponse is the response from GET /api/workflows/executions/{id}/status.
type RunStatusResponse struct {
	Status            string                 `json:"status"`
	NodeStatuses      []NodeStatus           `json:"nodeStatuses"`
	Progress          RunProgress            `json:"progress"`
	ErrorContext      any                    `json:"errorContext"`
	TransactionHashes []TransactionHashEntry `json:"transactionHashes"`
}

// NodeStatus holds per-node execution status.
type NodeStatus struct {
	NodeID string `json:"nodeId"`
	Status string `json:"status"`
}

// RunProgress holds step-level progress counters.
type RunProgress struct {
	TotalSteps      int     `json:"totalSteps"`
	CompletedSteps  int     `json:"completedSteps"`
	RunningSteps    int     `json:"runningSteps"`
	CurrentNodeID   *string `json:"currentNodeId"`
	CurrentNodeName *string `json:"currentNodeName"`
	Percentage      int     `json:"percentage"`
}

// TransactionHashEntry is an on-chain transaction broadcast by a workflow step.
// IterationIndex is set only for hashes produced inside a For-Each iteration.
type TransactionHashEntry struct {
	Hash           string  `json:"hash"`
	NodeID         string  `json:"nodeId"`
	NodeName       string  `json:"nodeName"`
	ChainID        *int    `json:"chainId,omitempty"`
	Network        *string `json:"network,omitempty"`
	IterationIndex *int    `json:"iterationIndex,omitempty"`
}

var terminalStatuses = map[string]bool{
	"success":   true,
	"error":     true,
	"cancelled": true,
}

func NewStatusCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "status <run-id>",
		Short:   "Show the status of a run",
		Aliases: []string{"st"},
		Args:    cobra.ExactArgs(1),
		Long: `Show the current status of a workflow run. Use --watch to poll
until the run reaches a terminal state (success, error, or cancelled).
Watch mode has no timeout and runs until Ctrl+C.

See also: kh r l, kh r cancel, kh wf run`,
		Example: `  # Show run status
  kh r st abc123

  # Watch until run completes
  kh r st abc123 --watch`,
		RunE: func(cmd *cobra.Command, args []string) error {
			runID := args[0]

			httpClient, err := f.HTTPClient()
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

			watch, _ := cmd.Flags().GetBool("watch")
			p := output.NewPrinter(f.IOStreams, cmd)

			fetchStatus := func() (*RunStatusResponse, error) {
				url := apiBase + "/api/workflows/executions/" + runID + "/status"
				req, reqErr := http.NewRequestWithContext(cmd.Context(), http.MethodGet, url, nil)
				if reqErr != nil {
					return nil, fmt.Errorf("creating request: %w", reqErr)
				}
				resp, doErr := httpClient.Do(req)
				if doErr != nil {
					return nil, fmt.Errorf("fetching run status: %w", doErr)
				}
				defer resp.Body.Close()

				if resp.StatusCode == http.StatusUnauthorized {
					return nil, fmt.Errorf("run monitoring requires interactive login. Use 'kh auth login' first")
				}
				if resp.StatusCode != http.StatusOK {
					return nil, fmt.Errorf("unexpected status %d from server", resp.StatusCode)
				}

				body, readErr := io.ReadAll(resp.Body)
				if readErr != nil {
					return nil, fmt.Errorf("reading response: %w", readErr)
				}
				var status RunStatusResponse
				if parseErr := json.Unmarshal(body, &status); parseErr != nil {
					return nil, fmt.Errorf("parsing response: %w", parseErr)
				}
				return &status, nil
			}

			printSummary := func(status *RunStatusResponse) error {
				if p.IsJSON() {
					return p.PrintJSON(status)
				}
				currentStep := "-"
				if status.Progress.CurrentNodeName != nil {
					currentStep = *status.Progress.CurrentNodeName
				}
				p.PrintKeyValue([][2]string{
					{"Status", status.Status},
					{"Steps", fmt.Sprintf("%d/%d", status.Progress.CompletedSteps, status.Progress.TotalSteps)},
					{"Current step", currentStep},
					{"Percentage", fmt.Sprintf("%d%%", status.Progress.Percentage)},
				})
				return nil
			}

			printTransactions := func(status *RunStatusResponse) {
				if p.IsJSON() || len(status.TransactionHashes) == 0 {
					return
				}
				fmt.Fprintln(f.IOStreams.Out, "")
				fmt.Fprintf(f.IOStreams.Out, "Transactions (%d):\n", len(status.TransactionHashes))
				for _, tx := range status.TransactionHashes {
					label := tx.NodeName
					if tx.IterationIndex != nil {
						label = fmt.Sprintf("%s[#%d]", tx.NodeName, *tx.IterationIndex)
					}
					var chain string
					switch {
					case tx.Network != nil && *tx.Network != "":
						chain = *tx.Network
					case tx.ChainID != nil:
						chain = strconv.Itoa(*tx.ChainID)
					}
					if chain != "" {
						fmt.Fprintf(f.IOStreams.Out, "  %s  %s  %s\n", tx.Hash, label, chain)
					} else {
						fmt.Fprintf(f.IOStreams.Out, "  %s  %s\n", tx.Hash, label)
					}
				}
			}

			if !watch {
				status, fetchErr := fetchStatus()
				if fetchErr != nil {
					return fetchErr
				}
				if printErr := printSummary(status); printErr != nil {
					return printErr
				}
				printTransactions(status)
				return nil
			}

			// Watch mode: poll until terminal status.
			// No timeout -- watch is purely observational; user presses Ctrl+C to exit.
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()

			isTTY := f.IOStreams.IsTerminal()

			for {
				status, fetchErr := fetchStatus()
				if fetchErr != nil {
					return fetchErr
				}

				isTerminal := terminalStatuses[status.Status]

				if !p.IsJSON() {
					nodeName := status.Status
					if status.Progress.CurrentNodeName != nil {
						nodeName = *status.Progress.CurrentNodeName
					}
					line := fmt.Sprintf("%s  %d/%d steps (%d%%)  %s",
						runID,
						status.Progress.CompletedSteps,
						status.Progress.TotalSteps,
						status.Progress.Percentage,
						nodeName,
					)
					if isTTY {
						fmt.Fprintf(f.IOStreams.Out, "\r%s", line)
					} else {
						fmt.Fprintln(f.IOStreams.Out, line)
					}
				}

				if isTerminal {
					if isTTY && !p.IsJSON() {
						fmt.Fprintln(f.IOStreams.Out, "")
					}
					if printErr := printSummary(status); printErr != nil {
						return printErr
					}
					printTransactions(status)
					if status.Status == "error" {
						if status.ErrorContext != nil {
							fmt.Fprintf(f.IOStreams.ErrOut, "Error: %v\n", status.ErrorContext)
						}
						return fmt.Errorf("run %s failed", runID)
					}
					return nil
				}

				<-ticker.C
			}
		},
	}

	cmd.Flags().Bool("watch", false, "Live-update until complete")

	return cmd
}
