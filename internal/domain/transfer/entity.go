package transfer

import (
	"context"
	"errors"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
)

var (
	ErrTransferNotFound = errors.New("transfer not found")
	ErrInvalidTransfer  = errors.New("invalid transfer")
)

type InternalStatus string

const (
	InternalStatusCreated   InternalStatus = "CREATED"
	InternalStatusPending   InternalStatus = "PENDING"
	InternalStatusConfirmed InternalStatus = "CONFIRMED"
	InternalStatusRejected  InternalStatus = "REJECTED"
	InternalStatusCancelled InternalStatus = "CANCELLED"
	InternalStatusReturned  InternalStatus = "RETURNED"
)

func (s InternalStatus) IsValid() bool {
	switch s {
	case InternalStatusCreated, InternalStatusPending, InternalStatusConfirmed,
		InternalStatusRejected, InternalStatusCancelled, InternalStatusReturned:
		return true
	default:
		return false
	}
}

type ExternalReference struct {
	SourceName shared.SourceName
	SourceRef  string
	ExternalID string
	CreatedAt  time.Time
}

type Transfer struct {
	ID                shared.TransferID
	ExternalRef       string
	Amount            money.Money
	Currency          money.Currency
	InternalStatus    InternalStatus
	CreatedAt         time.Time
	UpdatedAt         time.Time
	KnownExternalRefs []ExternalReference
}

func NewTransfer(externalRef string, amount money.Money, currency money.Currency, status InternalStatus) *Transfer {
	now := time.Now()
	return &Transfer{
		ID:             shared.NewTransferID(),
		ExternalRef:    externalRef,
		Amount:         amount,
		Currency:       currency,
		InternalStatus: status,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

func (t *Transfer) AddExternalReference(ref ExternalReference) {
	t.KnownExternalRefs = append(t.KnownExternalRefs, ref)
	t.UpdatedAt = time.Now()
}

func (t *Transfer) GetExternalReference(source shared.SourceName) *ExternalReference {
	for i := range t.KnownExternalRefs {
		if t.KnownExternalRefs[i].SourceName == source {
			return &t.KnownExternalRefs[i]
		}
	}
	return nil
}

func (t *Transfer) Validate() error {
	if t.ExternalRef == "" {
		return ErrInvalidTransfer
	}
	if !t.Amount.IsPositive() {
		return ErrInvalidTransfer
	}
	if !t.Currency.IsValid() {
		return ErrInvalidTransfer
	}
	if !t.InternalStatus.IsValid() {
		return ErrInvalidTransfer
	}
	return nil
}

type TransferRepository interface {
	Save(ctx context.Context, transfer *Transfer) error
	GetByID(ctx context.Context, id shared.TransferID) (*Transfer, error)
	GetByExternalRef(ctx context.Context, externalRef string) (*Transfer, error)
	ExistsByID(ctx context.Context, id shared.TransferID) (bool, error)
}
