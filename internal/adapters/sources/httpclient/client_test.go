package httpclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/observability"
)

func TestClient_Get_HeadersAndHash(t *testing.T) {
	var gotAuth, gotCID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCID = r.Header.Get("X-Correlation-ID")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"CONFIRMED"}`))
	}))
	defer srv.Close()

	client := New(Config{
		BaseURL:  srv.URL,
		Timeout:  2 * time.Second,
		AuthType: AuthTypeBearer,
		APIKey:   "secret-token",
	})

	ctx := observability.WithCorrelationID(context.Background(), "corr-123")
	resp, err := client.Get(ctx, "/v1/transfers", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	if gotCID != "corr-123" {
		t.Fatalf("expected correlation ID corr-123, got %q", gotCID)
	}
	if resp.RawHash == "" {
		t.Fatalf("expected non-empty raw hash")
	}
}

func TestClient_Get_RetriesOnServerError(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"temporary"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"CONFIRMED"}`))
	}))
	defer srv.Close()

	client := New(Config{
		BaseURL:      srv.URL,
		Timeout:      2 * time.Second,
		MaxRetries:   2,
		RetryBackoff: 5 * time.Millisecond,
	})

	resp, err := client.Get(context.Background(), "/v1/transfers", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after retries, got %d", resp.StatusCode)
	}
	if attempts.Load() != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts.Load())
	}
}

func TestClient_Get_DoesNotRetryOnNotFound(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := New(Config{
		BaseURL:      srv.URL,
		Timeout:      2 * time.Second,
		MaxRetries:   3,
		RetryBackoff: 5 * time.Millisecond,
	})

	resp, err := client.Get(context.Background(), "/v1/transfers", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
	if attempts.Load() != 1 {
		t.Fatalf("expected 1 attempt without retry, got %d", attempts.Load())
	}
}

func TestClient_Get_TimeoutReturnsSourceTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := New(Config{
		BaseURL: srv.URL,
		Timeout: 30 * time.Millisecond,
	})

	_, err := client.Get(context.Background(), "/v1/transfers", nil)
	if err == nil {
		t.Fatalf("expected timeout error, got nil")
	}

	var se *source.SourceError
	if !errors.As(err, &se) {
		t.Fatalf("expected *source.SourceError, got %T", err)
	}
	if se.Code != "SOURCE_TIMEOUT" {
		t.Fatalf("expected SOURCE_TIMEOUT, got %s", se.Code)
	}
}
