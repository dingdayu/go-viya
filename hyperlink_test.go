package viya

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestResolve(t *testing.T) {
	t.Parallel()

	base, err := url.Parse("https://viya.example.com/viya")
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(base))

	tests := []struct {
		name    string
		href    string
		want    string
		wantErr bool
	}{
		{name: "absolute path keeps base prefix", href: "/files/files/abc", want: "https://viya.example.com/viya/files/files/abc"},
		{name: "relative path", href: "files/abc", want: "https://viya.example.com/viya/files/abc"},
		{name: "same origin absolute", href: "https://viya.example.com/files/abc", want: "https://viya.example.com/files/abc"},
		{name: "scheme relative same origin", href: "//viya.example.com/files/abc", want: "https://viya.example.com/files/abc"},
		{name: "escaped path", href: "/files/files/a%2Fb", want: "https://viya.example.com/viya/files/files/a%2Fb"},
		{name: "escaped traversal stays encoded", href: "/files/files/a%2F..%2Fother", want: "https://viya.example.com/viya/files/files/a%2F..%2Fother"},
		{name: "cross origin", href: "https://evil.example/files/abc", wantErr: true},
		{name: "scheme relative cross origin", href: "//evil.example/files/abc", wantErr: true},
		{name: "scheme mismatch", href: "http://viya.example.com/files/abc", wantErr: true},
		{name: "user info", href: "https://user:pass@viya.example.com/files/abc", wantErr: true},
		{name: "empty", href: " ", wantErr: true},
		{name: "non-http scheme", href: "javascript:alert(1)", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := client.Resolve(tt.href)
			if tt.wantErr {
				if !errors.Is(err, ErrUnsafeLink) {
					t.Fatalf("Resolve(%q) error = %v, want ErrUnsafeLink", tt.href, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve(%q) error = %v", tt.href, err)
			}
			if got.String() != tt.want {
				t.Fatalf("Resolve(%q) = %q, want %q", tt.href, got, tt.want)
			}
		})
	}
}

func TestAllowedLinkMethod(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		http.MethodGet:     true,
		http.MethodPost:    true,
		http.MethodPut:     true,
		http.MethodPatch:   true,
		http.MethodDelete:  true,
		http.MethodHead:    true,
		http.MethodTrace:   false,
		http.MethodConnect: false,
		"":                 false,
	}

	for method, want := range tests {
		if got := allowedLinkMethod(method); got != want {
			t.Errorf("allowedLinkMethod(%q) = %v, want %v", method, got, want)
		}
	}
}

func TestPatchIdentitiesLDAPUserRejectsUnsafeLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		href   string
		method string
	}{
		{name: "cross origin", href: "https://evil.example/update", method: http.MethodPut},
		{name: "unsafe method", href: "/update", method: http.MethodTrace},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if got, want := r.URL.Path, "/configuration/configurations"; got != want {
					t.Errorf("path = %q, want %q", got, want)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"items":[{"objectFilter":"(x)","links":[{"rel":"update","method":"` + tt.method + `","href":"` + tt.href + `","type":"application/json"}]}]}`))
			}))
			defer server.Close()

			u, err := url.Parse(server.URL)
			if err != nil {
				t.Fatalf("url.Parse() error = %v", err)
			}
			client := NewClient(t.Context(), WithBaseURL(u))

			err = client.PatchIdentitiesLDAPUser(t.Context(), map[string]any{"objectFilter": "(x)"})
			if !errors.Is(err, ErrUnsafeLink) {
				t.Fatalf("PatchIdentitiesLDAPUser() error = %v, want ErrUnsafeLink", err)
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("requests = %d, want only the configuration lookup", got)
			}
		})
	}
}

func TestGetJobExecutionJobLogRejectsCrossOriginHref(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/jobExecution/jobs/job-1"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","results":{"main.log":"https://evil.example/log"}}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	_, err = client.GetJobExecutionJobLog(t.Context(), "job-1")
	if !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("GetJobExecutionJobLog() error = %v, want ErrUnsafeLink", err)
	}
}
