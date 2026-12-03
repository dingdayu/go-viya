package viya

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestGetConfigurationReturnsBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("definitionName"), "test.definition"; got != want {
			t.Fatalf("definitionName = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":1,"count":1,"items":[{"name":"test"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	config, err := client.GetConfiguration(t.Context(), "test.definition")
	if err != nil {
		t.Fatalf("GetConfiguration() error = %v", err)
	}
	if got, want := config.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if len(config.Items) != 1 || config.Items[0]["name"] != "test" {
		t.Fatalf("Items = %#v, want one item named test", config.Items)
	}
}

func TestGetConfigurationInvalidDefinition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	_, err = client.GetConfiguration(t.Context(), "missing")
	if err == nil {
		t.Fatal("GetConfiguration() error = nil, want an API error")
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("GetConfiguration() error = %T, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("status code = %d, want %d", apiErr.StatusCode, http.StatusNotFound)
	}
	if !IsNotFound(err) {
		t.Fatalf("IsNotFound(%v) = false, want true", err)
	}
}
