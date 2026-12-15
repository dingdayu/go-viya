package viya

import (
	"context"
	"net/http"
)

// Folder describes a SAS Content folder returned by the Folders service.
type Folder struct {
	ID              string `json:"id"`
	Name            string `json:"name,omitempty"`
	Description     string `json:"description,omitempty"`
	Type            string `json:"type,omitempty"`
	URI             string `json:"uri,omitempty"`
	ParentFolderURI string `json:"parentFolderUri,omitempty"`
}

// GetFolder returns one SAS Content folder by ID or the @myFolder alias.
func (c *Client) GetFolder(ctx context.Context, folderID string) (resp Folder, err error) {
	if err := requireNonEmpty("folderID", folderID); err != nil {
		return resp, err
	}
	_, err = c.do(ctx, "GetFolder", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/folders/folders/%s", folderID),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}
