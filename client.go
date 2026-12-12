package viya

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace"
	resty "resty.dev/v3"
)

const (
	defaultTimeout = 2 * time.Minute
	retryBaseDelay = 100 * time.Millisecond
	retryMaxDelay  = 2 * time.Second
)

// ParseURL validates a SAS Viya base URL and returns a Client option for it.
//
// The base URL should be the root of a SAS Viya deployment, without a trailing
// service path.
func ParseURL(baseURL string) (Option, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeBaseURL(u)
	if err != nil {
		return nil, err
	}
	return WithBaseURL(normalized), nil
}

// Option configures a Client.
type Option func(*clientOptions)

// RequestMiddleware can inspect or modify an outgoing HTTP request before it is
// sent. It runs after the request is built and before the transport is called.
type RequestMiddleware func(*http.Request) error

type clientOptions struct {
	baseURL           *url.URL
	rt                http.RoundTripper
	tlsConfig         *tls.Config
	tokenProvider     TokenProvider
	requestMiddleware RequestMiddleware
	timeout           time.Duration
	retryCount        int
	headers           map[string]string
	userAgent         string
	tracerProvider    trace.TracerProvider
	httpClient        *http.Client
	timeoutSet        bool
	logger            *slog.Logger
}

// WithRoundTripper configures the HTTP transport used by the underlying Resty client.
// It is primarily useful for tests, tracing, proxies, or custom TLS settings.
// When combined with WithTLSConfig, the custom round tripper takes precedence.
func WithRoundTripper(rt http.RoundTripper) Option {
	return func(o *clientOptions) {
		o.rt = rt
	}
}

// WithTLSConfig configures the TLS settings used by the default HTTP transport.
func WithTLSConfig(cfg *tls.Config) Option {
	return func(o *clientOptions) {
		o.tlsConfig = cfg
	}
}

// WithHTTPClient adopts the Transport, Timeout, cookie Jar, and CheckRedirect
// function from hc. WithTimeout overrides the adopted timeout, and
// WithRoundTripper overrides the adopted transport.
func WithHTTPClient(hc *http.Client) Option {
	return func(o *clientOptions) {
		o.httpClient = hc
	}
}

// WithTimeout sets the per-request timeout for API calls.
//
// The default is two minutes. A zero or negative duration disables the timeout;
// callers should then rely on context deadlines.
func WithTimeout(timeout time.Duration) Option {
	if timeout < 0 {
		timeout = 0
	}
	return func(o *clientOptions) {
		o.timeout = timeout
		o.timeoutSet = true
	}
}

// WithRetry enables retries for idempotent requests that fail with HTTP 429,
// 502, 503, or 504, or with a retryable transport error.
//
// count is the number of retries after the first attempt; zero disables retries.
// Retry-After is honored for every retryable response. Non-idempotent requests
// such as POST are never retried automatically.
func WithRetry(count int) Option {
	if count < 0 {
		count = 0
	}
	return func(o *clientOptions) {
		o.retryCount = count
	}
}

// WithRequestMiddleware injects a custom middleware for outgoing requests.
// It is mutually exclusive with WithTokenProvider; New returns an error if both
// are set.
func WithRequestMiddleware(mw RequestMiddleware) Option {
	return func(o *clientOptions) {
		o.requestMiddleware = mw
	}
}

// WithTokenProvider configures the client to use the given TokenProvider for authentication.
// It is mutually exclusive with WithRequestMiddleware.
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

// WithHeaders adds default headers to every request. Per-request headers set by
// the library, such as Accept, take precedence.
func WithHeaders(headers map[string]string) Option {
	copied := make(map[string]string, len(headers))
	for key, value := range headers {
		copied[key] = value
	}
	return func(o *clientOptions) {
		o.headers = copied
	}
}

// WithUserAgent sets the User-Agent header for API requests.
func WithUserAgent(userAgent string) Option {
	return func(o *clientOptions) {
		o.userAgent = userAgent
	}
}

// WithTracerProvider sets the OpenTelemetry tracer provider used by client
// operation spans. The package-level provider is used when this option is not
// set.
func WithTracerProvider(provider trace.TracerProvider) Option {
	return func(o *clientOptions) {
		o.tracerProvider = provider
	}
}

// WithLogger enables debug logging for failed operations. Logs contain the
// operation, HTTP status, and SAS error code, but never response bodies,
// tokens, or request URLs.
func WithLogger(logger *slog.Logger) Option {
	return func(o *clientOptions) {
		o.logger = logger
	}
}

// Client is a small SAS Viya REST API client.
//
// New clients should be constructed with New and a SAS Viya base URL, for
// example "https://example.viya.sas.com". Authentication can be supplied with
// WithTokenProvider.
type Client struct {
	baseURL string
	timeout time.Duration

	client        *resty.Client
	tokenProvider TokenProvider
	tracer        trace.Tracer
	logger        *slog.Logger
}

