package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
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

	// callerSubjectID + req.OrganizationID scope the idempotency lookup/store
	// to this caller acting in this Organization — an Idempotency-Key is a
	// client-supplied string, so without callerSubjectID, one caller reusing
	// (or guessing/observing) another caller's key for the same actionType
	// would replay that other caller's stored response verbatim, bypassing
	// policy evaluation for their own request entirely; without
	// OrganizationID too, a caller who holds RoleAssignments in multiple
	// Organizations could get back a stale response captured in a different
	// Organization for the same key+actionType, again skipping policy
	// evaluation for the real request's actual Organization.
	callerSubjectID := req.Caller.SubjectID()

	if idemKey != "" {
		if status, body, found, err := s.idempotency.Lookup(r.Context(), idemKey, req.ActionType, callerSubjectID, req.OrganizationID); err != nil {
			s.logger.Error("idempotency lookup failed", "error", err)
		} else if found {
			writeRaw(w, status, body)
			return
		}
	}

	result, err := s.dispatcher.Invoke(r.Context(), req)
	status, body := s.buildInvokeResponseBytes(result, err)
	writeRaw(w, status, body)

	if idemKey != "" {
		if storeErr := s.idempotency.Store(r.Context(), idemKey, req.ActionType, callerSubjectID, req.OrganizationID, status, body); storeErr != nil {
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
		PollURL:     "/operations/" + result.OperationID.String(),
	}, Meta: newMeta()}
	b, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		return http.StatusInternalServerError, []byte(`{"error":{"code":"INTERNAL","message":"failed to marshal response"}}`)
	}
	return http.StatusAccepted, b
}
