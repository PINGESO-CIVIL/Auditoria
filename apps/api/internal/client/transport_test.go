package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHTTPClientForwardsHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer token" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("X-Request-Id"); got != "request-123" {
			t.Errorf("X-Request-Id = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx := WithForwardedHeaders(context.Background(), "Bearer token", "request-123")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := NewHTTPClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestNewHTTPClientUsesDASDefaultTimeout(t *testing.T) {
	if got := NewHTTPClient().Timeout; got != DefaultTimeout {
		t.Fatalf("timeout = %s, esperado %s", got, DefaultTimeout)
	}
}
