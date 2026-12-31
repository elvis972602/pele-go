package usecase

import (
	"github.com/elvis972602/pele-go/core"
)

// Span is a [start, end) byte offset range in source.
type Span [2]int

// Arrow types matching upstream src/diagrams/usecase/types.ts Arrow enum.
const (
	arrowSolidArrow = iota
	arrowBackArrow
	arrowLineSolid
	arrowCircleArrow
	arrowCrossArrow
	arrowCircleArrowReversed
	arrowCrossArrowReversed
)

// Actor represents a parsed use case actor.
type Actor struct {
	ID         string
	Label      string
	LabelType  string
	Type       string // "normal" | "hollow" | "awesome" | "icon"
	Icon       string
	Business   bool
	Stereotype string
	ParentID   string
	Classes    []string
	Styles     []string
}

// UseCase represents a parsed use case node.
type UseCase struct {
	ID         string
	Label      string
	LabelType  string
	Shape      string // "ellipse" | "rect"
	Business   bool
	Stereotype string
	ParentID   string
	Classes    []string
	Styles     []string
}

// SystemBoundary represents a parsed system boundary group.
type SystemBoundary struct {
	ID        string
	Label     string
	LabelType string
	Type      string // "rect" | "package"
	Members   []string
	Classes   []string
	Styles    []string
}

// Relationship represents a parsed use case edge.
type Relationship struct {
	ID         string
	ExplicitID bool
	Source     string
	Target     string
	Type       string // "association" | "include" | "extend" | "generalization"
	ArrowType  int
	Label      string
	HasLabel   bool
	LabelType  string
	Minlen     int
	Classes    []string
	Styles     []string
	Animate    bool
	Animation  string // "" | "fast" | "slow"
}

// UsecaseNote represents a parsed note attached to a node.
type UsecaseNote struct {
	ID        string
	Target    string
	Label     string
	LabelType string
}

// UsecaseJsonNode represents a parsed JSON table node.
type UsecaseJsonNode struct {
	ID            string
	Value         map[string]any
	PropertyOrder map[string][]string
	Classes       []string
	Styles        []string
}

// ClassDef holds a classDef declaration.
type ClassDef struct {
	ID     string
	Styles []string
}

// MetadataOccurrence records a metadata property location in source.
type MetadataOccurrence struct {
	Key       string
	Span      Span
	KeySpan   Span
	ValueSpan Span
}

// NodeOccurrence records a node mention in a statement.
type NodeOccurrence struct {
	ID             string
	Span           Span
	IDSpan         Span
	LabelSpan      Span
	HasLabelSpan   bool
	Defines        bool
	StereotypeSpan Span
	HasStereotype  bool
	Metadata       []MetadataOccurrence
	ClassSpans     []Span
}

// EdgeOccurrence records an edge mention in a statement.
type EdgeOccurrence struct {
	ID           string
	Span         Span
	LabelSpan    Span
	HasLabelSpan bool
	IDSpan       Span
	HasIDSpan    bool
	Metadata     []MetadataOccurrence
}

// GraphStatement records one parsed statement.
type GraphStatement struct {
	Kind       string
	Span       Span
	Nodes      []NodeOccurrence
	Edges      []EdgeOccurrence
	Group      string
	IDSpan     Span
	TitleSpan  Span
	EndSpan    Span
	Ref        string
	RefSpan    Span
	Children   []GraphStatement
	Metadata   []MetadataOccurrence
	ClassSpans []Span
}

// Model is a parsed use case diagram.
//
// It corresponds to UsecaseModel in upstream Pele.
type Model struct {
	Actors           *core.Map[string, *Actor]
	UseCases         *core.Map[string, *UseCase]
	SystemBoundaries *core.Map[string, *SystemBoundary]
	Relationships    []*Relationship
	Notes            *core.Map[string, *UsecaseNote]
	JsonNodes        *core.Map[string, *UsecaseJsonNode]
	ClassDefs        *core.Map[string, *ClassDef]
	Direction        string
	Title            string
	HasTitle         bool
	AccTitle         string
	AccDescr         string
	AccDescription   string
	Source           string
	HeaderSpan       Span
	Statements       []GraphStatement
}

func emptyModel() *Model {
	return &Model{
		Actors:           core.NewMap[string, *Actor](),
		UseCases:         core.NewMap[string, *UseCase](),
		SystemBoundaries: core.NewMap[string, *SystemBoundary](),
		Notes:            core.NewMap[string, *UsecaseNote](),
		JsonNodes:        core.NewMap[string, *UsecaseJsonNode](),
		ClassDefs:        core.NewMap[string, *ClassDef](),
		Direction:        "LR",
	}
}
