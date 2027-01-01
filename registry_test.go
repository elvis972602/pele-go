package pele_test

import (
	"slices"
	"testing"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams"
	"github.com/elvis972602/pele-go/diagrams/pie"
)

func TestRegistry(t *testing.T) {
	const flow = "flowchart LR\n A --> B"
	registry := pele.NewRegistry(pie.Diagram, notes("memo"))
	opts := pele.Options{Registry: registry}
	if got := registry.Types(); !slices.Equal(got, []pele.DiagramType{"memo", pele.TypePie}) {
		t.Errorf("the types are %q", got)
	}

	if pele.Supports(flow, opts) || !pele.Supports(flow) {
		t.Error("the registries are not separate")
	}
	if got := pele.DetectType(flow, opts); got != pele.TypeFlowchart {
		t.Errorf("an unregistered type is detected as %q", got)
	}
	if _, ds := pele.RenderPreview(flow, opts); len(ds) != 1 || ds[0].Code != pele.ErrUnsupportedDiagram {
		t.Errorf("diagnostics for an unregistered type: %+v", ds)
	}

	if pele.DetectType("memo\nhello") != "" || pele.Registered("memo") {
		t.Error("the type is in the default registry")
	}
	parsed, err := pele.Parse("memo\nhello", opts)
	if err != nil {
		t.Fatal(err)
	}
	// A parsed diagram does not depend on the registry.
	if r, err := pele.RenderParsed(parsed); err != nil || r.Type != "memo" {
		t.Errorf("RenderParsed returns %q, %v", r.Type, err)
	}
}

func TestRegistryZeroValue(t *testing.T) {
	var registry pele.Registry
	opts := pele.Options{Registry: &registry}
	if pele.Supports("pie", opts) || len(registry.Types()) != 0 {
		t.Error("the registry is not empty")
	}
	registry.Register(pie.Diagram)
	if !pele.Supports("pie", opts) || !registry.Registered(pele.TypePie) {
		t.Error("the type is not registered")
	}
}

func TestAllDiagrams(t *testing.T) {
	registry := pele.NewRegistry(diagrams.All()...)
	eachGolden(t, func(t *testing.T, tc goldenCase) {
		if !pele.Supports(tc.Source, pele.Options{Registry: registry}) {
			t.Errorf("%s is not supported", tc.Type)
		}
	})
}
