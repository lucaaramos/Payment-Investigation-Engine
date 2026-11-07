package source

import (
	"context"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
)

type QueryRequest struct {
	TransferID     shared.TransferID
	ExternalRef    string
	Amount         *int64
	Currency       *string
	DateFrom       *string
	DateTo         *string
	CorrelationIDs map[string]string
}

type SourceResult struct {
	SourceName       shared.SourceName
	QueryStatus      investigation.QueryStatus
	NormalizedStatus *investigation.NormalizedStatus
	SourceReference  string
	ExternalID       string
	Amount           *int64
	Currency         *string
	EventAt          *string
	QueriedAt        string
	ErrorCode        *string
	ErrorMessageSafe string
	RawResponseHash  string
}

type AdapterConfig struct {
	Timeout        int
	MaxRetries     int
	RetryBackoff   int
	CircuitBreaker bool
}

type SourceAdapter interface {
	Name() shared.SourceName
	Query(ctx context.Context, req QueryRequest) (SourceResult, error)
	HealthCheck(ctx context.Context) error
	Config() AdapterConfig
}

var (
	ErrSourceNotFound        = NewSourceError("SOURCE_NOT_FOUND", "source not found")
	ErrSourceTimeout         = NewSourceError("SOURCE_TIMEOUT", "source query timed out")
	ErrSourceUnavailable     = NewSourceError("SOURCE_UNAVAILABLE", "source unavailable")
	ErrSourceInvalidResponse = NewSourceError("SOURCE_INVALID_RESPONSE", "invalid response from source")
	ErrSourceAuthFailed      = NewSourceError("SOURCE_AUTH_FAILED", "authentication failed")
	ErrSourceRateLimited     = NewSourceError("SOURCE_RATE_LIMITED", "rate limited")
	ErrSourceUnknown         = NewSourceError("SOURCE_UNKNOWN_ERROR", "unknown source error")
)

type SourceError struct {
	Code    string
	Message string
}

func NewSourceError(code, message string) *SourceError {
	return &SourceError{Code: code, Message: message}
}

func (e *SourceError) Error() string {
	return e.Code + ": " + e.Message
}

func (e *SourceError) Is(target error) bool {
	if se, ok := target.(*SourceError); ok {
		return e.Code == se.Code
	}
	return false
}

func ErrorCodeFromQueryStatus(status investigation.QueryStatus) string {
	switch status {
	case investigation.QueryStatusTimeout:
		return "SOURCE_TIMEOUT"
	case investigation.QueryStatusCommError:
		return "SOURCE_UNAVAILABLE"
	case investigation.QueryStatusInvalidResponse:
		return "SOURCE_INVALID_RESPONSE"
	case investigation.QueryStatusNotFound:
		return "SOURCE_NOT_FOUND"
	default:
		return "SOURCE_UNKNOWN_ERROR"
	}
}
