package viya_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"time"

	viya "github.com/dingdayu/go-viya"
)

func ExampleNew() {
	baseURL, _ := url.Parse("https://viya.example.com")
	client, err := viya.New(
		viya.WithBaseURL(baseURL),
		viya.WithTimeout(30*time.Second),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(client != nil)
	// Output: true
}

func ExampleAPIError() {
	err := &viya.APIError{
		Operation:  "GetBatchJobInfo",
		StatusCode: http.StatusNotFound,
		Message:    "job not found",
	}
	fmt.Println(viya.IsNotFound(err))
	fmt.Println(err)
	// Output:
	// true
	// viya: GetBatchJobInfo: HTTP 404: job not found
}

func ExampleListAll() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("start") == "" {
			_, _ = w.Write([]byte(`{"count":2,"limit":1,"items":[{"id":"job-1"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":2,"limit":1,"items":[{"id":"job-2"}]}`))
	}))
	defer server.Close()

	baseURL, _ := url.Parse(server.URL)
	client, _ := viya.New(viya.WithBaseURL(baseURL))

	for job, err := range viya.ListAll[viya.BatchJob](context.Background(), client, "/batch/jobs", viya.ListOptions{Limit: 1}) {
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(job.ID)
	}
	// Output:
	// job-1
	// job-2
}
