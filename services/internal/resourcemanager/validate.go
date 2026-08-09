package resourcemanager

import "encoding/json"

// validatable is any input struct with a resource.CreateInput-style
// Validate() error method.
type validatable interface {
	Validate() error
}

// jsonValidator adapts a validatable input type into an action.InputValidator
// by unmarshaling raw JSON into T and calling T's own Validate(). Mirrors
// vslice's own jsonValidator (doc.go) — duplicated rather than exported from
// there, since vslice is temporary scaffolding this package is in the
// process of outliving, not a dependency resourcemanager should have.
type jsonValidator[T validatable] struct{}

func (jsonValidator[T]) Validate(raw json.RawMessage) error {
	var in T
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	return in.Validate()
}
