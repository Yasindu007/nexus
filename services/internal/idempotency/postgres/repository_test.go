//go:build integration

package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/dbtest"
)

func TestRepository_StoreAndLookupRoundTrip(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	repo := New(pool)
	ctx := context.Background()

	key := "idem-key-1"
	actionType := "CreateProject"
	caller := uuid.New()
	org := uuid.New()
	target := uuid.Nil // creation-style action: no pre-existing target

	if err := repo.Store(ctx, key, actionType, caller, org, target, 200, []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("Store: %v", err)
	}

	status, body, found, err := repo.Lookup(ctx, key, actionType, caller, org, target)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if !found {
		t.Fatal("Lookup: expected found=true")
	}
	if status != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("Lookup returned (%d, %q), want (200, {\"ok\":true})", status, body)
	}
}

func TestRepository_Lookup_NotFound(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	repo := New(pool)
	ctx := context.Background()

	_, _, found, err := repo.Lookup(ctx, "no-such-key", "CreateProject", uuid.New(), uuid.New(), uuid.Nil)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if found {
		t.Fatal("Lookup: expected found=false for an unstored key")
	}
}

// TestRepository_Lookup_DoesNotCrossTargetResource is the regression test for
// the security-review finding: reusing the same (key, actionType, caller,
// organization) against a different targetResourceID must NOT hit the first
// resource's cached response. Before target_resource_id was added to the
// lookup/store key, a caller holding a Resource-scope grant on resource A
// only could replay A's cached success for a request against resource B,
// with zero policy evaluation for B.
func TestRepository_Lookup_DoesNotCrossTargetResource(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	repo := New(pool)
	ctx := context.Background()

	key := "idem-key-shared"
	actionType := "CancelOperation"
	caller := uuid.New()
	org := uuid.New()
	resourceA := uuid.New()
	resourceB := uuid.New()

	if err := repo.Store(ctx, key, actionType, caller, org, resourceA, 200, []byte(`{"operationId":"A"}`)); err != nil {
		t.Fatalf("Store for resource A: %v", err)
	}

	_, _, found, err := repo.Lookup(ctx, key, actionType, caller, org, resourceB)
	if err != nil {
		t.Fatalf("Lookup for resource B: %v", err)
	}
	if found {
		t.Fatal("Lookup for resource B incorrectly hit resource A's cached response — the idempotency key must be scoped per target resource")
	}

	// The original (key, actionType, caller, org, resourceA) lookup must
	// still hit — this isn't a blanket cache-miss regression.
	status, body, found, err := repo.Lookup(ctx, key, actionType, caller, org, resourceA)
	if err != nil {
		t.Fatalf("Lookup for resource A: %v", err)
	}
	if !found || status != 200 || string(body) != `{"operationId":"A"}` {
		t.Fatalf("Lookup for resource A = (found=%v, status=%d, body=%q), want (true, 200, the A body)", found, status, body)
	}
}
