package viya

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	resty "resty.dev/v3"
)

const (
	defaultTimeout = 2 * time.Minute
	retryBaseDelay = 100 * time.Millisecond
	retryMaxDelay  = 2 * time.Second
)

// ParseURL creates a Client option from the given SAS Viya base URL.
// The base URL should be the root of a SAS Viya deployment, without a trailing service path.
func ParseURL(baseURL string) (Option, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	return WithBaseURL(u), nil
}

// Option configures a Client.
type Option func(*clientOptions)

type clientOptions struct {
	baseURL        *url.URL
	rt             http.RoundTripper
	tokenProvider  TokenProvider
	authMiddleware resty.RequestMiddleware
	timeout        time.Duration
	retryCount     int
}

// WithRoundTripper configures the HTTP transport used by the underlying Resty client.
// It is primarily useful for tests, tracing, proxies, or custom TLS settings.
func WithRoundTripper(rt http.RoundTripper) Option {
	return func(o *clientOptions) {
		o.rt = rt
	}
}

// WithTimeout sets the per-request timeout for API calls.
//
// The default is two minutes. A zero or negative duration disables the timeout;
// callers should then rely on context deadlines.
func WithTimeout(timeout time.Duration) Option {
	return func(o *clientOptions) {
		if timeout < 0 {
			timeout = 0
		}
		o.timeout = timeout
	}
}

// WithRetry enables retries for idempotent requests that fail with HTTP 429,
// 502, 503, or 504, or with a retryable transport error.
//
// count is the number of retries after the first attempt; zero disables retries.
// Retry-After is honored for every retryable response. Non-idempotent requests
// such as POST are never retried automatically.
func WithRetry(count int) Option {
	return func(o *clientOptions) {
		if count < 0 {
			count = 0
		}
		o.retryCount = count
	}
}

// WithAuthMiddleware injects a custom authentication middleware for outgoing requests.
// If set, this middleware is used instead of the default token-provider middleware.
// The middleware should set the Authorization header or other auth details on the request.
func WithAuthMiddleware(mw resty.RequestMiddleware) Option {
	return func(o *clientOptions) {
		o.authMiddleware = mw
	}
}

// WithTokenProvider configures the client to use the given TokenProvider for authentication.
// It is mutually exclusive with WithAuthMiddleware; if both are set, WithAuthMiddleware takes precedence.
func WithTokenProvider(tp TokenProvider) Option {
	return func(o *clientOptions) {
		o.tokenProvider = tp
	}
}

// WithBaseURL configures the client's base URL for API requests.
func WithBaseURL(u *url.URL) Option {
	return func(o *clientOptions) {
		o.baseURL = u
	}
}

// Client is a small SAS Viya REST API client.
//
// New clients should be constructed with NewClient and a SAS Viya base URL, for example
// "https://example.viya.sas.com". Authentication can be supplied with WithTokenProvider.
type Client struct {
	baseURL string
	timeout time.Duration

	client        *resty.Client
	tokenProvider TokenProvider
}

// NewClient creates a SAS Viya REST client bound to baseURL.
//
// The baseURL should be the root of a SAS Viya deployment, without a trailing service path.
// See the SAS Viya REST API usage notes:
// https://developer.sas.com/docs/rest-apis/getting-started/authentication
//
// The ctx parameter is reserved for future context-aware initialization.
// Callers may pass context.Background() if no specific context is needed.
func NewClient(ctx context.Context, opts ...Option) *Client {
	cfg := &clientOptions{
		baseURL:        nil,
		rt:             nil,
		tokenProvider:  nil,
		authMiddleware: nil,
		timeout:        defaultTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}

	if cfg.baseURL == nil {
		panic("viya: WithBaseURL option is required")
	}
	client := resty.New().
		SetBaseURL(cfg.baseURL.String()).
		SetTimeout(cfg.timeout)
	// Resty skips its context timeout when the caller already set a deadline.
	// http.Client.Timeout is an additional bound, so the shorter deadline wins.
	client.Client().Timeout = cfg.timeout
	if cfg.rt != nil {
		client.SetTransport(cfg.rt)
	}
	if cfg.retryCount > 0 {
		client.SetRetryCount(cfg.retryCount).
			SetRetryDefaultConditions(true).
			SetRetryDelayStrategy(retryDelay).
			AddRetryConditions(retryableStatus)
	}

	result := &Client{
		baseURL:       cfg.baseURL.String(),
		timeout:       cfg.timeout,
		client:        client,
		tokenProvider: cfg.tokenProvider,
	}

	if cfg.authMiddleware != nil {
		client.AddRequestMiddleware(cfg.authMiddleware)
	} else if cfg.tokenProvider != nil {
		provider := cfg.tokenProvider
		client.AddRequestMiddleware(func(_ *resty.Client, r *resty.Request) error {
			token, err := provider.Token(r.Context())
			if err != nil {
				return err
			}
			if token == "" {
				return ErrViyaAuthFailed
			}
			r.SetAuthScheme("Bearer").SetAuthToken(token)
			return nil
		})
	}

	return result
}

// Close releases idle connections held by the underlying HTTP client.
//
// Close is optional for short-lived programs. Long-lived services should call
// it when the client is no longer used.
func (c *Client) Close() error {
	if c == nil || c.client == nil {
		return nil
	}
	// Resty v3 Close releases its own resources but does not close idle
	// connections. Do both so retired clients release their sockets.
	if httpClient := c.client.Client(); httpClient != nil {
		httpClient.CloseIdleConnections()
	}
	return c.client.Close()
}

// retryDelay honors Retry-After for every retryable response, not only the
// statuses Resty handles internally, and otherwise uses capped exponential
// backoff.
func retryDelay(res *resty.Response, _ error) (time.Duration, error) {
	if res != nil {
		if delay := parseRetryAfter(res.Header().Get("Retry-After")); delay > 0 {
			return delay, nil
		}
	}

	attempt := 1
	if res != nil && res.Request != nil && res.Request.Attempt > 1 {
		attempt = res.Request.Attempt
	}
	delay := retryBaseDelay
	for i := 1; i < attempt && delay < retryMaxDelay; i++ {
		delay *= 2
	}
	if delay > retryMaxDelay {
		delay = retryMaxDelay
	}
	return delay, nil
}

func retryableStatus(res *resty.Response, _ error) bool {
	if res == nil {
		return false
	}
	switch res.StatusCode() {
	case http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// TokenURL returns the SAS Logon OAuth2 token endpoint for the client's base URL.
//
// SAS Logon API reference:
// https://developer.sas.com/rest-apis/SASLogon
func (c *Client) TokenURL() string {
	return fmt.Sprintf("%s/SASLogon/oauth/token", c.baseURL)
}
