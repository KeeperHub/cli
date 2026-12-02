package execute

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/execrecovery"
	"github.com/keeperhub/cli/internal/output"
	"github.com/keeperhub/cli/pkg/cmdutil"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/spf13/cobra"
)

type contractCallRequest struct {
	ContractAddress string `json:"contractAddress"`
	Network         string `json:"network"`
	FunctionName    string `json:"functionName"`
	FunctionArgs    string `json:"functionArgs,omitempty"`
	ABI             string `json:"abi,omitempty"`
}

type contractCallReadResponse struct {
	Result any `json:"result"`
}

type contractCallWriteResponse struct {
	ExecutionID     string  `json:"executionId"`
	Status          string  `json:"status"`
	TransactionHash *string `json:"transactionHash,omitempty"`
}

func NewContractCallCmd(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "contract-call",
		Short:   "Call a smart contract method",
		Aliases: []string{"cc"},
		Example: `  # Call a read-only method (returns result immediately)
  kh ex cc --chain 1 --contract 0x... --method balanceOf --args '["0x..."]'

  # Call a write method and wait for the transaction
  kh ex cc --chain 1 --contract 0x... --method transfer --args '["0x...","1000"]' --wait`,
		RunE: func(cmd *cobra.Command, args []string) error {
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

			chain, _ := cmd.Flags().GetString("chain")
			contract, _ := cmd.Flags().GetString("contract")
			method, _ := cmd.Flags().GetString("method")
			argsStr, _ := cmd.Flags().GetString("args")
			abiFile, _ := cmd.Flags().GetString("abi-file")
			wait, _ := cmd.Flags().GetBool("wait")
			timeout, _ := cmd.Flags().GetDuration("timeout")
			idemKeyFlag, _ := cmd.Flags().GetString("idempotency-key")

			reqBody := contractCallRequest{
				ContractAddress: contract,
				Network:         chain,
				FunctionName:    method,
			}

			if argsStr != "" {
				reqBody.FunctionArgs = argsStr
			}

			if abiFile != "" {
				abiBytes, readErr := os.ReadFile(abiFile)
				if readErr != nil {
					return fmt.Errorf("reading abi file: %w", readErr)
				}
				if !json.Valid(abiBytes) {
					return cmdutil.FlagError{Err: fmt.Errorf("--abi-file does not contain valid JSON")}
				}
				reqBody.ABI = string(abiBytes)
			}

			bodyBytes, err := json.Marshal(reqBody)
			if err != nil {
				return fmt.Errorf("marshalling request: %w", err)
			}

			idemKey, err := execrecovery.ResolveIdempotencyKey(idemKeyFlag)
			if err != nil {
				return err
			}

			deadline := time.Now().Add(timeout)
			resp, err := postIdempotentJSON(cmd.Context(), client, apiBase+"/api/execute/contract-call", bodyBytes, idemKey, deadline)
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			p := output.NewPrinter(f.IOStreams, cmd)

			switch resp.StatusCode {
			case http.StatusOK:
				var readResp contractCallReadResponse
				if err := json.NewDecoder(resp.Body).Decode(&readResp); err != nil {
					return fmt.Errorf("decoding response: %w", err)
				}
				return printContractCallReadResult(p, &readResp)

			case http.StatusAccepted:
				var writeResp contractCallWriteResponse
				if err := json.NewDecoder(resp.Body).Decode(&writeResp); err != nil {
					return fmt.Errorf("decoding response: %w", err)
				}

				if !wait {
					return p.PrintData(writeResp, func(tw table.Writer) {
						tw.AppendRow(table.Row{"Execution", writeResp.ExecutionID})
						tw.AppendRow(table.Row{"Status", writeResp.Status})
						tw.Render()
					})
				}

				if execTerminalStatuses[writeResp.Status] && !completedWithoutTransaction(writeResp.Status, writeResp.TransactionHash) {
					if err := terminalExecError(writeResp.ExecutionID, writeResp.Status, nil); err != nil {
						return err
					}
					if err := printContractCallWriteResult(p, &writeResp); err != nil {
						return err
					}
					if writeResp.Status == execStatusUnconfirmed {
						printUnconfirmedNotice(f, writeResp.ExecutionID, writeResp.TransactionHash)
					}
					return nil
				}

				return pollExecStatus(cmd.Context(), f, client, host, writeResp.ExecutionID, timeout, p)

			default:
				return keeperhub.NewAPIError(resp)
			}
		},
	}

	cmd.Flags().String("chain", "", "Chain ID (required)")
	cmd.Flags().String("contract", "", "Contract address (required)")
	cmd.Flags().String("method", "", "Method name (required)")
	cmd.Flags().String("args", "", `Method arguments as JSON array: '["arg1","arg2"]'`)
	cmd.Flags().String("abi-file", "", "Path to local ABI JSON file")
	cmd.Flags().Bool("wait", false, "Wait for completion")
	cmd.Flags().Duration("timeout", 5*time.Minute, "Timeout when using --wait")
	cmd.Flags().String("idempotency-key", "", "Stable Idempotency-Key for write intents (auto-generated if empty)")

	_ = cmd.MarkFlagRequired("chain")
	_ = cmd.MarkFlagRequired("contract")
	_ = cmd.MarkFlagRequired("method")

	return cmd
}

func printContractCallReadResult(p *output.Printer, r *contractCallReadResponse) error {
	return p.PrintData(r, func(tw table.Writer) {
		tw.AppendRow(table.Row{"Result", fmt.Sprintf("%v", r.Result)})
		tw.Render()
	})
}

func printContractCallWriteResult(p *output.Printer, r *contractCallWriteResponse) error {
	return p.PrintData(r, func(tw table.Writer) {
		tw.AppendRow(table.Row{"Execution", r.ExecutionID})
		tw.AppendRow(table.Row{"Status", r.Status})
		if r.TransactionHash != nil && *r.TransactionHash != "" {
			tw.AppendRow(table.Row{"TX Hash", *r.TransactionHash})
		}
		tw.Render()
	})
}
