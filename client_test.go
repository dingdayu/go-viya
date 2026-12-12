package viya

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

type staticTokenProvider string

func (p staticTokenProvider) Token(context.Context) (string, error) {
	return string(p), nil
}

func TestParseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{name: "valid URL", url: "https://viya.example.com", wantErr: false},
		{name: "valid URL with port", url: "https://viya.example.com:8443", wantErr: false},
		{name: "invalid URL", url: "://bad", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			opt, err := ParseURL(tt.url)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, opt)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, opt)
			}
		})
	}
}

func TestTokenURL(t *testing.T) {
	t.Parallel()

	baseURL, _ := url.Parse("https://viya.example.com")
	client := NewClient(context.Background(), WithBaseURL(baseURL))
	assert.Equal(t, "https://viya.example.com/SASLogon/oauth/token", client.TokenURL())
}

func TestTokenURLWithTrailingSlash(t *testing.T) {
	t.Parallel()

	baseURL, _ := url.Parse("https://viya.example.com/")
	client := NewClient(context.Background(), WithBaseURL(baseURL))
	assert.Equal(t, "https://viya.example.com/SASLogon/oauth/token", client.TokenURL())
}

func TestWithRoundTripper(t *testing.T) {
	t.Parallel()

	baseURL, _ := url.Parse("https://viya.example.com")
	client := NewClient(context.Background(), WithBaseURL(baseURL), WithRoundTripper(nil))
	assert.NotNil(t, client)
}

func TestNilOptions(t *testing.T) {
	t.Parallel()

	baseURL, _ := url.Parse("https://viya.example.com")
	client := NewClient(context.Background(), WithBaseURL(baseURL))
	assert.NotNil(t, client)
}

func TestNewClientSetsBearerAuthorizationHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("Authorization"), "Bearer token-value"; got != want {
			t.Fatalf("Authorization = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u), WithTokenProvider(staticTokenProvider("token-value")))

	resp, err := client.client.R().SetContext(t.Context()).Get("/")
	if err != nil {
		t.Fatalf("GET error = %v", err)
	}
	if resp.StatusCode() != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", resp.StatusCode(), http.StatusNoContent)
	}
}

func TestNewValidatesBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
	}{
		{name: "missing", url: ""},
		{name: "relative", url: "viya.example.com"},
		{name: "unsupported scheme", url: "ftp://viya.example.com"},
		{name: "missing host", url: "https:///viya"},
		{name: "query", url: "https://viya.example.com?x=1"},
		{name: "fragment", url: "https://viya.example.com#fragment"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			opts := []Option{}
			if tt.url != "" {
				u, err := url.Parse(tt.url)
				require.NoError(t, err)
				opts = append(opts, WithBaseURL(u))
			}
			_, err := New(opts...)
			assert.Error(t, err)
		})
	}
}

func TestNewNormalizesBaseURL(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("https://viya.example.com/viya/")
	require.NoError(t, err)

	client, err := New(WithBaseURL(u))
	require.NoError(t, err)
	assert.Equal(t, "https://viya.example.com/viya", client.baseURL)
}

