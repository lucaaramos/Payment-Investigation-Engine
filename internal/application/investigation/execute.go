package investigation

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/diagnosis"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/sources"
	"golang.org/x/sync/errgroup"
)

var (
	ErrTransferNotFound    = errors.New("transfer not found")
	ErrInvestigationFailed = errors.New("investigation failed")
	ErrNoSourcesConfigured = errors.New("no sources configured")
)

type ExecuteInvestigationUseCase struct {
	transferRepo      transfer.TransferRepository
	investigationRepo persistence.InvestigationRepository
	txManager         persistence.TxManager
	sourceRegistry    sources.SourceRegistry
	diagnosisEngine   *diagnosis.Engine
	correlationEngine *diagnosis.CorrelationEngine
	rulesVersion      string
	maxConcurrency    int
	defaultTimeout    time.Duration
}

func NewExecuteInvestigationUseCase(
	transferRepo transfer.TransferRepository,
	investigationRepo persistence.InvestigationRepository,
	txManager persistence.TxManager,
	sourceRegistry sources.SourceRegistry,
	rulesVersion string,
	maxConcurrency int,
	defaultTimeout time.Duration,
) *ExecuteInvestigationUseCase {
	return &ExecuteInvestigationUseCase{
		transferRepo:      transferRepo,
		investigationRepo: investigationRepo,
		txManager:         txManager,
		sourceRegistry:    sourceRegistry,
		diagnosisEngine:   diagnosis.NewEngine(rulesVersion),
		correlationEngine: diagnosis.NewCorrelationEngine(),
		rulesVersion:      rulesVersion,
		maxConcurrency:    maxConcurrency,
		defaultTimeout:    defaultTimeout,
	}
}

type ExecuteInvestigationCommand struct {
	TransferID    shared.TransferID
	CorrelationID string
}

type ExecuteInvestigationResult struct {
	Investigation *investigation.Investigation
}

func (uc *ExecuteInvestigationUseCase) Execute(ctx context.Context, cmd ExecuteInvestigationCommand) (ExecuteInvestigationResult, error) {
	t, err := uc.transferRepo.GetByID(ctx, cmd.TransferID)
	if err != nil {
		if errors.Is(err, transfer.ErrTransferNotFound) {
			return ExecuteInvestigationResult{}, ErrTransferNotFound
		}
		return ExecuteInvestigationResult{}, err
	}

	inv := investigation.NewInvestigation(cmd.TransferID, cmd.CorrelationID, uc.rulesVersion)

	if err := uc.investigationRepo.Save(ctx, inv); err != nil {
		return ExecuteInvestigationResult{}, err
	}

	adapters := uc.sourceRegistry.GetEnabledAdapters()
	if len(adapters) == 0 {
		inv.Fail()
		_ = uc.investigationRepo.Save(ctx, inv)
		return ExecuteInvestigationResult{}, ErrNoSourcesConfigured
	}

	internalResult := uc.buildInternalSourceResult(t)
	inv.AddSourceQueried(shared.SourceInternal)

	extResults := uc.queryExternalSources(ctx, adapters, t, inv)

	allResults := append([]*investigation.SourceResult{internalResult}, extResults...)
	knownRefs := uc.buildKnownReferences(t)
	correlations := uc.correlationEngine.CorrelateAllWithKnownRefs(internalResult, extResults, knownRefs)

	diag := uc.diagnosisEngine.Diagnose(allResults, correlations)
	inv.Complete(diag.Code, diag.Summary, diag.Evidence, diag.Limitations)

	if err := uc.persistResults(ctx, inv, allResults, correlations); err != nil {
		inv.Fail()
		_ = uc.investigationRepo.Save(ctx, inv)
		return ExecuteInvestigationResult{}, err
	}

	return ExecuteInvestigationResult{Investigation: inv}, nil
}

