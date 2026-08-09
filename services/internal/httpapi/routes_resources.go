package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	"github.com/nexus-cloud-platform/nexus/internal/vslice"
)

// longRunningView is the wire shape of a 202 Accepted response (API
// Standards §2): "the data, in the same single-resource envelope shape" for
// a long-running action's Operation handle.
type longRunningView struct {
	OperationID string `json:"operationId"`
	Phase       string `json:"phase"`
	PollURL     string `json:"pollUrl"`
}

// createOrganizationHandler backs POST /organizations. Unlike every other
// creation-sugar route, there is no {organizationId} path segment — the
// bootstrap Organization doesn't have a parent org yet (policy.Engine's
// CreateOrganization special case doesn't need one either, see
// policy/engine.go).
func (s *Server) createOrganizationHandler(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveIdentity(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "could not read request body", "", nil)
		return
	}
	s.invokeAndRespond(w, r, dispatcher.InvokeRequest{ActionType: "CreateOrganization", Caller: caller, Input: body})
}

// creationSugarHandler backs the POST /organizations/{organizationId}/...
// routes — API Standards §1's documented creation-sugar convention ("POST
// /organizations/{organizationId}/projects to create a Project... routing
// sugar over the same underlying Platform Action, not a different
// mechanism").
func (s *Server) creationSugarHandler(actionType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := s.resolveIdentity(w, r)
		if !ok {
			return
		}

		orgID, err := uuid.Parse(r.PathValue("organizationId"))
		if err != nil {
			writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "invalid organizationId", "", nil)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "could not read request body", "", nil)
			return
		}

		s.invokeAndRespond(w, r, dispatcher.InvokeRequest{
			ActionType:     actionType,
			Caller:         caller,
			OrganizationID: orgID,
			Input:          body,
		})
	}
}

// getApplicationStatusHandler backs GET /applications/{applicationId}/status.
// Unlike GetOperation/ListActions/DescribeAction, GetApplicationStatus is
// dispatched through dispatcher.Dispatcher (audited, policy-checked) — it
// returns a resource.Resource, so it fits action.Handler's contract, and the
// Vertical Slice milestone doc registers it alongside the mutating actions
// with the same "with audit logging" scoping.
func (s *Server) getApplicationStatusHandler(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveIdentity(w, r)
	if !ok {
		return
	}

	appID, err := uuid.Parse(r.PathValue("applicationId"))
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "invalid applicationId", "", nil)
		return
	}

	target, err := s.resources.Get(r.Context(), appID)
	if err != nil {
		status, code, details := mapError(err)
		writeErrorResponse(w, status, code, err.Error(), "", details)
		return
	}
	// Defense-in-depth, mirroring invokeGenericHandler's own kind guard
	// below: dispatcher.Invoke never checks Definition.TargetKinds against
	// the actual fetched resource, so without this a Resource-scope grant
	// on some non-Application resource with this exact ID could have
	// policy.Evaluate match at ScopeResource here. vslice.GetApplicationStatus's
	// own Handler already re-checks Kind and rejects with RESOURCE_NOT_FOUND
	// (code-review finding: not currently exploitable because of that,
	// but relying solely on each individual Handler to self-defend is
	// fragile — this route should fail the same way every other
	// kind-scoped route does).
	if target.Metadata.Kind != vslice.ApplicationKind {
		writeErrorResponse(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "resource kind mismatch for applications", "", nil)
		return
	}

	s.invokeAndRespond(w, r, dispatcher.InvokeRequest{
		ActionType:       "GetApplicationStatus",
		Caller:           caller,
		OrganizationID:   target.Metadata.OrganizationID,
		TargetResourceID: appID,
	})
}

// invokeGenericHandler backs POST /{resourceType}/{resourceId}/actions/{actionType}
// — the generic action-invocation route every mutation not covered by a
// creation-sugar route uses (e.g. CancelOperation via resourceType=operations).
func (s *Server) invokeGenericHandler(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveIdentity(w, r)
	if !ok {
		return
	}

	resourceType := r.PathValue("resourceType")
	actionType := r.PathValue("actionType")

	resourceID, err := uuid.Parse(r.PathValue("resourceId"))
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "invalid resource id", "", nil)
		return
	}

	kind, ok := resourceTypeKinds[resourceType]
	if !ok {
		writeErrorResponse(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", fmt.Sprintf("unknown resource type %q", resourceType), "", nil)
		return
	}

	target, err := s.resources.Get(r.Context(), resourceID)
	if err != nil {
		status, code, details := mapError(err)
		writeErrorResponse(w, status, code, err.Error(), "", details)
		return
	}
	if target.Metadata.Kind != kind {
		writeErrorResponse(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "resource kind mismatch for "+resourceType, "", nil)
		return
	}

	// A Resource-scope RoleAssignment grants permission scoped to this exact
	// target resource — but nothing in policy.matchScope checks that the
	// invoked action actually operates on a resource of this kind (Definition
	// carries its own TargetKinds independent of the URL). Without this
	// check, a Contributor grant scoped narrowly to one Environment could
	// invoke e.g. CreateSecret against that Environment's ID and have it
	// authorized purely because *some* Resource-scope grant exists on that
	// ID, even though CreateSecret's Handler never reads TargetResourceID and
	// creates an organization-wide Secret instead (security-review finding,
	// Control Plane step: a narrow single-resource grant must never
	// authorize an action unrelated to that resource's own kind).
	//
	// An unregistered actionType is deliberately NOT rejected here — that
	// falls through to dispatcher.Invoke below, which is the single place
	// that audits an unregistered-action invocation attempt (Control Plane
	// Spec §6). Short-circuiting here too would silently bypass that audit
	// record for this route only.
	if def, ok := s.actions.Get(actionType); ok && !slices.Contains(def.TargetKinds, kind) {
		writeErrorResponse(w, http.StatusNotFound, "ACTION_NOT_FOUND", fmt.Sprintf("action %q does not target resource type %q", actionType, resourceType), "", nil)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "could not read request body", "", nil)
		return
	}

	var expectedVersion *int64
	if v := r.Header.Get("If-Match"); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeErrorResponse(w, http.StatusBadRequest, "INVALID_INPUT", "invalid If-Match header", "", nil)
			return
		}
		expectedVersion = &parsed
	}

	s.invokeAndRespond(w, r, dispatcher.InvokeRequest{
		ActionType:       actionType,
		Caller:           caller,
		OrganizationID:   target.Metadata.OrganizationID,
		TargetResourceID: resourceID,
		ExpectedVersion:  expectedVersion,
		Input:            body,
	})
}

