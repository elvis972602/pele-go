package detect

import (
	"regexp"
	"slices"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/types"
)

type detector struct {
	typ         core.DiagramType
	mermaidType core.MermaidType
	re          *regexp.Regexp
}

// Exact detector order matching upstream src/detect.ts DETECTORS.
var detectors = []detector{
	{core.TypeFlowchart, "flowchart-elk", jsstr.Regexp(`^flowchart-elk`)},
	{core.TypeMindmap, "mindmap", jsstr.Regexp(`^mindmap`)},
	{core.TypeArchitecture, "architecture", jsstr.Regexp(`^architecture`)},
	{core.TypeAgentflow, "agentflow", jsstr.Regexp(`^agentflow-beta\b`)},
	{core.TypeC4, "c4", jsstr.Regexp(`^(?:C4Context|C4Container|C4Component|C4Dynamic|C4Deployment)`)},
	{core.TypeKanban, "kanban", jsstr.Regexp(`^kanban`)},
	{core.TypeClass, "classDiagram", jsstr.Regexp(`^classDiagram`)},
	{core.TypeER, "er", jsstr.Regexp(`^erDiagram`)},
	{core.TypeGantt, "gantt", jsstr.Regexp(`^gantt`)},
	{core.TypeInfo, "info", jsstr.Regexp(`^info`)},
	{core.TypePie, "pie", jsstr.Regexp(`^pie`)},
	{core.TypeRequirement, "requirement", jsstr.Regexp(`^requirement(?:Diagram)?`)},
	{core.TypeSequence, "sequence", jsstr.Regexp(`^sequenceDiagram`)},
	{core.TypeSwimlane, "swimlane", jsstr.Regexp(`^swimlane-beta\b`)},
	{core.TypeFlowchart, "flowchart-v2", jsstr.Regexp(`^(?:graph|flowchart)`)},
	{core.TypeTimeline, "timeline", jsstr.Regexp(`^timeline`)},
	{core.TypeGitGraph, "gitGraph", jsstr.Regexp(`^gitGraph`)},
	{core.TypeState, "stateDiagram", jsstr.Regexp(`^stateDiagram`)},
	{core.TypeJourney, "journey", jsstr.Regexp(`^journey`)},
	{core.TypeQuadrantChart, "quadrantChart", jsstr.Regexp(`^quadrantChart`)},
	{core.TypeSankey, "sankey", jsstr.Regexp(`^sankey(?:-beta)?`)},
	{core.TypePacket, "packet", jsstr.Regexp(`^packet(?:-beta)?`)},
	{core.TypeXYChart, "xychart", jsstr.Regexp(`^xychart(?:-beta)?`)},
	{core.TypeBlock, "block", jsstr.Regexp(`^block(?:-beta)?`)},
	{core.TypeEventmodeling, "eventmodeling", jsstr.Regexp(`^eventmodeling`)},
	{core.TypeTreeView, "treeView", jsstr.Regexp(`^treeView-beta`)},
	{core.TypeRadar, "radar", jsstr.Regexp(`^radar-beta`)},
	{core.TypeIshikawa, "ishikawa", jsstr.Regexp(`(?i)^ishikawa(?:-beta)?\b`)},
	{core.TypeTreemap, "treemap", jsstr.Regexp(`^treemap`)},
	{core.TypeRailroad, "railroad", jsstr.Regexp(`(?i)^railroad-beta`)},
	{core.TypeRailroad, "railroadEbnf", jsstr.Regexp(`(?i)^railroad-ebnf-beta`)},
	{core.TypeRailroad, "railroadAbnf", jsstr.Regexp(`(?i)^railroad-abnf-beta`)},
	{core.TypeRailroad, "railroadPeg", jsstr.Regexp(`(?i)^railroad-peg-beta`)},
	{core.TypeVenn, "venn", jsstr.Regexp(`^venn-beta`)},
	{core.TypeWardley, "wardley", jsstr.Regexp(`(?i)^wardley-beta`)},
	{core.TypeCynefin, "cynefin", jsstr.Regexp(`^cynefin-beta(?:[\s:]|$)`)},
	{core.TypeUsecase, "usecase", jsstr.Regexp(`^usecase-beta(?:\s|$)`)},
}

// DetectDiagram identifies both DiagramType and MermaidType from preprocessed text.
func DetectDiagram(cleaned string) (types.Detected, bool) {
	cleaned = jsstr.TrimStart(cleaned)
	for _, d := range detectors {
		if d.re.MatchString(cleaned) {
			return types.Detected{Type: d.typ, MermaidType: d.mermaidType}, true
		}
	}
	return types.Detected{}, false
}

// Known reports whether t is one of the types that DetectDiagram finds.
func Known(t core.DiagramType) bool {
	return slices.ContainsFunc(detectors, func(d detector) bool { return d.typ == t })
}
