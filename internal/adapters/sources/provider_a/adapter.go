package provider_a

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math/rand"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
)

type Adapter struct {
	config AdapterConfig
	rng    *rand.Rand
}

type AdapterConfig struct {
	Timeout time.Duration
	Enabled bool
	BaseURL string
}

func NewAdapter(config AdapterConfig) *Adapter {
	return &Adapter{
		config: config,
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())), // #nosec G404 -- simulated latency/outcome, not security-sensitive
	}
}

func (a *Adapter) Name() shared.SourceName {
	return shared.SourceProviderA
}

func (a *Adapter) Query(ctx context.Context, req source.QueryRequest) (source.SourceResult, error) {
	ctxTimeout, cancel := context.WithTimeout(ctx, a.config.Timeout)
	defer cancel()

	select {
	case <-ctxTimeout.Done():
		return source.SourceResult{
			SourceName:       shared.SourceProviderA,
			QueryStatus:      investigation.QueryStatusTimeout,
			ErrorCode:        ptr("SOURCE_TIMEOUT"),
			ErrorMessageSafe: "Provider A query timed out",
			QueriedAt:        time.Now().Format(time.RFC3339),
		}, nil
	default:
	}

	time.Sleep(time.Duration(a.rng.Intn(100)) * time.Millisecond)

	scenario := a.rng.Intn(100)
	var result source.SourceResult
	result.SourceName = shared.SourceProviderA
	result.QueriedAt = time.Now().Format(time.RFC3339)
	result.SourceReference = req.ExternalRef + "_prov_a"
	result.ExternalID = "prov_a_" + req.ExternalRef

	if req.Amount != nil {
		result.Amount = req.Amount
	}
	if req.Currency != nil {
		result.Currency = req.Currency
	}

	body := ""

	switch {
	case scenario < 60: // 60% SUCCESS CONFIRMED
		status := investigation.NormalizedStatusConfirmed
		result.QueryStatus = investigation.QueryStatusSuccess
		result.NormalizedStatus = &status
		if req.Amount != nil {
			result.Amount = req.Amount
		}
		body = "CONFIRMED"

	case scenario < 75: // 15% SUCCESS PENDING
		status := investigation.NormalizedStatusPending
		result.QueryStatus = investigation.QueryStatusSuccess
		result.NormalizedStatus = &status
		body = "PENDING"

	case scenario < 85: // 10% NOT_FOUND
		result.QueryStatus = investigation.QueryStatusNotFound
		body = "NOT_FOUND"

	case scenario < 92: // 7% TIMEOUT
		result.QueryStatus = investigation.QueryStatusTimeout
		return result, nil

	case scenario < 97: // 5% COMM_ERROR
		result.QueryStatus = investigation.QueryStatusCommError
		body = "COMM_ERROR"
		result.ErrorCode = ptr("SOURCE_UNAVAILABLE")
		result.ErrorMessageSafe = "Provider A unavailable"

	case scenario < 99: // 2% INVALID_RESPONSE
		result.QueryStatus = investigation.QueryStatusInvalidResponse
		body = "INVALID_RESPONSE"
		result.ErrorCode = ptr("SOURCE_INVALID_RESPONSE")
		result.ErrorMessageSafe = "Provider A returned invalid response"

	default: // 1% INDETERMINATE
		result.QueryStatus = investigation.QueryStatusIndeterminate
		body = "INDETERMINATE"
	}

	hash := sha256.Sum256([]byte(body))
	result.RawResponseHash = hex.EncodeToString(hash[:])

	return result, nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	return nil
}

func (a *Adapter) Config() source.AdapterConfig {
	return source.AdapterConfig{
		Timeout:    int(a.config.Timeout.Milliseconds()),
		MaxRetries: 0,
	}
}

func ptr[T any](v T) *T {
	return &v
}
