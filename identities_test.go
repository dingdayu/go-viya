package viya

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGetIdentitiesUsersReturnsUsers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/identities/users?limit=100"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"user-1","name":"Alice","providerId":"ldap","type":"user","state":"active"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	users, err := client.GetIdentitiesUsers(t.Context())
	if err != nil {
		t.Fatalf("GetIdentitiesUsers() error = %v", err)
	}
	if got, want := users.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if len(users.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(users.Items))
	}
	if got, want := users.Items[0].Name, "Alice"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
	if got, want := users.Items[0].ProviderID, "ldap"; got != want {
		t.Fatalf("ProviderID = %q, want %q", got, want)
	}
}

func TestGetIdentitiesUsersReturnsStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"unauthorized"}`, http.StatusUnauthorized)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	_, err = client.GetIdentitiesUsers(t.Context())
	if err == nil {
		t.Fatal("GetIdentitiesUsers() error = nil, want error")
	}
	requireAPIStatus(t, err, http.StatusUnauthorized)
}

func TestRefreshIdentitiesCache(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPost; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/identities/cache/refreshes"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	if err := client.RefreshIdentitiesCache(t.Context()); err != nil {
		t.Fatalf("RefreshIdentitiesCache() error = %v", err)
	}
}

func TestUpdateIdentitiesLDAPObjectFilter(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if got, want := r.URL.Query().Get("definitionName"), "sas.identities.providers.ldap.user"; got != want {
				t.Fatalf("definitionName = %q, want %q", got, want)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"objectFilter":"(old)","links":[{"rel":"update","method":"PUT","href":"/configuration/configurations/ldap","type":"application/json"}]}]}`))
		case http.MethodPut:
			if got, want := r.URL.Path, "/configuration/configurations/ldap"; got != want {
				t.Fatalf("path = %q, want %q", got, want)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			filter, _ := body["objectFilter"].(string)
			if !strings.Contains(filter, "sAMAccountName=alice") || !strings.Contains(filter, "sAMAccountName=bob") {
				t.Fatalf("objectFilter = %q, want both users", filter)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected method %q", r.Method)
		}
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	if err := client.UpdateIdentitiesLDAPObjectFilter(t.Context(), []string{"alice", "bob"}); err != nil {
		t.Fatalf("UpdateIdentitiesLDAPObjectFilter() error = %v", err)
	}
}

func TestGetIdentitiesGroups(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/identities/groups"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("limit"), "100"; got != want {
			t.Fatalf("limit = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"group-1","name":"Admins","providerId":"ldap"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	groups, err := client.GetIdentitiesGroups(t.Context())
	if err != nil {
		t.Fatalf("GetIdentitiesGroups() error = %v", err)
	}
	if len(groups.Items) != 1 || groups.Items[0].Name != "Admins" {
		t.Fatalf("Items = %#v, want Admins", groups.Items)
	}
	if got, want := groups.Items[0].ProviderID, "ldap"; got != want {
		t.Fatalf("ProviderID = %q, want %q", got, want)
	}
}

func TestGetIdentityGroup(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/identities/groups/group-1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"group-1","name":"Admins"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	group, err := client.GetIdentityGroup(t.Context(), "group-1")
	if err != nil {
		t.Fatalf("GetIdentityGroup() error = %v", err)
	}
	if got, want := group.Name, "Admins"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}
