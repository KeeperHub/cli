package khapi

import (
	"context"
	"net/http"
	"net/url"
)

// FailureAlerts is a workflow's failure alert settings.
type FailureAlerts struct {
	WorkflowID string `json:"workflowId"`
	// Applies is false for a workflow that only runs by hand.
	Applies   bool `json:"applies"`
	CanManage bool `json:"canManage"`
	// Version must be sent back on update; a stale one is refused with 409.
	Version  int                  `json:"version"`
	Override FailureAlertOverride `json:"override"`
}

// FailureAlertOverride is the workflow's own settings; null fields follow the organization.
type FailureAlertOverride struct {
	Threshold        *int `json:"threshold"`
	TimeLimitMinutes *int `json:"timeLimitMinutes"`
	// RecipientUserIDs is nil when following the organization; a custom list may gain fallback managers.
	RecipientUserIDs  []string              `json:"recipientUserIds"`
	CustomChannels    bool                  `json:"customChannels"`
	Channels          []FailureAlertChannel `json:"channels"`
	PausedUntil       *string               `json:"pausedUntil"`
	PauseUntilSuccess bool                  `json:"pauseUntilSuccess"`
	PauseReason       *string               `json:"pauseReason"`
	DisableWorkflow   bool                  `json:"disableWorkflow"`
}

// FailureAlertChannel is a chat or PagerDuty destination for failure alerts.
type FailureAlertChannel struct {
	ID            string `json:"id,omitempty"`
	Kind          string `json:"kind,omitempty"`
	IntegrationID string `json:"integrationId"`
	Destination   string `json:"destination"`
	// Role is "always" or "backup" (sent only when another channel failed).
	Role string `json:"role"`
}

// FailureAlertsInput replaces a workflow's override; nil and zero fields follow the organization.
type FailureAlertsInput struct {
	Version   int  `json:"version"`
	Threshold *int `json:"threshold"`
	// TimeLimitMinutes of 0 turns the time limit off for this workflow.
	TimeLimitMinutes *int `json:"timeLimitMinutes"`
	// RecipientUserIDs of nil follows the organization's list.
	RecipientUserIDs []string `json:"recipientUserIds"`
	CustomChannels   bool     `json:"customChannels"`
	// Channels replaces the workflow's own channels when CustomChannels is set.
	Channels          []FailureAlertChannel `json:"channels"`
	PausedUntil       *string               `json:"pausedUntil,omitempty"`
	PauseUntilSuccess bool                  `json:"pauseUntilSuccess"`
	PauseReason       string                `json:"pauseReason,omitempty"`
	DisableWorkflow   bool                  `json:"disableWorkflow"`
}

func failureAlertsPath(workflowID string) string {
	return "/api/workflows/" + url.PathEscape(workflowID) + "/failure-alerts"
}

// GetFailureAlerts returns a workflow's failure alert settings.
func (c *Client) GetFailureAlerts(ctx context.Context, workflowID string) (*FailureAlerts, error) {
	var out FailureAlerts
	if _, err := c.DoJSON(ctx, http.MethodGet, failureAlertsPath(workflowID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateFailureAlerts saves a workflow's override and returns the new settings.
// A Version that no longer matches the server's is refused with a 409 *APIError.
func (c *Client) UpdateFailureAlerts(ctx context.Context, workflowID string, in FailureAlertsInput) (*FailureAlerts, error) {
	if in.Channels == nil {
		in.Channels = []FailureAlertChannel{}
	}
	var out FailureAlerts
	if _, err := c.DoJSON(ctx, http.MethodPut, failureAlertsPath(workflowID), in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
