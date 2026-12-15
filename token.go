package viya

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
	"golang.org/x/sync/singleflight"
)

const (
	defaultClientID     = "go-viya"
	tokenRefreshTimeout = 30 * time.Second
)

// ErrViyaAuthFailed is returned when SAS Viya authentication cannot produce a bearer token.
var ErrViyaAuthFailed = errors.New("viya authentication failed")

// InvalidParameterError is returned when required parameters are missing or invalid.
type InvalidParameterError struct {
	Parameter string
	Reason    string
}

func (e *InvalidParameterError) Error() string {
	return fmt.Sprintf("invalid parameter %s: %s", e.Parameter, e.Reason)
}

// ErrInvalidParameter is kept as a deprecated alias for InvalidParameterError.
//
// Deprecated: use InvalidParameterError.
type ErrInvalidParameter = InvalidParameterError

// TokenProvider supplies bearer tokens for authenticated SAS Viya requests.
//
// Implementations may use SAS Logon OAuth2 grants, cached tokens, or an external
// credential source. Implementations should honor ctx cancellation where possible.
// In distributed services, implement this interface with your own shared cache,
// secret storage, refresh-token rotation, and cross-instance locking strategy.
// This package intentionally consumes only bearer access tokens and does not
// expose refresh tokens.
// SAS Logon API reference:
// https://developer.sas.com/rest-apis/SASLogon
type TokenProvider interface {
	Token(ctx context.Context) (string, error)
}

type tokenProviderOptions struct {
	baseURL        *url.URL
	clientID       string
	clientSecret   string
	tracerProvider trace.TracerProvider
	httpClient     *http.Client
}

// TokenProviderOption configures token providers that use SAS Logon OAuth2 clients.
type TokenProviderOption func(*tokenProviderOptions)

// WithOAuthClient configures the OAuth2 client used by password and authorization-code flows.
//
// clientSecret is optional for public clients.
func WithOAuthClient(clientID, clientSecret string) TokenProviderOption {
	return func(o *tokenProviderOptions) {
		o.clientID = clientID
		o.clientSecret = clientSecret
	}
}

// WithOAuthClientProvider reuses base URL and OAuth2 client settings from an
// existing ClientCredentialsTokenProvider.
func WithOAuthClientProvider(provider *ClientCredentialsTokenProvider) TokenProviderOption {
	return func(o *tokenProviderOptions) {
		if provider == nil {
			return
		}
		o.baseURL = provider.baseURL
		o.clientID = provider.clientID
		o.clientSecret = provider.clientSecret
	}
}

// WithTokenTracerProvider sets the OpenTelemetry tracer provider used by token
// provider spans. The package-level provider is used when this option is not
// set.
func WithTokenTracerProvider(provider trace.TracerProvider) TokenProviderOption {
	return func(o *tokenProviderOptions) {
		o.tracerProvider = provider
	}
}

// WithTokenHTTPClient sets the HTTP client used by SAS Logon token requests.
//
// Use it when the token endpoint requires the same enterprise CA bundle,
// proxy, or transport settings as the Viya API client. The client is passed to
// golang.org/x/oauth2 through the request context; TLS verification is never
// disabled by this option.
func WithTokenHTTPClient(client *http.Client) TokenProviderOption {
	return func(o *tokenProviderOptions) {
		o.httpClient = client
	}
}

// ClientCredentialsTokenProvider provides bearer tokens using the OAuth2 client credentials flow.
//
// It is also used as the shared credential holder by Password/AuthCode providers.
type ClientCredentialsTokenProvider struct {
	baseURL      *url.URL
	clientID     string
	clientSecret string
	httpClient   *http.Client

	mu      sync.Mutex
	token   *oauth2.Token
	refresh singleflight.Group
	tracer  trace.Tracer
}

// tokenContext attaches the provider's HTTP client so golang.org/x/oauth2 uses
// it for the token request.
func (p *ClientCredentialsTokenProvider) tokenContext(ctx context.Context) context.Context {
	if p == nil || p.httpClient == nil {
		return ctx
	}
	return context.WithValue(ctx, oauth2.HTTPClient, p.httpClient)
}

func (p *ClientCredentialsTokenProvider) tokenURL() string {
	return p.baseURL.String() + "/SASLogon/oauth/token"
}

