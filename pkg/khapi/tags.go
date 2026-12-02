package khapi

import (
	"context"
	"net/http"
	"net/url"
)

// Tag labels workflows within an organization, as create and update return it.
type Tag struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Color          string `json:"color"`
	OrganizationID string `json:"organizationId"`
	UserID         string `json:"userId"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// TagListItem is a tag as list and get return it, with its workflow count and creator.
type TagListItem struct {
	Tag
	WorkflowCount  int     `json:"workflowCount"`
	CreatedByName  *string `json:"createdByName"`
	CreatedByEmail *string `json:"createdByEmail"`
	CreatedByRole  *string `json:"createdByRole"`
}

// TagInput is the body of a tag create or update; nil fields are left out.
type TagInput struct {
	Name  *string `json:"name,omitempty"`
	Color *string `json:"color,omitempty"`
}

// ListTags returns the organization's tags ordered by name.
func (c *Client) ListTags(ctx context.Context) ([]TagListItem, error) {
	var out []TagListItem
	_, err := c.DoJSON(ctx, http.MethodGet, "/api/tags", nil, &out)
	return out, err
}

// GetTag returns one tag.
func (c *Client) GetTag(ctx context.Context, id string) (*TagListItem, error) {
	var out TagListItem
	if _, err := c.DoJSON(ctx, http.MethodGet, "/api/tags/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateTag creates a tag; Name is required and Color defaults to a palette colour.
func (c *Client) CreateTag(ctx context.Context, in TagInput) (*Tag, error) {
	var out Tag
	if _, err := c.DoJSON(ctx, http.MethodPost, "/api/tags", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateTag changes the fields set in in.
func (c *Client) UpdateTag(ctx context.Context, id string, in TagInput) (*Tag, error) {
	var out Tag
	if _, err := c.DoJSON(ctx, http.MethodPatch, "/api/tags/"+url.PathEscape(id), in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteTag deletes a tag.
func (c *Client) DeleteTag(ctx context.Context, id string) error {
	_, err := c.DoJSON(ctx, http.MethodDelete, "/api/tags/"+url.PathEscape(id), nil, nil)
	return err
}
