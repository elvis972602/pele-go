package block

import (
	"github.com/elvis972602/pele-go/core"
)

// Block represents a block, edge, composite, space, or directive statement.
type Block struct {
	ID             string
	Type           string
	Label          string
	Children       []*Block
	Columns        int
	HasColumns     bool
	WidthInColumns int
	HasWidthInCols bool
	Width          int
	HasWidth       bool
	Directions     []string
	Classes        []string
	Styles         []string
	ColorIndex     int
	Start          string
	End            string
	ArrowTypeStart string
	ArrowTypeEnd   string
	Thickness      string
	Pattern        string
	CSS            string
	StyleClass     string
	StylesStr      string
}

// statement is either a single *Block or a chain []*Block (for linked statements).
type statement struct {
	Single *Block
	Chain  []*Block
}

// BlockClassDef defines a Mermaid classDef style set.
type BlockClassDef struct {
	ID         string
	Styles     []string
	TextStyles []string
}

// Model is a parsed block diagram.
//
// It corresponds to BlockModel and BlockDb in upstream Pele.
type Model struct {
	Type     string
	Root     *Block
	Blocks   []*Block
	Edges    []*Block
	Classes  *core.Map[string, *BlockClassDef]
	ByID     *core.Map[string, *Block]
	Title    string
	HasTitle bool
	AccTitle string
	AccDescr string

	pending   map[string]bool
	edgeCount map[string]int
	ids       int
	colors    int
	spaces    int
}
