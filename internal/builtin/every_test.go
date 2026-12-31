package builtin_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/agentflow"
	"github.com/elvis972602/pele-go/diagrams/architecture"
	"github.com/elvis972602/pele-go/diagrams/block"
	"github.com/elvis972602/pele-go/diagrams/c4"
	"github.com/elvis972602/pele-go/diagrams/class"
	"github.com/elvis972602/pele-go/diagrams/cynefin"
	"github.com/elvis972602/pele-go/diagrams/er"
	"github.com/elvis972602/pele-go/diagrams/eventmodeling"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
	"github.com/elvis972602/pele-go/diagrams/gantt"
	"github.com/elvis972602/pele-go/diagrams/git"
	"github.com/elvis972602/pele-go/diagrams/info"
	"github.com/elvis972602/pele-go/diagrams/ishikawa"
	"github.com/elvis972602/pele-go/diagrams/journey"
	"github.com/elvis972602/pele-go/diagrams/kanban"
	"github.com/elvis972602/pele-go/diagrams/mindmap"
	"github.com/elvis972602/pele-go/diagrams/packet"
	"github.com/elvis972602/pele-go/diagrams/pie"
	"github.com/elvis972602/pele-go/diagrams/quadrant"
	"github.com/elvis972602/pele-go/diagrams/radar"
	"github.com/elvis972602/pele-go/diagrams/railroad"
	"github.com/elvis972602/pele-go/diagrams/requirement"
	"github.com/elvis972602/pele-go/diagrams/sankey"
	"github.com/elvis972602/pele-go/diagrams/sequence"
	"github.com/elvis972602/pele-go/diagrams/state"
	"github.com/elvis972602/pele-go/diagrams/swimlane"
	"github.com/elvis972602/pele-go/diagrams/timeline"
	"github.com/elvis972602/pele-go/diagrams/treemap"
	"github.com/elvis972602/pele-go/diagrams/treeview"
	"github.com/elvis972602/pele-go/diagrams/usecase"
	"github.com/elvis972602/pele-go/diagrams/venn"
	"github.com/elvis972602/pele-go/diagrams/wardley"
	"github.com/elvis972602/pele-go/diagrams/xychart"
)

var every = []*pele.Diagram{
	agentflow.Diagram, architecture.Diagram, block.Diagram, c4.Diagram, class.Diagram, cynefin.Diagram,
	er.Diagram, eventmodeling.Diagram, flowchart.Diagram, gantt.Diagram, git.Diagram, info.Diagram,
	ishikawa.Diagram, journey.Diagram, kanban.Diagram, mindmap.Diagram, packet.Diagram, pie.Diagram,
	quadrant.Diagram, radar.Diagram, railroad.Diagram, requirement.Diagram, sankey.Diagram, sequence.Diagram,
	state.Diagram, swimlane.Diagram, timeline.Diagram, treemap.Diagram, treeview.Diagram, usecase.Diagram,
	venn.Diagram, wardley.Diagram, xychart.Diagram,
}

// The Parse and Render functions of all built-in types accept input that was not
// created by pele.Parse, and return errors instead of panicking.
func TestEveryDiagramStandsAlone(t *testing.T) {
	// The golden files were generated at this time and in this time zone.
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	zone := time.FixedZone("UTC+8", 8*60*60)
	files, err := filepath.Glob("../../testdata/golden/*.json")
	if err != nil {
		t.Fatal(err)
	}
	type example struct{ Source, Type, SVG string }
	examples := map[pele.DiagramType][]example{}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var list []example
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		for _, e := range list {
			examples[pele.DiagramType(e.Type)] = append(examples[pele.DiagramType(e.Type)], e)
		}
	}
	for _, d := range every {
		drawn := 0
		for _, e := range examples[d.Type] {
			// Skip sources that require preprocessing.
			if strings.ContainsAny(e.Source, "#<\r") || strings.Contains(e.Source, "---\n") || strings.Contains(e.Source, "%%") {
				continue
			}
			src := strings.TrimSpace(e.Source)
			model, err := d.Parse(pele.ParseInput{Source: src})
			if err != nil {
				t.Errorf("%s: %v\n%s", d.Type, err, src)
				continue
			}
			got, err := d.Render(model, pele.RenderInput{Options: pele.Options{Now: &now, Location: zone}})
			if err != nil || got.SVG != e.SVG {
				t.Errorf("%s draws differently (%v)\n%s", d.Type, err, src)
			}
			drawn++
			for i := range len(src) {
				var pe *pele.Error
				if model, err := d.Parse(pele.ParseInput{Source: src[:i]}); err != nil && (!errors.As(err, &pe) || model != nil) {
					t.Fatalf("%s gives %T and the error %#v", d.Type, model, err)
				}
				if i > 200 {
					break
				}
			}
		}
		if drawn == 0 {
			t.Errorf("%s has no plain example", d.Type)
		}
		if _, err := d.Render(d, pele.RenderInput{}); err == nil {
			t.Errorf("%s draws anything", d.Type)
		}
	}
}
