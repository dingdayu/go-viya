// Package rest is the internal HTTP boundary for go-viya. It is the only
// package that imports Resty.
package rest

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	resty "resty.dev/v3"
)

const (
	retryBaseDelay = 100 * time.Millisecond
	retryMaxDelay  = 2 * time.Second
)

// Config configures the HTTP client.
type Config struct {
	BaseURL    *url.URL
	Timeout    time.Duration
	TimeoutSet bool
	Transport  http.RoundTripper
	TLSConfig  *tls.Config
	HTTPClient *http.Client
	Headers    map[string]string
	UserAgent  string
	RetryCount int
	Token      func(context.Context) (string, error)
	Middleware func(*http.Request) error
}

// Client executes API requests.
type Client struct {
	rc      *resty.Client
	timeout time.Duration
}

// Request describes one HTTP request.
type Request struct {
	Method      string
	Path        string
	Accept      string
	ContentType string
	IfMatch     string
	Body        any
	Result      any
	Headers     map[string]string
	Query       map[string]string
	Multipart   *Multipart
	RawBody     bool
	NoRedirect  bool
	NoRetry     bool
}

// Multipart describes a multipart request.
type Multipart struct {
	Fields      map[string]string
	Field       string
	FileName    string
	ContentType string
	Reader      io.Reader
}

// Response wraps a Resty response. Callers outside this package can use its
// promoted methods and fields without importing Resty.
type Response struct {
	*resty.Response
}

// New creates the internal HTTP client.
func New(cfg Config) *Client {
	timeout := cfg.Timeout
	if cfg.HTTPClient != nil && !cfg.TimeoutSet {
		timeout = cfg.HTTPClient.Timeout
	}

	rc := resty.New().
		SetBaseURL(cfg.BaseURL.String()).
		SetTimeout(timeout)
	rc.Client().Timeout = timeout
	if cfg.TLSConfig != nil {
		rc.SetTLSClientConfig(cfg.TLSConfig)
	}
	if cfg.HTTPClient != nil {
		httpClient := rc.Client()
		transport := cfg.HTTPClient.Transport
		if transport == nil {
			transport = http.DefaultTransport
		}
		httpClient.Transport = transport
		httpClient.Jar = cfg.HTTPClient.Jar
		httpClient.CheckRedirect = cfg.HTTPClient.CheckRedirect
	}
	if cfg.Transport != nil {
		rc.SetTransport(cfg.Transport)
	}
	if len(cfg.Headers) > 0 {
		rc.SetHeaders(cfg.Headers)
	}
	if cfg.UserAgent != "" {
		rc.SetHeader("User-Agent", cfg.UserAgent)
	}
	if cfg.RetryCount > 0 {
		rc.SetRetryCount(cfg.RetryCount).
			SetRetryDefaultConditions(true).
			SetRetryDelayStrategy(retryDelay).
			AddRetryConditions(retryableStatus)
	}

	switch {
	case cfg.Middleware != nil:
		rc.SetRequestMiddlewares(
			resty.MiddlewareRequestCreate,
			func(_ *resty.Client, r *resty.Request) error {
				if r.RawRequest == nil {
					return fmt.Errorf("viya: request middleware requires a built HTTP request")
				}
				if err := cfg.Middleware(r.RawRequest); err != nil {
					return err
				}
				r.SetContext(r.RawRequest.Context())
				return nil
			},
		)
	case cfg.Token != nil:
		rc.SetRequestMiddlewares(
			func(_ *resty.Client, r *resty.Request) error {
				token, err := cfg.Token(r.Context())
				if err != nil {
					return err
				}
				if token == "" {
					return fmt.Errorf("viya: empty access token")
				}
				r.SetAuthScheme("Bearer").SetAuthToken(token)
				return nil
			},
			resty.MiddlewareRequestCreate,
		)
	}

	return &Client{rc: rc, timeout: timeout}
}

// Do executes a request.
func (c *Client) Do(ctx context.Context, in Request) (*Response, error) {
	rc := c.rc
	if in.NoRedirect || in.NoRetry {
		rc = c.rc.Clone(ctx)
		if in.NoRedirect {
			rc.SetRedirectPolicy(resty.RedirectNoPolicy())
		}
		if in.NoRetry {
			rc.SetRetryCount(0)
		}
	}
	req := rc.R().SetContext(ctx)
	if in.Accept != "" {
		req.SetHeader("Accept", in.Accept)
	}
	if in.Result != nil {
		req.SetResult(in.Result)
	}
	if in.Body != nil {
		contentType := in.ContentType
		if contentType == "" {
			contentType = "application/json"
		}
		req.SetContentType(contentType).SetBody(in.Body)
	}
	if in.IfMatch != "" {
		req.SetHeader("If-Match", in.IfMatch)
	}
	for key, value := range in.Headers {
		req.SetHeader(key, value)
	}
	for key, value := range in.Query {
		req.SetQueryParam(key, value)
	}
	if in.Multipart != nil {
		if in.Multipart.Fields != nil {
			req.SetMultipartFormData(in.Multipart.Fields)
		}
		if in.Multipart.Reader != nil {
			req.SetMultipartField(
				in.Multipart.Field,
				in.Multipart.FileName,
				in.Multipart.ContentType,
				in.Multipart.Reader,
			)
		}
	}
	if in.RawBody {
		req.SetResponseDoNotParse(true)
	}

	resp, err := req.Execute(in.Method, in.Path)
	if resp != nil {
		if err != nil {
			return &Response{Response: resp}, err
		}
		return &Response{Response: resp}, nil
	}
	return nil, err
}

// Timeout returns the effective request timeout.
func (c *Client) Timeout() time.Duration {
	return c.timeout
}

// Transport returns the underlying transport.
func (c *Client) Transport() http.RoundTripper {
	return c.rc.Client().Transport
}

// Close releases idle connections and Resty resources.
func (c *Client) Close() error {
	if c == nil || c.rc == nil {
		return nil
	}
	if httpClient := c.rc.Client(); httpClient != nil {
		httpClient.CloseIdleConnections()
	}
	return c.rc.Close()
}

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

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}