func (uc *ExecuteInvestigationUseCase) buildInternalSourceResult(t *transfer.Transfer) *investigation.SourceResult {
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

	amount := t.Amount
	currency := t.Currency
	now := time.Now()

	return &investigation.SourceResult{
		ID:               shared.NewSourceResultID(),
		InvestigationID:  shared.InvestigationID(""),
		SourceName:       shared.SourceInternal,
		QueryStatus:      investigation.QueryStatusSuccess,
		NormalizedStatus: &normStatus,
		SourceReference:  t.ExternalRef,
		ExternalID:       "",
		Amount:           &amount,
		Currency:         &currency,
		EventAt:          &t.CreatedAt,
		QueriedAt:        now,
	}
}

func (uc *ExecuteInvestigationUseCase) queryExternalSources(
	ctx context.Context,
	adapters []source.SourceAdapter,
	t *transfer.Transfer,
	inv *investigation.Investigation,
) []*investigation.SourceResult {
	results := make([]*investigation.SourceResult, 0, len(adapters))
	var mu sync.Mutex

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(uc.maxConcurrency)

	req := source.QueryRequest{
		TransferID:     t.ID,
		ExternalRef:    t.ExternalRef,
		Amount:         func() *int64 { a := t.Amount.Int64(); return &a }(),
		Currency:       func() *string { c := t.Currency.String(); return &c }(),
		CorrelationIDs: uc.buildCorrelationIDs(t),
	}

	for _, adapter := range adapters {
		if adapter.Name() == shared.SourceInternal {
			continue
		}
		adapter := adapter
		inv.AddSourceQueried(adapter.Name())

		g.Go(func() error {
			timeout := uc.defaultTimeout
			if cfg := adapter.Config().Timeout; cfg > 0 {
				timeout = time.Duration(cfg) * time.Millisecond
			}
			ctxTimeout, cancel := context.WithTimeout(gctx, timeout)
			defer cancel()

			result, err := adapter.Query(ctxTimeout, req)
			sr := uc.convertSourceResult(adapter.Name(), result, err, inv.ID)

			mu.Lock()
			results = append(results, sr)
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()
	return results
}

func (uc *ExecuteInvestigationUseCase) buildCorrelationIDs(t *transfer.Transfer) map[string]string {
	ids := make(map[string]string)
	for _, ref := range t.KnownExternalRefs {
		ids[string(ref.SourceName)] = ref.SourceRef
		if ref.ExternalID != "" {
			ids[string(ref.SourceName)+"_id"] = ref.ExternalID
		}
	}
	return ids
}

func (uc *ExecuteInvestigationUseCase) buildKnownReferences(t *transfer.Transfer) map[shared.SourceName]diagnosis.KnownReference {
	refs := make(map[shared.SourceName]diagnosis.KnownReference, len(t.KnownExternalRefs))
	for _, ref := range t.KnownExternalRefs {
		refs[ref.SourceName] = diagnosis.KnownReference{
			SourceRef:  ref.SourceRef,
			ExternalID: ref.ExternalID,
		}
	}
	return refs
}

func (uc *ExecuteInvestigationUseCase) convertSourceResult(
	sourceName shared.SourceName,
	result source.SourceResult,
	err error,
	invID shared.InvestigationID,
) *investigation.SourceResult {
	resolvedSource := result.SourceName
	if resolvedSource == "" {
		resolvedSource = sourceName
	}

	sr := &investigation.SourceResult{
		ID:              shared.NewSourceResultID(),
		InvestigationID: invID,
		SourceName:      resolvedSource,
		QueriedAt:       time.Now(),
	}

	if err != nil {
		var se *source.SourceError
		if errors.As(err, &se) {
			sr.QueryStatus = uc.mapSourceErrorToQueryStatus(se.Code)
			sr.ErrorCode = &se.Code
			sr.ErrorMessageSafe = se.Message
		} else {
			sr.QueryStatus = investigation.QueryStatusCommError
			code := "SOURCE_UNKNOWN_ERROR"
			sr.ErrorCode = &code
			sr.ErrorMessageSafe = "Unknown error querying source"
		}
		return sr
	}

	sr.QueryStatus = result.QueryStatus
	sr.SourceReference = result.SourceReference
	sr.ExternalID = result.ExternalID
	if result.Amount != nil {
		a := money.Money(*result.Amount)
		sr.Amount = &a
	}
	if result.Currency != nil {
		if c, parseErr := money.ParseCurrency(*result.Currency); parseErr == nil {
			sr.Currency = &c
		}
	}
	sr.EventAt = uc.parseTime(result.EventAt)
	sr.ErrorCode = result.ErrorCode
	sr.ErrorMessageSafe = result.ErrorMessageSafe
	sr.RawResponseHash = result.RawResponseHash

	if result.NormalizedStatus != nil {
		sr.NormalizedStatus = result.NormalizedStatus
	}

	return sr
}

func (uc *ExecuteInvestigationUseCase) mapSourceErrorToQueryStatus(code string) investigation.QueryStatus {
	switch code {
	case "SOURCE_TIMEOUT":
		return investigation.QueryStatusTimeout
	case "SOURCE_UNAVAILABLE":
		return investigation.QueryStatusCommError
	case "SOURCE_INVALID_RESPONSE":
		return investigation.QueryStatusInvalidResponse
	case "SOURCE_NOT_FOUND":
		return investigation.QueryStatusNotFound
	case "SOURCE_AUTH_FAILED":
		return investigation.QueryStatusCommError
	case "SOURCE_RATE_LIMITED":
		return investigation.QueryStatusCommError
	default:
		return investigation.QueryStatusCommError
	}
}

func (uc *ExecuteInvestigationUseCase) parseTime(s *string) *time.Time {
	if s == nil {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, *s); err == nil {
		return &t
	}
	return nil
}

func (uc *ExecuteInvestigationUseCase) persistResults(
	ctx context.Context,
	inv *investigation.Investigation,
	results []*investigation.SourceResult,
	correlations []diagnosis.Correlation,
) error {
	for i := range results {
		results[i].InvestigationID = inv.ID
	}

	events := uc.buildEvents(inv, results, correlations)

	saveAll := func(repo persistence.InvestigationRepository) error {
		if err := repo.SaveSourceResults(ctx, results); err != nil {
			return err
		}
		if err := repo.SaveEvents(ctx, events); err != nil {
			return err
		}
		return repo.Save(ctx, inv)
	}

	if uc.txManager != nil {
		return uc.txManager.WithTx(ctx, func(tx persistence.Tx) error {
			return saveAll(tx.InvestigationRepo())
		})
	}

	return saveAll(uc.investigationRepo)
}

func (uc *ExecuteInvestigationUseCase) buildEvents(
	inv *investigation.Investigation,
	results []*investigation.SourceResult,
	correlations []diagnosis.Correlation,
) []*investigation.InvestigationEvent {
	events := make([]*investigation.InvestigationEvent, 0)

	events = append(events, investigation.NewInvestigationEvent(
		inv.ID, investigation.EventTypeStarted, inv.CorrelationID, map[string]any{
			"transfer_id": inv.TransferID.String(),
		},
	))

	for _, r := range results {
		events = append(events, investigation.NewInvestigationEvent(
			inv.ID, investigation.EventTypeSourceQueried, inv.CorrelationID, map[string]any{
				"source": r.SourceName.String(),
			},
		))
		events = append(events, investigation.NewInvestigationEvent(
			inv.ID, investigation.EventTypeSourceResponded, inv.CorrelationID, map[string]any{
				"source":       r.SourceName.String(),
				"query_status": r.QueryStatus,
				"normalized_status": func() string {
					if r.NormalizedStatus != nil {
						return string(*r.NormalizedStatus)
					}
					return ""
				}(),
			},
		))
	}

	for _, c := range correlations {
		events = append(events, investigation.NewInvestigationEvent(
			inv.ID, investigation.EventTypeCorrelated, inv.CorrelationID, map[string]any{
				"source":         c.SourceName.String(),
				"result":         c.Result,
				"matched_fields": c.MatchedFields,
			},
		))
	}

	events = append(events, investigation.NewInvestigationEvent(
		inv.ID, investigation.EventTypeDiagnosed, inv.CorrelationID, map[string]any{
			"diagnosis_code": inv.DiagnosisCode.String(),
			"summary":        inv.DiagnosisSummary,
		},
	))

	events = append(events, investigation.NewInvestigationEvent(
		inv.ID, investigation.EventTypePersisted, inv.CorrelationID, map[string]any{},
	))

	return events
}
