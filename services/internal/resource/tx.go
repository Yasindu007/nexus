package resource

import "context"

// Executor runs a single write against whatever transaction a TxRunner.RunInTx
// call is currently inside. It exists so a caller in a different package
// (Resource Manager's outbox writer, internal/outbox) can enlist its own
// write in the same database transaction as a Resource mutation, without
// this package knowing anything about that caller's schema — the coupling
// is one method wide, not a shared transaction type.
type Executor interface {
	Exec(ctx context.Context, sql string, args ...any) (rowsAffected int64, err error)
}

// TxRunner lets a caller run a sequence of Repository operations, plus its
// own additional writes via Executor, inside one database transaction. This
// is what makes Resource Manager's transactional-outbox requirement (writing
// a Resource row and enqueueing its lifecycle event atomically) possible
// without Repository itself knowing anything about events or outboxes —
// Repository stays exactly what its own doc comment says it is: a trusted
// persistence boundary, nothing else.
//
// Not every Repository implementation needs to support this (resourcetest's
// in-memory fake can satisfy it trivially, see resourcetest.Repository) —
// callers that need it should type-assert or accept TxRunner explicitly,
// the same way callers needing SetManagementMode already accept the full
// Repository interface rather than a narrower one.
type TxRunner interface {
	// RunInTx calls fn with a Repository whose writes participate in one
	// transaction, and an Executor enlisted in that same transaction. The
	// transaction commits if fn returns nil, and rolls back (undoing every
	// write fn made through txRepo or exec) if fn returns an error or
	// panics. fn must not retain txRepo or exec past its own return.
	RunInTx(ctx context.Context, fn func(ctx context.Context, txRepo Repository, exec Executor) error) error
}
