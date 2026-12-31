package flowchart

import (
	"testing"

	"github.com/elvis972602/pele-go/internal/layout"
)

func TestSeparateLabels(t *testing.T) {
	nodes := []layout.CNode{{X: 40, Y: 50}}
	views := []nodeView{{w: 20, h: 20}}
	edges := []layout.CEdge{
		{LabelX: 52, LabelY: 50, LabelW: 20, LabelH: 12},
		{LabelX: 68, LabelY: 50, LabelW: 20, LabelH: 12},
		{LabelX: 110, LabelY: 50, LabelW: 20, LabelH: 12},
	}
	separateLabels(nodes, edges, views, 140, 100, 8)
	if edges[0].LabelY == 50 || edges[1].LabelY != 50 || edges[2].LabelX != 110 || edges[2].LabelY != 50 {
		t.Fatalf("unexpected label displacement %+v", edges)
	}
}
