package block

import (
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
)

const maxSpaces = 100000

// newModel returns an empty Model.
func newModel() *Model {
	return &Model{
		Type:      "block",
		Root:      &Block{ID: "root", Type: "composite", Columns: -1, HasColumns: true},
		Classes:   core.NewMap[string, *BlockClassDef](),
		ByID:      core.NewMap[string, *Block](),
		pending:   make(map[string]bool),
		edgeCount: make(map[string]int),
	}
}

func typeStr2Type(typeStr string) string {
	switch typeStr {
	case "[]":
		return "square"
	case "()":
		return "round"
	case "(())":
		return "circle"
	case ">]":
		return "rect_left_inv_arrow"
	case "{}":
		return "diamond"
	case "{{}}":
		return "hexagon"
	case "([])":
		return "stadium"
	case "[[]]":
		return "subroutine"
	case "[()]":
		return "cylinder"
	case "((()))":
		return "doublecircle"
	case "[//]":
		return "lean_right"
	case `[\\]`:
		return "lean_left"
	case `[/\]`:
		return "trapezoid"
	case `[\/]`:
		return "inv_trapezoid"
	case "<[]>":
		return "block_arrow"
	default:
		return "na"
	}
}

func edgeStrToEdgeData(typeStr string) string {
	t := jsstr.Trim(typeStr)
	if t == "" {
		return ""
	}
	switch t[len(t)-1] {
	case 'x':
		return "arrow_cross"
	case 'o':
		return "arrow_circle"
	case '>':
		return "arrow_point"
	default:
		return ""
	}
}

func edgeStrToEdgeStartData(typeStr string) string {
	t := jsstr.Trim(typeStr)
	if t == "" {
		return "arrow_open"
	}
	switch t[0] {
	case 'x':
		return "arrow_cross"
	case 'o':
		return "arrow_circle"
	case '<':
		return "arrow_point"
	default:
		return "arrow_open"
	}
}

func edgeStrToThickness(typeStr string) string {
	if strings.Contains(typeStr, "==") {
		return "thick"
	}
	return "normal"
}

func edgeStrToPattern(typeStr string) string {
	if strings.Contains(typeStr, ".-") {
		return "dotted"
	}
	return "solid"
}

func (db *Model) generateID() string {
	db.ids++
	return "id-" + strconv.Itoa(db.ids)
}

func (db *Model) addStyleClass(id, styleAttributes string) {
	found, ok := db.Classes.Get(id)
	if !ok {
		found = &BlockClassDef{ID: id}
		db.Classes.Set(id, found)
	}
	for _, attribute := range strings.Split(styleAttributes, ",") {
		semi := strings.IndexByte(attribute, ';')
		fixed := attribute
		if semi != -1 {
			fixed = attribute[:semi] + attribute[semi+1:]
		}
		fixed = jsstr.Trim(fixed)
		if strings.Contains(attribute, "color") {
			ts := strings.Replace(fixed, "fill", "bgFill", 1)
			ts = strings.Replace(ts, "color", "fill", 1)
			found.TextStyles = append(found.TextStyles, ts)
		}
		found.Styles = append(found.Styles, fixed)
	}
}

func (db *Model) addStyle2Node(id, styles string) {
	db.named(id).Styles = strings.Split(styles, ",")
}

func (db *Model) setCSSClass(itemIDs, cssClassName string) {
	for _, id := range strings.Split(itemIDs, ",") {
		b := db.named(jsstr.Trim(id))
		b.Classes = append(b.Classes, cssClassName)
	}
}

func (db *Model) named(id string) *Block {
	b, ok := db.ByID.Get(id)
	if !ok {
		b = &Block{ID: id, Type: "na"}
		db.ByID.Set(id, b)
		db.pending[id] = true
	}
	return b
}

type dbFrame struct {
	list     []*Block
	at       int
	parent   *Block
	children []*Block
	columns  int
}

func makeFrame(list []*Block, parent *Block) dbFrame {
	columns := -1
	for _, b := range list {
		if b.Type == "column-setting" {
			if b.HasColumns {
				columns = b.Columns
			}
			break
		}
	}
	return dbFrame{list: list, parent: parent, columns: columns}
}

func (db *Model) setHierarchy(list []*Block) {
	stack := []dbFrame{makeFrame(list, db.Root)}
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.at == len(f.list) {
			f.parent.Children = f.children
			stack = stack[:len(stack)-1]
			continue
		}
		b := f.list[f.at]
		f.at++
		switch b.Type {
		case "classDef":
			db.addStyleClass(b.ID, b.CSS)
			continue
		case "applyClass":
			db.setCSSClass(b.ID, b.StyleClass)
			continue
		case "applyStyles":
			if b.StylesStr != "" {
				db.addStyle2Node(b.ID, b.StylesStr)
			}
			continue
		case "column-setting":
			if b.HasColumns {
				f.parent.Columns = b.Columns
			} else {
				f.parent.Columns = -1
			}
			f.parent.HasColumns = true
			continue
		case "edge":
			count := db.edgeCount[b.ID] + 1
			db.edgeCount[b.ID] = count
			b.ID = strconv.Itoa(count) + "-" + b.ID
			db.Edges = append(db.Edges, b)
			continue
		}

		if b.ID == "" {
			b.ID = db.generateID()
		}
		if b.Label == "" && b.Type != "composite" {
			b.Label = b.ID
		}
		known, hasKnown := db.ByID.Get(b.ID)
		fresh := !hasKnown || db.pending[b.ID]
		delete(db.pending, b.ID)
		if !fresh {
			if b.Type != "na" {
				known.Type = b.Type
			}
			if b.Label != b.ID {
				known.Label = b.Label
			}
		} else {
			if hasKnown {
				b.Classes = known.Classes
				b.Styles = known.Styles
			}
			if b.Type == "composite" {
				b.ColorIndex = db.colors
				db.colors++
			}
			db.ByID.Set(b.ID, b)
		}

		inner := b.Children
		b.Children = nil
		if b.Type == "space" {
			width := 1
			if b.HasWidth {
				width = b.Width
			}
			if width > maxSpaces-db.spaces {
				perr.Throw(perr.Of("block", perr.New("A block diagram can hold at most "+strconv.Itoa(maxSpaces)+" space blocks.", core.ErrLimit)))
			}
			if width > 0 {
				db.spaces += width
			}
			for j := 0; j < width; j++ {
				cp := *b
				cp.ID = b.ID + "-" + strconv.Itoa(j)
				cp.Children = nil
				db.ByID.Set(cp.ID, &cp)
				f.children = append(f.children, &cp)
			}
		} else if fresh {
			f.children = append(f.children, b)
		}
		if len(inner) > 0 {
			stack = append(stack, makeFrame(inner, b))
		}
	}
	db.Blocks = db.Root.Children
}
