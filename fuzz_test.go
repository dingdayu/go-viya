package viya

import (
	"context"
	"net/url"
	"testing"
)

func FuzzAPIErrorBody(f *testing.F) {
	f.Add([]byte(`{"message":"not found","error":{"code":"notFound"}}`))
	f.Add([]byte(`plain text error`))
	f.Add([]byte(`{"errorCode":4001,"httpStatusCode":404,"details":["a","b"]}`))

	f.Fuzz(func(t *testing.T, body []byte) {
		err := &APIError{StatusCode: 400}
		err.populateFromBody(body)
		if err.Message == "" {
			t.Fatal("Message = empty, want a fallback message")
		}
		_ = err.Error()
	})
}

func FuzzResolveHyperlink(f *testing.F) {
	f.Add("https://viya.example.com/files/abc")
	f.Add("/files/files/abc")
	f.Add("//evil.example/log")
	f.Add("files/abc?a=1")

	base, err := url.Parse("https://viya.example.com/viya")
	if err != nil {
		f.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(context.Background(), WithBaseURL(base))

	f.Fuzz(func(t *testing.T, href string) {
		_, _ = client.Resolve(href)
	})
}