// New creates a SAS Viya REST client from the supplied options.
//
// WithBaseURL is required. The base URL must be an absolute http or https URL
// without a query or fragment; a trailing slash is removed.
func New(opts ...Option) (*Client, error) {
	cfg := &clientOptions{timeout: defaultTimeout}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}

	if cfg.baseURL == nil {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "WithBaseURL is required"}
	}
	baseURL, err := normalizeBaseURL(cfg.baseURL)
	if err != nil {
		return nil, err
	}
	if cfg.requestMiddleware != nil && cfg.tokenProvider != nil {
		return nil, &InvalidParameterError{
			Parameter: "WithRequestMiddleware",
			Reason:    "cannot be combined with WithTokenProvider",
		}
	}

	effectiveTimeout := cfg.timeout
	if cfg.httpClient != nil && !cfg.timeoutSet {
		effectiveTimeout = cfg.httpClient.Timeout
	}

	client := resty.New().
		SetBaseURL(baseURL.String()).
		SetTimeout(effectiveTimeout)
	// Resty skips its context timeout when the caller already set a deadline.
	// http.Client.Timeout is an additional bound, so the shorter deadline wins.
	client.Client().Timeout = effectiveTimeout
	if cfg.tlsConfig != nil {
		client.SetTLSClientConfig(cfg.tlsConfig)
	}
	if cfg.httpClient != nil {
		httpClient := client.Client()
		transport := cfg.httpClient.Transport
		if transport == nil {
			transport = http.DefaultTransport
		}
		httpClient.Transport = transport
		httpClient.Jar = cfg.httpClient.Jar
		httpClient.CheckRedirect = cfg.httpClient.CheckRedirect
	}
	if cfg.rt != nil {
		client.SetTransport(cfg.rt)
	}
	if len(cfg.headers) > 0 {
		client.SetHeaders(cfg.headers)
	}
	if cfg.userAgent != "" {
		client.SetHeader("User-Agent", cfg.userAgent)
	}
	if cfg.retryCount > 0 {
		client.SetRetryCount(cfg.retryCount).
			SetRetryDefaultConditions(true).
			SetRetryDelayStrategy(retryDelay).
			AddRetryConditions(retryableStatus)
	}

	operationTracer := tracer
	if cfg.tracerProvider != nil {
		operationTracer = cfg.tracerProvider.Tracer("github.com/dingdayu/go-viya")
	}
	result := &Client{
		baseURL:       baseURL.String(),
		timeout:       effectiveTimeout,
		client:        client,
		tokenProvider: cfg.tokenProvider,
		tracer:        operationTracer,
		logger:        cfg.logger,
	}

	switch {
	case cfg.requestMiddleware != nil:
		middleware := cfg.requestMiddleware
		client.SetRequestMiddlewares(
			resty.MiddlewareRequestCreate,
			func(_ *resty.Client, r *resty.Request) error {
				if r.RawRequest == nil {
					return fmt.Errorf("viya: request middleware requires a built HTTP request")
				}
				if err := middleware(r.RawRequest); err != nil {
					return err
				}
				// Resty derives the transport context from Request.Context().
				// Propagate context values or deadlines added by middleware.
				r.SetContext(r.RawRequest.Context())
				return nil
			},
		)
	case cfg.tokenProvider != nil:
		provider := cfg.tokenProvider
		client.SetRequestMiddlewares(
			func(_ *resty.Client, r *resty.Request) error {
				token, err := provider.Token(r.Context())
				if err != nil {
					return err
				}
				if token == "" {
					return ErrViyaAuthFailed
				}
				r.SetAuthScheme("Bearer").SetAuthToken(token)
				return nil
			},
			resty.MiddlewareRequestCreate,
		)
	}

	return result, nil
}

// NewClient creates a SAS Viya REST client bound to baseURL.
//
// Deprecated: use New, which returns configuration errors instead of panicking.
// The ctx parameter is ignored.
func NewClient(_ context.Context, opts ...Option) *Client {
	client, err := New(opts...)
	if err != nil {
		panic(err)
	}
	return client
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

func normalizeBaseURL(u *url.URL) (*url.URL, error) {
	if u == nil {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "must not be nil"}
	}
	if u.Opaque != "" {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "must be a hierarchical URL"}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "scheme must be http or https"}
	}
	if u.Host == "" {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "must include a host"}
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "must not include a query or fragment"}
	}

	normalized := *u
	normalized.Scheme = scheme
	normalized.Path = strings.TrimRight(normalized.Path, "/")
	normalized.RawPath = strings.TrimRight(normalized.RawPath, "/")
	return &normalized, nil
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
