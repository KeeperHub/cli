package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/output"
	"github.com/keeperhub/cli/pkg/cmdutil"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/spf13/cobra"
)

type executeResponse struct {
	ExecutionID string `json:"executionId"`
	Status      string `json:"status"`
}

type statusResponse struct {
	Status   string `json:"status"`
	Progress struct {
		TotalSteps      int    `json:"totalSteps"`
		CompletedSteps  int    `json:"completedSteps"`
		CurrentNodeName string `json:"currentNodeName"`
		Percentage      int    `json:"percentage"`
	} `json:"progress"`
}

var terminalStatuses = map[string]bool{
	"success":   true,
	"error":     true,
	"cancelled": true,
}

func NewRunCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "run <workflow-id>",
		Short:   "Run a workflow",
		Aliases: []string{"r"},
		Args:    cobra.ExactArgs(1),
		Long: `Run triggers a workflow execution. By default the command returns the
execution ID immediately. Use --wait to block until the run completes
or times out (default timeout: 5 minutes).

See also: kh r st, kh r l`,
		Example: `  # Run a workflow
  kh wf run abc123

  # Run and wait for completion
  kh wf run abc123 --wait --timeout 2m`,
		RunE: func(cmd *cobra.Command, args []string) error {
			workflowID := args[0]

			wait, err := cmd.Flags().GetBool("wait")
			if err != nil {
				return err
			}
			timeout, err := cmd.Flags().GetDuration("timeout")
			if err != nil {
				return err
			}

			client, err := f.HTTPClient()
			if err != nil {
				return err
			}
			cfg, err := f.Config()
			if err != nil {
				return err
			}
			host := cmdutil.ResolveHost(cmd, cfg)

			apiBase, err := config.BaseURL(host)
			if err != nil {
				return err
			}
			execURL := apiBase + "/api/workflow/" + workflowID + "/execute"
			req, err := http.NewRequestWithContext(cmd.Context(), http.MethodPost, execURL, bytes.NewBufferString("{}"))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")

			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
				return keeperhub.NewAPIError(resp)
			}

			var execResp executeResponse
			if err := json.NewDecoder(resp.Body).Decode(&execResp); err != nil {
				return fmt.Errorf("decoding execute response: %w", err)
			}

			p := output.NewPrinter(f.IOStreams, cmd)

			if !wait {
				if p.IsJSON() {
					return p.PrintJSON(execResp)
				}
				fmt.Fprintf(f.IOStreams.Out, "Triggered run: %s\n", execResp.ExecutionID)
				return nil
			}

			return runWaitLoop(cmd.Context(), f, client, host, execResp.ExecutionID, timeout, p)
		},
	}

	cmd.Flags().Bool("wait", false, "Wait for completion")
	cmd.Flags().Duration("timeout", 5*time.Minute, "Timeout when using --wait")

	return cmd
}

func runWaitLoop(ctx context.Context, f *cmdutil.Factory, client *cmdutil.APIClient, host, executionID string, timeout time.Duration, p *output.Printer) error {
	deadline := time.Now().Add(timeout)
	pollInterval := 2 * time.Second

	isTTY := f.IOStreams.IsTerminal()

	var finalStatus statusResponse

	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout after %s: run %s timed out", timeout, executionID)
		}

		sr, err := fetchStatus(ctx, client, host, executionID)
		if err != nil {
			return err
		}

		if isTTY && !p.IsJSON() {
			fmt.Fprintf(f.IOStreams.Out, "\r%s  %d/%d steps (%d%%)",
				executionID,
				sr.Progress.CompletedSteps,
				sr.Progress.TotalSteps,
				sr.Progress.Percentage,
			)
		}

		if terminalStatuses[sr.Status] {
			finalStatus = *sr
			break
		}

		// Sleep with deadline awareness
		sleepUntil := time.Now().Add(pollInterval)
		if sleepUntil.After(deadline) {
			sleepUntil = deadline
		}
		time.Sleep(time.Until(sleepUntil))
	}

	if isTTY && !p.IsJSON() {
		fmt.Fprintln(f.IOStreams.Out)
	}

	if p.IsJSON() {
		return p.PrintJSON(finalStatus)
	}

	if finalStatus.Status == "error" {
		return fmt.Errorf("run %s finished with status: error", executionID)
	}

	p.PrintTable(func(tw table.Writer) {
		tw.AppendHeader(table.Row{"EXECUTION ID", "STATUS", "STEPS"})
		tw.AppendRow(table.Row{
			executionID,
			finalStatus.Status,
			fmt.Sprintf("%d/%d", finalStatus.Progress.CompletedSteps, finalStatus.Progress.TotalSteps),
		})
		tw.Render()
	})

	return nil
}

func fetchStatus(ctx context.Context, client *cmdutil.APIClient, host, executionID string) (*statusResponse, error) {
	apiBase, err := config.BaseURL(host)
	if err != nil {
		return nil, err
	}
	statusURL := apiBase + "/api/workflows/executions/" + executionID + "/status"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, statusURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, keeperhub.NewAPIError(resp)
	}

	var sr statusResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, fmt.Errorf("decoding status response: %w", err)
	}
	return &sr, nil
}
