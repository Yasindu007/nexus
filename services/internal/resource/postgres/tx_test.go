//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// TestRunInTx_CommitsTxRepoAndExecutorTogether proves txRepo (typed writes)
// and exec (raw writes, e.g. an outbox insert) share one transaction: a raw
// exec.Exec write against a row txRepo.Create just made — still uncommitted
// at that point — must see it, and both must be durable together once
// RunInTx returns nil.
func TestRunInTx_CommitsTxRepoAndExecutorTogether(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	var createdID uuid.UUID
	err := repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		created, err := txRepo.Create(ctx, testCreateInput(orgID, "tx-commit"))
		if err != nil {
			return err
		}
		createdID = created.Metadata.ResourceID

		// A raw write via exec, in the same transaction, against the row
		// txRepo just created (uncommitted at this point) -- proves exec
		// and txRepo aren't independent connections.
		affected, err := exec.Exec(ctx, "UPDATE resources SET name = $1 WHERE resource_id = $2", "renamed-via-exec", createdID)
		if err != nil {
			return err
		}
		if affected != 1 {
			t.Fatalf("exec.Exec affected %d rows, want 1", affected)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunInTx: %v", err)
	}

	got, err := repo.Get(ctx, createdID)
	if err != nil {
		t.Fatalf("Get after commit: %v", err)
	}
	if got.Metadata.Name != "renamed-via-exec" {
		t.Fatalf("Name = %q, want %q (exec's write inside RunInTx must have committed)", got.Metadata.Name, "renamed-via-exec")
	}
}

// TestRunInTx_RollsBackTxRepoAndExecutorTogether proves an error from fn
// undoes every write made through both txRepo and exec -- nothing partial
// survives.
func TestRunInTx_RollsBackTxRepoAndExecutorTogether(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	sentinel := errors.New("deliberate failure")
	var createdID uuid.UUID
	err := repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		created, err := txRepo.Create(ctx, testCreateInput(orgID, "tx-rollback"))
		if err != nil {
			return err
		}
		createdID = created.Metadata.ResourceID

		if _, err := exec.Exec(ctx, "UPDATE resources SET name = $1 WHERE resource_id = $2", "should-not-persist", createdID); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("RunInTx: got %v, want the sentinel error", err)
	}

	if _, err := repo.Get(ctx, createdID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("Get after rollback: got %v, want resource.ErrNotFound (the Create must not have persisted)", err)
	}
}

// TestRunInTx_RejectsNestedCall confirms a Repository already inside a
// transaction (the txRepo RunInTx hands to fn) refuses a nested RunInTx
// call rather than silently starting an unrelated transaction.
func TestRunInTx_RejectsNestedCall(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	err := repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		nested, ok := txRepo.(resource.TxRunner)
		if !ok {
			t.Fatal("txRepo does not implement resource.TxRunner")
		}
		err := nested.RunInTx(ctx, func(context.Context, resource.Repository, resource.Executor) error {
			t.Fatal("nested RunInTx's fn must never run")
			return nil
		})
		if !errors.Is(err, errNestedTx) {
			t.Fatalf("nested RunInTx: got %v, want errNestedTx", err)
		}
		return err
	})
	if !errors.Is(err, errNestedTx) {
		t.Fatalf("RunInTx: got %v, want errNestedTx", err)
	}
}
