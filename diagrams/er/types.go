package er

// Cardinality identifies an ER relationship endpoint cardinality.
type Cardinality string

// Relationship cardinalities.
const (
	CardZeroOrOne  Cardinality = "ZERO_OR_ONE"
	CardZeroOrMore Cardinality = "ZERO_OR_MORE"
	CardOneOrMore  Cardinality = "ONE_OR_MORE"
	CardOnlyOne    Cardinality = "ONLY_ONE"
	CardMDParent   Cardinality = "MD_PARENT"
)

// Identification identifies an ER relationship line type.
type Identification string

// Relationship line types.
const (
	IdentNonIdentifying Identification = "NON_IDENTIFYING"
	IdentIdentifying    Identification = "IDENTIFYING"
)

// ErAttribute is a single attribute row of an entity.
type ErAttribute struct {
	Type    string
	Name    string
	Keys    []string
	Comment string
}

// parsedAttribute is what the parser hands over for one attribute.
type parsedAttribute struct {
	Type    string
	Name    string
	Keys    []string
	Comment string
}

// ErEntity is a parsed ER entity.
type ErEntity struct {
	ID         string
	Label      string
	Alias      string
	Attributes []ErAttribute
	CSSClasses string
	CSSStyles  []string
}

// RelSpec holds cardinality and identification for a relationship.
// CardB sits at EntityA's end of the line and CardA at EntityB's, as in Mermaid.
type RelSpec struct {
	CardA   Cardinality
	RelType Identification
	CardB   Cardinality
}

// ErRelationship connects EntityA and EntityB with RoleA and RelSpec.
type ErRelationship struct {
	EntityA string
	RoleA   string
	EntityB string
	RelSpec RelSpec
}

// ErClassDef holds style declarations for a named class.
type ErClassDef struct {
	ID         string
	Styles     []string
	TextStyles []string
}

// ErSubgraph is a parsed ER subgraph container.
type ErSubgraph struct {
	ID        string
	Nodes     []string
	Title     string
	Classes   []string
	CSSStyles []string
	Dir       string
	LabelType string // "text" | "string" | "markdown"
}

// docItem represents either a string item or a direction statement inside a subgraph.
type docItem struct {
	IsDir bool
	Text  string
	Dir   string
}
