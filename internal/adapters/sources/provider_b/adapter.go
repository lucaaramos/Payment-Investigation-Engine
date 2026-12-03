package provider_b

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math/rand"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/httpclient"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/httpprovider"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
)

type Adapter struct {
	config       AdapterConfig
	rng          *rand.Rand
	httpDelegate *httpprovider.Adapter
}

type AdapterConfig struct {
	Mode         string
	Timeout      time.Duration
	Enabled      bool
	BaseURL      string
	APIKey       string
	AuthType     string
	MaxRetries   int
	RetryBackoff time.Duration
}

func NewAdapter(config AdapterConfig) *Adapter {
	var delegate *httpprovider.Adapter
	if config.Mode == "http" {
		delegate = httpprovider.NewAdapter(httpprovider.Config{
			Name:         shared.SourceProviderB,
			BaseURL:      config.BaseURL,
			Timeout:      config.Timeout,
			MaxRetries:   config.MaxRetries,
			RetryBackoff: config.RetryBackoff,
			AuthType:     httpclient.AuthType(config.AuthType),
			APIKey:       config.APIKey,
		})
	}

	return &Adapter{
		config:       config,
		rng:          rand.New(rand.NewSource(time.Now().UnixNano() + 42)), // #nosec G404 -- simulated latency/outcome, not security-sensitive
		httpDelegate: delegate,
	}
}

func (a *Adapter) Name() shared.SourceName {
	return shared.SourceProviderB
}

func (a *Adapter) Query(ctx context.Context, req source.QueryRequest) (source.SourceResult, error) {
	if a.httpDelegate != nil {
		return a.httpDelegate.Query(ctx, req)
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, a.config.Timeout)
	defer cancel()

	select {
	case <-ctxTimeout.Done():
		return source.SourceResult{
			SourceName:       shared.SourceProviderB,
			QueryStatus:      investigation.QueryStatusTimeout,
			ErrorCode:        ptr("SOURCE_TIMEOUT"),
			ErrorMessageSafe: "Provider B query timed out",
			QueriedAt:        time.Now().Format(time.RFC3339),
		}, nil
	default:
	}

	time.Sleep(time.Duration(a.rng.Intn(150)) * time.Millisecond)

	scenario := a.rng.Intn(100)
	var result source.SourceResult
	result.SourceName = shared.SourceProviderB
	result.QueriedAt = time.Now().Format(time.RFC3339)
	result.SourceReference = req.ExternalRef + "_prov_b"
	result.ExternalID = "prov_b_" + req.ExternalRef

	if req.Amount != nil {
		result.Amount = req.Amount
	}
	if req.Currency != nil {
		result.Currency = req.Currency
	}

	body := ""

	switch {
	case scenario < 55: // 55% SUCCESS CONFIRMED
		status := investigation.NormalizedStatusConfirmed
		result.QueryStatus = investigation.QueryStatusSuccess
		result.NormalizedStatus = &status
		body = "CONFIRMED"

	case scenario < 70: // 15% SUCCESS PENDING
		status := investigation.NormalizedStatusPending
		result.QueryStatus = investigation.QueryStatusSuccess
		result.NormalizedStatus = &status
		body = "PENDING"

	case scenario < 80: // 10% SUCCESS REJECTED (different from A)
		status := investigation.NormalizedStatusRejected
		result.QueryStatus = investigation.QueryStatusSuccess
		result.NormalizedStatus = &status
		body = "REJECTED"

	case scenario < 88: // 8% NOT_FOUND
		result.QueryStatus = investigation.QueryStatusNotFound
		body = "NOT_FOUND"

	case scenario < 94: // 6% TIMEOUT
		result.QueryStatus = investigation.QueryStatusTimeout
		return result, nil

	case scenario < 98: // 4% COMM_ERROR
		result.QueryStatus = investigation.QueryStatusCommError
		body = "COMM_ERROR"
		result.ErrorCode = ptr("SOURCE_UNAVAILABLE")
		result.ErrorMessageSafe = "Provider B unavailable"

	default: // 2% INVALID_RESPONSE
		result.QueryStatus = investigation.QueryStatusInvalidResponse
		body = "INVALID_RESPONSE"
		result.ErrorCode = ptr("SOURCE_INVALID_RESPONSE")
		result.ErrorMessageSafe = "Provider B returned invalid response"
	}

	hash := sha256.Sum256([]byte(body))
	result.RawResponseHash = hex.EncodeToString(hash[:])

	return result, nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	if a.httpDelegate != nil {
		return a.httpDelegate.HealthCheck(ctx)
	}
	return nil
}

func (a *Adapter) Config() source.AdapterConfig {
	if a.httpDelegate != nil {
		return a.httpDelegate.Config()
	}
	return source.AdapterConfig{
		Timeout:    int(a.config.Timeout.Milliseconds()),
		MaxRetries: 0,
	}
}

func ptr[T any](v T) *T {
	return &v
}
