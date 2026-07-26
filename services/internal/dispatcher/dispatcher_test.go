package dispatcher

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/audit"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

// fakeAuditRepo is an in-memory audit.Repository for unit tests — audit's
// only real implementation is Postgres-backed (integration-tag tests only),
// so dispatcher's own unit tests need a fake, mirroring resourcetest's role
// for resource.Repository.
type fakeAuditRepo struct {
	mu      sync.Mutex
	records []audit.Record
}

func (f *fakeAuditRepo) Append(ctx context.Context, rec audit.Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, rec)
	return nil
}

func (f *fakeAuditRepo) ListByActionID(ctx context.Context, actionID uuid.UUID) ([]audit.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []audit.Record
	for _, r := range f.records {
		if r.ActionID == actionID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeAuditRepo) ListByOperationID(ctx context.Context, operationID uuid.UUID) ([]audit.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []audit.Record
	for _, r := range f.records {
		if r.OperationID != nil && *r.OperationID == operationID {
			out = append(out, r)
		}
	}
	return out, nil
}

type testInput struct {
	Name string `json:"name"`
}

func (in testInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

type testInputValidator struct{}

func (testInputValidator) Validate(raw json.RawMessage) error {
	var in testInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	return in.Validate()
}

func newTestDispatcher(t *testing.T) (*Dispatcher, resource.Repository, *action.Registry, *fakeAuditRepo) {
	t.Helper()
	repo := resourcetest.New()
	reg := action.NewRegistry()
	pol := policy.NewEngine(repo)
	ops := operation.NewTracker(repo)
	auditRepo := &fakeAuditRepo{}
	logger := slog.New(slog.DiscardHandler)

	disp := New(reg, pol, ops, auditRepo, eventbus.NoopPublisher{}, logger)
	return disp, repo, reg, auditRepo
}

func humanCaller() identity.Identity {
	id := uuid.New()
	return identity.Identity{UserID: &id}
}

func syncEchoHandler() action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in testInput
		_ = json.Unmarshal(inv.Input, &in)
		return action.HandlerResult{Resource: resource.Resource{
			Metadata: resource.Metadata{ResourceID: uuid.New(), Kind: "TestKind", OrganizationID: inv.OrganizationID, Name: in.Name},
		}}, nil
	}
}

func longRunningHandler(succeed bool) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		if !succeed {
			return action.HandlerResult{}, errors.New("handler failed")
		}
		result, _ := json.Marshal(map[string]string{"ok": "true"})
		return action.HandlerResult{
			Resource:         resource.Resource{Metadata: resource.Metadata{ResourceID: uuid.New(), Kind: "Application", OrganizationID: inv.OrganizationID}},
			OperationOutcome: &action.OperationOutcome{Succeeded: true, Result: result},
		}, nil
	}
}

func TestInvoke_ActionNotFound(t *testing.T) {
	disp, _, _, _ := newTestDispatcher(t)
	_, err := disp.Invoke(context.Background(), InvokeRequest{ActionType: "DoesNotExist"})
	if !errors.Is(err, ErrActionNotFound) {
		t.Fatalf("got %v, want ErrActionNotFound", err)
	}
}

