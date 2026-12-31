package pele_test

import (
	"reflect"
	"strings"
	"testing"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/internal/quality"
	"github.com/elvis972602/pele-go/scene"
)

func checkedLayout(t *testing.T, src string, opts pele.Options) *scene.Scene {
	t.Helper()
	got, err := pele.RenderScene(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	result, err := pele.Render(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := result.Scene()
	if err != nil || !reflect.DeepEqual(ref, got) {
		t.Fatalf("native and SVG layout differ: %v", err)
	}
	return got
}

func TestEnhancedLayout(t *testing.T) {
	const nested = `flowchart TD
 subgraph outer
 subgraph inner
 A
 B
 C
 end
 D
 E
 end
 F
 G
 H
 H --> C
 G --> A
 D --> G
 F --> F
 F --> H
 H --> E
 E --> F
 B --> G
 F --> H`
	for _, tc := range []struct{ name, src string }{
		{"nested", nested},
		{"vertical loops", "flowchart TD\nG -->|first label| G\nG -->|second label| G"},
		{"horizontal loops", "flowchart LR\nG -->|first label| G\nG -->|second label| G"},
		{"dense", benchMesh(30, 20)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := quality.Flowchart(checkedLayout(t, tc.src, pele.Options{}))
			enhanced := quality.Flowchart(checkedLayout(t, tc.src, pele.Options{EnhancedLayout: true}))
			if enhanced.Nodes != base.Nodes || enhanced.Labels != base.Labels || enhanced.Edges != base.Edges || enhanced.CrossingPairs > base.CrossingPairs || enhanced.LabelOverlaps+enhanced.LabelNodeOverlaps+enhanced.NodeOverlaps > 0 {
				t.Fatalf("got %+v, default layout %+v", enhanced, base)
			}
			if tc.name == "nested" && enhanced.CrossingPairs >= base.CrossingPairs {
				t.Fatal("expected fewer cross-group crossings")
			}
			if strings.Contains(tc.name, "loops") && base.LabelOverlaps == 0 {
				t.Fatal("fixture must exercise self-loop label overlap")
			}
		})
	}
}

// TestEnhancedLayoutGolden checks that the enhanced layout is not worse than the
// default layout for any of the golden flowcharts.
func TestEnhancedLayoutGolden(t *testing.T) {
	for _, tc := range goldenCases(t)["flowchart"] {
		base := quality.Flowchart(checkedLayout(t, tc.Source, pele.Options{}))
		enhanced := quality.Flowchart(checkedLayout(t, tc.Source, pele.Options{EnhancedLayout: true}))
		if enhanced.CrossingPairs > base.CrossingPairs || enhanced.NodeOverlaps > base.NodeOverlaps ||
			enhanced.LabelNodeOverlaps > base.LabelNodeOverlaps || enhanced.LabelOverlaps > base.LabelOverlaps {
			t.Errorf("case %d: got %+v, default layout %+v", tc.Index, enhanced, base)
		}
	}
}

func TestRoundedRouting(t *testing.T) {
	const src = "flowchart TD\nA-->B\nA-->C\nB-->D\nC-->D"
	opts := pele.Options{EnhancedLayout: true, Orthogonal: true}
	sc := checkedLayout(t, src, opts)
	bends := 0
	for _, item := range sc.HitItems {
		if item.Kind != scene.HitEdge {
			continue
		}
		var x, y float64
		for _, c := range item.Node.Children[0].PathCmds {
			switch c.Op {
			case scene.PathLine:
				if c.X != x && c.Y != y {
					t.Fatal("diagonal segment")
				}
			case scene.PathQuad:
				bends++
			case scene.PathMove:
			default:
				t.Fatal("unexpected curve")
			}
			x, y = c.X, c.Y
		}
	}
	if bends == 0 {
		t.Fatal("expected rounded bends")
	}
	for _, dir := range []string{"TD", "LR"} {
		loop := checkedLayout(t, "flowchart "+dir+"\n A -->|repeat| A", opts)
		var path string
		for _, item := range loop.HitItems {
			if item.Kind == scene.HitEdge {
				path = item.Node.Children[0].PathD
			}
		}
		if strings.Count(path, "Q") != 2 || strings.Contains(path, "C") {
			t.Errorf("expected rounded orthogonal loop, got %q", path)
		}
	}
	explicit := "---\nconfig:\n  flowchart:\n    curve: linear\n---\n" + src
	if checkedLayout(t, explicit, opts).SVG() != checkedLayout(t, explicit, pele.Options{EnhancedLayout: true}).SVG() {
		t.Fatal("explicit curve was overridden")
	}
}
