package state

// StateNote attaches a note to a state.
type StateNote struct {
	Position string
	Text     string
}

// Stmt is a statement in a state diagram. The concrete types are StringStmt, *StateStmt, *RelationStmt, *ClassDefStmt,
// *StyleStmt, *ApplyClassStmt, *DirectionStmt, *ClickStmt.
type Stmt interface {
	isStateStmt()
}

// StringStmt represents a no-op statement string kept in the document.
type StringStmt string

func (StringStmt) isStateStmt() {}

// StateStmt represents a state declaration or composite state.
type StateStmt struct {
	ID           string
	Type         string
	HasDesc      bool
	DescIsList   bool
	DescStr      string
	DescList     []string
	Descriptions []string
	Doc          []Stmt // non-nil when this state has a body `{ ... }` or region doc
	Note         *StateNote
	HasStart     bool
	Start        bool
	Classes      []string
	Styles       []string
	TextStyles   []string
}

func (*StateStmt) isStateStmt() {}

func (s *StateStmt) hasTruthyDesc() bool {
	if !s.HasDesc {
		return false
	}
	if s.DescIsList {
		return true
	}
	return s.DescStr != ""
}

// RelationStmt represents a transition between two states.
type RelationStmt struct {
	State1      *StateStmt
	State2      *StateStmt
	Description string
}

func (*RelationStmt) isStateStmt() {}

// ClassDefStmt represents a classDef statement.
type ClassDefStmt struct {
	ID      string
	Classes string
}

func (*ClassDefStmt) isStateStmt() {}

// StyleStmt represents a style statement.
type StyleStmt struct {
	ID         string
	StyleClass string
}

func (*StyleStmt) isStateStmt() {}

// ApplyClassStmt represents a class application statement.
type ApplyClassStmt struct {
	ID         string
	StyleClass string
}

func (*ApplyClassStmt) isStateStmt() {}

// DirectionStmt represents a direction statement.
type DirectionStmt struct {
	Value string
}

func (*DirectionStmt) isStateStmt() {}

// ClickStmt represents a click link statement.
type ClickStmt struct {
	ID      *StateStmt
	IDStr   string
	URL     string
	Tooltip string
}

func (*ClickStmt) isStateStmt() {}

// StateRelation is a flattened transition in Model.
type StateRelation struct {
	ID1           string
	ID2           string
	RelationTitle string
}

// StateClassDef is a parsed classDef style entry.
type StateClassDef struct {
	ID         string
	Styles     []string
	TextStyles []string
}

// StateLink is a click link attached to a state.
type StateLink struct {
	URL     string
	Tooltip string
}
