package project_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keeperhub/cli/cmd/project"
	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/pkg/cmdutil"
	"github.com/keeperhub/cli/pkg/iostreams"
	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newProjectFactory(server *httptest.Server, ios *iostreams.IOStreams) *cmdutil.Factory {
	client, clientErr := cmdutil.NewAPIClient(keeperhub.ClientOptions{Host: server.URL}, "1.0.0", nil)
	return &cmdutil.Factory{
		AppVersion: "1.0.0",
		IOStreams:  ios,
		HTTPClient: func() (*cmdutil.APIClient, error) { return client, clientErr },
		Config:     func() (config.Config, error) { return config.Config{DefaultHost: server.URL}, nil },
	}
}

func makeProjectsServer(t *testing.T, projects []map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/projects" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(projects)
	}))
}

func TestListCmd(t *testing.T) {
	projects := []map[string]interface{}{
		{
			"id":            "proj-001",
			"name":          "My Project",
			"description":   "A test project",
			"color":         "#6366f1",
			"workflowCount": 3,
			"createdAt":     "2026-01-01T00:00:00Z",
			"updatedAt":     "2026-02-01T00:00:00Z",
		},
	}
	server := makeProjectsServer(t, projects)
	defer server.Close()

	ios, outBuf, _, _ := iostreams.Test()
	f := newProjectFactory(server, ios)

	cmd := project.NewProjectCmd(f)
	cmd.SetArgs([]string{"ls"})
	err := cmd.Execute()
	require.NoError(t, err)

	out := outBuf.String()
	assert.Contains(t, out, "proj-001")
	assert.Contains(t, out, "My Project")
	assert.Contains(t, out, "A test project")
	assert.Contains(t, out, "3")
}

func TestListCmd_Empty(t *testing.T) {
	server := makeProjectsServer(t, []map[string]interface{}{})
	defer server.Close()

	ios, outBuf, _, _ := iostreams.Test()
	f := newProjectFactory(server, ios)

	cmd := project.NewProjectCmd(f)
	cmd.SetArgs([]string{"ls"})
	err := cmd.Execute()
	require.NoError(t, err)

	out := outBuf.String()
	assert.Contains(t, out, "No projects found")
	assert.Contains(t, out, "kh p create 'name'")
}

func TestListCmd_JSON(t *testing.T) {
	projects := []map[string]interface{}{
		{"id": "proj-001", "name": "Alpha", "description": "desc", "workflowCount": 1},
	}
	server := makeProjectsServer(t, projects)
	defer server.Close()

	ios, outBuf, _, _ := iostreams.Test()
	f := newProjectFactory(server, ios)

	cmd := project.NewProjectCmd(f)
	cmd.SetArgs([]string{"ls", "--json"})
	err := cmd.Execute()
	require.NoError(t, err)

	out := outBuf.String()
	assert.Contains(t, out, `"id"`)
	assert.Contains(t, out, "proj-001")
}

func TestListCmd_JQ(t *testing.T) {
	projects := []map[string]interface{}{
		{"id": "proj-001", "name": "Alpha", "description": "desc", "workflowCount": 1},
	}
	server := makeProjectsServer(t, projects)
	defer server.Close()

	ios, outBuf, _, _ := iostreams.Test()
	f := newProjectFactory(server, ios)

	cmd := project.NewProjectCmd(f)
	cmd.SetArgs([]string{"ls", "--jq", ".[0].name"})
	err := cmd.Execute()
	require.NoError(t, err)

	out := strings.TrimSpace(outBuf.String())
	assert.Equal(t, `"Alpha"`, out)
}

func TestListCmd_PersistentServerErrorShowsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Retry-After keeps the client from backing off between retries.
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"maintenance","request_id":"req_9"}`))
	}))
	defer server.Close()

	ios, _, _, _ := iostreams.Test()
	cmd := project.NewProjectCmd(newProjectFactory(server, ios))
	cmd.SetArgs([]string{"list"})
	err := cmd.Execute()

	require.Error(t, err)
	assert.Equal(t, "HTTP 503: maintenance (request_id: req_9)", err.Error())
}

func TestListCmd_CancelledContextSendsNothing(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ios, _, _, _ := iostreams.Test()
	cmd := project.NewProjectCmd(newProjectFactory(server, ios))
	cmd.SetContext(ctx)
	cmd.SetArgs([]string{"list"})
	err := cmd.Execute()

	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, called, "a cancelled command must not reach the server")
}
