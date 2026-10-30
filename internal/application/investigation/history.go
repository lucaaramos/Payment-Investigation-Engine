package investigation

import (
	"context"
	"errors"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

type ListInvestigationsUseCase struct {
	repo persistence.InvestigationRepository
}

func NewListInvestigationsUseCase(repo persistence.InvestigationRepository) *ListInvestigationsUseCase {
	return &ListInvestigationsUseCase{repo: repo}
}

type ListInvestigationsCommand struct {
	TransferID shared.TransferID
	Limit      int
	Offset     int
}

type ListInvestigationsResult struct {
	Investigations []*investigation.Investigation
	Total          int
}

func (uc *ListInvestigationsUseCase) Execute(ctx context.Context, cmd ListInvestigationsCommand) (ListInvestigationsResult, error) {
	if cmd.Limit <= 0 {
		cmd.Limit = 20
	}
	if cmd.Limit > 100 {
		cmd.Limit = 100
	}
	if cmd.Offset < 0 {
		cmd.Offset = 0
	}

	invs, err := uc.repo.GetByTransferID(ctx, cmd.TransferID)
	if err != nil {
		if errors.Is(err, investigation.ErrInvestigationNotFound) {
			return ListInvestigationsResult{Investigations: []*investigation.Investigation{}, Total: 0}, nil
		}
		return ListInvestigationsResult{}, err
	}

	// Simple pagination in memory (for now)
	start := cmd.Offset
	end := start + cmd.Limit
	if start > len(invs) {
		start = len(invs)
	}
	if end > len(invs) {
		end = len(invs)
	}

	return ListInvestigationsResult{
		Investigations: invs[start:end],
		Total:          len(invs),
	}, nil
}
