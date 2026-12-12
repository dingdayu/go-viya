package viya

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// MLProject describes a SAS Viya AutoML pipeline automation project.
type MLProject struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description,omitempty"`
	State             string    `json:"state,omitempty"`
	Type              string    `json:"type,omitempty"`
	CreatedBy         string    `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string    `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp,omitempty"`
	Version           int       `json:"version,omitempty"`
	Links             []Link    `json:"links,omitempty"`
	// ETag is the current resource ETag from the response, when provided.
	ETag string `json:"-"`
}

// MLProjectsResponse is a collection of SAS Viya AutoML projects.
type MLProjectsResponse = ListResponse[MLProject]

// CreateMLProjectRequest is the request body for creating an AutoML project.
type CreateMLProjectRequest struct {
	Name                       string                  `json:"name"`
	Description                string                  `json:"description,omitempty"`
	Type                       string                  `json:"type"`
	DataTableURI               string                  `json:"dataTableUri"`
	PipelineBuildMethod        string                  `json:"pipelineBuildMethod"`
	Settings                   MLProjectSettings       `json:"settings"`
	AnalyticsProjectAttributes MLProjectAnalyticsAttrs `json:"analyticsProjectAttributes"`
}

// MLProjectSettings configures automatic pipeline project creation.
type MLProjectSettings struct {
	ApplyGlobalMetadata bool `json:"applyGlobalMetadata"`
	AutoRun             bool `json:"autoRun"`
	NumberOfModels      int  `json:"numberOfModels"`
}

// MLProjectAnalyticsAttrs configures target metadata for an AutoML project.
type MLProjectAnalyticsAttrs struct {
	TargetVariable          string `json:"targetVariable"`
	TargetLevel             string `json:"targetLevel"`
	TargetEventLevel        string `json:"targetEventLevel,omitempty"`
	PartitionEnabled        bool   `json:"partitionEnabled"`
	ClassSelectionStatistic string `json:"classSelectionStatistic"`
}

// RegisteredModel describes a model in the SAS Viya model repository.
type RegisteredModel struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description,omitempty"`
	Author            string    `json:"author,omitempty"`
	ModelVersionName  string    `json:"modelVersionName,omitempty"`
	CreatedBy         string    `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string    `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp,omitempty"`
	Version           int       `json:"version,omitempty"`
	Links             []Link    `json:"links,omitempty"`
}

// RegisteredModelsResponse is a collection of registered models.
type RegisteredModelsResponse = ListResponse[RegisteredModel]

// ModelDecision describes a published MAS module for a model or decision.
type ModelDecision struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description,omitempty"`
	Type              string    `json:"type,omitempty"`
	CreatedBy         string    `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string    `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp,omitempty"`
	Version           int       `json:"version,omitempty"`
	Links             []Link    `json:"links,omitempty"`
}

// ModelsAndDecisionsResponse is a collection of published MAS modules.
type ModelsAndDecisionsResponse = ListResponse[ModelDecision]

// ScoreDataRequest is the request body for scoring through a MAS module step.
type ScoreDataRequest struct {
	Inputs []ScoreInput `json:"inputs"`
}

// ScoreInput describes one named scoring input value.
type ScoreInput struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// NewCreateMLProjectRequest builds an AutoML project request matching SAS MCP defaults.
func NewCreateMLProjectRequest(projectName string, dataTableURI string, targetVariable string) CreateMLProjectRequest {
	return CreateMLProjectRequest{
		Name:                projectName,
		Type:                "predictive",
		DataTableURI:        dataTableURI,
		PipelineBuildMethod: "automatic",
		Settings: MLProjectSettings{
			ApplyGlobalMetadata: true,
			AutoRun:             true,
			NumberOfModels:      5,
		},
		AnalyticsProjectAttributes: MLProjectAnalyticsAttrs{
			TargetVariable:          targetVariable,
			TargetLevel:             "binary",
			TargetEventLevel:        "1",
			PartitionEnabled:        true,
			ClassSelectionStatistic: "ks",
		},
	}
}

// NewScoreDataRequest builds a MAS scoring request from inputs in step signature order.
func NewScoreDataRequest(inputs ...ScoreInput) ScoreDataRequest {
	return ScoreDataRequest{Inputs: inputs}
}

