package requirement

// Requirement holds a parsed requirement node.
type Requirement struct {
	Name          string
	Type          string
	RequirementID string
	Text          string
	Risk          string
	VerifyMethod  string
	CSSStyles     []string
	Classes       []string
}

// RequirementElement holds a parsed element node.
type RequirementElement struct {
	Name      string
	Type      string
	DocRef    string
	CSSStyles []string
	Classes   []string
}

// Relation holds a directed relationship between two nodes.
type Relation struct {
	Type string
	Src  string
	Dst  string
}

// RequirementClass holds a classDef definition.
type RequirementClass struct {
	ID         string
	Styles     []string
	TextStyles []string
}
