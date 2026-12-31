package flowchart

import (
	"github.com/elvis972602/pele-go/core"
)

// LabelType is "text", "string", or "markdown".
type LabelType string

// Label types.
const (
	LabelText     LabelType = "text"
	LabelString   LabelType = "string"
	LabelMarkdown LabelType = "markdown"
)

// flowText pairs text with its LabelType.
type flowText struct {
	Text string
	Type LabelType
}

// FlowNode is a parsed flowchart vertex.
type FlowNode struct {
	ID          string
	Text        string
	HasText     bool
	LabelType   LabelType
	Type        string
	Styles      []string
	Classes     []string
	Dir         string
	Props       map[string]string
	Link        string
	LinkTarget  string
	Icon        string
	Form        string
	Pos         string
	Img         string
	Constraint  string
	AssetWidth  float64
	AssetHeight float64
}

// FlowEdge is a parsed flowchart edge.
type FlowEdge struct {
	Start           string
	End             string
	Type            string
	Text            string
	LabelType       LabelType
	Stroke          string
	Length          int
	HasLength       bool
	Style           []string
	Classes         []string
	ID              string
	IsUserDefinedID bool
	Interpolate     string
	Animate         bool
	Animation       string
}

// FlowClassDef holds styles for a named classDef.
type FlowClassDef struct {
	ID         string
	Styles     []string
	TextStyles []string
}

// FlowSubgraph is a parsed subgraph.
type FlowSubgraph struct {
	ID        string
	Nodes     []string
	Title     string
	Classes   []string
	Dir       string
	LabelType LabelType
	Metadata  core.Config
}

// flowLinkInfo is parsed edge connector metadata.
type flowLinkInfo struct {
	Type      string
	Stroke    string
	Length    int
	HasLength bool
	Text      *flowText
	ID        string
}

// docItem represents an item collected inside a subgraph body: string, []string, or dirStmt.
type docItem any

type dirStmt struct {
	value string
}

// Model is a parsed flowchart or swimlane diagram.
//
// It corresponds to FlowchartModel and FlowDb in upstream Pele.
type Model struct {
	Direction          string
	Nodes              *core.Map[string, *FlowNode]
	Edges              []*FlowEdge
	Subgraphs          []*FlowSubgraph
	Classes            *core.Map[string, *FlowClassDef]
	Tooltips           *core.Map[string, string]
	DefaultEdgeStyle   []string
	DefaultInterpolate string
	Title              string
	AccTitle           string
	AccDescr           string

	subgraphLookup map[string]*FlowSubgraph
	members        map[string]bool
	edgeByID       map[string]*FlowEdge
	pairCount      map[string]int
	subCount       int
	options        modelOptions
}

// modelOptions configures Model construction.
type modelOptions struct {
	MaxEdges   int
	InheritDir bool
	Direction  string
}