// GetMLProjects returns AutoML projects visible to the caller.
func (c *Client) GetMLProjects(ctx context.Context, opts ListOptions) (resp MLProjectsResponse, err error) {
	_, err = c.do(ctx, "GetMLProjects", apiCall{
		method: http.MethodGet,
		path:   "/mlPipelineAutomation/projects",
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// GetMLProject returns one AutoML pipeline automation project.
func (c *Client) GetMLProject(ctx context.Context, projectID string) (resp MLProject, err error) {
	if err := requireNonEmpty("projectID", projectID); err != nil {
		return resp, err
	}

	httpResp, err := c.do(ctx, "GetMLProject", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/mlPipelineAutomation/projects/%s", projectID),
		accept: AcceptMLProject,
		result: &resp,
	})
	if err != nil {
		return resp, err
	}
	resp.ETag = httpResp.Header().Get("ETag")
	return resp, nil
}

// CreateMLProject creates a new AutoML project.
func (c *Client) CreateMLProject(ctx context.Context, req CreateMLProjectRequest) (resp MLProject, err error) {
	if err := requireNonEmpty("Name", req.Name); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("DataTableURI", req.DataTableURI); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("AnalyticsProjectAttributes.TargetVariable", req.AnalyticsProjectAttributes.TargetVariable); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "CreateMLProject", apiCall{
		method: http.MethodPost,
		path:   "/mlPipelineAutomation/projects",
		accept: AcceptJSONError,
		body:   req,
		result: &resp,
	})
	return resp, err
}

// RunMLProject runs pipeline automation for an AutoML project.
func (c *Client) RunMLProject(ctx context.Context, projectID string) (resp MLProject, err error) {
	if err := requireNonEmpty("projectID", projectID); err != nil {
		return resp, err
	}

	var projectPayload json.RawMessage
	projectPath := c.apiPath("/mlPipelineAutomation/projects/%s", projectID)
	getResp, err := c.do(ctx, "GetMLProject", apiCall{
		method: http.MethodGet,
		path:   projectPath,
		accept: AcceptMLProject,
		result: &projectPayload,
	})
	if err != nil {
		return resp, err
	}
	if err := json.Unmarshal(projectPayload, &resp); err != nil {
		return resp, fmt.Errorf("failed to decode ML project: %w", err)
	}
	resp.ETag = getResp.Header().Get("ETag")

	putResp, err := c.do(ctx, "RunMLProject", apiCall{
		method:      http.MethodPut,
		path:        projectPath,
		accept:      AcceptMLProject,
		contentType: AcceptMLProject,
		ifMatch:     getResp.Header().Get("etag"),
		headers:     map[string]string{"Accept-Language": "en"},
		query:       map[string]string{"action": "retrainProject"},
		body:        projectPayload,
		result:      &resp,
	})
	if err != nil {
		return resp, err
	}
	if etag := putResp.Header().Get("ETag"); etag != "" {
		resp.ETag = etag
	}
	return resp, nil
}

// GetRegisteredModels returns models in the repository visible to the caller.
func (c *Client) GetRegisteredModels(ctx context.Context, opts ListOptions) (resp RegisteredModelsResponse, err error) {
	_, err = c.do(ctx, "GetRegisteredModels", apiCall{
		method: http.MethodGet,
		path:   "/modelRepository/models",
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// GetModelsAndDecisions returns published MAS modules visible to the caller.
func (c *Client) GetModelsAndDecisions(ctx context.Context, opts ListOptions) (resp ModelsAndDecisionsResponse, err error) {
	_, err = c.do(ctx, "GetModelsAndDecisions", apiCall{
		method: http.MethodGet,
		path:   "/microanalyticScore/modules",
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// ScoreData scores input data through a MAS module step.
func (c *Client) ScoreData(ctx context.Context, moduleID string, stepID string, req ScoreDataRequest) (resp map[string]any, err error) {
	if err := requireNonEmpty("moduleID", moduleID); err != nil {
		return nil, err
	}
	if err := requireNonEmpty("stepID", stepID); err != nil {
		return nil, err
	}

	_, err = c.do(ctx, "ScoreData", apiCall{
		method: http.MethodPost,
		path:   c.apiPath("/microanalyticScore/modules/%s/steps/%s", moduleID, stepID),
		accept: AcceptJSONError,
		body:   req,
		result: &resp,
	})
	return resp, err
}
