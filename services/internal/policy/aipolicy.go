package policy

import (
	"fmt"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
)

// gateAI applies D-012's AI-execution policy on top of an already-RBAC-allowed
// Decision. Every Step 2 (Vertical Slice) action is RiskTierLow with
// AIPolicyAutoAllowed by design, so no approval-flow mechanism is built this
// step (confirmed against VERTICAL_SLICE_MILESTONE.md's cut list: "D-012's
// Medium/High-risk approval flows aren't exercised — Step 10 only needs the
// lowest tier"). This gate still exists, rather than being omitted entirely,
// so a future non-Low Definition registered without an approval-flow
// implementation fails closed for AI callers instead of silently defaulting
// to allow.
func (e *Engine) gateAI(caller identity.Identity, def action.Definition, d Decision) (Decision, error) {
	if !caller.IsAI() {
		return d, nil
	}
	if def.RiskTier == action.RiskTierLow && def.AIPolicy == action.AIPolicyAutoAllowed {
		return d, nil
	}
	return Decision{
		Allowed: false,
		Reason: fmt.Sprintf(
			"action %s (risk tier %s) requires human approval; AI approval workflow is not implemented until a later step",
			def.ActionType, def.RiskTier),
	}, nil
}
