package action

import (
	"errors"
	"testing"
)

func TestRegistry_RegisterAndGet(t *testing.T) {
	reg := NewRegistry()
	def := Definition{ActionType: "CreateOrganization", Version: 1}

	if err := reg.Register(def); err != nil {
		t.Fatalf("Register: %v", err)
	}

	got, ok := reg.Get("CreateOrganization")
	if !ok {
		t.Fatal("Get: expected ok=true")
	}
	if got.ActionType != def.ActionType {
		t.Fatalf("Get: got %+v, want %+v", got, def)
	}
}

func TestRegistry_Get_Unknown(t *testing.T) {
	reg := NewRegistry()
	if _, ok := reg.Get("DoesNotExist"); ok {
		t.Fatal("Get: expected ok=false for unregistered action type")
	}
}

func TestRegistry_Register_Collision(t *testing.T) {
	reg := NewRegistry()
	def := Definition{ActionType: "CreateOrganization"}

	if err := reg.Register(def); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	err := reg.Register(def)
	if !errors.Is(err, ErrAlreadyRegistered) {
		t.Fatalf("second Register: got %v, want ErrAlreadyRegistered", err)
	}
}

func TestRegistry_List_SortedByActionType(t *testing.T) {
	reg := NewRegistry()
	for _, at := range []string{"CreateSecret", "CreateOrganization", "DeployApplication"} {
		if err := reg.Register(Definition{ActionType: at}); err != nil {
			t.Fatalf("Register(%s): %v", at, err)
		}
	}

	got := reg.List()
	if len(got) != 3 {
		t.Fatalf("List: got %d definitions, want 3", len(got))
	}
	want := []string{"CreateOrganization", "CreateSecret", "DeployApplication"}
	for i, def := range got {
		if def.ActionType != want[i] {
			t.Errorf("List()[%d] = %s, want %s", i, def.ActionType, want[i])
		}
	}
}
