//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/audit"
	"github.com/nexus-cloud-platform/nexus/internal/dbtest"
)

func testRecord(actionID uuid.UUID) audit.Record {
	userID := uuid.New()
	return audit.Record{
		AuditID:           uuid.New(),
		ActionID:          actionID,
		ActionType:        "CreateOrganization",
		ActionVersion:     1,
		CallerUserID:      &userID,
		OrganizationID:    uuid.New(),
		TargetResourceIDs: []uuid.UUID{uuid.New()},
		Decision:          audit.DecisionAllow,
		MatchedRule:       "bootstrap: CreateOrganization is open to any authenticated human",
		ErrorCode:         "",
		Timestamp:         time.Now().UTC().Truncate(time.Microsecond),
	}
}

func TestRepository_AppendAndListByActionID(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	repo := New(pool)
	ctx := context.Background()

	rec := testRecord(uuid.New())
	if err := repo.Append(ctx, rec); err != nil {
		t.Fatalf("Append: %v", err)
	}

	got, err := repo.ListByActionID(ctx, rec.ActionID)
	if err != nil {
		t.Fatalf("ListByActionID: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("ListByActionID: got %d records, want 1", len(got))
	}
	if got[0].AuditID != rec.AuditID || got[0].Decision != rec.Decision || got[0].MatchedRule != rec.MatchedRule {
		t.Fatalf("ListByActionID: got %+v, want %+v", got[0], rec)
	}
	if *got[0].CallerUserID != *rec.CallerUserID {
		t.Fatalf("CallerUserID mismatch: got %s, want %s", *got[0].CallerUserID, *rec.CallerUserID)
	}
	if len(got[0].TargetResourceIDs) != 1 || got[0].TargetResourceIDs[0] != rec.TargetResourceIDs[0] {
		t.Fatalf("TargetResourceIDs mismatch: got %+v, want %+v", got[0].TargetResourceIDs, rec.TargetResourceIDs)
	}
}

func TestRepository_ListByOperationID(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	repo := New(pool)
	ctx := context.Background()

	opID := uuid.New()
	rec := testRecord(uuid.New())
	rec.OperationID = &opID
	if err := repo.Append(ctx, rec); err != nil {
		t.Fatalf("Append: %v", err)
	}

	// A second, unrelated record must not show up in the operation-scoped list.
	other := testRecord(uuid.New())
	if err := repo.Append(ctx, other); err != nil {
		t.Fatalf("Append (unrelated): %v", err)
	}

	got, err := repo.ListByOperationID(ctx, opID)
	if err != nil {
		t.Fatalf("ListByOperationID: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("ListByOperationID: got %d records, want 1", len(got))
	}
	if got[0].OperationID == nil || *got[0].OperationID != opID {
		t.Fatalf("OperationID mismatch: got %+v, want %s", got[0].OperationID, opID)
	}
}

func TestRepository_ListByActionID_Empty(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	repo := New(pool)
	ctx := context.Background()

	got, err := repo.ListByActionID(ctx, uuid.New())
	if err != nil {
		t.Fatalf("ListByActionID: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListByActionID: got %d records, want 0", len(got))
	}
}
