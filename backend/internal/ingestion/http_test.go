package ingestion

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProviderRetriesAndCache(t *testing.T) {
	client, err := NewClient([]string{"data.sec.gov"}, "QuantForge contact@example.org")
	if err != nil {
		t.Fatal(err)
	}
	client.pause = 0
	calls := 0
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.UserAgent() != "QuantForge contact@example.org" {
			t.Fatal("missing user agent")
		}
		status := 200
		if calls == 1 {
			status = 429
		}
		return &http.Response{StatusCode: status, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	for range 2 {
		result, err := client.Get(context.Background(), "https://data.sec.gov/fixture")
		if err != nil || string(result) != "{}" {
			t.Fatalf("fetch: %q %v", result, err)
		}
	}
	if calls != 2 {
		t.Fatalf("expected one retry and a cached read, calls=%d", calls)
	}
	for _, url := range []string{"http://data.sec.gov/a", "https://127.0.0.1/a",
		"https://data.sec.gov.evil.invalid/a", "https://data.sec.gov:8443/a"} {
		if _, err := client.Get(context.Background(), url); err == nil {
			t.Fatalf("unsafe URL accepted: %s", url)
		}
	}
}
