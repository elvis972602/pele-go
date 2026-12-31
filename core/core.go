// Package core defines the types shared by package pele and the diagram
// packages. Package pele provides aliases for all of them, so most programs do
// not need to import core.
package core

// DiagramType identifies a diagram type, such as "flowchart".
type DiagramType string

// Built-in diagram types.
const (
	TypeFlowchart     DiagramType = "flowchart"
	TypeSequence      DiagramType = "sequence"
	TypeClass         DiagramType = "class"
	TypeState         DiagramType = "state"
	TypeER            DiagramType = "er"
	TypePie           DiagramType = "pie"
	TypeGantt         DiagramType = "gantt"
	TypeGitGraph      DiagramType = "gitGraph"
	TypeMindmap       DiagramType = "mindmap"
	TypeTimeline      DiagramType = "timeline"
	TypeJourney       DiagramType = "journey"
	TypeXYChart       DiagramType = "xychart"
	TypeQuadrantChart DiagramType = "quadrantChart"
	TypeRequirement   DiagramType = "requirement"
	TypeC4            DiagramType = "c4"
	TypeSankey        DiagramType = "sankey"
	TypeBlock         DiagramType = "block"
	TypePacket        DiagramType = "packet"
	TypeKanban        DiagramType = "kanban"
	TypeArchitecture  DiagramType = "architecture"
	TypeRadar         DiagramType = "radar"
	TypeTreemap       DiagramType = "treemap"
	TypeInfo          DiagramType = "info"
	TypeAgentflow     DiagramType = "agentflow"
	TypeUsecase       DiagramType = "usecase"
	TypeRailroad      DiagramType = "railroad"
	TypeTreeView      DiagramType = "treeView"
	TypeVenn          DiagramType = "venn"
	TypeCynefin       DiagramType = "cynefin"
	TypeWardley       DiagramType = "wardley"
	TypeSwimlane      DiagramType = "swimlane"
	TypeIshikawa      DiagramType = "ishikawa"
	TypeEventmodeling DiagramType = "eventmodeling"
)

// MermaidType is the name that Mermaid uses for a diagram type, such as
// "flowchart-v2".
type MermaidType string

// Config is a Mermaid configuration. Values are of type nil, bool, float64,
// string, []any or Config.
type Config = *Map[string, any]

// NewConfig returns an empty Config.
func NewConfig() Config { return NewMap[string, any]() }
