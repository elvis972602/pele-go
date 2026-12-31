package treeview

import (
	"errors"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// TreeNode represents a file or directory entry in a treeView diagram.
type TreeNode struct {
	ID          int
	Level       int
	Name        string
	NodeType    string // "file" or "directory"
	Icon        string
	CSSClass    string
	Description string
	Children    []*TreeNode
}

// Model is a parsed tree view.
//
// It corresponds to TreeViewModel in upstream Pele.
type Model struct {
	Title    string
	AccTitle string
	AccDescr string
	Root     *TreeNode
	Count    int
}

type treeViewDb struct {
	count int
	root  *TreeNode
	stack []*TreeNode
}

func newTreeViewDb() *treeViewDb {
	root := &TreeNode{ID: 0, Level: -1, Name: "/", NodeType: "directory"}
	return &treeViewDb{
		count: 1,
		root:  root,
		stack: []*TreeNode{root},
	}
}

func (db *treeViewDb) addNode(level int, name, nodeType, cssClass, icon, description string) {
	for level <= db.stack[len(db.stack)-1].Level {
		db.stack = db.stack[:len(db.stack)-1]
	}
	node := &TreeNode{
		ID:          db.count,
		Level:       level,
		Name:        name,
		NodeType:    nodeType,
		Icon:        icon,
		CSSClass:    cssClass,
		Description: description,
	}
	db.count++
	parent := db.stack[len(db.stack)-1]
	parent.Children = append(parent.Children, node)
	db.stack = append(db.stack, node)
}

func populateTreeView(ast treeViewAst, db *treeViewDb) {
	for _, node := range ast.nodes {
		level := 0
		if node.hasIndent {
			level = node.indent
		}
		name := node.name
		isDir := strings.HasSuffix(name, "/")
		if isDir {
			name = name[:len(name)-1]
		}
		nodeType := "file"
		if isDir {
			nodeType = "directory"
		}
		icon := ""
		if node.hasIcon {
			if node.iconAnnotation != "" {
				icon = node.iconAnnotation
			} else {
				icon = "none"
			}
		}
		db.addNode(level, name, nodeType, node.classAnnotation, icon, node.descAnnotation)
	}
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func readTreeView(source string, origin *srcpos.Origin) (treeViewAst, error) {
	prep := preprocessBoxDrawing(source, origin)
	var ast treeViewAst
	var err error
	err = perr.Recover(func() error {
		var e error
		ast, e = parseTreeView(prep.text, origin)
		return e
	})
	if err == nil {
		return ast, nil
	}
	var pe *core.Error
	if !errors.As(err, &pe) || prep.text == source {
		return treeViewAst{}, err
	}
	origLine, ok := prep.lineMap[pe.Line]
	if !ok {
		return treeViewAst{}, err
	}
	at := 0
	if pe.Column > 0 {
		if fn, ok := prep.columns[pe.Line]; ok {
			at = fn(pe.Column - 1)
		} else {
			at = pe.Column - 1
		}
	}
	written := srcpos.Locate(origin, source, lineStart(source, origLine)+at)
	head := strings.IndexByte(pe.Message, '\n')
	if head == -1 {
		head = len(pe.Message)
	}
	rest := pe.Message[head:]
	if pe.Snippet != "" {
		rest = strings.Replace(rest, pe.Snippet, written.Snippet, 1)
	}
	msg := remapErrorLines(pe.Message[:head], map[int]int{pe.Line: written.Line}) + rest
	outErr := perr.Of(pe.Type, perr.New(msg, pe.Code))
	outErr.Line = written.Line
	if pe.Column > 0 {
		outErr.Column = written.Column
	}
	if pe.Snippet != "" {
		outErr.Snippet = written.Snippet
	}
	return treeViewAst{}, outErr
}

func buildTreeView(ast treeViewAst, title string) *Model {
	db := newTreeViewDb()
	populateTreeView(ast, db)
	t := ast.title
	if t == "" {
		t = title
	}
	accT := ""
	if ast.accTitle != "" {
		accT = reLeadWS.ReplaceAllString(ast.accTitle, "")
	}
	accD := ""
	if ast.accDescr != "" {
		accD = reLineLead.ReplaceAllString(ast.accDescr, "\n")
	}
	return &Model{
		Title:    t,
		AccTitle: accT,
		AccDescr: accD,
		Root:     db.root,
		Count:    db.count,
	}
}
