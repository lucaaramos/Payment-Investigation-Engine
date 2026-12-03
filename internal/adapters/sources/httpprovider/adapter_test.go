package httpprovider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/httpclient"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
)

func TestAdapter_Query_SuccessByExternalRef(t *testing.T) {
	var gotPath, gotQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("external_ref")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "prov_a_777",
			"external_ref": "EXT-REF-100",
			"status": "approved",
			"amount": "1500.50",
			"currency": "ARS",
			"event_at": "2026-10-16T18:00:00Z"
		}`))
	}))
	defer srv.Close()

	adapter := NewAdapter(Config{
		Name:     shared.SourceProviderA,
		BaseURL:  srv.URL,
		Timeout:  2 * time.Second,
		AuthType: httpclient.AuthTypeAPIKey,
		APIKey:   "key-123",
	})

	res, err := adapter.Query(context.Background(), source.QueryRequest{
		ExternalRef: "EXT-REF-100",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/v1/transfers" || gotQuery != "EXT-REF-100" {
		t.Fatalf("unexpected request target: path=%q query=%q", gotPath, gotQuery)
	}
	if res.QueryStatus != investigation.QueryStatusSuccess {
		t.Fatalf("expected SUCCESS, got %s", res.QueryStatus)
	}
	if res.NormalizedStatus == nil || *res.NormalizedStatus != investigation.NormalizedStatusConfirmed {
		t.Fatalf("expected CONFIRMED, got %v", res.NormalizedStatus)
	}
	if res.Amount == nil || *res.Amount != 150050 {
		t.Fatalf("expected amount 150050, got %v", res.Amount)
	}
	if res.ExternalID != "prov_a_777" {
		t.Fatalf("expected external_id prov_a_777, got %q", res.ExternalID)
	}
	if res.RawResponseHash == "" {
		t.Fatalf("expected raw response hash")
	}
}

func TestAdapter_Query_UsesKnownExternalID(t *testing.T) {
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"ext-99","external_ref":"EXT-REF-99","status":"declined","amount_minor":5000,"currency":"USD"}`))
	}))
	defer srv.Close()

	adapter := NewAdapter(Config{
		Name:    shared.SourceProviderB,
		BaseURL: srv.URL,
		Timeout: 2 * time.Second,
	})

	res, err := adapter.Query(context.Background(), source.QueryRequest{
		ExternalRef: "EXT-REF-99",
		CorrelationIDs: map[string]string{
			"provider_b_id": "ext-99",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/v1/transfers/ext-99" {
		t.Fatalf("expected path /v1/transfers/ext-99, got %q", gotPath)
	}
	if res.NormalizedStatus == nil || *res.NormalizedStatus != investigation.NormalizedStatusRejected {
		t.Fatalf("expected REJECTED, got %v", res.NormalizedStatus)
	}
}

func TestAdapter_Query_NotFoundAndErrorMapping(t *testing.T) {
	tests := []struct {
		name           string
		statusCode     int
		body           string
		wantErrCode    string
		wantQueryState investigation.QueryStatus
	}{
		{
			name:           "404 maps to QueryStatusNotFound without error",
			statusCode:     http.StatusNotFound,
			body:           `{"error":"not found"}`,
			wantQueryState: investigation.QueryStatusNotFound,
		},
		{
			name:        "401 maps to SOURCE_AUTH_FAILED",
			statusCode:  http.StatusUnauthorized,
			body:        `{"error":"unauthorized"}`,
			wantErrCode: "SOURCE_AUTH_FAILED",
		},
		{
			name:        "429 maps to SOURCE_RATE_LIMITED",
			statusCode:  http.StatusTooManyRequests,
			body:        `{"error":"slow down"}`,
			wantErrCode: "SOURCE_RATE_LIMITED",
		},
		{
			name:        "invalid JSON maps to SOURCE_INVALID_RESPONSE",
			statusCode:  http.StatusOK,
			body:        `{not-json`,
			wantErrCode: "SOURCE_INVALID_RESPONSE",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			adapter := NewAdapter(Config{
				Name:    shared.SourceProviderA,
				BaseURL: srv.URL,
				Timeout: 2 * time.Second,
			})

			res, err := adapter.Query(context.Background(), source.QueryRequest{ExternalRef: "REF-1"})
			if tc.wantErrCode != "" {
				var se *source.SourceError
				if !errors.As(err, &se) {
					t.Fatalf("expected *source.SourceError, got %v", err)
				}
				if se.Code != tc.wantErrCode {
					t.Fatalf("expected error code %s, got %s", tc.wantErrCode, se.Code)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.QueryStatus != tc.wantQueryState {
				t.Fatalf("expected query status %s, got %s", tc.wantQueryState, res.QueryStatus)
			}
		})
	}
}

func TestAdapter_HealthCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	adapter := NewAdapter(Config{
		Name:    shared.SourceProviderA,
		BaseURL: srv.URL,
		Timeout: 2 * time.Second,
	})

	if err := adapter.HealthCheck(context.Background()); err != nil {
		t.Fatalf("expected nil health check error, got %v", err)
	}
}
