package config

import "testing"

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
			MaxConns: 10,
		},
		Sources: SourcesConfig{
			ProviderA: ProviderAConfig{Mode: "mock"},
			ProviderB: ProviderBConfig{Mode: "mock"},
		},
	}
}

func TestConfig_Validate_ProductionRequiresAuth(t *testing.T) {
	tests := []struct {
		name       string
		env        string
		enableAuth bool
		apiKey     string
		wantErr    bool
	}{
		{
			name:       "development allows auth disabled",
			env:        "development",
			enableAuth: false,
			wantErr:    false,
		},
		{
			name:       "production rejects auth disabled",
			env:        "production",
			enableAuth: false,
			wantErr:    true,
		},
		{
			name:       "prod alias rejects auth disabled",
			env:        "prod",
			enableAuth: false,
			wantErr:    true,
		},
		{
			name:       "production rejects empty API key when auth enabled",
			env:        "production",
			enableAuth: true,
			apiKey:     "   ",
			wantErr:    true,
		},
		{
			name:       "production passes when auth enabled with API key",
			env:        "production",
			enableAuth: true,
			apiKey:     "prod-secret-key",
			wantErr:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validBaseConfig()
			cfg.App.Environment = tc.env
			cfg.HTTP.EnableAuth = tc.enableAuth
			cfg.HTTP.APIKey = tc.apiKey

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
