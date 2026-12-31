package sankey

// Node is a single vertex in a sankey diagram.
type Node struct {
	ID    string
	Index int
}

// Link is a directed weighted flow between two nodes.
type Link struct {
	Source *Node
	Target *Node
	Value  float64
}

// Model is a parsed sankey diagram.
//
// It corresponds to SankeyModel and SankeyDb in upstream Pele.
type Model struct {
	Nodes    []*Node
	Links    []Link
	Title    string
	AccTitle string
	AccDescr string

	lookup map[string]*Node
}

func newModel() *Model {
	return &Model{lookup: make(map[string]*Node)}
}

func (m *Model) findOrCreateNode(id string) *Node {
	if node, ok := m.lookup[id]; ok {
		return node
	}
	node := &Node{ID: id, Index: len(m.Nodes)}
	m.lookup[id] = node
	m.Nodes = append(m.Nodes, node)
	return node
}

func (m *Model) addLink(source, target *Node, value float64) {
	m.Links = append(m.Links, Link{Source: source, Target: target, Value: value})
}