func TestInvoke_InvalidInput(t *testing.T) {
	disp, _, reg, auditRepo := newTestDispatcher(t)
	if err := reg.Register(action.Definition{
		ActionType: "TestAction", InputSchema: testInputValidator{}, RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed,
		Handler: syncEchoHandler(),
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	_, err := disp.Invoke(context.Background(), InvokeRequest{ActionType: "TestAction", Caller: humanCaller(), Input: []byte(`{}`)})
	var detailed *ErrInvalidInputDetailed
	if !errors.As(err, &detailed) {
		t.Fatalf("got %v, want *ErrInvalidInputDetailed", err)
	}

	records, _ := auditRepo.ListByActionID(context.Background(), uuid.Nil) // no-op sanity: won't match, just ensures no panic
	_ = records
	if len(auditRepo.records) != 1 {
		t.Fatalf("expected 1 audit record for invalid input, got %d", len(auditRepo.records))
	}
	if auditRepo.records[0].Decision != audit.DecisionDeny {
		t.Errorf("Decision = %s, want deny", auditRepo.records[0].Decision)
	}
}

func TestInvoke_PolicyDenied(t *testing.T) {
	disp, _, reg, auditRepo := newTestDispatcher(t)
	if err := reg.Register(action.Definition{
		ActionType: "TestAction", RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed, Handler: syncEchoHandler(),
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	_, err := disp.Invoke(context.Background(), InvokeRequest{
		ActionType: "TestAction", Caller: humanCaller(), OrganizationID: uuid.New(), Input: []byte(`{"name":"x"}`),
	})
	if !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("got %v, want ErrPolicyDenied", err)
	}
	if len(auditRepo.records) != 1 || auditRepo.records[0].Decision != audit.DecisionDeny {
		t.Fatalf("expected 1 deny audit record, got %+v", auditRepo.records)
	}
}

func TestInvoke_Synchronous_Success(t *testing.T) {
	disp, repo, reg, auditRepo := newTestDispatcher(t)
	if err := reg.Register(action.Definition{
		ActionType: "TestAction", RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed, Handler: syncEchoHandler(),
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	caller := humanCaller()
	orgID := uuid.New()
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, caller, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	result, err := disp.Invoke(context.Background(), InvokeRequest{
		ActionType: "TestAction", Caller: caller, OrganizationID: orgID, Input: []byte(`{"name":"x"}`),
	})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if !result.Synchronous || result.Resource == nil {
		t.Fatalf("expected synchronous result with a Resource, got %+v", result)
	}
	if result.ActionID == uuid.Nil {
		t.Error("expected a non-nil ActionID")
	}
	if len(auditRepo.records) != 1 || auditRepo.records[0].Decision != audit.DecisionAllow {
		t.Fatalf("expected 1 allow audit record, got %+v", auditRepo.records)
	}

	// The request had no pre-existing target (a creation action), so the
	// audit record must link to the Resource the Handler actually created,
	// not stay empty.
	gotTargets := auditRepo.records[0].TargetResourceIDs
	if len(gotTargets) != 1 || gotTargets[0] != result.Resource.Metadata.ResourceID {
		t.Fatalf("audit record TargetResourceIDs = %v, want [%s] (the created resource's ID)",
			gotTargets, result.Resource.Metadata.ResourceID)
	}
}

func TestInvoke_LongRunning_CompletesAsynchronously(t *testing.T) {
	disp, repo, reg, auditRepo := newTestDispatcher(t)
	if err := reg.Register(action.Definition{
		ActionType: "DeployApplication", RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed,
		IsLongRunning: true, IsCancellable: true, Handler: longRunningHandler(true),
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	caller := humanCaller()
	orgID := uuid.New()
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, caller, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	result, err := disp.Invoke(context.Background(), InvokeRequest{
		ActionType: "DeployApplication", Caller: caller, OrganizationID: orgID, Input: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if result.Synchronous || result.OperationID == nil {
		t.Fatalf("expected asynchronous result with an OperationID, got %+v", result)
	}
	if result.Phase != operation.PhasePending {
		t.Errorf("Phase = %q, want %q", result.Phase, operation.PhasePending)
	}

	ops := operation.NewTracker(repo)
	deadline := time.Now().Add(2 * time.Second)
	var final resource.Resource
	for time.Now().Before(deadline) {
		final, err = ops.Get(context.Background(), *result.OperationID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if operation.Terminal(final.Status.Phase) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if final.Status.Phase != operation.PhaseSucceeded {
		t.Fatalf("Operation did not reach Succeeded in time, final phase: %q", final.Status.Phase)
	}

	// Two audit records: the initial "accepted" one and none other, since
	// runAsync's completion doesn't itself append a further audit record
	// (only the initial acceptance is audited for long-running actions, per
	// dispatcher.go's invokeLongRunning).
	found, _ := auditRepo.ListByOperationID(context.Background(), *result.OperationID)
	if len(found) != 1 {
		t.Fatalf("expected 1 audit record linked to the operation, got %d", len(found))
	}
}

func TestErrorCodeFor(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{resource.ErrNotFound, "RESOURCE_NOT_FOUND"},
		{&resource.ErrVersionConflict{}, "RESOURCE_VERSION_CONFLICT"},
		{resource.ErrInvalidInput, "INVALID_INPUT"},
		{errors.New("something else"), "INTERNAL"},
	}
	for _, c := range cases {
		if got := errorCodeFor(c.err); got != c.want {
			t.Errorf("errorCodeFor(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}
