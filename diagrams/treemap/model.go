package treemap

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

// Node represents a section or leaf in a treemap hierarchy.
type Node struct {
	Name              string
	IsLeaf            bool
	Children          []*Node
	Value             float64
	HasValue          bool
	ClassSelector     string
	CSSCompiledStyles []string
}

// Model is a parsed treemap.
//
// It corresponds to TreemapModel in upstream Pele.
type Model struct {
	Title    string
	AccTitle string
	AccDescr string
	Roots    []*Node
	Classes  map[string][]string
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

type stackEntry struct {
	node  *Node
	level int
}

func buildHierarchy(rows []astRow, classes map[string][]string) []*Node {
	var roots []*Node
	var stack []stackEntry
	for _, row := range rows {
		if row.kind != rowTreemap {
			continue
		}
		var styles []string
		if row.classSelector != "" {
			if s := classes[row.classSelector]; len(s) > 0 {
				styles = s
			}
		}
		node := &Node{
			Name:              row.name,
			IsLeaf:            row.isLeaf,
			Value:             row.value,
			HasValue:          row.isLeaf,
			ClassSelector:     row.classSelector,
			CSSCompiledStyles: styles,
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= row.indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			parent := stack[len(stack)-1].node
			parent.Children = append(parent.Children, node)
		}
		if !row.isLeaf {
			stack = append(stack, stackEntry{node: node, level: row.indent})
		}
	}
	return roots
}

func buildTreemap(ast treemapAst, title string) *Model {
	classes := make(map[string][]string)
	for _, row := range ast.rows {
		if row.kind != rowClassDef {
			continue
		}
		styles := classes[row.className]
		txt := strings.ReplaceAll(row.styleText, `\,`, "§§§")
		txt = strings.ReplaceAll(txt, ",", ";")
		txt = strings.ReplaceAll(txt, "§§§", ",")
		for _, part := range strings.Split(txt, ";") {
			styles = append(styles, part)
		}
		classes[row.className] = styles
	}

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
		Roots:    buildHierarchy(ast.rows, classes),
		Classes:  classes,
	}
}
