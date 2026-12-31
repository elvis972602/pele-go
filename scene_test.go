package pele_test

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/scene"
)

func TestRenderParsedScene(t *testing.T) {
	cases := []struct {
		name, source string
		opts         pele.Options
	}{
		{"linked and styled", `flowchart LR
  A["A & B"] -->|狀態| B{完成？}
  classDef hot fill:#f96,stroke:#333,color:#fff
  class B hot
  click A "https://example.org/?a=1&b=2" "Open & read"`, pele.Options{MaxWidth: 120, FontFamily: "Microsoft JhengHei", FontSize: 17.25}},
		{"nested routes", `---
config:
  flowchart:
    curve: step
---
flowchart TB
  subgraph parent
    subgraph child
      A --> B
    end
    B -.->|repeat| A
  end
  B --> C
  C --> C`, pele.Options{MaxWidth: 180}},
		{"custom icon", `flowchart LR
  A@{ icon: "test:circle", label: "Icon" } --> B`, pele.Options{Icons: func(name string) string { return `<g><circle cx="5" cy="5" r="3"/></g>` }}},
		{"palette", `---
config:
  themeVariables:
    pie1: "#225588"
---
pie title 小動物
 "Dogs" : 2
 "Cats" : 4`, pele.Options{MaxWidth: 190}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pm, err := pele.Parse(tc.source, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			result, err := pele.RenderParsed(pm, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "custom icon" && !strings.Contains(result.SVG, "<g><circle") {
				t.Fatal("icon resolver was not exercised")
			}
			want, err := result.Scene()
			if err != nil {
				t.Fatal(err)
			}
			got, err := pele.RenderParsedScene(pm, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("different geometry, metadata, or hit index")
			}
		})
	}
}

func TestSceneLimits(t *testing.T) {
	for _, tc := range []struct {
		opts   pele.Options
		source string
	}{
		{pele.Options{OutputLimit: 100}, "flowchart TD\nA --> B"},
		{pele.Options{Limit: 10}, "flowchart TD\nA --> B"},
		{pele.Options{MaxEdges: 1}, "flowchart TD\nA --> B --> C"},
	} {
		got, err := pele.RenderScene(tc.source, tc.opts)
		var pe *pele.Error
		if got != nil || !errors.As(err, &pe) || pe.Code != pele.ErrLimit {
			t.Fatalf("expected limit error, got %v", err)
		}
	}
	if sc, err := pele.RenderParsedScene(nil); sc != nil || err == nil {
		t.Fatal("nil parsed model should fail")
	}
}

func TestSceneInvalidWidth(t *testing.T) {
	sc, err := pele.RenderScene("flowchart\n subgraph s\n  a\n end\n style s fill:#000\n a --> b\n linkStyle 0 stroke-width:.")
	if err != nil {
		t.Fatal(err)
	}
	var check func(nodes []*scene.Node)
	check = func(nodes []*scene.Node) {
		for _, n := range nodes {
			if math.IsNaN(n.Paint.StrokeWidth) {
				t.Errorf("the width of %+v is not a number", n)
			}
			check(n.Children)
		}
	}
	check(sc.Root)
}
