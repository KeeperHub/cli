package serve

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/keeperhub/cli/pkg/cmdutil"
	keeperhub "github.com/keeperhub/keeperhub-go"
)

// SchemasResponse is the correct shape of the /api/mcp/schemas response.
// The Actions field is a map keyed by actionType (e.g. "web3/check-balance").
// NOTE: This is intentionally separate from cmd/plugin/list.go which uses a
// different (incorrect) response shape for the protocol discovery commands.
type SchemasResponse struct {
	Actions map[string]ActionSchema `json:"actions"`
}

// ActionSchema describes a single action available from the MCP schemas endpoint.
type ActionSchema struct {
	ActionType          string            `json:"actionType"`
	Label               string            `json:"label"`
	Description         string            `json:"description"`
	Category            string            `json:"category"`
	Integration         string            `json:"integration"`
	RequiresCredentials bool              `json:"requiresCredentials"`
	RequiredFields      map[string]string `json:"requiredFields"`
	OptionalFields      map[string]string `json:"optionalFields"`
	OutputFields        map[string]string `json:"outputFields"`
}

// fetchMCPSchemas fetches and decodes the /api/mcp/schemas response.
func fetchMCPSchemas(ctx context.Context, f *cmdutil.Factory) (*SchemasResponse, error) {
	client, err := f.HTTPClient()
	if err != nil {
		return nil, fmt.Errorf("creating HTTP client: %w", err)
	}

	baseURL, err := f.BaseURL()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/mcp/schemas", nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, keeperhub.NewAPIError(resp)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	var schemas SchemasResponse
	if err := json.Unmarshal(body, &schemas); err != nil {
		return nil, fmt.Errorf("decoding schemas response: %w", err)
	}

	return &schemas, nil
}
