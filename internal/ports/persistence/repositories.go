package persistence

import (
	"context"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
)

type TransferRepository interface {
	Save(ctx context.Context, t *transfer.Transfer) error
	GetByID(ctx context.Context, id shared.TransferID) (*transfer.Transfer, error)
	GetByExternalRef(ctx context.Context, externalRef string) (*transfer.Transfer, error)
	ExistsByID(ctx context.Context, id shared.TransferID) (bool, error)
}

type InvestigationRepository interface {
	Save(ctx context.Context, inv *investigation.Investigation) error
	SaveSourceResults(ctx context.Context, results []*investigation.SourceResult) error
	SaveEvents(ctx context.Context, events []*investigation.InvestigationEvent) error
	GetByID(ctx context.Context, id shared.InvestigationID) (*investigation.Investigation, error)
	GetByTransferID(ctx context.Context, transferID shared.TransferID) ([]*investigation.Investigation, error)
	GetSourceResults(ctx context.Context, investigationID shared.InvestigationID) ([]*investigation.SourceResult, error)
	GetEvents(ctx context.Context, investigationID shared.InvestigationID) ([]*investigation.InvestigationEvent, error)
}

type TxManager interface {
	Begin() (Tx, error)
	WithTx(ctx context.Context, fn func(Tx) error) error
}

type Tx interface {
	Commit() error
	Rollback() error
	TransferRepo() TransferRepository
	InvestigationRepo() InvestigationRepository
}
