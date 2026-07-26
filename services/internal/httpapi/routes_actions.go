package httpapi

import (
	"net/http"

	"github.com/nexus-cloud-platform/nexus/internal/action"
)

// definitionView is the wire shape of an action.Definition (API Standards
// §1's GET /actions / GET /actions/{actionType}).
type definitionView struct {
	ActionType    string   `json:"actionType"`
	Version       int      `json:"version"`
	TargetKinds   []string `json:"targetKinds"`
	RiskTier      string   `json:"riskTier"`
	AIPolicy      string   `json:"aiPolicy"`
	IsLongRunning bool     `json:"isLongRunning"`
	IsCancellable bool     `json:"isCancellable"`
	IsQuery       bool     `json:"isQuery"`
}

func toDefinitionView(def action.Definition) definitionView {
	kinds := make([]string, 0, len(def.TargetKinds))
	for _, k := range def.TargetKinds {
		kinds = append(kinds, string(k))
	}
	return definitionView{
		ActionType: def.ActionType, Version: def.Version, TargetKinds: kinds,
		RiskTier: string(def.RiskTier), AIPolicy: string(def.AIPolicy),
		IsLongRunning: def.IsLongRunning, IsCancellable: def.IsCancellable, IsQuery: def.IsQuery,
	}
}

// listActionsHandler backs GET /actions (Control Plane Spec §2.2). Like
// GetOperation, this is a Query reading directly from action.Registry — it
// deliberately does not go through dispatcher.Dispatcher, since a list of
// Action Definitions isn't a resource.Resource and doesn't fit
// action.Handler's Resource-shaped return contract (see cpactions'
// package doc comment).
func (s *Server) listActionsHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.resolveIdentity(w, r); !ok {
		return
	}
	defs := s.actions.List()
	views := make([]definitionView, 0, len(defs))
	for _, def := range defs {
		views = append(views, toDefinitionView(def))
	}
	writeData(w, http.StatusOK, views)
}

// describeActionHandler backs GET /actions/{actionType}.
func (s *Server) describeActionHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.resolveIdentity(w, r); !ok {
		return
	}
	actionType := r.PathValue("actionType")
	def, ok := s.actions.Get(actionType)
	if !ok {
		writeErrorResponse(w, http.StatusNotFound, "ACTION_NOT_FOUND", "no such action type: "+actionType, "", nil)
		return
	}
	writeData(w, http.StatusOK, toDefinitionView(def))
}
