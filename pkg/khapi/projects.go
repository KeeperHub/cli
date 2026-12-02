package khapi

import (
	"context"
	"net/http"
	"net/url"
)

// Project groups workflows within an organization, as create and update return it.
type Project struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Description    *string `json:"description"`
	Color          *string `json:"color"`
	OrganizationID string  `json:"organizationId"`
	UserID         string  `json:"userId"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// ProjectListItem is a project as list and get return it, with its workflow count and creator.
type ProjectListItem struct {
	Project
	WorkflowCount  int     `json:"workflowCount"`
	CreatedByName  *string `json:"createdByName"`
	CreatedByEmail *string `json:"createdByEmail"`
	CreatedByRole  *string `json:"createdByRole"`
}

// ProjectInput is the body of a project create or update; nil fields are left out.
type ProjectInput struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
}

// ListProjects returns the organization's projects ordered by name.
func (c *Client) ListProjects(ctx context.Context) ([]ProjectListItem, error) {
	var out []ProjectListItem
	_, err := c.DoJSON(ctx, http.MethodGet, "/api/projects", nil, &out)
	return out, err
}

// GetProject returns one project.
func (c *Client) GetProject(ctx context.Context, id string) (*ProjectListItem, error) {
	var out ProjectListItem
	if _, err := c.DoJSON(ctx, http.MethodGet, "/api/projects/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateProject creates a project; Name is required.
func (c *Client) CreateProject(ctx context.Context, in ProjectInput) (*Project, error) {
	var out Project
	if _, err := c.DoJSON(ctx, http.MethodPost, "/api/projects", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateProject changes the fields set in in; an empty Description or Color clears it.
func (c *Client) UpdateProject(ctx context.Context, id string, in ProjectInput) (*Project, error) {
	var out Project
	if _, err := c.DoJSON(ctx, http.MethodPatch, "/api/projects/"+url.PathEscape(id), in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteProject deletes a project.
func (c *Client) DeleteProject(ctx context.Context, id string) error {
	_, err := c.DoJSON(ctx, http.MethodDelete, "/api/projects/"+url.PathEscape(id), nil, nil)
	return err
}
