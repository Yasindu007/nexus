// Package httpapi implements the Action API's HTTP surface per
// API_STANDARDS.md: request/response envelopes, routing, and error mapping.
// It is the first HTTP surface and cmd/ entrypoint in this repo — see
// cmd/controlplane/main.go for wiring.
package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// dataEnvelope is API Standards §2's single/collection response shape.
type dataEnvelope struct {
	Data any  `json:"data"`
	Meta meta `json:"meta"`
}

type meta struct {
	RequestID  string      `json:"requestId"`
	Timestamp  string      `json:"timestamp"`
	Pagination *pagination `json:"pagination,omitempty"`
}

type pagination struct {
	NextPageToken string `json:"nextPageToken,omitempty"`
}

// errorEnvelope is API Standards §3's error response shape.
type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code          string        `json:"code"`
	Message       string        `json:"message"`
	CorrelationID string        `json:"correlationId,omitempty"`
	Details       []errorDetail `json:"details,omitempty"`
}

type errorDetail struct {
	Field string `json:"field,omitempty"`
	Issue string `json:"issue"`
}

func newMeta() meta {
	return meta{RequestID: uuid.New().String(), Timestamp: time.Now().UTC().Format(time.RFC3339Nano)}
}

// writeData writes a single-resource or collection response.
func writeData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, dataEnvelope{Data: data, Meta: newMeta()})
}

// writeErrorResponse writes an API Standards §3 error response.
func writeErrorResponse(w http.ResponseWriter, status int, code, message, correlationID string, details []errorDetail) {
	writeJSON(w, status, errorEnvelope{Error: errorBody{
		Code: code, Message: message, CorrelationID: correlationID, Details: details,
	}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	b, err := json.Marshal(body)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeRaw(w, status, b)
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// resourceView is the wire shape of a resource.Resource — Core Resource
// Model §2's field names in camelCase.
type resourceView struct {
	ResourceID      string            `json:"resourceId"`
	Kind            string            `json:"kind"`
	OrganizationID  string            `json:"organizationId"`
	Name            string            `json:"name"`
	Labels          map[string]string `json:"labels"`
	Annotations     map[string]string `json:"annotations"`
	ManagementMode  string            `json:"managementMode"`
	OwnerID         string            `json:"ownerId"`
	CreatedBy       string            `json:"createdBy"`
	UpdatedBy       string            `json:"updatedBy"`
	CreatedAt       time.Time         `json:"createdAt"`
	UpdatedAt       time.Time         `json:"updatedAt"`
	ResourceVersion int64             `json:"resourceVersion"`
	Spec            json.RawMessage   `json:"spec"`
	Status          statusView        `json:"status"`
}

type statusView struct {
	Phase       string          `json:"phase"`
	DriftStatus string          `json:"driftStatus"`
	Conditions  []conditionView `json:"conditions"`
	StatusExtra json.RawMessage `json:"statusExtra,omitempty"`
}

type conditionView struct {
	Type               string    `json:"type"`
	Status             string    `json:"status"`
	Reason             string    `json:"reason"`
	Message            string    `json:"message"`
	LastTransitionTime time.Time `json:"lastTransitionTime"`
}

func toResourceView(res resource.Resource) resourceView {
	conditions := make([]conditionView, 0, len(res.Status.Conditions))
	for _, c := range res.Status.Conditions {
		conditions = append(conditions, conditionView{
			Type: c.Type, Status: string(c.Status), Reason: c.Reason,
			Message: c.Message, LastTransitionTime: c.LastTransitionTime,
		})
	}
	return resourceView{
		ResourceID:      res.Metadata.ResourceID.String(),
		Kind:            string(res.Metadata.Kind),
		OrganizationID:  res.Metadata.OrganizationID.String(),
		Name:            res.Metadata.Name,
		Labels:          res.Metadata.Labels,
		Annotations:     res.Metadata.Annotations,
		ManagementMode:  string(res.Metadata.ManagementMode),
		OwnerID:         res.Metadata.OwnerID.String(),
		CreatedBy:       res.Metadata.CreatedBy.String(),
		UpdatedBy:       res.Metadata.UpdatedBy.String(),
		CreatedAt:       res.Metadata.CreatedAt,
		UpdatedAt:       res.Metadata.UpdatedAt,
		ResourceVersion: res.Metadata.ResourceVersion,
		Spec:            res.Spec,
		Status: statusView{
			Phase: string(res.Status.Phase), DriftStatus: string(res.Status.DriftStatus),
			Conditions: conditions, StatusExtra: res.Status.StatusExtra,
		},
	}
}
