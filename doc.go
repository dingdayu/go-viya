// Package viya provides a hand-written Go client for selected SAS Viya REST
// APIs, including authentication, identities, configuration, batch, compute,
// CAS, files, Job Execution, reports, and model management.
//
// # Construction
//
// Create a client with New and a SAS Viya deployment base URL:
//
//	client, err := viya.New(
//		viya.WithBaseURL(baseURL),
//		viya.WithTokenProvider(tokens),
//	)
//	if err != nil {
//		return err
//	}
//	defer client.Close()
//
// The base URL must be absolute, use http or https, and must not contain a
// query or fragment. A trailing slash is normalized. NewClient is retained as a
// deprecated compatibility wrapper that panics on invalid options.
//
// # Authentication
//
// TokenProvider supplies bearer tokens. The package includes OAuth2 providers
// for client credentials, password, and authorization-code flows. Applications
// with distributed token caches or refresh-token rotation can implement
// TokenProvider themselves.
//
// # Errors
//
// Non-2xx responses are returned as *APIError. Use errors.As to inspect the
// status code, SAS error code, details, request ID, or Retry-After, and use
// IsNotFound, IsConflict, IsUnauthorized, IsForbidden, IsRateLimited,
// IsServerError, and IsUnsupported for common cases. Authorization failures
// can be checked with errors.Is(err, ErrViyaAuthFailed). Content read failures
// can be checked with ErrContentTooLarge, ErrContentTruncated,
// ErrUnexpectedPartialContent, and ErrUnexpectedContent. Incomplete collection
// pagination returns an error matching ErrListIncomplete after any items already
// yielded.
//
// APIError.Body contains a bounded copy of the raw response body. It is
// intentionally excluded from Error(), spans, and default logging because it
// may contain deployment data.
//
// # Timeouts and retries
//
// Requests default to a two-minute timeout. Use WithTimeout to change it or
// disable it. WithRetry enables retries for idempotent requests on 429, 502,
// 503, and 504, or on retryable transport errors; Retry-After is honored.
//
// # Collections
//
// Collection helpers accept optional ListOptions. ListAll iterates over every
// page of a collection:
//
//	for job, err := range viya.ListAll[viya.BatchJob](ctx, client, "/batch/jobs", viya.ListOptions{Limit: 100}) {
//		if err != nil {
//			return err
//		}
//		_ = job
//	}
//
// # Concurrency
//
// A *Client is safe for concurrent use by multiple goroutines. A TokenProvider
// implementation must also be safe for concurrent use.
//
// # Scope
//
// This package is intentionally small and grows around tested SAS Viya
// workflows. It is not a generated client for every SAS Viya endpoint.
//
// SAS Viya REST API documentation: https://developer.sas.com/rest-apis
package viya
