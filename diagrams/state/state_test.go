package state_test

import (
	"testing"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/diagrams/state"
)

func TestCompositeState(t *testing.T) {
	parsed, err := state.Diagram.Parse(core.ParseInput{Source: "stateDiagram-v2\nstate S {\nA --> B : go\n}\n"})
	if err != nil {
		t.Fatal(err)
	}
	composite, ok := parsed.(*state.Model).RootDoc[0].(*state.StateStmt)
	if !ok || composite.ID != "S" || len(composite.Doc) != 1 {
		t.Fatalf("got %#v, want the composite state S", composite)
	}
	transition, ok := composite.Doc[0].(*state.RelationStmt)
	if !ok || transition.State1.ID != "A" || transition.State2.ID != "B" {
		t.Errorf("got %#v, want the transition from A to B", composite.Doc[0])
	}
}
