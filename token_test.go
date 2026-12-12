package viya

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace/noop"
	"golang.org/x/oauth2"
)

func TestNewPasswordTokenProviderDefaultsOAuthClient(t *testing.T) {
	baseURL, _ := url.Parse("https://viya.example.com")
	provider, err := NewPasswordTokenProvider("user", "password", baseURL)
	if err != nil {
		t.Fatalf("NewPasswordTokenProvider() error = %v", err)
	}

	passwordProvider, ok := provider.(*PasswordTokenProvider)
	if !ok {
		t.Fatalf("provider type = %T, want *PasswordTokenProvider", provider)
	}
	if passwordProvider.clientID != defaultClientID {
		t.Fatalf("clientID = %q, want %q", passwordProvider.clientID, defaultClientID)
	}
	if passwordProvider.clientSecret != "" {
		t.Fatalf("clientSecret = %q, want empty", passwordProvider.clientSecret)
	}
}

func TestNewAuthCodeTokenProviderUsesOAuthClientProvider(t *testing.T) {
	baseURL, _ := url.Parse("https://viya.example.com")
	base, err := NewClientCredentialsTokenProvider("client-id", "client-secret", baseURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	provider, err := NewAuthCodeTokenProvider("auth-code", baseURL, WithOAuthClientProvider(base))
	if err != nil {
		t.Fatalf("NewAuthCodeTokenProvider() error = %v", err)
	}

	authCodeProvider, ok := provider.(*AuthCodeTokenProvider)
	if !ok {
		t.Fatalf("provider type = %T, want *AuthCodeTokenProvider", provider)
	}
	if authCodeProvider.baseURL != base.baseURL {
		t.Fatalf("baseURL = %q, want %q", authCodeProvider.baseURL, base.baseURL)
	}
	if authCodeProvider.clientID != base.clientID {
		t.Fatalf("clientID = %q, want %q", authCodeProvider.clientID, base.clientID)
	}
	if authCodeProvider.clientSecret != base.clientSecret {
		t.Fatalf("clientSecret = %q, want %q", authCodeProvider.clientSecret, base.clientSecret)
	}
}

func TestNewClientCredentialsTokenProviderRequiresSecret(t *testing.T) {
	baseURL, _ := url.Parse("https://viya.example.com")
	if _, err := NewClientCredentialsTokenProvider("client-id", "", baseURL); err == nil {
		t.Fatal("NewClientCredentialsTokenProvider() error = nil, want error")
	}
}

func TestClientCredentialsTokenProviderRefreshUsesCurrentContext(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/SASLogon/oauth/token"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got, want := r.FormValue("grant_type"), "client_credentials"; got != want {
			t.Errorf("grant_type = %q, want %q", got, want)
		}

		tokenNumber := atomic.AddInt32(&requests, 1)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"access_token": "token-" + strconv.FormatInt(int64(tokenNumber), 10),
			"token_type":   "bearer",
			"expires_in":   3600,
		}); err != nil {
			t.Errorf("encode token response: %v", err)
		}
	}))
	defer server.Close()

	serverURL, _ := url.Parse(server.URL)
	provider, err := NewClientCredentialsTokenProvider("client-id", "client-secret", serverURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	firstCtx, cancel := context.WithCancel(t.Context())
	token, err := provider.Token(firstCtx)
	if err != nil {
		t.Fatalf("Token(firstCtx) error = %v", err)
	}
	if token != "token-1" {
		t.Fatalf("Token(firstCtx) = %q, want token-1", token)
	}
	cancel()

	provider.mu.Lock()
	provider.token.Expiry = time.Now().Add(-time.Hour)
	provider.mu.Unlock()

	secondCtx, secondCancel := context.WithTimeout(t.Context(), time.Second)
	defer secondCancel()
	token, err = provider.Token(secondCtx)
	if err != nil {
		t.Fatalf("Token(secondCtx) error = %v", err)
	}
	if token != "token-2" {
		t.Fatalf("Token(secondCtx) = %q, want token-2", token)
	}
	if got := atomic.LoadInt32(&requests); got != 2 {
		t.Fatalf("token requests = %d, want 2", got)
	}
}

func TestClientCredentialsTokenConcurrentAccess(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"access_token": "concurrent-token",
			"token_type":   "bearer",
			"expires_in":   3600,
		}); err != nil {
			t.Errorf("encode token response: %v", err)
		}
	}))
	defer server.Close()

	serverURL, _ := url.Parse(server.URL)
	provider, err := NewClientCredentialsTokenProvider("client-id", "client-secret", serverURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			token, err := provider.Token(t.Context())
			if err != nil {
				t.Errorf("Token() error = %v", err)
			}
			if token != "concurrent-token" {
				t.Errorf("Token() = %q, want concurrent-token", token)
			}
		}()
	}
	wg.Wait()

	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("token requests = %d, want 1 (concurrent callers should share one token)", got)
	}
}

