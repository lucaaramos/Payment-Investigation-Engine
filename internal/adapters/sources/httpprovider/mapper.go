package httpprovider

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
)

// TransferDTO represents the standard JSON payload returned by a REST payment provider.
type TransferDTO struct {
	ID           string `json:"id"`
	ExternalRef  string `json:"external_ref"`
	Status       string `json:"status"`
	Amount       string `json:"amount,omitempty"`
	AmountMinor  *int64 `json:"amount_minor,omitempty"`
	Currency     string `json:"currency"`
	EventAt      string `json:"event_at,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

func mapBodyToSourceResult(
	sourceName shared.SourceName,
	body []byte,
	rawHash string,
	now time.Time,
) (source.SourceResult, error) {
	var dto TransferDTO
	if err := json.Unmarshal(body, &dto); err != nil {
		return source.SourceResult{}, source.NewSourceError("SOURCE_INVALID_RESPONSE", "invalid JSON payload from provider")
	}

	if strings.TrimSpace(dto.Status) == "" {
		return source.SourceResult{}, source.NewSourceError("SOURCE_INVALID_RESPONSE", "missing status in provider response")
	}

	normStatus := NormalizeStatus(dto.Status)

	var currencyPtr *string
	var parsedCurrency money.Currency
	if trimmedCurr := strings.TrimSpace(dto.Currency); trimmedCurr != "" {
		if c, err := money.ParseCurrency(trimmedCurr); err == nil {
			parsedCurrency = c
			cs := c.String()
			currencyPtr = &cs
		}
	}

	var amountPtr *int64
	if dto.AmountMinor != nil {
		v := *dto.AmountMinor
		amountPtr = &v
	} else if trimmedAmt := strings.TrimSpace(dto.Amount); trimmedAmt != "" {
		parsedAmt, err := money.ParseMoney(trimmedAmt, parsedCurrency)
		if err != nil {
			return source.SourceResult{}, source.NewSourceError("SOURCE_INVALID_RESPONSE", "invalid amount in provider response")
		}
		v := parsedAmt.Int64()
		amountPtr = &v
	}

	var eventAtPtr *string
	if trimmedEventAt := strings.TrimSpace(dto.EventAt); trimmedEventAt != "" {
		if _, err := time.Parse(time.RFC3339, trimmedEventAt); err == nil {
			eventAtPtr = &trimmedEventAt
		}
	}

	var errCodePtr *string
	if trimmedErrCode := strings.TrimSpace(dto.ErrorCode); trimmedErrCode != "" {
		errCodePtr = &trimmedErrCode
	}

	return source.SourceResult{
		SourceName:       sourceName,
		QueryStatus:      investigation.QueryStatusSuccess,
		NormalizedStatus: &normStatus,
		SourceReference:  strings.TrimSpace(dto.ExternalRef),
		ExternalID:       strings.TrimSpace(dto.ID),
		Amount:           amountPtr,
		Currency:         currencyPtr,
		EventAt:          eventAtPtr,
		QueriedAt:        now.UTC().Format(time.RFC3339),
		ErrorCode:        errCodePtr,
		ErrorMessageSafe: strings.TrimSpace(dto.ErrorMessage),
		RawResponseHash:  rawHash,
	}, nil
}

// NormalizeStatus maps common provider status strings into domain NormalizedStatus values.
func NormalizeStatus(raw string) investigation.NormalizedStatus {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "CONFIRMED", "APPROVED", "COMPLETED", "SETTLED", "PAID", "SUCCEEDED":
		return investigation.NormalizedStatusConfirmed
	case "PENDING", "PROCESSING", "IN_PROCESS", "IN_PROGRESS", "CREATED", "AUTHORIZED":
		return investigation.NormalizedStatusPending
	case "REJECTED", "DECLINED", "FAILED", "DENIED":
		return investigation.NormalizedStatusRejected
	case "RETURNED", "REFUNDED", "REVERSED", "CHARGED_BACK":
		return investigation.NormalizedStatusReturned
	case "CANCELLED", "CANCELED", "VOIDED", "EXPIRED":
		return investigation.NormalizedStatusCancelled
	default:
		return investigation.NormalizedStatusUnknown
	}
}
