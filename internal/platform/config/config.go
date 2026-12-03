package config

import (
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App           AppConfig
	HTTP          HTTPConfig
	Database      DatabaseConfig
	Sources       SourcesConfig
	Observability ObservabilityConfig
}

type AppConfig struct {
	Environment string
	LogLevel    string
}

type HTTPConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	BodyLimit    int
	EnableAuth   bool
	APIKey       string
}

type DatabaseConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

type SourcesConfig struct {
	Internal  InternalSourceConfig
	ProviderA ProviderAConfig
	ProviderB ProviderBConfig
}

type InternalSourceConfig struct {
	Timeout time.Duration
	Enabled bool
}

type ProviderAConfig struct {
	Mode         string
	Timeout      time.Duration
	Enabled      bool
	BaseURL      string
	APIKey       string
	AuthType     string
	MaxRetries   int
	RetryBackoff time.Duration
}

type ProviderBConfig struct {
	Mode         string
	Timeout      time.Duration
	Enabled      bool
	BaseURL      string
	APIKey       string
	AuthType     string
	MaxRetries   int
	RetryBackoff time.Duration
}

type ObservabilityConfig struct {
	MetricsEnabled bool
	MetricsPort    int
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		App: AppConfig{
			Environment: getEnv("APP_ENV", "development"),
			LogLevel:    getEnv("LOG_LEVEL", "info"),
		},
		HTTP: HTTPConfig{
			Host:         getEnv("HTTP_HOST", "0.0.0.0"),
			Port:         getEnvAsInt("HTTP_PORT", 8080),
			ReadTimeout:  getEnvAsDuration("HTTP_READ_TIMEOUT", 10*time.Second),
			WriteTimeout: getEnvAsDuration("HTTP_WRITE_TIMEOUT", 10*time.Second),
			IdleTimeout:  getEnvAsDuration("HTTP_IDLE_TIMEOUT", 60*time.Second),
			BodyLimit:    getEnvAsInt("HTTP_BODY_LIMIT", 1024*1024), // 1MB
			EnableAuth:   getEnvAsBool("HTTP_ENABLE_AUTH", false),
			APIKey:       getEnv("HTTP_API_KEY", ""),
		},
		Database: DatabaseConfig{
			Host:            getEnv("DB_HOST", "localhost"),
			Port:            getEnvAsInt("DB_PORT", 5432),
			User:            getEnv("DB_USER", "postgres"),
			Password:        getEnv("DB_PASSWORD", "postgres"),
			Name:            getEnv("DB_NAME", "payment_investigation"),
			SSLMode:         getEnv("DB_SSL_MODE", "disable"),
			MaxConns:        getEnvAsInt32("DB_MAX_CONNS", 20),
			MinConns:        getEnvAsInt32("DB_MIN_CONNS", 2),
			MaxConnLifetime: getEnvAsDuration("DB_MAX_CONN_LIFETIME", 30*time.Minute),
			MaxConnIdleTime: getEnvAsDuration("DB_MAX_CONN_IDLE_TIME", 5*time.Minute),
		},
		Sources: SourcesConfig{
			Internal: InternalSourceConfig{
				Timeout: getEnvAsDuration("SOURCE_INTERNAL_TIMEOUT", 2*time.Second),
				Enabled: getEnvAsBool("SOURCE_INTERNAL_ENABLED", true),
			},
			ProviderA: ProviderAConfig{
				Mode:         getEnv("SOURCE_PROVIDER_A_MODE", "mock"),
				Timeout:      getEnvAsDuration("SOURCE_PROVIDER_A_TIMEOUT", 5*time.Second),
				Enabled:      getEnvAsBool("SOURCE_PROVIDER_A_ENABLED", true),
				BaseURL:      getEnv("SOURCE_PROVIDER_A_BASE_URL", "http://localhost:9001"),
				APIKey:       getEnv("SOURCE_PROVIDER_A_API_KEY", ""),
				AuthType:     getEnv("SOURCE_PROVIDER_A_AUTH_TYPE", "bearer"),
				MaxRetries:   getEnvAsInt("SOURCE_PROVIDER_A_MAX_RETRIES", 2),
				RetryBackoff: getEnvAsDuration("SOURCE_PROVIDER_A_RETRY_BACKOFF", 200*time.Millisecond),
			},
			ProviderB: ProviderBConfig{
				Mode:         getEnv("SOURCE_PROVIDER_B_MODE", "mock"),
				Timeout:      getEnvAsDuration("SOURCE_PROVIDER_B_TIMEOUT", 5*time.Second),
				Enabled:      getEnvAsBool("SOURCE_PROVIDER_B_ENABLED", true),
				BaseURL:      getEnv("SOURCE_PROVIDER_B_BASE_URL", "http://localhost:9002"),
				APIKey:       getEnv("SOURCE_PROVIDER_B_API_KEY", ""),
				AuthType:     getEnv("SOURCE_PROVIDER_B_AUTH_TYPE", "bearer"),
				MaxRetries:   getEnvAsInt("SOURCE_PROVIDER_B_MAX_RETRIES", 2),
				RetryBackoff: getEnvAsDuration("SOURCE_PROVIDER_B_RETRY_BACKOFF", 200*time.Millisecond),
			},
		},
		Observability: ObservabilityConfig{
			MetricsEnabled: getEnvAsBool("METRICS_ENABLED", true),
			MetricsPort:    getEnvAsInt("METRICS_PORT", 9090),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	if c.HTTP.Port <= 0 || c.HTTP.Port > 65535 {
		return ErrInvalidConfig("HTTP_PORT must be between 1 and 65535")
	}
	if c.Database.MaxConns <= 0 {
		return ErrInvalidConfig("DB_MAX_CONNS must be > 0")
	}
	if isProductionEnv(c.App.Environment) {
		if !c.HTTP.EnableAuth {
			return ErrInvalidConfig("HTTP_ENABLE_AUTH must be true in production")
		}
		if strings.TrimSpace(c.Database.Password) == "" || c.Database.Password == "postgres" {
			return ErrInvalidConfig("DB_PASSWORD must be explicitly configured in production")
		}
		if strings.EqualFold(strings.TrimSpace(c.Database.SSLMode), "disable") || strings.TrimSpace(c.Database.SSLMode) == "" {
			return ErrInvalidConfig("DB_SSL_MODE cannot be 'disable' in production")
		}
	}
	if c.HTTP.EnableAuth && strings.TrimSpace(c.HTTP.APIKey) == "" {
		return ErrInvalidConfig("HTTP_API_KEY is required when auth is enabled")
	}
	if err := validateProviderMode("SOURCE_PROVIDER_A_MODE", c.Sources.ProviderA.Mode); err != nil {
		return err
	}
	if err := validateProviderMode("SOURCE_PROVIDER_B_MODE", c.Sources.ProviderB.Mode); err != nil {
		return err
	}
	return nil
}

func validateProviderMode(envKey, mode string) error {
	switch mode {
	case "", "mock", "http":
		return nil
	default:
		return ErrInvalidConfig(envKey + " must be 'mock' or 'http'")
	}
}

func isProductionEnv(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "production", "prod":
		return true
	default:
		return false
	}
}

type ConfigError string

func (e ConfigError) Error() string { return string(e) }

func ErrInvalidConfig(msg string) error { return ConfigError("invalid config: " + msg) }

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvAsInt32(key string, fallback int32) int32 {
	value := getEnvAsInt(key, int(fallback))
	if value < 0 {
		return fallback
	}
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(value)
}

func getEnvAsDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func getEnvAsBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func (c *Config) DSN() string {
	q := url.Values{}
	if c.Database.SSLMode != "" {
		q.Set("sslmode", c.Database.SSLMode)
	}
	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.Database.User, c.Database.Password),
		Host:     net.JoinHostPort(c.Database.Host, strconv.Itoa(c.Database.Port)),
		Path:     "/" + c.Database.Name,
		RawQuery: q.Encode(),
	}
	return u.String()
}
