package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// errNestedTx guards against a caller trying to start a second transaction
// from inside RunInTx's own callback — the Repository handed to fn has
// pool == nil specifically so this can be detected, rather than silently
// starting a savepoint no caller asked for.
var errNestedTx = errors.New("postgres: RunInTx called on a Repository already inside a transaction")

// RunInTx implements resource.TxRunner. See resource.TxRunner's doc comment
// for the contract; this is the one concrete implementation.
func (r *Repository) RunInTx(ctx context.Context, fn func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error) error {
	if r.pool == nil {
		return errNestedTx
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op; rollback after a real failure is best-effort cleanup

	txRepo := &Repository{db: tx} // pool left nil: see errNestedTx above
	if err := fn(ctx, txRepo, txExecutor{tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// txExecutor adapts a pgx.Tx to resource.Executor, so a caller in another
// package (internal/outbox) can enlist its own write in the same
// transaction as a Resource mutation without importing pgx itself.
type txExecutor struct{ tx pgx.Tx }

func (e txExecutor) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := e.tx.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
