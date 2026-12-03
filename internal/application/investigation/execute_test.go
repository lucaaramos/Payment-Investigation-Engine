package investigation

import (
	"context"
	"errors"
	"testing"
	"time"

	domainInv "github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

type stubTransferRepo struct {
	t *transfer.Transfer
}

func (r *stubTransferRepo) Save(ctx context.Context, t *transfer.Transfer) error { return nil }
func (r *stubTransferRepo) GetByID(ctx context.Context, id shared.TransferID) (*transfer.Transfer, error) {
	if r.t == nil || r.t.ID != id {
		return nil, transfer.ErrTransferNotFound
	}
	return r.t, nil
}
func (r *stubTransferRepo) GetByExternalRef(ctx context.Context, externalRef string) (*transfer.Transfer, error) {
	return nil, transfer.ErrTransferNotFound
}
func (r *stubTransferRepo) ExistsByID(ctx context.Context, id shared.TransferID) (bool, error) {
	return r.t != nil && r.t.ID == id, nil
}

type stubInvestigationRepo struct {
	savedInvs    []*domainInv.Investigation
	savedResults []*domainInv.SourceResult
	savedEvents  []*domainInv.InvestigationEvent
	failOnEvents error
}

func (r *stubInvestigationRepo) Save(ctx context.Context, inv *domainInv.Investigation) error {
	cp := *inv
	r.savedInvs = append(r.savedInvs, &cp)
	return nil
}
func (r *stubInvestigationRepo) SaveSourceResults(ctx context.Context, results []*domainInv.SourceResult) error {
	r.savedResults = append(r.savedResults, results...)
	return nil
}
func (r *stubInvestigationRepo) SaveEvents(ctx context.Context, events []*domainInv.InvestigationEvent) error {
	if r.failOnEvents != nil {
		return r.failOnEvents
	}
	r.savedEvents = append(r.savedEvents, events...)
	return nil
}
func (r *stubInvestigationRepo) GetByID(ctx context.Context, id shared.InvestigationID) (*domainInv.Investigation, error) {
	return nil, domainInv.ErrInvestigationNotFound
}
func (r *stubInvestigationRepo) GetByTransferID(ctx context.Context, transferID shared.TransferID) ([]*domainInv.Investigation, error) {
	return nil, nil
}
func (r *stubInvestigationRepo) GetSourceResults(ctx context.Context, investigationID shared.InvestigationID) ([]*domainInv.SourceResult, error) {
	return nil, nil
}
func (r *stubInvestigationRepo) GetEvents(ctx context.Context, investigationID shared.InvestigationID) ([]*domainInv.InvestigationEvent, error) {
	return nil, nil
}

type stubTx struct {
	invRepo    *stubInvestigationRepo
	committed  bool
	rolledBack bool
}

func (t *stubTx) Commit() error                                          { t.committed = true; return nil }
func (t *stubTx) Rollback() error                                        { t.rolledBack = true; return nil }
func (t *stubTx) TransferRepo() persistence.TransferRepository           { return nil }
func (t *stubTx) InvestigationRepo() persistence.InvestigationRepository { return t.invRepo }

type stubTxManager struct {
	tx      *stubTx
	withTxN int
}

func (m *stubTxManager) Begin() (persistence.Tx, error) { return m.tx, nil }
func (m *stubTxManager) WithTx(ctx context.Context, fn func(persistence.Tx) error) error {
	m.withTxN++
	if err := fn(m.tx); err != nil {
		_ = m.tx.Rollback()
		return err
	}
	return m.tx.Commit()
}

type stubAdapter struct {
	name shared.SourceName
	res  source.SourceResult
}

func (a *stubAdapter) Name() shared.SourceName { return a.name }
func (a *stubAdapter) Query(ctx context.Context, req source.QueryRequest) (source.SourceResult, error) {
	return a.res, nil
}
func (a *stubAdapter) HealthCheck(ctx context.Context) error { return nil }
func (a *stubAdapter) Config() source.AdapterConfig          { return source.AdapterConfig{Timeout: 1000} }

type stubRegistry struct {
	adapters []source.SourceAdapter
}

func (r *stubRegistry) GetEnabledAdapters() []source.SourceAdapter { return r.adapters }
func (r *stubRegistry) GetAdapter(name shared.SourceName) (source.SourceAdapter, bool) {
	for _, a := range r.adapters {
		if a.Name() == name {
			return a, true
		}
	}
	return nil, false
}
func (r *stubRegistry) RegisterAdapter(adapter source.SourceAdapter) {
	r.adapters = append(r.adapters, adapter)
}

func TestExecuteInvestigationUseCase_PersistsAtomicallyWithTxManager(t *testing.T) {
	tr := transfer.NewTransfer("EXT-TX-001", money.Money(150000), money.CurrencyARS, transfer.InternalStatusPending)
	confirmed := domainInv.NormalizedStatusConfirmed
	amt := int64(150000)
	curr := "ARS"

	txRepo := &stubInvestigationRepo{}
	tx := &stubTx{invRepo: txRepo}
	txMgr := &stubTxManager{tx: tx}
	outerRepo := &stubInvestigationRepo{}

	reg := &stubRegistry{
		adapters: []source.SourceAdapter{
			&stubAdapter{
				name: shared.SourceProviderA,
				res: source.SourceResult{
					SourceName:       shared.SourceProviderA,
					QueryStatus:      domainInv.QueryStatusSuccess,
					NormalizedStatus: &confirmed,
					SourceReference:  "EXT-TX-001",
					Amount:           &amt,
					Currency:         &curr,
				},
			},
		},
	}

	uc := NewExecuteInvestigationUseCase(
		&stubTransferRepo{t: tr},
		outerRepo,
		txMgr,
		reg,
		"v1.0.0",
		2,
		2*time.Second,
	)

	res, err := uc.Execute(context.Background(), ExecuteInvestigationCommand{
		TransferID:    tr.ID,
		CorrelationID: "corr-tx-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if txMgr.withTxN != 1 {
		t.Fatalf("expected WithTx to be called once, got %d", txMgr.withTxN)
	}
	if !tx.committed || tx.rolledBack {
		t.Fatalf("expected tx committed=true rolledBack=false, got committed=%v rolledBack=%v", tx.committed, tx.rolledBack)
	}
	if len(txRepo.savedResults) != 2 {
		t.Fatalf("expected 2 source results persisted in tx, got %d", len(txRepo.savedResults))
	}
	if len(txRepo.savedEvents) == 0 {
		t.Fatalf("expected events persisted in tx")
	}
	if len(txRepo.savedInvs) != 1 || txRepo.savedInvs[0].ExecutionStatus != domainInv.ExecutionStatusCompleted {
		t.Fatalf("expected completed investigation persisted in tx")
	}
	if res.Investigation.DiagnosisCode == nil || *res.Investigation.DiagnosisCode != domainInv.DiagnosisConfirmed {
		t.Fatalf("expected CONFIRMED diagnosis, got %v", res.Investigation.DiagnosisCode)
	}
}

func TestExecuteInvestigationUseCase_RollsBackOnTxFailure(t *testing.T) {
	tr := transfer.NewTransfer("EXT-TX-002", money.Money(150000), money.CurrencyARS, transfer.InternalStatusPending)
	confirmed := domainInv.NormalizedStatusConfirmed
	amt := int64(150000)
	curr := "ARS"

	txRepo := &stubInvestigationRepo{failOnEvents: errors.New("db write error")}
	tx := &stubTx{invRepo: txRepo}
	txMgr := &stubTxManager{tx: tx}
	outerRepo := &stubInvestigationRepo{}

	reg := &stubRegistry{
		adapters: []source.SourceAdapter{
			&stubAdapter{
				name: shared.SourceProviderA,
				res: source.SourceResult{
					SourceName:       shared.SourceProviderA,
					QueryStatus:      domainInv.QueryStatusSuccess,
					NormalizedStatus: &confirmed,
					SourceReference:  "EXT-TX-002",
					Amount:           &amt,
					Currency:         &curr,
				},
			},
		},
	}

	uc := NewExecuteInvestigationUseCase(
		&stubTransferRepo{t: tr},
		outerRepo,
		txMgr,
		reg,
		"v1.0.0",
		2,
		2*time.Second,
	)

	_, err := uc.Execute(context.Background(), ExecuteInvestigationCommand{
		TransferID:    tr.ID,
		CorrelationID: "corr-tx-2",
	})
	if err == nil {
		t.Fatalf("expected error on tx failure, got nil")
	}
	if tx.committed || !tx.rolledBack {
		t.Fatalf("expected tx rolledBack=true committed=false, got committed=%v rolledBack=%v", tx.committed, tx.rolledBack)
	}
	if len(outerRepo.savedInvs) < 2 || outerRepo.savedInvs[len(outerRepo.savedInvs)-1].ExecutionStatus != domainInv.ExecutionStatusFailed {
		t.Fatalf("expected investigation to be marked FAILED after rollback")
	}
}
