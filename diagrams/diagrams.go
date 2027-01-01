// Package diagrams lists the built-in diagram types.
package diagrams

import (
	"github.com/elvis972602/pele-go/core"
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

// All returns all built-in diagram types, for use with Registry.Register. Package
// all registers them in the default registry.
func All() []*core.Diagram {
	return []*core.Diagram{
		agentflow.Diagram,
		architecture.Diagram,
		block.Diagram,
		c4.Diagram,
		class.Diagram,
		cynefin.Diagram,
		er.Diagram,
		eventmodeling.Diagram,
		flowchart.Diagram,
		gantt.Diagram,
		git.Diagram,
		info.Diagram,
		ishikawa.Diagram,
		journey.Diagram,
		kanban.Diagram,
		mindmap.Diagram,
		packet.Diagram,
		pie.Diagram,
		quadrant.Diagram,
		radar.Diagram,
		railroad.Diagram,
		requirement.Diagram,
		sankey.Diagram,
		sequence.Diagram,
		state.Diagram,
		swimlane.Diagram,
		timeline.Diagram,
		treemap.Diagram,
		treeview.Diagram,
		usecase.Diagram,
		venn.Diagram,
		wardley.Diagram,
		xychart.Diagram,
	}
}
