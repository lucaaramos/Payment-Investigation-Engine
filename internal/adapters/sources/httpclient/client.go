package httpclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/observability"
)

const (
	defaultTimeout      = 5 * time.Second
	defaultRetryBackoff = 200 * time.Millisecond
	defaultMaxBodyBytes = 1 << 20 // 1 MiB
	defaultUserAgent    = "payment-investigation-engine/1.0"
	defaultAPIKeyHeader = "X-API-Key"
)

type AuthType string

const (
	AuthTypeNone   AuthType = "none"
	AuthTypeBearer AuthType = "bearer"
	AuthTypeAPIKey AuthType = "api_key"
)

type Config struct {
	BaseURL      string
	Timeout      time.Duration
	MaxRetries   int
	RetryBackoff time.Duration
	MaxBodyBytes int64
	AuthType     AuthType
	APIKey       string
	APIKeyHeader string
	UserAgent    string
	HTTPClient   *http.Client
}

type Response struct {
	StatusCode int
	Body       []byte
	RawHash    string
	Headers    http.Header
}

type Client struct {
	baseURL      string
	httpClient   *http.Client
	maxRetries   int
	retryBackoff time.Duration
	maxBodyBytes int64
	authType     AuthType
	apiKey       string
	apiKeyHeader string
	userAgent    string
}

func New(cfg Config) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	backoff := cfg.RetryBackoff
	if backoff <= 0 {
		backoff = defaultRetryBackoff
	}

	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = defaultMaxBodyBytes
	}

	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	userAgent := cfg.UserAgent
	if userAgent == "" {
		userAgent = defaultUserAgent
	}

	apiKeyHeader := cfg.APIKeyHeader
	if apiKeyHeader == "" {
		apiKeyHeader = defaultAPIKeyHeader
	}

	authType := cfg.AuthType
	if authType == "" {
		authType = AuthTypeNone
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				MaxIdleConns:        50,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		}
	}

	return &Client{
		baseURL:      strings.TrimRight(cfg.BaseURL, "/"),
		httpClient:   httpClient,
		maxRetries:   maxRetries,
		retryBackoff: backoff,
		maxBodyBytes: maxBody,
		authType:     authType,
		apiKey:       cfg.APIKey,
		apiKeyHeader: apiKeyHeader,
		userAgent:    userAgent,
	}
}

func (c *Client) Get(ctx context.Context, path string, query url.Values) (*Response, error) {
	fullURL, err := c.buildURL(path, query)
	if err != nil {
		return nil, source.NewSourceError("SOURCE_UNAVAILABLE", "invalid provider URL configuration")
	}

	var lastResp *Response
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			if err := sleepWithContext(ctx, c.backoffForAttempt(attempt)); err != nil {
				return nil, classifyTransportError(ctx, err)
			}
		}

		resp, err := c.doGetOnce(ctx, fullURL)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return nil, classifyTransportError(ctx, err)
			}
			continue
		}

		lastResp = resp
		lastErr = nil

		if !isRetryableStatus(resp.StatusCode) {
			return resp, nil
		}
	}

	if lastErr != nil {
		return nil, classifyTransportError(ctx, lastErr)
	}

	return lastResp, nil
}

func (c *Client) doGetOnce(ctx context.Context, fullURL string) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	if cid := observability.GetCorrelationID(ctx); cid != "" {
		req.Header.Set("X-Correlation-ID", cid)
	}

	c.applyAuth(req)

	resp, err := c.httpClient.Do(req) // #nosec G704 -- URL is constructed from operator-configured provider BaseURL
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBodyBytes))
	if err != nil {
		return nil, err
	}

	hash := sha256.Sum256(body)

	return &Response{
		StatusCode: resp.StatusCode,
		Body:       body,
		RawHash:    hex.EncodeToString(hash[:]),
		Headers:    resp.Header.Clone(),
	}, nil
}

func (c *Client) buildURL(path string, query url.Values) (string, error) {
	if c.baseURL == "" {
		return "", errors.New("empty base URL")
	}

	joined := c.baseURL
	if path != "" {
		if !strings.HasPrefix(path, "/") {
			joined += "/"
		}
		joined += path
	}

	u, err := url.Parse(joined)
	if err != nil {
		return "", err
	}

	if len(query) > 0 {
		q := u.Query()
		for k, vals := range query {
			for _, v := range vals {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}

	return u.String(), nil
}

func (c *Client) applyAuth(req *http.Request) {
	if c.apiKey == "" {
		return
	}

	switch c.authType {
	case AuthTypeBearer:
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	case AuthTypeAPIKey:
		req.Header.Set(c.apiKeyHeader, c.apiKey)
	}
}

func (c *Client) backoffForAttempt(attempt int) time.Duration {
	shift := attempt - 1
	if shift < 0 {
		shift = 0
	}
	if shift > 6 {
		shift = 6
	}
	return c.retryBackoff * (1 << shift)
}

func isRetryableStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests || statusCode >= http.StatusInternalServerError
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func classifyTransportError(ctx context.Context, err error) *source.SourceError {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return source.NewSourceError("SOURCE_TIMEOUT", "provider request timed out")
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return source.NewSourceError("SOURCE_TIMEOUT", "provider request timed out")
	}
	return source.NewSourceError("SOURCE_UNAVAILABLE", "provider unreachable")
}

// MapHTTPErrorStatus maps non-2xx/404 HTTP status codes to domain SourceErrors without leaking raw bodies.
func MapHTTPErrorStatus(statusCode int, providerName string) *source.SourceError {
	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return source.NewSourceError("SOURCE_AUTH_FAILED", fmt.Sprintf("%s authentication failed", providerName))
	case statusCode == http.StatusTooManyRequests:
		return source.NewSourceError("SOURCE_RATE_LIMITED", fmt.Sprintf("%s rate limit exceeded", providerName))
	case statusCode >= http.StatusInternalServerError:
		return source.NewSourceError("SOURCE_UNAVAILABLE", fmt.Sprintf("%s returned server error (%d)", providerName, statusCode))
	default:
		return source.NewSourceError("SOURCE_INVALID_RESPONSE", fmt.Sprintf("%s returned unexpected status (%d)", providerName, statusCode))
	}
}
