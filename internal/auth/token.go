package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/keeperhub/cli/internal/config"
	"github.com/keeperhub/cli/internal/version"
	keeperhub "github.com/keeperhub/keeperhub-go"
)

// AuthMethod describes how the token was resolved.
type AuthMethod string

const (
	AuthMethodAPIKey AuthMethod = "api-key"
	AuthMethodToken  AuthMethod = "token"
	AuthMethodNone   AuthMethod = "none"
)

// ResolvedToken holds a resolved token and its source.
type ResolvedToken struct {
	Token  string
	Method AuthMethod
	Host   string
}

// TokenInfo holds session details fetched from the server.
type TokenInfo struct {
	UserID    string
	Email     string
	Name      string
	OrgID     string
	OrgName   string
	Role      string
	ExpiresAt time.Time
	Method    AuthMethod
}

type sessionResponse struct {
	User    *sessionUser    `json:"user"`
	Session *sessionSession `json:"session"`
}

type sessionUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type sessionSession struct {
	ExpiresAt            string `json:"expiresAt"`
	ActiveOrganizationID string `json:"activeOrganizationId"`
}

type orgMembership struct {
	Organization struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"organization"`
	Role string `json:"role"`
}

// FetchTokenInfo queries the server for session details using the given token.
// For session tokens, calls /api/auth/get-session.
// For API keys (kh_ prefix), validates via /api/workflows and returns basic info.
func FetchTokenInfo(host, token string) (TokenInfo, error) {
	baseURL, err := config.BaseURL(host)
	if err != nil {
		return TokenInfo{}, err
	}
	if strings.HasPrefix(token, "kh_") {
		return fetchAPIKeyInfo(host, baseURL, token)
	}
	return fetchSessionInfo(host, baseURL, token)
}

// newTokenRequest builds a GET to path on baseURL that carries token and the
// host's hosts.yml headers; a refused hosts.yml header is returned as is.
func newTokenRequest(host, baseURL, path, token string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if err := config.ApplyHostHeaders(req, host); err != nil {
		return nil, err
	}
	return req, nil
}

func fetchSessionInfo(host, baseURL, token string) (TokenInfo, error) {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: keeperhub.RedirectPolicy(version.CLIHeader)}

	req, err := newTokenRequest(host, baseURL, "/api/auth/get-session", token)
	if err != nil {
		return TokenInfo{}, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return TokenInfo{}, fmt.Errorf("fetching session: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return TokenInfo{}, fmt.Errorf("token is invalid or expired")
	}

	var session sessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&session); err != nil {
		return TokenInfo{}, fmt.Errorf("decoding session response: %w", err)
	}

	if session.User == nil {
		return TokenInfo{}, fmt.Errorf("token is invalid or expired")
	}

	info := TokenInfo{
		UserID: session.User.ID,
		Email:  session.User.Email,
		Name:   session.User.Name,
	}

	if session.Session != nil {
		if session.Session.ExpiresAt != "" {
			if t, parseErr := time.Parse(time.RFC3339, session.Session.ExpiresAt); parseErr == nil {
				info.ExpiresAt = t
			}
		}
		info.OrgID = session.Session.ActiveOrganizationID
	}

	// Attempt to fetch org name and role; failure is non-fatal.
	if info.OrgID != "" {
		orgName, role := fetchOrgDetails(client, host, baseURL, token, info.OrgID)
		info.OrgName = orgName
		info.Role = role
	}
	if info.OrgName == "" && info.OrgID != "" {
		info.OrgName = info.OrgID
	}
	if info.Role == "" {
		info.Role = "unknown"
	}

	return info, nil
}

// fetchAPIKeyInfo validates an API key by calling an authenticated endpoint.
// API keys don't have session data, so we probe /api/workflows to confirm
// the key is accepted and extract org info from the response context.
func fetchAPIKeyInfo(host, baseURL, token string) (TokenInfo, error) {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: keeperhub.RedirectPolicy(version.CLIHeader)}

	// Must be an endpoint that requires auth. This previously probed
	// /api/workflows, which resolves auth with required:false and answers 200
	// with an empty list to anonymous callers - so every string beginning with
	// kh_ validated, including revoked and fabricated keys.
	req, err := newTokenRequest(host, baseURL, CredentialProbePath, token)
	if err != nil {
		return TokenInfo{}, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return TokenInfo{}, fmt.Errorf("validating API key: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return TokenInfo{}, fmt.Errorf("API key is invalid or revoked")
	}
	if resp.StatusCode != http.StatusOK {
		return TokenInfo{}, fmt.Errorf("API key validation failed (status %d)", resp.StatusCode)
	}

	prefix := token
	if len(prefix) > 14 {
		prefix = prefix[:14]
	}

	return TokenInfo{
		Email:  prefix + "...",
		Name:   "API Key",
		Method: AuthMethodAPIKey,
		Role:   "api-key",
	}, nil
}

func fetchOrgDetails(client *http.Client, host, baseURL, token, orgID string) (string, string) {
	req, err := newTokenRequest(host, baseURL, "/api/organizations/"+orgID, token)
	if err != nil {
		return "", ""
	}

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return "", ""
	}
	defer resp.Body.Close()

	var membership orgMembership
	if err := json.NewDecoder(resp.Body).Decode(&membership); err != nil {
		return "", ""
	}

	return membership.Organization.Name, membership.Role
}
