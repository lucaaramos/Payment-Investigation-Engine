package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

type DB struct {
	pool *pgxpool.Pool
}

func NewDB(ctx context.Context, dsn string, maxConns int32) (*DB, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	config.MaxConns = maxConns
	config.MinConns = 2
	config.MaxConnLifetime = 30 * time.Minute
	config.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}

	return &DB{pool: pool}, nil
}

func (db *DB) Close() {
	db.pool.Close()
}

func (db *DB) Pool() *pgxpool.Pool {
	return db.pool
}

func (db *DB) HealthCheck(ctx context.Context) error {
	return db.pool.Ping(ctx)
}

type dbtx interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

type transferRepo struct {
	db dbtx
}

func NewTransferRepo(db *pgxpool.Pool) persistence.TransferRepository {
	return newTransferRepoWithDB(db)
}

func newTransferRepoWithDB(db dbtx) persistence.TransferRepository {
	return &transferRepo{db: db}
}

func (r *transferRepo) Save(ctx context.Context, t *transfer.Transfer) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO transfers (id, external_ref, amount_minor, currency, internal_status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET
			external_ref = EXCLUDED.external_ref,
			amount_minor = EXCLUDED.amount_minor,
			currency = EXCLUDED.currency,
			internal_status = EXCLUDED.internal_status,
			updated_at = EXCLUDED.updated_at
	`, t.ID, t.ExternalRef, t.Amount.Int64(), t.Currency.String(), t.InternalStatus, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return err
	}

	for _, ref := range t.KnownExternalRefs {
		_, err = tx.Exec(ctx, `
			INSERT INTO transfer_external_references (id, transfer_id, source_name, source_ref, external_id, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (transfer_id, source_name, source_ref) DO UPDATE SET
				external_id = EXCLUDED.external_id
		`, shared.NewEventID(), t.ID, ref.SourceName, ref.SourceRef, ref.ExternalID, ref.CreatedAt)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *transferRepo) GetByID(ctx context.Context, id shared.TransferID) (*transfer.Transfer, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, external_ref, amount_minor, currency, internal_status, created_at, updated_at
		FROM transfers WHERE id = $1
	`, id)

	t, err := scanTransfer(row)
	if err != nil {
		return nil, err
	}

	refs, err := r.getExternalRefs(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	t.KnownExternalRefs = refs

	return t, nil
}

func (r *transferRepo) GetByExternalRef(ctx context.Context, externalRef string) (*transfer.Transfer, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, external_ref, amount_minor, currency, internal_status, created_at, updated_at
		FROM transfers WHERE external_ref = $1
	`, externalRef)

	t, err := scanTransfer(row)
	if err != nil {
		return nil, err
	}

	refs, err := r.getExternalRefs(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	t.KnownExternalRefs = refs

	return t, nil
}

func (r *transferRepo) ExistsByID(ctx context.Context, id shared.TransferID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM transfers WHERE id = $1)`, id).Scan(&exists)
	return exists, err
}

