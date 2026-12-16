package viya

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func newPageContractClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(WithBaseURL(base))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func collectBatchIDs(t *testing.T, seq func(func(BatchJob, error) bool)) ([]string, error) {
	t.Helper()
	var ids []string
	var iterErr error
	for job, err := range seq {
		if err != nil {
			iterErr = err
			break
		}
		ids = append(ids, job.ID)
	}
	return ids, iterErr
}

func TestListAllShortPageWithCountContinuesUntilComplete(t *testing.T) {
	t.Parallel()
	var (
		mu       sync.Mutex
		requests []string
	)
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.RawQuery)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		start := r.URL.Query().Get("start")
		switch start {
		case "":
			_, _ = w.Write([]byte(`{"count":5,"limit":2,"items":[{"id":"job-1"}]}`))
		case "1":
			_, _ = w.Write([]byte(`{"count":5,"limit":2,"items":[{"id":"job-2"},{"id":"job-3"}]}`))
		case "3":
			_, _ = w.Write([]byte(`{"count":5,"limit":2,"items":[{"id":"job-4"},{"id":"job-5"}]}`))
		default:
			t.Fatalf("unexpected start %q", start)
		}
	}))

	seq := ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2})
	ids, err := collectBatchIDs(t, seq)
	if err != nil {
		t.Fatalf("ListAll() error = %v", err)
	}
	if got, want := strings.Join(ids, ","), "job-1,job-2,job-3,job-4,job-5"; got != want {
		t.Fatalf("ids = %q, want %q", got, want)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatalf("requests = %v, want 3 pages", requests)
	}
	if requests[1] != "limit=2&start=1" || requests[2] != "limit=2&start=3" {
		t.Fatalf("requests = %v, want starts advancing by items returned", requests)
	}
}

func TestListAllShortPageWithoutCountOrNextIsIncomplete(t *testing.T) {
	t.Parallel()
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"limit":2,"items":[{"id":"job-1"}]}`))
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
	if len(ids) != 1 || ids[0] != "job-1" {
		t.Fatalf("ids = %v, want partial item job-1", ids)
	}
	if !errors.Is(err, ErrListIncomplete) {
		t.Fatalf("error = %v, want ErrListIncomplete", err)
	}
	var incomplete *IncompleteListError
	if !errors.As(err, &incomplete) || incomplete.ItemsRead != 1 {
		t.Fatalf("error = %#v, want IncompleteListError with ItemsRead=1", err)
	}
}

func TestListAllFollowsTrustedNextLinkForShortPage(t *testing.T) {
	t.Parallel()
	var requests []string
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("start") == "" {
			_, _ = w.Write([]byte(`{"limit":2,"items":[{"id":"job-1"}],"links":[{"rel":"next","method":"GET","href":"/batch/jobs?start=1&limit=2"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":2,"start":1,"limit":2,"items":[{"id":"job-2"}]}`))
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
	if err != nil || strings.Join(ids, ",") != "job-1,job-2" {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
	if len(requests) != 2 || requests[1] != "/batch/jobs?start=1&limit=2" {
		t.Fatalf("requests = %v", requests)
	}
}

func TestListAllRejectsCrossOriginNextLink(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"limit":2,"items":[{"id":"job-1"}],"links":[{"rel":"next","href":"https://evil.example/batch/jobs?start=1"}]}`))
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
	if len(ids) != 1 {
		t.Fatalf("ids = %v, want partial item", ids)
	}
	if !errors.Is(err, ErrListIncomplete) || !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("error = %v, want ErrListIncomplete wrapping ErrUnsafeLink", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestListAllDetectsDuplicatePages(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":4,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}]}`))
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
	if strings.Join(ids, ",") != "job-1,job-2" {
		t.Fatalf("ids = %v, want one page before duplicate detection", ids)
	}
	if !errors.Is(err, ErrListIncomplete) {
		t.Fatalf("error = %v, want ErrListIncomplete", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (duplicate detected instead of looping)", calls.Load())
	}
}

func TestListAllEmptyPageBeforeCountIsIncomplete(t *testing.T) {
	t.Parallel()
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":3,"start":0,"limit":2,"items":[]}`))
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
	if len(ids) != 0 || !errors.Is(err, ErrListIncomplete) {
		t.Fatalf("ids = %v, err = %v, want empty partial failure", ids, err)
	}
}

func TestListAllSupportsServerReducedPageSize(t *testing.T) {
	t.Parallel()
	var requests []string
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("start") {
		case "":
			_, _ = w.Write([]byte(`{"count":5,"start":0,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}]}`))
		case "2":
			_, _ = w.Write([]byte(`{"count":5,"start":2,"limit":2,"items":[{"id":"job-3"},{"id":"job-4"}]}`))
		case "4":
			_, _ = w.Write([]byte(`{"count":5,"start":4,"limit":2,"items":[{"id":"job-5"}]}`))
		default:
			t.Fatalf("unexpected query %q", r.URL.RawQuery)
		}
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 100}))
	if err != nil || strings.Join(ids, ",") != "job-1,job-2,job-3,job-4,job-5" {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
	if len(requests) != 3 {
		t.Fatalf("requests = %v, want 3", requests)
	}
	if !strings.Contains(requests[1], "limit=2") || !strings.Contains(requests[1], "start=2") {
		t.Fatalf("second query = %q, want reduced limit=2 and start=2", requests[1])
	}
}

