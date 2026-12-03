package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

const rollbackTimeout = 5 * time.Second

type txManager struct {
	pool *pgxpool.Pool
}

func NewTxManager(pool *pgxpool.Pool) persistence.TxManager {
	return &txManager{pool: pool}
}

func (m *txManager) Begin() (persistence.Tx, error) {
	ctx := context.Background()
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &pgxTx{tx: tx, ctx: ctx}, nil
}

func (m *txManager) WithTx(ctx context.Context, fn func(persistence.Tx) error) (err error) {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		if rbErr := tx.Rollback(rbCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, rbErr)
		}
	}()

	pgxTx := &pgxTx{tx: tx, ctx: ctx}
	if err = fn(pgxTx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

type pgxTx struct {
	tx  pgx.Tx
	ctx context.Context
}

func (t *pgxTx) Commit() error {
	return t.tx.Commit(t.ctx)
}

func (t *pgxTx) Rollback() error {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(t.ctx), rollbackTimeout)
	defer cancel()
	return t.tx.Rollback(rbCtx)
}

func (t *pgxTx) TransferRepo() persistence.TransferRepository {
	return newTransferRepoWithDB(t.tx)
}

func (t *pgxTx) InvestigationRepo() persistence.InvestigationRepository {
	return newInvestigationRepoWithDB(t.tx)
}
