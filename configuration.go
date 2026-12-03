package viya

import (
	"context"
	"net/http"
)

// ConfigurationsResp is a SAS Viya configuration collection response.
//
// Configuration payloads vary by definition, so items are represented as map[string]any.
type ConfigurationsResp = ListResponse[map[string]any]

// GetConfiguration returns configuration instances for a SAS Viya definition name.
//
// definitionName is passed to /configuration/configurations as the definitionName query parameter.
// Items are represented as map[string]any because configuration shapes are dynamic.
// A non-2xx response is returned as an *APIError.
func (c *Client) GetConfiguration(ctx context.Context, definitionName string) (ConfigurationsResp, error) {
	var resp ConfigurationsResp
	_, err := c.do(ctx, "GetConfiguration", apiCall{
		method: http.MethodGet,
		path:   "/configuration/configurations",
		accept: AcceptCollection,
		query:  map[string]string{"definitionName": definitionName},
		result: &resp,
	})
	return resp, err
}