func (r *transferRepo) getExternalRefs(ctx context.Context, transferID shared.TransferID) ([]transfer.ExternalReference, error) {
	rows, err := r.db.Query(ctx, `
		SELECT source_name, source_ref, external_id, created_at
		FROM transfer_external_references WHERE transfer_id = $1
	`, transferID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	refs := make([]transfer.ExternalReference, 0)
	for rows.Next() {
		var ref transfer.ExternalReference
		var sourceName string
		if err := rows.Scan(&sourceName, &ref.SourceRef, &ref.ExternalID, &ref.CreatedAt); err != nil {
			return nil, err
		}
		ref.SourceName = shared.SourceName(sourceName)
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

func scanTransfer(row pgx.Row) (*transfer.Transfer, error) {
	var t transfer.Transfer
	var amount int64
	var currency string
	err := row.Scan(&t.ID, &t.ExternalRef, &amount, &currency, &t.InternalStatus, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, transfer.ErrTransferNotFound
		}
		return nil, err
	}
	t.Amount = money.Money(amount)
	t.Currency = money.Currency(currency)
	return &t, nil
}

type investigationRepo struct {
	db dbtx
}

func NewInvestigationRepo(db *pgxpool.Pool) persistence.InvestigationRepository {
	return newInvestigationRepoWithDB(db)
}

func newInvestigationRepoWithDB(db dbtx) persistence.InvestigationRepository {
	return &investigationRepo{db: db}
}

func (r *investigationRepo) Save(ctx context.Context, inv *investigation.Investigation) error {
	var diagCode *string
	if inv.DiagnosisCode != nil {
		code := inv.DiagnosisCode.String()
		diagCode = &code
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO investigations (id, transfer_id, execution_status, diagnosis_code, diagnosis_summary, rules_version, started_at, completed_at, correlation_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			execution_status = EXCLUDED.execution_status,
			diagnosis_code = EXCLUDED.diagnosis_code,
			diagnosis_summary = EXCLUDED.diagnosis_summary,
			completed_at = EXCLUDED.completed_at
	`, inv.ID, inv.TransferID, inv.ExecutionStatus, diagCode, inv.DiagnosisSummary, inv.RulesVersion, inv.StartedAt, inv.CompletedAt, inv.CorrelationID)
	return err
}

func (r *investigationRepo) SaveSourceResults(ctx context.Context, results []*investigation.SourceResult) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, sr := range results {
		var normStatus *string
		if sr.NormalizedStatus != nil {
			s := string(*sr.NormalizedStatus)
			normStatus = &s
		}
		var amount *int64
		if sr.Amount != nil {
			amount = ptr(sr.Amount.Int64())
		}
		var currency *string
		if sr.Currency != nil {
			currency = ptr(sr.Currency.String())
		}
		var eventAt *time.Time
		if sr.EventAt != nil {
			eventAt = sr.EventAt
		}
		var errorCode *string
		if sr.ErrorCode != nil {
			errorCode = sr.ErrorCode
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO source_results (id, investigation_id, source_name, query_status, normalized_status, source_reference, external_id, amount_minor, currency, event_at, queried_at, error_code, error_message_safe, raw_response_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		`, sr.ID, sr.InvestigationID, sr.SourceName, sr.QueryStatus, normStatus, sr.SourceReference, sr.ExternalID, amount, currency, eventAt, sr.QueriedAt, errorCode, sr.ErrorMessageSafe, sr.RawResponseHash)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *investigationRepo) SaveEvents(ctx context.Context, events []*investigation.InvestigationEvent) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, e := range events {
		details := "{}"
		if e.Details != nil {
			if raw, err := json.Marshal(e.Details); err == nil {
				details = string(raw)
			}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO investigation_events (id, investigation_id, event_type, occurred_at, details, correlation_id)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, e.ID, e.InvestigationID, e.EventType, e.OccurredAt, details, e.CorrelationID)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *investigationRepo) GetByID(ctx context.Context, id shared.InvestigationID) (*investigation.Investigation, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, transfer_id, execution_status, diagnosis_code, diagnosis_summary, rules_version, started_at, completed_at, correlation_id
		FROM investigations WHERE id = $1
	`, id)

	inv, err := scanInvestigation(row)
	if err != nil {
		if errors.Is(err, investigation.ErrInvestigationNotFound) {
			return nil, err
		}
		return nil, err
	}
	return inv, nil
}

func (r *investigationRepo) GetByTransferID(ctx context.Context, transferID shared.TransferID) ([]*investigation.Investigation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, transfer_id, execution_status, diagnosis_code, diagnosis_summary, rules_version, started_at, completed_at, correlation_id
		FROM investigations WHERE transfer_id = $1 ORDER BY started_at DESC
	`, transferID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	invs := make([]*investigation.Investigation, 0)
	for rows.Next() {
		inv, err := scanInvestigation(rows)
		if err != nil {
			return nil, err
		}
		invs = append(invs, inv)
	}
	return invs, rows.Err()
}

func scanInvestigation(row pgx.Row) (*investigation.Investigation, error) {
	var inv investigation.Investigation
	var diagCode sql.NullString
	var completedAt sql.NullTime
	err := row.Scan(&inv.ID, &inv.TransferID, &inv.ExecutionStatus, &diagCode, &inv.DiagnosisSummary, &inv.RulesVersion, &inv.StartedAt, &completedAt, &inv.CorrelationID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, investigation.ErrInvestigationNotFound
		}
		return nil, err
	}
	if diagCode.Valid {
		code := investigation.DiagnosisCode(diagCode.String)
		inv.DiagnosisCode = &code
	}
	if completedAt.Valid {
		t := completedAt.Time
		inv.CompletedAt = &t
	}
	return &inv, nil
}

func (r *investigationRepo) GetSourceResults(ctx context.Context, investigationID shared.InvestigationID) ([]*investigation.SourceResult, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, investigation_id, source_name, query_status, normalized_status, source_reference, external_id, amount_minor, currency, event_at, queried_at, error_code, error_message_safe, raw_response_hash
		FROM source_results WHERE investigation_id = $1
	`, investigationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]*investigation.SourceResult, 0)
	for rows.Next() {
		var sr investigation.SourceResult
		var normStatus sql.NullString
		var amount sql.NullInt64
		var currency sql.NullString
		var eventAt sql.NullTime
		var errorCode sql.NullString
		if err := rows.Scan(&sr.ID, &sr.InvestigationID, &sr.SourceName, &sr.QueryStatus, &normStatus, &sr.SourceReference, &sr.ExternalID, &amount, &currency, &eventAt, &sr.QueriedAt, &errorCode, &sr.ErrorMessageSafe, &sr.RawResponseHash); err != nil {
			return nil, err
		}
		if normStatus.Valid {
			ns := investigation.NormalizedStatus(normStatus.String)
			sr.NormalizedStatus = &ns
		}
		if amount.Valid {
			a := money.Money(amount.Int64)
			sr.Amount = &a
		}
		if currency.Valid {
			c := money.Currency(currency.String)
			sr.Currency = &c
		}
		if eventAt.Valid {
			sr.EventAt = &eventAt.Time
		}
		if errorCode.Valid {
			sr.ErrorCode = &errorCode.String
		}
		results = append(results, &sr)
	}
	return results, rows.Err()
}

func (r *investigationRepo) GetEvents(ctx context.Context, investigationID shared.InvestigationID) ([]*investigation.InvestigationEvent, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, investigation_id, event_type, occurred_at, details, correlation_id
		FROM investigation_events WHERE investigation_id = $1 ORDER BY occurred_at
	`, investigationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]*investigation.InvestigationEvent, 0)
	for rows.Next() {
		var e investigation.InvestigationEvent
		var details []byte
		if err := rows.Scan(&e.ID, &e.InvestigationID, &e.EventType, &e.OccurredAt, &details, &e.CorrelationID); err != nil {
			return nil, err
		}
		events = append(events, &e)
	}
	return events, rows.Err()
}

func ptr[T any](v T) *T {
	return &v
}