// Token returns a bearer token from SAS Logon, refreshing the cached token as needed.
func (p *ClientCredentialsTokenProvider) Token(ctx context.Context) (string, error) {
	ctx, span := p.tracer.Start(ctx, "ClientCredentialsTokenProvider.Token")
	defer span.End()

	tok, cached, err := p.obtainToken(ctx, func(ctx context.Context, _ *oauth2.Token) (*oauth2.Token, error) {
		oauthCfg := &clientcredentials.Config{
			ClientID:     p.clientID,
			ClientSecret: p.clientSecret,
			TokenURL:     p.tokenURL(),
			AuthStyle:    oauth2.AuthStyleAutoDetect,
		}
		return oauthCfg.Token(p.tokenContext(ctx))
	})
	return p.tokenResult(span, "ClientCredentialsTokenProvider.Token", tok, cached, err)
}

// obtainToken returns the cached token, or refreshes it once across concurrent
// callers. fetch must not be called while holding p.mu.
func (p *ClientCredentialsTokenProvider) obtainToken(
	ctx context.Context,
	fetch func(context.Context, *oauth2.Token) (*oauth2.Token, error),
) (*oauth2.Token, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}

	p.mu.Lock()
	if p.token.Valid() {
		tok := p.token
		p.mu.Unlock()
		return tok, true, nil
	}
	p.mu.Unlock()

	result := p.refresh.DoChan("token", func() (any, error) {
		// Detach the shared refresh from the initiating caller so one canceled
		// request does not fail every waiter. The refresh still has its own
		// bound and preserves context values for tracing.
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tokenRefreshTimeout)
		defer cancel()

		p.mu.Lock()
		current := p.token
		if current.Valid() {
			p.mu.Unlock()
			return current, nil
		}
		p.mu.Unlock()

		tok, err := fetch(refreshCtx, current)
		if err != nil {
			return nil, err
		}
		if tok == nil || tok.AccessToken == "" {
			return nil, ErrViyaAuthFailed
		}

		p.mu.Lock()
		p.token = tok
		p.mu.Unlock()
		return tok, nil
	})

	select {
	case <-ctx.Done():
		return nil, false, ctx.Err()
	case res := <-result:
		if res.Err != nil {
			return nil, false, res.Err
		}
		tok, ok := res.Val.(*oauth2.Token)
		if !ok || tok == nil {
			return nil, false, ErrViyaAuthFailed
		}
		return tok, false, nil
	}
}

func (p *ClientCredentialsTokenProvider) tokenResult(
	span trace.Span,
	operation string,
	tok *oauth2.Token,
	cached bool,
	err error,
) (string, error) {
	if cached {
		span.SetAttributes(attribute.Bool("token.cached", true))
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		span.RecordError(transportSpanError(operation, err))
		return "", err
	}
	if err != nil {
		if errors.Is(err, ErrViyaAuthFailed) {
			span.RecordError(ErrViyaAuthFailed)
			return "", ErrViyaAuthFailed
		}
		span.RecordError(transportSpanError(operation, err))
		return "", fmt.Errorf("%w: %w", ErrViyaAuthFailed, err)
	}

	return tok.AccessToken, nil
}

// PasswordTokenProvider provides bearer tokens using the OAuth2 password flow.
//
// This flow requires SAS Logon to allow password grants for the configured OAuth client.
type PasswordTokenProvider struct {
	*ClientCredentialsTokenProvider
	username string
	password string
}

// Token returns a bearer token for the configured username and password, refreshing the cached token as needed.
func (p *PasswordTokenProvider) Token(ctx context.Context) (string, error) {
	ctx, span := p.tracer.Start(ctx, "PasswordTokenProvider.Token")
	defer span.End()

	tok, cached, err := p.obtainToken(ctx, func(ctx context.Context, current *oauth2.Token) (*oauth2.Token, error) {
		conf := &oauth2.Config{
			ClientID:     p.clientID,
			ClientSecret: p.clientSecret,
			Endpoint: oauth2.Endpoint{
				TokenURL:  p.tokenURL(),
				AuthStyle: oauth2.AuthStyleInParams,
			},
		}
		if current == nil {
			return conf.PasswordCredentialsToken(p.tokenContext(ctx), p.username, p.password)
		}
		return conf.TokenSource(p.tokenContext(ctx), current).Token()
	})
	return p.tokenResult(span, "PasswordTokenProvider.Token", tok, cached, err)
}

