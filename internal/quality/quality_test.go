package quality

import (
	"testing"

	"github.com/elvis972602/pele-go/scene"
)

func TestMeasureFlowchart(t *testing.T) {
	sc, err := scene.BuildFromSVG(`<svg width="100" height="100">
 <g transform="translate(10,10)">
  <g class="pele-node" data-id="a"><rect width="10" height="10"/></g>
  <g class="pele-edge-label" data-id="first"><rect width="4" height="4"/></g>
  <g class="pele-edge" data-id="a-b"><path d="M0 0 L20 20"/><path class="pele-marker" d="M0 20 L20 0"/></g>
 </g>
 <g class="pele-node" data-id="b"><rect x="18" y="18" width="10" height="10"/></g>
 <g class="pele-node" data-id="c"><rect x="28" y="18" width="10" height="10"/></g>
 <g class="pele-edge-label" data-id="second"><rect x="12" y="12" width="4" height="4"/></g>
 <g class="pele-edge" data-id="b-c"><path d="M0 20 L40 20"/></g>
 </svg>`, scene.Meta{Width: 100, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	want := Metrics{Nodes: 3, Labels: 2, Edges: 2, NodeOverlaps: 1, LabelNodeOverlaps: 2, LabelOverlaps: 1, CrossingPairs: 1}
	if got := Flowchart(sc); got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestCrossPaths(t *testing.T) {
	a := []float64{0, 0, 10, 0}
	for _, tc := range []struct {
		b    []float64
		want bool
	}{
		{[]float64{5, -1, 5, 1}, true},
		{[]float64{5, -1, 5, 0, 5, 1}, true},
		{[]float64{5, -1, 5, 0, 6, -1}, false},
		{[]float64{5, -1, 5, 0}, false},
		{[]float64{10, 0, 12, 2}, false},
		{[]float64{2, 0, 6, 0}, false},
	} {
		if crossPaths(a, tc.b) != tc.want || crossPaths(tc.b, a) != tc.want {
			t.Errorf("unexpected crossing for %v", tc.b)
		}
	}
}
