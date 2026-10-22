package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

type txManager struct {
	pool *pgxpool.Pool
}

func NewTxManager(pool *pgxpool.Pool) persistence.TxManager {
	return &txManager{pool: pool}
}

func (m *txManager) Begin() (persistence.Tx, error) {
	tx, err := m.pool.Begin(context.Background())
	if err != nil {
		return nil, err
	}
	return &pgxTx{tx: tx}, nil
}

func (m *txManager) WithTx(ctx context.Context, fn func(persistence.Tx) error) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	pgxTx := &pgxTx{tx: tx}
	if err := fn(pgxTx); err != nil {
		_ = pgxTx.Rollback()
		return err
	}
	return pgxTx.Commit()
}

type pgxTx struct {
	tx interface {
		Commit(context.Context) error
		Rollback(context.Context) error
	}
}

func (t *pgxTx) Commit() error {
	return t.tx.Commit(context.Background())
}

func (t *pgxTx) Rollback() error {
	return t.tx.Rollback(context.Background())
}

func (t *pgxTx) TransferRepo() persistence.TransferRepository {
	return nil // Not implemented for Tx
}

func (t *pgxTx) InvestigationRepo() persistence.InvestigationRepository {
	return nil // Not implemented for Tx
}