func TestNewRequestMiddleware(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("X-Request-Middleware"), "applied"; got != want {
			t.Errorf("X-Request-Middleware = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("User-Agent"), "go-viya-test"; got != want {
			t.Errorf("User-Agent = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("X-Default"), "yes"; got != want {
			t.Errorf("X-Default = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	client, err := New(
		WithBaseURL(u),
		WithUserAgent("go-viya-test"),
		WithHeaders(map[string]string{"X-Default": "yes"}),
		WithRequestMiddleware(func(req *http.Request) error {
			req.Header.Set("X-Request-Middleware", "applied")
			return nil
		}),
	)
	require.NoError(t, err)

	if _, err := client.GetBatchContexts(t.Context()); err != nil {
		t.Fatalf("GetBatchContexts() error = %v", err)
	}
}

type testContextKey string

type contextRoundTripper struct{}

func (contextRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if got := req.Context().Value(testContextKey("middleware")); got != "value" {
		return nil, fmt.Errorf("middleware context value = %v, want value", got)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
	}, nil
}

func TestRequestMiddlewareContextIsPreserved(t *testing.T) {
	t.Parallel()

	client, err := New(
		WithBaseURL(&url.URL{Scheme: "https", Host: "viya.example.com"}),
		WithRoundTripper(contextRoundTripper{}),
		WithRequestMiddleware(func(req *http.Request) error {
			*req = *req.WithContext(context.WithValue(req.Context(), testContextKey("middleware"), "value"))
			return nil
		}),
	)
	require.NoError(t, err)

	if _, err := client.GetBatchContexts(t.Context()); err != nil {
		t.Fatalf("GetBatchContexts() error = %v", err)
	}
}

func TestNewPreservesEscapedBasePath(t *testing.T) {
	t.Parallel()

	u, err := url.Parse("https://viya.example.com/tenant%2Fname/")
	require.NoError(t, err)

	client, err := New(WithBaseURL(u))
	require.NoError(t, err)
	assert.Equal(t, "https://viya.example.com/tenant%2Fname", client.baseURL)
}

func TestWithTracerProvider(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	client, err := New(
		WithBaseURL(u),
		WithTracerProvider(noop.NewTracerProvider()),
	)
	require.NoError(t, err)

	if _, err := client.GetBatchContexts(t.Context()); err != nil {
		t.Fatalf("GetBatchContexts() error = %v", err)
	}
}

func TestWithTLSConfig(t *testing.T) {
	t.Parallel()

	client, err := New(
		WithBaseURL(&url.URL{Scheme: "https", Host: "viya.example.com"}),
		WithTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12}),
	)
	require.NoError(t, err)
	assert.NotNil(t, client)
}

type countingRoundTripper struct {
	calls int
}

func (rt *countingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	rt.calls++
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
	}, nil
}

func TestWithHTTPClient(t *testing.T) {
	t.Parallel()

	rt := &countingRoundTripper{}
	httpClient := &http.Client{Transport: rt, Timeout: 5 * time.Second}
	client, err := New(
		WithBaseURL(&url.URL{Scheme: "https", Host: "viya.example.com"}),
		WithHTTPClient(httpClient),
	)
	require.NoError(t, err)
	assert.Equal(t, 5*time.Second, client.timeout)

	if _, err := client.GetBatchContexts(t.Context()); err != nil {
		t.Fatalf("GetBatchContexts() error = %v", err)
	}
	assert.Equal(t, 1, rt.calls)
}

func TestWithTimeoutOverridesHTTPClientTimeout(t *testing.T) {
	t.Parallel()

	client, err := New(
		WithBaseURL(&url.URL{Scheme: "https", Host: "viya.example.com"}),
		WithHTTPClient(&http.Client{Timeout: 5 * time.Second}),
		WithTimeout(time.Second),
	)
	require.NoError(t, err)
	assert.Equal(t, time.Second, client.timeout)
}

func TestWithHTTPClientUsesDefaultTransportWhenNil(t *testing.T) {
	t.Parallel()

	client, err := New(
		WithBaseURL(&url.URL{Scheme: "https", Host: "viya.example.com"}),
		WithHTTPClient(&http.Client{}),
	)
	require.NoError(t, err)
	if got := client.client.Client().Transport; got != http.DefaultTransport {
		t.Fatalf("Transport = %T, want http.DefaultTransport", got)
	}
}

func TestWithLoggerLogsSanitizedFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", AcceptSASError)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"internal details","error":{"code":"serverError"}}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client, err := New(WithBaseURL(u), WithLogger(logger))
	require.NoError(t, err)

	if _, err := client.GetBatchContexts(t.Context()); err == nil {
		t.Fatal("GetBatchContexts() error = nil, want API error")
	}

	output := logs.String()
	for _, want := range []string{"operation=GetBatchContexts", "status=500", "code=serverError"} {
		if !strings.Contains(output, want) {
			t.Fatalf("logs = %q, want %q", output, want)
		}
	}
	if strings.Contains(output, "internal details") {
		t.Fatalf("logs contain response body: %q", output)
	}
}
