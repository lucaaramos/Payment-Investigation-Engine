package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestAPIKeyAuth_DisabledAllowsRequests(t *testing.T) {
	app := fiber.New()
	api := app.Group("/api/v1", APIKeyAuth(false, ""))
	api.Get("/ping", func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when auth disabled, got %d", resp.StatusCode)
	}
}

func TestAPIKeyAuth_EnabledEnforcesKey(t *testing.T) {
	app := fiber.New()
	api := app.Group("/api/v1", APIKeyAuth(true, "super-secret-key"))
	api.Get("/ping", func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	tests := []struct {
		name       string
		headerName string
		headerVal  string
		wantStatus int
	}{
		{
			name:       "missing key returns 401",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid X-API-Key returns 401",
			headerName: "X-API-Key",
			headerVal:  "wrong-key",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "valid X-API-Key returns 200",
			headerName: "X-API-Key",
			headerVal:  "super-secret-key",
			wantStatus: http.StatusOK,
		},
		{
			name:       "valid Bearer token returns 200",
			headerName: "Authorization",
			headerVal:  "Bearer super-secret-key",
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
			if tc.headerName != "" {
				req.Header.Set(tc.headerName, tc.headerVal)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("expected %d, got %d", tc.wantStatus, resp.StatusCode)
			}
		})
	}
}
