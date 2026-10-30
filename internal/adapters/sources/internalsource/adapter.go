package internalsource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
)

type Adapter struct {
	transferRepo transfer.TransferRepository
	config       AdapterConfig
}

type AdapterConfig struct {
	Timeout time.Duration
	Enabled bool
}

func NewAdapter(transferRepo transfer.TransferRepository, config AdapterConfig) *Adapter {
	return &Adapter{
		transferRepo: transferRepo,
		config:       config,
	}
}

func (a *Adapter) Name() shared.SourceName {
	return shared.SourceInternal
}

func (a *Adapter) Query(ctx context.Context, req source.QueryRequest) (source.SourceResult, error) {
	ctxTimeout, cancel := context.WithTimeout(ctx, a.config.Timeout)
	defer cancel()

	t, err := a.transferRepo.GetByID(ctxTimeout, req.TransferID)
	if err != nil {
		if errors.Is(err, transfer.ErrTransferNotFound) {
			return source.SourceResult{
				SourceName:       shared.SourceInternal,
				QueryStatus:      investigation.QueryStatusNotFound,
				ErrorCode:        ptr("SOURCE_NOT_FOUND"),
				ErrorMessageSafe: "Transfer not found in internal system",
				QueriedAt:        time.Now().Format(time.RFC3339),
			}, nil
		}
		return source.SourceResult{}, &source.SourceError{Code: "SOURCE_UNAVAILABLE", Message: "Database error"}
	}

	var normStatus investigation.NormalizedStatus
	switch t.InternalStatus {
	case transfer.InternalStatusConfirmed:
		normStatus = investigation.NormalizedStatusConfirmed
	case transfer.InternalStatusPending:
		normStatus = investigation.NormalizedStatusPending
	case transfer.InternalStatusRejected:
		normStatus = investigation.NormalizedStatusRejected
	case transfer.InternalStatusReturned:
		normStatus = investigation.NormalizedStatusReturned
	case transfer.InternalStatusCancelled:
		normStatus = investigation.NormalizedStatusCancelled
	default:
		normStatus = investigation.NormalizedStatusUnknown
	}

	amount := t.Amount.Int64()
	currency := t.Currency.String()
	now := time.Now()
	body := t.ExternalRef + string(t.InternalStatus) + now.Format(time.RFC3339)
	hash := sha256.Sum256([]byte(body))

	return source.SourceResult{
		SourceName:       shared.SourceInternal,
		QueryStatus:      investigation.QueryStatusSuccess,
		NormalizedStatus: &normStatus,
		SourceReference:  t.ExternalRef,
		ExternalID:       "",
		Amount:           &amount,
		Currency:         &currency,
		EventAt:          ptr(t.CreatedAt.Format(time.RFC3339)),
		QueriedAt:        now.Format(time.RFC3339),
		RawResponseHash:  hex.EncodeToString(hash[:]),
	}, nil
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