func TestListAllCancellationAndEarlyStop(t *testing.T) {
	t.Parallel()
	t.Run("cancel after partial items", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":3,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}]}`))
		}))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var ids []string
		var iterErr error
		for job, err := range ListAll[BatchJob](ctx, client, "/batch/jobs", ListOptions{Limit: 2}) {
			if err != nil {
				iterErr = err
				break
			}
			ids = append(ids, job.ID)
			if len(ids) == 1 {
				cancel()
			}
		}
		if strings.Join(ids, ",") != "job-1" {
			// The second item from the same page may already be yielded before
			// the next loop iteration checks context cancellation.
			if strings.Join(ids, ",") != "job-1,job-2" {
				t.Fatalf("ids = %v", ids)
			}
		}
		if !errors.Is(iterErr, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", iterErr)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})

	t.Run("caller stops early", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":10,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}]}`))
		}))
		for job, err := range ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}) {
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if job.ID == "job-1" {
				break
			}
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})
}

func TestListAllComputePathShortPageContinues(t *testing.T) {
	t.Parallel()
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compute/sessions/session-1/jobs" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("start") {
		case "":
			_, _ = w.Write([]byte(`{"count":2,"limit":2,"items":[{"id":"job-1"}]}`))
		default:
			_, _ = w.Write([]byte(`{"count":2,"limit":2,"items":[{"id":"job-2"}]}`))
		}
	}))
	var ids []string
	var iterErr error
	for job, err := range ListAll[ComputeJob](context.Background(), client, "/compute/sessions/session-1/jobs", ListOptions{Limit: 2}) {
		if err != nil {
			iterErr = err
			break
		}
		ids = append(ids, job.ID)
	}
	if iterErr != nil || strings.Join(ids, ",") != "job-1,job-2" {
		t.Fatalf("ids = %v, err = %v", ids, iterErr)
	}
}

func TestListAllDetectsNextLinkGapAndOverlap(t *testing.T) {
	t.Parallel()
	t.Run("gap reproduced count5 start0 item1 next start4", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("start") == "" {
				_, _ = w.Write([]byte(`{"count":5,"start":0,"limit":2,"items":[{"id":"job-1"}],"links":[{"rel":"next","method":"GET","href":"/batch/jobs?start=4&limit=2"}]}`))
				return
			}
			t.Fatalf("gap must be rejected before requesting offset %q", r.URL.RawQuery)
		}))
		ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
		if strings.Join(ids, ",") != "job-1" {
			t.Fatalf("ids = %v, want first item before gap error", ids)
		}
		if !errors.Is(err, ErrListIncomplete) {
			t.Fatalf("error = %v, want ErrListIncomplete", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})

	t.Run("overlap", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":5,"start":0,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}],"links":[{"rel":"next","method":"GET","href":"/batch/jobs?start=1&limit=2"}]}`))
		}))
		ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
		if strings.Join(ids, ",") != "job-1,job-2" {
			t.Fatalf("ids = %v", ids)
		}
		if !errors.Is(err, ErrListIncomplete) {
			t.Fatalf("error = %v, want ErrListIncomplete", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})
}

func TestListAllDetectsCountAndNextContradiction(t *testing.T) {
	t.Parallel()
	client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":2,"start":0,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}],"links":[{"rel":"next","method":"GET","href":"/batch/jobs?start=2&limit=2"}]}`))
	}))
	ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
	if strings.Join(ids, ",") != "job-1,job-2" || !errors.Is(err, ErrListIncomplete) {
		t.Fatalf("ids = %v, err = %v, want partial rejection of count/next conflict", ids, err)
	}
}

func TestListAllOpaqueCursorDoesNotGuessOffset(t *testing.T) {
	t.Parallel()
	t.Run("valid opaque cursor", func(t *testing.T) {
		t.Parallel()
		var queries []string
		client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			queries = append(queries, r.URL.RawQuery)
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("cursor") == "" {
				_, _ = w.Write([]byte(`{"count":2,"items":[{"id":"job-1"}],"links":[{"rel":"next","method":"GET","href":"/batch/jobs?cursor=opaque-page-2"}]}`))
				return
			}
			if r.URL.Query().Get("cursor") != "opaque-page-2" {
				t.Fatalf("cursor query = %q", r.URL.RawQuery)
			}
			if r.URL.Query().Get("start") != "" || r.URL.Query().Get("limit") != "" {
				t.Fatalf("opaque cursor request must not guess start/limit: %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"count":2,"items":[{"id":"job-2"}]}`))
		}))
		ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
		if err != nil || strings.Join(ids, ",") != "job-1,job-2" {
			t.Fatalf("ids = %v, err = %v", ids, err)
		}
		if len(queries) != 2 || strings.Contains(queries[1], "start=") {
			t.Fatalf("queries = %v", queries)
		}
	})

	t.Run("opaque cursor without count cannot prove completeness", func(t *testing.T) {
		t.Parallel()
		client := newPageContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("cursor") == "" {
				_, _ = w.Write([]byte(`{"items":[{"id":"job-1"}],"links":[{"rel":"next","method":"GET","href":"/batch/jobs?cursor=opaque-page-2"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"items":[{"id":"job-2"}]}`))
		}))
		ids, err := collectBatchIDs(t, ListAll[BatchJob](context.Background(), client, "/batch/jobs", ListOptions{Limit: 2}))
		if strings.Join(ids, ",") != "job-1,job-2" || !errors.Is(err, ErrListIncomplete) {
			t.Fatalf("ids = %v, err = %v, want partial result error", ids, err)
		}
	})
}
