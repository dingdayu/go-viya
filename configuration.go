package viya

import (
	"context"
	"net/http"
)

// Metadata contains metadata fields commonly returned by SAS Viya configuration resources.
type Metadata struct {
	CreationTimeStamp string   `json:"creationTimeStamp"`
	CreatedBy         string   `json:"createdBy"`
	ModifiedTimeStamp string   `json:"modifiedTimeStamp"`
	ModifiedBy        string   `json:"modifiedBy"`
	IsDefault         bool     `json:"isDefault"`
	MediaType         string   `json:"mediaType"`
	Services          []string `json:"services"`
}

// ConfigurationsResp is a SAS Viya configuration collection response.
//
// Configuration payloads vary by definition, so items are represented as map[string]any.
type ConfigurationsResp = ListResponse[map[string]any]

// GetConfiguration returns configuration instances for a SAS Viya definition name.
//
// definitionName is passed to /configuration/configurations as the definitionName query parameter.
// The response body is returned as a string because configuration shapes are dynamic.
// A non-2xx response is returned as an *APIError.
func (c *Client) GetConfiguration(ctx context.Context, definitionName string) (string, error) {
	resp, err := c.do(ctx, "GetConfiguration", apiCall{
		method: http.MethodGet,
		path:   "/configuration/configurations",
		accept: AcceptCollection,
		query:  map[string]string{"definitionName": definitionName},
	})
	if err != nil {
		return "", err
	}

	return resp.String(), nil
}
