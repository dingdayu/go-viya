package viya

import (
	"context"
	"net/http"
)

const (
	// AcceptStudioGeneratedCode negotiates the Studio Development generated-code result.
	AcceptStudioGeneratedCode = "application/vnd.sas.publish.code.generation.result+json, application/json, " + AcceptSASError
	// ContentTypeStudioCodeRequest is the JSON media type for a code generation request.
	ContentTypeStudioCodeRequest = "application/vnd.sas.publish.code.generation.request+json"
)

// StudioCodeReference points to a SAS Content or Compute file.
type StudioCodeReference struct {
	Type      string `json:"type"`
	Path      string `json:"path"`
	MediaType string `json:"mediaType,omitempty"`
}

// StudioCodeSource embeds flow JSON or SAS program text directly.
type StudioCodeSource struct {
	Value     string `json:"value"`
	MediaType string `json:"mediaType,omitempty"`
}

// StudioCodeGenerationRequest describes the item to translate into SAS code.
type StudioCodeGenerationRequest struct {
	Reference    *StudioCodeReference `json:"reference,omitempty"`
	Object       *StudioCodeSource    `json:"object,omitempty"`
	InitCode     *bool                `json:"initCode,omitempty"`
	WrapperCode  *bool                `json:"wrapperCode,omitempty"`
	UserAutoExec *bool                `json:"userAutoExec,omitempty"`
	SessionID    string               `json:"-"`
	ContextID    string               `json:"-"`
}

// StudioCodeGenerationResult is the generated SAS code.
type StudioCodeGenerationResult struct {
	Code string `json:"code"`
}

// GetGeneratedCode asks Studio Development for the SAS code it would run for a
// flow or program. It does not execute, deploy, or modify the source item.
//
// Studio Development API:
// https://developer.sas.com/rest-apis/studioDevelopment/getGeneratedCode
func (c *Client) GetGeneratedCode(ctx context.Context, req StudioCodeGenerationRequest) (resp StudioCodeGenerationResult, err error) {
	query := map[string]string{}
	if req.SessionID != "" {
		query["sessionId"] = req.SessionID
	}
	if req.ContextID != "" {
		query["contextId"] = req.ContextID
	}
	_, err = c.do(ctx, "GetGeneratedCode", apiCall{
		method:      http.MethodPost,
		path:        "/studioDevelopment/code",
		accept:      AcceptStudioGeneratedCode,
		contentType: ContentTypeStudioCodeRequest,
		query:       query,
		body:        req,
		result:      &resp,
	})
	return resp, err
}
