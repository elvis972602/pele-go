package kanban

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/util"
)

// Node represents a kanban card or column header.
type Node struct {
	ID         string
	Level      int
	Label      string
	Icon       string
	Assigned   string
	Ticket     string
	Priority   string
	CSSClasses string
}

// Section represents a kanban column and its cards.
type Section struct {
	Node
	Items []*Node
}

// Model is a parsed kanban board.
//
// It corresponds to KanbanModel and KanbanDb in upstream Pele.
type Model struct {
	Title        string
	Sections     []*Section
	last         *Node
	sectionLevel int
	misplaced    *Node
}

// newModel creates an empty kanban Model.
func newModel() *Model {
	return &Model{}
}

// outline fills a Model from the outline parser.
type outline struct{ *Model }

func (db outline) GetType(start, end string) int {
	return common.OutlineGetType(start, end)
}

func yamlTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	case string:
		return x != ""
	default:
		return true
	}
}

func (db outline) AddNode(level int, id, descr string, _ int, shapeData string, hasShapeData bool) {
	node := &Node{ID: id, Level: level, Label: descr}

	if hasShapeData {
		yamlSrc := "{\n" + shapeData + "\n}"
		if strings.ContainsRune(shapeData, '\n') {
			yamlSrc = shapeData + "\n"
		}
		doc, err := util.ParseYaml(yamlSrc)
		if err != nil {
			perr.Throw(perr.Of("kanban", perr.New(`Metadata of "`+node.ID+`" is not valid YAML. `+err.Error(), core.ErrSyntax)))
		}
		// Mermaid throws a TypeError on metadata that is empty or not a mapping. Here it is ignored.
		if m, ok := doc.(core.Config); ok && m != nil {
			if v, ok := m.Get("shape"); ok && yamlTruthy(v) {
				shape := util.YamlString(v)
				if shape != strings.ToLower(shape) || strings.ContainsRune(shape, '_') {
					perr.Throw(perr.Of("kanban", perr.New("No such shape: "+shape+". Shape names should be lowercase.", core.ErrSemantic)))
				}
			}
			if v, ok := m.Get("label"); ok && yamlTruthy(v) {
				node.Label = util.YamlString(v)
			}
			if v, ok := m.Get("icon"); ok && yamlTruthy(v) {
				node.Icon = util.YamlString(v)
			}
			if v, ok := m.Get("assigned"); ok && yamlTruthy(v) {
				node.Assigned = util.YamlString(v)
			}
			if v, ok := m.Get("ticket"); ok && yamlTruthy(v) {
				node.Ticket = util.YamlString(v)
			}
			if v, ok := m.Get("priority"); ok && yamlTruthy(v) {
				node.Priority = util.YamlString(v)
			}
		}
	}

	// A node indented less than the first column becomes a card, and Mermaid rejects whatever follows it.
	if db.misplaced != nil {
		perr.Throw(perr.Of("kanban", perr.New(`Items without section detected, found section ("`+db.misplaced.Label+`")`, core.ErrSemantic)))
	}
	if len(db.Sections) == 0 {
		db.sectionLevel = level
	}
	if level == db.sectionLevel {
		sec := &Section{Node: *node}
		db.last = &sec.Node
		db.Sections = append(db.Sections, sec)
	} else {
		db.last = node
		lastSec := db.Sections[len(db.Sections)-1]
		lastSec.Items = append(lastSec.Items, node)
		if level < db.sectionLevel {
			db.misplaced = node
		}
	}
}

// DecorateNode applies an icon or CSS class decoration to the most recently added node.
func (db outline) DecorateNode(icon string, hasIcon bool, class string, hasClass bool) {
	if db.last == nil {
		return
	}
	if hasIcon && icon != "" {
		db.last.Icon = icon
	}
	if hasClass && class != "" {
		db.last.CSSClasses = class
	}
}
