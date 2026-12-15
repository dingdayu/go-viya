package viya

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestEnterpriseCACoversOAuthTokenAndAPICalls(t *testing.T) {
	var tokenCalls, apiCalls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SASLogon/oauth/token":
			tokenCalls++
			if got, want := r.Header.Get("Authorization"), "Basic Y2xpZW50OnNlY3JldA=="; got != want {
				t.Fatalf("token Authorization = %q, want %q", got, want)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"test-token","token_type":"Bearer","expires_in":3600}`))
		case "/identities/users/@currentUser":
			apiCalls++
			if got, want := r.Header.Get("Authorization"), "Bearer test-token"; got != want {
				t.Fatalf("API Authorization = %q, want %q", got, want)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"alice","name":"Alice"}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	baseURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	// Without the CA the token request must fail; TLS verification is never
	// silently disabled.
	untrusted, err := NewClientCredentialsTokenProvider("client", "secret", baseURL)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProvider() error = %v", err)
	}
	if _, err := untrusted.Token(t.Context()); err == nil {
		t.Fatal("token request without the enterprise CA succeeded, want TLS verification failure")
	}
	if tokenCalls != 0 {
		t.Fatalf("token endpoint was reached without a trusted CA (%d calls)", tokenCalls)
	}

	serverClient := server.Client()
	transport, ok := serverClient.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil {
		t.Fatal("httptest client transport does not expose a TLS config")
	}
	if transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("test transport disables TLS verification")
	}
	rootCAs := transport.TLSClientConfig.RootCAs

	provider, err := NewClientCredentialsTokenProviderWithOptions(
		"client", "secret", baseURL,
		WithTokenHTTPClient(serverClient),
	)
	if err != nil {
		t.Fatalf("NewClientCredentialsTokenProviderWithOptions() error = %v", err)
	}

	client, err := New(WithBaseURL(baseURL), WithTokenProvider(provider), WithTLSConfig(&tls.Config{RootCAs: rootCAs, MinVersion: tls.VersionTLS12}))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	user, err := client.GetCurrentIdentityUser(t.Context())
	if err != nil {
		t.Fatalf("GetCurrentIdentityUser() error = %v", err)
	}
	if user.ID != "alice" {
		t.Fatalf("identity = %#v, want alice", user)
	}
	if tokenCalls != 1 || apiCalls != 1 {
		t.Fatalf("tokenCalls=%d apiCalls=%d, want 1 and 1", tokenCalls, apiCalls)
	}
}

func TestGetCurrentIdentityUserUsesCurrentUserResource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/identities/users/@currentUser"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"alice","name":"Alice"}`))
	}))
	defer server.Close()

	baseURL, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(baseURL))
	user, err := client.GetCurrentIdentityUser(t.Context())
	if err != nil {
		t.Fatalf("GetCurrentIdentityUser() error = %v", err)
	}
	if user.ID != "alice" {
		t.Fatalf("identity = %#v", user)
	}
}
