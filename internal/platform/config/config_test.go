package config

import (
	"net/url"
	"testing"
)

func validBaseConfig() *Config {
	return &Config{
		App: AppConfig{
			Environment: "development",
			LogLevel:    "info",
		},
		HTTP: HTTPConfig{
			Host:       "0.0.0.0",
			Port:       8080,
			EnableAuth: false,
		},
		Database: DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			User:     "postgres",
			Password: "postgres",
			Name:     "payment_investigation",
			SSLMode:  "disable",
			MaxConns: 10,
		},
		Sources: SourcesConfig{
			ProviderA: ProviderAConfig{Mode: "mock"},
			ProviderB: ProviderBConfig{Mode: "mock"},
		},
	}
}

func TestConfig_Validate_ProductionHardening(t *testing.T) {
	tests := []struct {
		name       string
		env        string
		enableAuth bool
		apiKey     string
		dbPass     string
		dbSSLMode  string
		wantErr    bool
	}{
		{
			name:       "development allows defaults",
			env:        "development",
			enableAuth: false,
			dbPass:     "postgres",
			dbSSLMode:  "disable",
			wantErr:    false,
		},
		{
			name:       "production rejects auth disabled",
			env:        "production",
			enableAuth: false,
			dbPass:     "strong-db-pass",
			dbSSLMode:  "require",
			wantErr:    true,
		},
		{
			name:       "prod alias rejects auth disabled",
			env:        "prod",
			enableAuth: false,
			dbPass:     "strong-db-pass",
			dbSSLMode:  "require",
			wantErr:    true,
		},
		{
			name:       "production rejects empty API key when auth enabled",
			env:        "production",
			enableAuth: true,
			apiKey:     "   ",
			dbPass:     "strong-db-pass",
			dbSSLMode:  "require",
			wantErr:    true,
		},
		{
			name:       "production rejects default DB password",
			env:        "production",
			enableAuth: true,
			apiKey:     "prod-secret-key",
			dbPass:     "postgres",
			dbSSLMode:  "require",
			wantErr:    true,
		},
		{
			name:       "production rejects disabled DB SSL mode",
			env:        "production",
			enableAuth: true,
			apiKey:     "prod-secret-key",
			dbPass:     "strong-db-pass",
			dbSSLMode:  "disable",
			wantErr:    true,
		},
		{
			name:       "production passes when auth, DB password, and SSL are configured",
			env:        "production",
			enableAuth: true,
			apiKey:     "prod-secret-key",
			dbPass:     "strong-db-pass",
			dbSSLMode:  "require",
			wantErr:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validBaseConfig()
			cfg.App.Environment = tc.env
			cfg.HTTP.EnableAuth = tc.enableAuth
			cfg.HTTP.APIKey = tc.apiKey
			cfg.Database.Password = tc.dbPass
			cfg.Database.SSLMode = tc.dbSSLMode

			err := cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("expected validation error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func TestConfig_DSN_EscapesSpecialCharacters(t *testing.T) {
	cfg := validBaseConfig()
	cfg.Database.User = "app_user"
	cfg.Database.Password = "p@ss:w?rd#123"
	cfg.Database.Host = "db.internal"
	cfg.Database.Port = 5432
	cfg.Database.Name = "payments"
	cfg.Database.SSLMode = "verify-full"

	parsed, err := url.Parse(cfg.DSN())
	if err != nil {
		t.Fatalf("failed to parse DSN: %v", err)
	}
	gotPass, ok := parsed.User.Password()
	if !ok || gotPass != "p@ss:w?rd#123" {
		t.Fatalf("expected password %q, got %q", "p@ss:w?rd#123", gotPass)
	}
	if parsed.Query().Get("sslmode") != "verify-full" {
		t.Fatalf("expected sslmode verify-full, got %q", parsed.Query().Get("sslmode"))
	}
}