// AuthCodeTokenProvider provides bearer tokens using the OAuth2 authorization code flow.
type AuthCodeTokenProvider struct {
	*ClientCredentialsTokenProvider
	code string
}

// Token exchanges the configured authorization code for a bearer token, then refreshes the cached token as needed.
func (p *AuthCodeTokenProvider) Token(ctx context.Context) (string, error) {
	ctx, span := p.tracer.Start(ctx, "AuthCodeTokenProvider.Token")
	defer span.End()

	tok, cached, err := p.obtainToken(ctx, func(ctx context.Context, current *oauth2.Token) (*oauth2.Token, error) {
		conf := &oauth2.Config{
			ClientID:     p.clientID,
			ClientSecret: p.clientSecret,
			Endpoint: oauth2.Endpoint{
				TokenURL:  p.tokenURL(),
				AuthStyle: oauth2.AuthStyleInParams,
			},
		}
		if current == nil {
			return conf.Exchange(p.tokenContext(ctx), p.code)
		}
		return conf.TokenSource(p.tokenContext(ctx), current).Token()
	})
	return p.tokenResult(span, "AuthCodeTokenProvider.Token", tok, cached, err)
}

func newCredentialBase(options tokenProviderOptions, requireSecret bool) (*ClientCredentialsTokenProvider, error) {
	baseURL := options.baseURL
	clientID := options.clientID
	clientSecret := options.clientSecret

	if baseURL == nil {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "must not be nil"}
	}
	if clientID == "" {
		clientID = defaultClientID
	}
	if requireSecret && clientSecret == "" {
		return nil, &InvalidParameterError{Parameter: "clientSecret", Reason: "must not be empty for client credentials flow"}
	}

	tokenTracer := tracer
	if options.tracerProvider != nil {
		tokenTracer = options.tracerProvider.Tracer("github.com/dingdayu/go-viya")
	}

	return &ClientCredentialsTokenProvider{
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		tracer:       tokenTracer,
		httpClient:   options.httpClient,
	}, nil
}

// NewPasswordTokenProvider creates a token provider that authenticates with username and password.
func NewPasswordTokenProvider(username, password string, baseURL *url.URL, opts ...TokenProviderOption) (TokenProvider, error) {
	if username == "" {
		return nil, &InvalidParameterError{Parameter: "username", Reason: "must not be empty"}
	}
	if password == "" {
		return nil, &InvalidParameterError{Parameter: "password", Reason: "must not be empty"}
	}

	options := tokenProviderOptions{
		baseURL:  baseURL,
		clientID: defaultClientID,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	base, err := newCredentialBase(options, false)
	if err != nil {
		return nil, err
	}

	return &PasswordTokenProvider{
		ClientCredentialsTokenProvider: base,
		username:                       username,
		password:                       password,
	}, nil
}

// NewAuthCodeTokenProvider creates a token provider that exchanges an OAuth2 authorization code.
func NewAuthCodeTokenProvider(code string, baseURL *url.URL, opts ...TokenProviderOption) (TokenProvider, error) {
	if code == "" {
		return nil, &InvalidParameterError{Parameter: "code", Reason: "must not be empty"}
	}
	if baseURL == nil {
		return nil, &InvalidParameterError{Parameter: "baseURL", Reason: "must not be nil"}
	}

	options := tokenProviderOptions{
		baseURL:  baseURL,
		clientID: defaultClientID,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	base, err := newCredentialBase(options, false)
	if err != nil {
		return nil, err
	}

	return &AuthCodeTokenProvider{
		ClientCredentialsTokenProvider: base,
		code:                           code,
	}, nil
}

// NewClientCredentialsTokenProvider creates a token provider for service-to-service authentication.
func NewClientCredentialsTokenProvider(clientID, clientSecret string, baseURL *url.URL) (*ClientCredentialsTokenProvider, error) {
	return NewClientCredentialsTokenProviderWithOptions(clientID, clientSecret, baseURL)
}

// NewClientCredentialsTokenProviderWithOptions creates a client-credentials
// provider with additional token-provider options, such as a custom tracer.
func NewClientCredentialsTokenProviderWithOptions(clientID, clientSecret string, baseURL *url.URL, opts ...TokenProviderOption) (*ClientCredentialsTokenProvider, error) {
	options := tokenProviderOptions{
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	return newCredentialBase(options, true)
}