// invokeAndRespond dispatches req and writes the resulting HTTP response,
// applying API Standards §5's Idempotency-Key contract around the dispatch
// call.
func (s *Server) invokeAndRespond(w http.ResponseWriter, r *http.Request, req dispatcher.InvokeRequest) {
	idemKey := r.Header.Get("Idempotency-Key")

	// callerSubjectID + req.OrganizationID + req.TargetResourceID scope the
	// idempotency lookup/store to this caller acting in this Organization
	// against this specific target — an Idempotency-Key is a client-supplied
	// string, so without callerSubjectID, one caller reusing (or
	// guessing/observing) another caller's key for the same actionType would
	// replay that other caller's stored response verbatim, bypassing policy
	// evaluation for their own request entirely; without OrganizationID too,
	// a caller who holds RoleAssignments in multiple Organizations could get
	// back a stale response captured in a different Organization for the
	// same key+actionType, again skipping policy evaluation for the real
	// request's actual Organization. TargetResourceID closes a further gap:
	// a caller holding a Resource-scope grant restricted to one resource
	// (no organization-wide grant) could otherwise reuse the same key
	// against a different resource and replay the first resource's cached
	// success, again with zero policy evaluation for the real request
	// (security-review finding, Control Plane step). uuid.Nil is used as-is
	// for creation-style actions, which have no target resource.
	callerSubjectID := req.Caller.SubjectID()

	if idemKey != "" {
		if status, body, found, err := s.idempotency.Lookup(r.Context(), idemKey, req.ActionType, callerSubjectID, req.OrganizationID, req.TargetResourceID); err != nil {
			s.logger.Error("idempotency lookup failed", "error", err)
		} else if found {
			writeRaw(w, status, body)
			return
		}
	}

	result, err := s.dispatcher.Invoke(r.Context(), req)
	status, body := s.buildInvokeResponseBytes(result, err)
	writeRaw(w, status, body)

	// A 5xx response is the platform's own failure, not a durable outcome of
	// the request — caching it would permanently replay a transient error
	// (e.g. a DB write blip surfaced as 500 INTERNAL) for every future
	// request carrying this key, defeating the retry semantics
	// Idempotency-Key exists to support (code-review finding). Only a
	// response the platform actually stands behind (2xx/4xx — including a
	// deliberate deny like 403 POLICY_DENIED, which is a real, repeatable
	// outcome of the request as given) is cached.
	if idemKey != "" && status < http.StatusInternalServerError {
		if storeErr := s.idempotency.Store(r.Context(), idemKey, req.ActionType, callerSubjectID, req.OrganizationID, req.TargetResourceID, status, body); storeErr != nil {
			s.logger.Error("failed to store idempotency record", "error", storeErr)
		}
	}
}

func (s *Server) buildInvokeResponseBytes(result dispatcher.InvokeResult, err error) (int, []byte) {
	if err != nil {
		status, code, details := mapError(err)
		env := errorEnvelope{Error: errorBody{
			Code: code, Message: err.Error(), CorrelationID: result.ActionID.String(), Details: details,
		}}
		b, marshalErr := json.Marshal(env)
		if marshalErr != nil {
			return http.StatusInternalServerError, []byte(`{"error":{"code":"INTERNAL","message":"failed to marshal error response"}}`)
		}
		return status, b
	}

	if result.Synchronous {
		env := dataEnvelope{Data: toResourceView(*result.Resource), Meta: newMeta()}
		b, marshalErr := json.Marshal(env)
		if marshalErr != nil {
			return http.StatusInternalServerError, []byte(`{"error":{"code":"INTERNAL","message":"failed to marshal response"}}`)
		}
		return http.StatusOK, b
	}

	env := dataEnvelope{Data: longRunningView{
		OperationID: result.OperationID.String(),
		Phase:       string(result.Phase),
		PollURL:     "/v1/operations/" + result.OperationID.String(),
	}, Meta: newMeta()}
	b, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		return http.StatusInternalServerError, []byte(`{"error":{"code":"INTERNAL","message":"failed to marshal response"}}`)
	}
	return http.StatusAccepted, b
}
