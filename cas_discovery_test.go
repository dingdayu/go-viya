package viya

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestGetCASServersRequestsCollection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/casManagement/servers"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("limit"), "10"; got != want {
			t.Fatalf("limit = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Authorization"), "Bearer token-value"; got != want {
			t.Fatalf("Authorization = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"server-1","name":"cas-shared-default","description":"shared"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u), WithTokenProvider(staticTokenProvider("token-value")))

	servers, err := client.GetCASServers(t.Context(), ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("GetCASServers() error = %v", err)
	}
	if got, want := servers.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if got, want := servers.Items[0].Name, "cas-shared-default"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}

func TestGetCASTablesEscapesPathAndSetsPaging(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.RequestURI, "/casManagement/servers/server%201/caslibs/Public%20Data/tables?limit=25&start=5"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"name":"class","rowCount":19,"columnCount":5}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	tables, err := client.GetCASTables(t.Context(), "server 1", "Public Data", ListOptions{Start: 5, Limit: 25})
	if err != nil {
		t.Fatalf("GetCASTables() error = %v", err)
	}
	if got, want := tables.Items[0].RowCount, int64(19); got != want {
		t.Fatalf("RowCount = %d, want %d", got, want)
	}
}

func TestGetCASTableColumnsReturnsStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"missing"}`, http.StatusNotFound)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	_, err = client.GetCASTableColumns(t.Context(), "server-1", "Public", "missing", ListOptions{})
	if err == nil {
		t.Fatal("GetCASTableColumns() error = nil, want error")
	}
	requireAPIStatus(t, err, http.StatusNotFound)
}

func TestGetCASTableRowsUsesDataTablesAndRowSets(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.RequestURI)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.EscapedPath() {
		case "/dataTables/dataSources/cas~fs~server%201~fs~Public%20Data/tables/class%20table/columns":
			if got, want := r.URL.Query().Get("limit"), "1000"; got != want {
				t.Fatalf("column limit = %q, want %q", got, want)
			}
			_, _ = w.Write([]byte(`{"count":2,"items":[{"name":"Name","type":"string","index":0},{"name":"Age","type":"double","index":1}]}`))
		case "/rowSets/tables/cas~fs~server%201~fs~Public%20Data~fs~class%20table/rows":
			if got, want := r.URL.Query().Get("start"), "2"; got != want {
				t.Fatalf("row start = %q, want %q", got, want)
			}
			if got, want := r.URL.Query().Get("limit"), "3"; got != want {
				t.Fatalf("row limit = %q, want %q", got, want)
			}
			_, _ = w.Write([]byte(`{"count":1,"items":[{"cells":["Alice",13]}]}`))
		default:
			t.Fatalf("unexpected path %q", r.URL.EscapedPath())
		}
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	rows, err := client.GetCASTableRows(t.Context(), "server 1", "Public Data", "class table", ListOptions{Start: 2, Limit: 3})
	if err != nil {
		t.Fatalf("GetCASTableRows() error = %v", err)
	}
	if !reflect.DeepEqual(rows.Columns, []string{"Name", "Age"}) {
		t.Fatalf("Columns = %#v, want Name/Age", rows.Columns)
	}
	if got, want := rows.Rows[0]["Name"], any("Alice"); got != want {
		t.Fatalf("Name cell = %#v, want %#v", got, want)
	}
	if got, want := rows.Rows[0]["Age"], any(float64(13)); got != want {
		t.Fatalf("Age cell = %#v, want %#v", got, want)
	}
	if got, want := len(requests), 2; got != want {
		t.Fatalf("requests = %d, want %d", got, want)
	}
}

func TestGetCASLibs(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/casManagement/servers/server 1/caslibs"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"name":"Public"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	libs, err := client.GetCASLibs(t.Context(), "server 1", ListOptions{})
	if err != nil {
		t.Fatalf("GetCASLibs() error = %v", err)
	}
	if len(libs.Items) != 1 || libs.Items[0].Name != "Public" {
		t.Fatalf("Items = %#v, want Public", libs.Items)
	}
}

func TestGetCASTableInfo(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/casManagement/servers/server-1/caslibs/Public/tables/class"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"class","rowCount":19}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	table, err := client.GetCASTableInfo(t.Context(), "server-1", "Public", "class")
	if err != nil {
		t.Fatalf("GetCASTableInfo() error = %v", err)
	}
	if got, want := table.RowCount, int64(19); got != want {
		t.Fatalf("RowCount = %d, want %d", got, want)
	}
}

func TestGetCASLibInfo(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/casManagement/servers/server-1/caslibs/Public"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Public","type":"path"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	lib, err := client.GetCASLibInfo(t.Context(), "server-1", "Public")
	if err != nil {
		t.Fatalf("GetCASLibInfo() error = %v", err)
	}
	if got, want := lib.Name, "Public"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}
