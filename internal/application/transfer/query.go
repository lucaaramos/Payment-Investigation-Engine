package transfer

import (
	"context"
	"errors"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
)

var ErrTransferNotFound = errors.New("transfer not found")

type QueryTransferUseCase struct {
	repo transfer.TransferRepository
}

func NewQueryTransferUseCase(repo transfer.TransferRepository) *QueryTransferUseCase {
	return &QueryTransferUseCase{repo: repo}
}

type QueryTransferCommand struct {
	TransferID shared.TransferID
}

type QueryTransferResult struct {
	Transfer *transfer.Transfer
}

func (uc *QueryTransferUseCase) Execute(ctx context.Context, cmd QueryTransferCommand) (QueryTransferResult, error) {
	t, err := uc.repo.GetByID(ctx, cmd.TransferID)
	if err != nil {
		if errors.Is(err, transfer.ErrTransferNotFound) {
			return QueryTransferResult{}, ErrTransferNotFound
		}
		return QueryTransferResult{}, err
	}
	return QueryTransferResult{Transfer: t}, nil
}
