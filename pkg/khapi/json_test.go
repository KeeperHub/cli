package khapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/keeperhub/cli/pkg/khapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDoJSON_SendsBodyAndDecodesResponse(t *testing.T) {
	var gotMethod, gotPath, gotContentType, gotAccept, gotIfMatch string
	var gotBody map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.RequestURI()
		gotContentType = r.Header.Get("Content-Type")
		gotAccept = r.Header.Get("Accept")
		gotIfMatch = r.Header.Get("If-Match")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("ETag", `"v2"`)
		w.Header().Set("Deprecation", "true")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"abc","name":"renamed"}`))
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL + "/"})
	var out struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	resp, err := client.DoJSON(context.Background(), http.MethodPatch, "/api/things/abc?x=1",
		map[string]string{"name": "renamed"}, &out, khapi.WithHeader("If-Match", `"v1"`))
	require.NoError(t, err)

	assert.Equal(t, http.MethodPatch, gotMethod)
	assert.Equal(t, "/api/things/abc?x=1", gotPath)
	assert.Equal(t, "application/json", gotContentType)
	assert.Equal(t, "application/json", gotAccept)
	assert.Equal(t, `"v1"`, gotIfMatch)
	assert.Equal(t, map[string]string{"name": "renamed"}, gotBody)
	assert.Equal(t, "abc", out.ID)
	assert.Equal(t, "renamed", out.Name)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
	assert.Equal(t, `"v2"`, resp.Header.Get("ETag"))
	assert.Equal(t, "true", resp.Header.Get("Deprecation"))
}

func TestDoJSON_NoBodyAndNoOutput(t *testing.T) {
	var gotContentType string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	resp, err := client.DoJSON(context.Background(), http.MethodDelete, "/api/things/abc", nil, nil)
	require.NoError(t, err)

	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Empty(t, gotContentType)
	assert.Empty(t, gotBody)
}

func TestDoJSON_ErrorStatusReturnsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Warning", `299 - "deprecated"`)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"stale","detail":"reload and try again","request_id":"req_1"}`))
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	var out map[string]any
	resp, err := client.DoJSON(context.Background(), http.MethodPut, "/api/x", map[string]int{"version": 1}, &out)

	var apiErr *khapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "stale: reload and try again", apiErr.Message)
	assert.Equal(t, "req_1", apiErr.RequestID)
	require.NotNil(t, resp)
	assert.Equal(t, `299 - "deprecated"`, resp.Header.Get("Warning"))
	assert.Nil(t, out)
}

func TestDoJSON_InvalidResponseBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	var out map[string]any
	_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, &out)

	require.ErrorContains(t, err, "decoding response")
}

func TestDoJSON_UnencodableBody(t *testing.T) {
	client := khapi.NewClient(khapi.ClientOptions{Host: "http://127.0.0.1:1"})

	_, err := client.DoJSON(context.Background(), http.MethodPost, "/api/x", map[string]any{"bad": make(chan int)}, nil)

	require.ErrorContains(t, err, "encoding request body")
}

func TestDoJSON_HonoursContextDeadline(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := client.DoJSON(ctx, http.MethodGet, "/api/x", nil, nil)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestDoJSON_EmptySuccessBodyIsNoContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	var out map[string]any
	resp, err := client.DoJSON(context.Background(), http.MethodDelete, "/api/x", nil, &out)

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Nil(t, out)
}

// endlessBody streams JSON-looking bytes until the client goes away.
func endlessBody(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"pad":"`))
	chunk := bytes.Repeat([]byte("a"), 64<<10)
	for r.Context().Err() == nil {
		if _, err := w.Write(chunk); err != nil {
			return
		}
	}
}

func TestDoJSON_OversizedBodyIsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(endlessBody))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	var out map[string]any
	done := make(chan error, 1)
	go func() {
		_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, &out)
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorContains(t, err, "response body exceeds 10 MiB")
	case <-time.After(10 * time.Second):
		t.Fatal("DoJSON kept reading an endless body")
	}
}

func TestDoJSON_UnreadBodyIsNotDrainedForever(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(endlessBody))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	done := make(chan error, 1)
	go func() {
		_, err := client.DoJSON(context.Background(), http.MethodPost, "/api/x", nil, nil)
		done <- err
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("DoJSON kept draining an endless body")
	}
}

func TestDoJSON_RequestOptionWinsOverClientHeaders(t *testing.T) {
	var gotIfMatch, gotProxy string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIfMatch = r.Header.Get("If-Match")
		gotProxy = r.Header.Get("CF-Access-Client-Id")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{
		Host:    srv.URL,
		Headers: map[string]string{"If-Match": `"client-wide"`, "CF-Access-Client-Id": "id"},
	})
	_, err := client.DoJSON(context.Background(), http.MethodPut, "/api/x", nil, nil, khapi.WithHeader("If-Match", `"per-call"`))

	require.NoError(t, err)
	assert.Equal(t, `"per-call"`, gotIfMatch)
	assert.Equal(t, "id", gotProxy)
}

func TestDoJSON_EndlessErrorBodyIsBounded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		chunk := bytes.Repeat([]byte("e"), 64<<10)
		for r.Context().Err() == nil {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	client := khapi.NewClient(khapi.ClientOptions{Host: srv.URL})
	done := make(chan error, 1)
	go func() {
		_, err := client.DoJSON(context.Background(), http.MethodGet, "/api/x", nil, nil)
		done <- err
	}()

	select {
	case err := <-done:
		var apiErr *khapi.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.Len(t, apiErr.Body, 10<<20)
	case <-time.After(10 * time.Second):
		t.Fatal("NewAPIError kept reading an endless body")
	}
}
