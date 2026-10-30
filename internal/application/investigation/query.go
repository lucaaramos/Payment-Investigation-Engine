package investigation

import (
	"context"
	"errors"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

var ErrInvestigationNotFound = errors.New("investigation not found")

type QueryInvestigationUseCase struct {
	repo persistence.InvestigationRepository
}

func NewQueryInvestigationUseCase(repo persistence.InvestigationRepository) *QueryInvestigationUseCase {
	return &QueryInvestigationUseCase{repo: repo}
}

type QueryInvestigationCommand struct {
	InvestigationID shared.InvestigationID
}

type QueryInvestigationResult struct {
	Investigation *investigation.Investigation
	SourceResults []*investigation.SourceResult
	Events        []*investigation.InvestigationEvent
}

func (uc *QueryInvestigationUseCase) Execute(ctx context.Context, cmd QueryInvestigationCommand) (QueryInvestigationResult, error) {
	inv, err := uc.repo.GetByID(ctx, cmd.InvestigationID)
	if err != nil {
		if errors.Is(err, investigation.ErrInvestigationNotFound) {
			return QueryInvestigationResult{}, ErrInvestigationNotFound
		}
		return QueryInvestigationResult{}, err
	}

	sourceResults, err := uc.repo.GetSourceResults(ctx, cmd.InvestigationID)
	if err != nil {
		return QueryInvestigationResult{}, err
	}

	events, err := uc.repo.GetEvents(ctx, cmd.InvestigationID)
	if err != nil {
		return QueryInvestigationResult{}, err
	}

	return QueryInvestigationResult{
		Investigation: inv,
		SourceResults: sourceResults,
		Events:        events,
	}, nil
}
