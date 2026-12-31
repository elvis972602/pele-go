package agentflow

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// LabelType is "text", "string" or "markdown".
type LabelType = string

type flowText struct {
	Text string
	Type LabelType
}

type loc struct {
	FirstLine   int
	FirstColumn int
	LastLine    int
	LastColumn  int
}

// Metadata contains the @{ ... } properties of a node, edge or subgraph.
type Metadata = *core.Map[string, any]

// AgentNode is a node, or a connector if IsConnector is true.
type AgentNode struct {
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
	Metadata    Metadata
	IsConnector bool
}

// AgentEdge is an edge between the nodes with the IDs Start and End.
type AgentEdge struct {
	Start           string
	End             string
	Type            string
	Text            string
	LabelType       LabelType
	Stroke          string
	EdgeSemantic    string
	Length          int
	HasLength       bool
	Style           []string
	Classes         []string
	ID              string
	IsUserDefinedID bool
	Interpolate     string
	Animate         any
	Animation       any
	Metadata        Metadata
}

// AgentClassDef contains the style declarations of a class.
type AgentClassDef struct {
	ID         string
	Styles     []string
	TextStyles []string
}

// AgentSubgraph is a subgraph. Nodes contains the IDs of its members.
type AgentSubgraph struct {
	ID        string
	Nodes     []string
	Title     string
	Classes   []string
	Dir       string
	LabelType LabelType
	Type      string
	Metadata  Metadata
}

type linkInfo struct {
	Type         string
	Stroke       string
	Length       int
	HasLength    bool
	EdgeSemantic string
	Text         *flowText
	ID           string
	HasID        bool
}

type docItem struct {
	Kind  int // 0=str, 1=strs, 2=dir
	Str   string
	Strs  []string
	Value string
}

// ElementPosition is a range in the source. Lines are 1-based and columns are
// 0-based. StartIndex and EndIndex are always zero, as in upstream Pele.
type ElementPosition struct {
	StartLine   int
	StartColumn int
	EndLine     int
	EndColumn   int
	StartIndex  int
	EndIndex    int
}

// ElementMapping maps an element to its position in the source.
type ElementMapping struct {
	ID       string
	Type     string
	Position ElementPosition
}

// Diagnostic is a problem that does not prevent rendering. ID is one of the Diag
// constants.
type Diagnostic struct {
	ID       string
	Severity string
	Message  string
	NodeID   string
	EdgeID   string
	Position *ElementPosition
}

// Model is a parsed agentflow diagram.
//
// It corresponds to AgentflowModel and AgentflowDb in upstream Pele.
type Model struct {
	Type               string
	Direction          string
	Nodes              *core.Map[string, *AgentNode]
	Edges              []*AgentEdge
	Subgraphs          []*AgentSubgraph
	Connectors         *core.Map[string, *AgentNode]
	Classes            *core.Map[string, *AgentClassDef]
	Tooltips           map[string]string
	DefaultEdgeStyle   []string
	DefaultInterpolate string
	Mappings           []*ElementMapping
	Diagnostics        []Diagnostic
	Title              string
	HasTitle           bool
	AccTitle           string
	AccDescr           string
	LineOffset         int

	subgraphLookup map[string]*AgentSubgraph
	globalNodes    map[string]bool
	members        map[string]bool
	edgeByID       map[string]*AgentEdge
	pairCount      map[string]int
	subCount       int
	bareMappings   map[*ElementMapping]bool
	firstMapping   map[string]*ElementMapping
	reported       map[string][]Diagnostic
	opts           modelOptions
	graph          *resolved
}

type modelOptions struct {
	MaxEdges   int
	InheritDir bool
	Direction  string
	LineOffset int
	Source     string
	Origin     *srcpos.Origin
}
