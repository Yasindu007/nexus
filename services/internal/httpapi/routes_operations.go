package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// getOperationQueryDefinition is used only to run GetOperation's caller
// through policy.Engine.Evaluate's RBAC scope-walk (IsQuery: true so a
// Viewer-scoped grant suffices) — it is never registered in action.Catalog,
// since GetOperation is a Query (Control Plane Spec §4), not a Platform
// Action invoked through dispatcher.Dispatcher.
var getOperationQueryDefinition = action.Definition{
	ActionType: "GetOperation",
	RiskTier:   action.RiskTierLow,
	AIPolicy:   action.AIPolicyAutoAllowed,
	IsQuery:    true,
}

// operationView is the wire shape of an Operation (Control Plane Spec §4).
//
// ResourceVersion is included specifically so a client can construct the
// If-Match header CancelOperation requires (API Standards §4) — without it,
// there is no way for a real caller to learn the value needed to cancel an
// Operation at all, since ExpectedVersion otherwise defaults to 0 while every
// Operation is created at version 1 (security/correctness finding, Control
// Plane step: the CAS would unconditionally reject a version-less cancel).
type operationView struct {
	OperationID       string          `json:"operationId"`
	ActionType        string          `json:"actionType"`
	ActionID          string          `json:"actionId"`
	TargetResourceIDs []string        `json:"targetResourceIds"`
	Cancellable       bool            `json:"cancellable"`
	Phase             string          `json:"phase"`
	ProgressPercent   int             `json:"progressPercent"`
	Result            json.RawMessage `json:"result,omitempty"`
	ErrorMessage      string          `json:"errorMessage,omitempty"`
	ResourceVersion   int64           `json:"resourceVersion"`
}

func toOperationView(res resource.Resource, spec operation.Spec) (operationView, error) {
	var extra operation.StatusExtra
	if len(res.Status.StatusExtra) > 0 {
		if err := json.Unmarshal(res.Status.StatusExtra, &extra); err != nil {
			return operationView{}, err
		}
	}

	targetIDs := make([]string, 0, len(spec.TargetResourceIDs))
	for _, id := range spec.TargetResourceIDs {
		targetIDs = append(targetIDs, id.String())
	}

	return operationView{
		OperationID:       res.Metadata.ResourceID.String(),
		ActionType:        spec.ActionType,
		ActionID:          spec.ActionID.String(),
		TargetResourceIDs: targetIDs,
		Cancellable:       spec.Cancellable,
		Phase:             string(res.Status.Phase),
		ProgressPercent:   extra.ProgressPercent,
		Result:            extra.Result,
		ErrorMessage:      extra.ErrorMessage,
		ResourceVersion:   res.Metadata.ResourceVersion,
	}, nil
}

// getOperationHandler backs GET /operations/{operationId} (Control Plane
// Spec §4: "Polling: GetOperation(operationId) — a Query, read-only, no
// side effects"). It deliberately bypasses dispatcher.Dispatcher's audit
// logging — the spec names GetOperation explicitly as a Query, not a
// Platform Action — but it still runs the caller through policy.Engine
// directly: being audit-exempt does not mean being authorization-exempt.
// Without this check, any authenticated caller could read any
// organization's Operation records (including other tenants' Action
// results) purely by guessing/observing an operationId (security-review
// finding, Control Plane step).
func (s *Server) getOperationHandler(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveIdentity(w, r)
	if !ok {
		return
	}

	opID, err := uuid.Parse(r.PathValue("operationId"))
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "invalid operationId", "", nil)
		return
	}

	res, err := s.ops.Get(r.Context(), opID)
	if err != nil {
		status, code, details := mapError(err)
		writeErrorResponse(w, status, code, err.Error(), "", details)
		return
	}

	spec, err := resource.DecodeSpec[operation.Spec](res)
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, "INTERNAL", err.Error(), "", nil)
		return
	}

	// Authorize against the Operation's actual target resource, not the
	// Operation's own ID — nothing ever grants a Resource-scope
	// RoleAssignment against an Operation itself, so checking opID meant a
	// caller with only a narrow Resource-scope grant on the resource they
	// invoked the original action against (sufficient to start it) got
	// POLICY_DENIED when polling the resulting Operation (code-review
	// finding). A creation-style action has no target resource
	// (TargetResourceIDs is empty) — uuid.Nil there falls through to
	// Organization-scope only, same as before.
	var authTargetID uuid.UUID
	if len(spec.TargetResourceIDs) > 0 {
		authTargetID = spec.TargetResourceIDs[0]
	}

	decision, err := s.policy.Evaluate(r.Context(), caller, getOperationQueryDefinition, res.Metadata.OrganizationID, authTargetID)
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, "INTERNAL", err.Error(), "", nil)
		return
	}
	if !decision.Allowed {
		writeErrorResponse(w, http.StatusForbidden, "POLICY_DENIED", decision.Reason, "", nil)
		return
	}

	view, err := toOperationView(res, spec)
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, "INTERNAL", err.Error(), "", nil)
		return
	}
	writeData(w, http.StatusOK, view)
}
