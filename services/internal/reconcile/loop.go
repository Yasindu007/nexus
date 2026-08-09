package reconcile

import (
	"context"
	"log/slog"
	"time"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// DefaultLoopInterval and DefaultLoopPageSize are Loop's polling defaults.
// Not exposed as constructor options yet — no caller needs anything else
// in Step 5.
const (
	DefaultLoopInterval = 5 * time.Second
	DefaultLoopPageSize = 50
)

// Loop polls every Resource kind with a registered Reconciler and drives
// one reconciliation cycle per matching Resource, per pass. Single-process,
// sequential — Run processes one Resource at a time, so Service Invariant 8
// ("only one reconciliation loop per Resource runs concurrently") holds by
// construction; sharded/concurrent workers are explicitly out of scope for
// Step 5.
type Loop struct {
	repo     resource.Repository
	registry *Registry
	logger   *slog.Logger
	interval time.Duration
	pageSize int
}

// NewLoop returns a Loop backed by repo and registry.
func NewLoop(repo resource.Repository, registry *Registry, logger *slog.Logger) *Loop {
	return &Loop{repo: repo, registry: registry, logger: logger, interval: DefaultLoopInterval, pageSize: DefaultLoopPageSize}
}

// Run polls every interval until ctx is cancelled or reaches its deadline.
// A single reconcileAll pass's errors are logged per-Resource, not fatal —
// Run keeps polling on the next tick.
func (l *Loop) Run(ctx context.Context) error {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		l.reconcileAll(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (l *Loop) reconcileAll(ctx context.Context) {
	for _, kind := range l.registry.Kinds() {
		cursor := ""
		for {
			page, err := l.repo.List(ctx, resource.ListOptions{Kind: kind, Cursor: cursor, PageSize: l.pageSize})
			if err != nil {
				l.logger.Error("failed to list resources for reconciliation", "kind", kind, "error", err)
				break
			}
			for _, res := range page.Items {
				if err := l.ReconcileOne(ctx, res); err != nil {
					l.logger.Error("reconciliation cycle failed", "resourceId", res.Metadata.ResourceID, "kind", kind, "error", err)
				}
			}
			if page.NextCursor == "" {
				break
			}
			cursor = page.NextCursor
		}
	}
}

// ReconcileOne runs one reconciliation cycle for res against its
// registered Reconciler, persisting the resulting Status via
// resource.Repository.UpdateStatus. A no-op (returns nil immediately) if
// res.Metadata.Kind has no registered Reconciler — see Registry.Get's own
// doc comment. Exported so tests can drive exactly one cycle deterministically
// instead of waiting on Run's ticker.
func (l *Loop) ReconcileOne(ctx context.Context, res resource.Resource) error {
	rec, ok := l.registry.Get(res.Metadata.Kind)
	if !ok {
		return nil
	}

	verified, stepErr := runCycle(ctx, rec, res)

	newStatus, err := rec.UpdateStatus(ctx, res, verified, stepErr)
	if err != nil {
		return err
	}
	if err := newStatus.Validate(); err != nil {
		return err
	}

	_, err = l.repo.UpdateStatus(ctx, res.Metadata.ResourceID, res.Metadata.ResourceVersion, newStatus)
	return err
}

// runCycle runs Observe -> Diff -> Plan -> Apply -> Verify in order,
// stopping at the first error. The returned VerifyResult is nil if any
// step before Verify failed.
func runCycle(ctx context.Context, rec Reconciler, res resource.Resource) (VerifyResult, error) {
	observed, err := rec.Observe(ctx, res)
	if err != nil {
		return nil, err
	}
	diff, err := rec.Diff(ctx, res, observed)
	if err != nil {
		return nil, err
	}
	plan, err := rec.Plan(ctx, res, diff)
	if err != nil {
		return nil, err
	}
	applied, err := rec.Apply(ctx, res, plan)
	if err != nil {
		return nil, err
	}
	return rec.Verify(ctx, res, applied)
}
