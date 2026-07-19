package resource

import "time"

// ConditionStatus is the tri-state value of a Condition (Core Resource Model
// §5.1).
type ConditionStatus string

const (
	ConditionTrue    ConditionStatus = "True"
	ConditionFalse   ConditionStatus = "False"
	ConditionUnknown ConditionStatus = "Unknown"
)

// Valid reports whether s is one of the three values §5.1 defines.
func (s ConditionStatus) Valid() bool {
	switch s {
	case ConditionTrue, ConditionFalse, ConditionUnknown:
		return true
	}
	return false
}

// Condition is one entry in a Resource's status.conditions array (§5.1).
type Condition struct {
	Type               string          `json:"type"`
	Status             ConditionStatus `json:"status"`
	Reason             string          `json:"reason"`
	Message            string          `json:"message"`
	LastTransitionTime time.Time       `json:"lastTransitionTime"`
}