func TestNewAuthCodeTokenProviderAllowsEmptySecret(t *testing.T) {
	baseURL, _ := url.Parse("https://viya.example.com")
	provider, err := NewAuthCodeTokenProvider("auth-code", baseURL)
	if err != nil {
		t.Fatalf("NewAuthCodeTokenProvider() error = %v", err)
	}

	authCodeProvider, ok := provider.(*AuthCodeTokenProvider)
	if !ok {
		t.Fatalf("provider type = %T, want *AuthCodeTokenProvider", provider)
	}
	if authCodeProvider.clientSecret != "" {
		t.Fatalf("clientSecret = %q, want empty for a public client", authCodeProvider.clientSecret)
	}
}

func TestTokenProviderWrapsOAuthError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"bad secret"}`))
	}))
	defer server.Close()

	serverURL, _ := url.Parse(server.URL)
	provider, err := NewClientCredentialsTokenProvider("client-id", "client-secret", serverURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	_, err = provider.Token(t.Context())
	if err == nil {
		t.Fatal("Token() error = nil, want OAuth error")
	}
	if !errors.Is(err, ErrViyaAuthFailed) {
		t.Fatalf("errors.Is(err, ErrViyaAuthFailed) = false, err = %v", err)
	}

	var retrieveErr *oauth2.RetrieveError
	if !errors.As(err, &retrieveErr) {
		t.Fatalf("error = %T, want wrapped *oauth2.RetrieveError", err)
	}
	if retrieveErr.Response == nil || retrieveErr.Response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("RetrieveError status = %v, want 401", retrieveErr.Response)
	}
}

func TestTokenProviderHonorsCanceledContext(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	serverURL, _ := url.Parse(server.URL)
	provider, err := NewClientCredentialsTokenProvider("client-id", "client-secret", serverURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = provider.Token(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Token() error = %v, want context.Canceled", err)
	}
	if got := atomic.LoadInt32(&requests); got != 0 {
		t.Fatalf("token requests = %d, want 0", got)
	}
}

func TestConcurrentTokenWaitersSurviveInitiatorCancellation(t *testing.T) {
	var requests int32
	started := make(chan struct{})
	var once sync.Once

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&requests, 1)
		once.Do(func() { close(started) })
		time.Sleep(100 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"access_token": "shared-token",
			"token_type":   "bearer",
			"expires_in":   3600,
		}); err != nil {
			t.Errorf("encode token response: %v", err)
		}
	}))
	defer server.Close()

	serverURL, _ := url.Parse(server.URL)
	provider, err := NewClientCredentialsTokenProvider("client-id", "client-secret", serverURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	initiatorCtx, cancelInitiator := context.WithCancel(t.Context())
	initiatorResult := make(chan error, 1)
	go func() {
		_, err := provider.Token(initiatorCtx)
		initiatorResult <- err
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("token request did not start")
	}

	waiterResult := make(chan struct {
		token string
		err   error
	}, 1)
	go func() {
		token, err := provider.Token(t.Context())
		waiterResult <- struct {
			token string
			err   error
		}{token: token, err: err}
	}()

	cancelInitiator()

	select {
	case err := <-initiatorResult:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("initiator error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("initiator did not return after cancellation")
	}

	select {
	case result := <-waiterResult:
		if result.err != nil {
			t.Fatalf("waiter error = %v, want the shared token", result.err)
		}
		if result.token != "shared-token" {
			t.Fatalf("waiter token = %q, want shared-token", result.token)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiter did not receive the shared token")
	}

	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("token requests = %d, want 1", got)
	}
}

func TestPasswordTokenProviderToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.FormValue("grant_type"), "password"; got != want {
			t.Fatalf("grant_type = %q, want %q", got, want)
		}
		if got, want := r.FormValue("username"), "alice"; got != want {
			t.Fatalf("username = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"password-token","token_type":"bearer","expires_in":3600}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	provider, err := NewPasswordTokenProvider("alice", "secret", u, WithOAuthClient("client-id", "client-secret"))
	if err != nil {
		t.Fatalf("NewPasswordTokenProvider() error = %v", err)
	}

	token, err := provider.Token(t.Context())
	if err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	if got, want := token, "password-token"; got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
}

func TestAuthCodeTokenProviderToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.FormValue("grant_type"), "authorization_code"; got != want {
			t.Fatalf("grant_type = %q, want %q", got, want)
		}
		if got, want := r.FormValue("code"), "auth-code"; got != want {
			t.Fatalf("code = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"auth-code-token","token_type":"bearer","expires_in":3600}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	provider, err := NewAuthCodeTokenProvider("auth-code", u, WithOAuthClient("client-id", ""))
	if err != nil {
		t.Fatalf("NewAuthCodeTokenProvider() error = %v", err)
	}

	token, err := provider.Token(t.Context())
	if err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	if got, want := token, "auth-code-token"; got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
}

func TestTokenProviderWithTracerProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"traced-token","token_type":"bearer","expires_in":3600}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	provider, err := NewClientCredentialsTokenProviderWithOptions(
		"client-id",
		"client-secret",
		u,
		WithTokenTracerProvider(noop.NewTracerProvider()),
	)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}

	token, err := provider.Token(t.Context())
	if err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	if got, want := token, "traced-token"; got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
}
