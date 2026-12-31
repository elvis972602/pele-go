package agentflow

import (
	"github.com/elvis972602/pele-go/internal/diagrams/common"
)

const defaultShape = "roundedRect"

var shapeAliases = map[string]string{
	"task":     "roundedRect",
	"tool":     "subroutine",
	"input":    "lean-right",
	"decision": "diamond",
	"refdoc":   "lin-doc",
	"action":   "hexagon",
	"round":    "rect",
}

var removedShapes = map[string]bool{
	"doc":                    true,
	"stadium":                true,
	"terminal":               true,
	"circle":                 true,
	"trapezoid":              true,
	"inv_trapezoid":          true,
	"inv-trapezoid":          true,
	"doublecircle":           true,
	"double-circle":          true,
	"typeDeclaration":        true,
	"procs":                  true,
	"lean_left":              true,
	"lean-left":              true,
	"in-out":                 true,
	"cylinder":               true,
	"ellipse":                true,
	"odd":                    true,
	"tag-rect":               true,
	"tagged-rectangle":       true,
	"delay":                  true,
	"half-rounded-rectangle": true,
	"lin-rect":               true,
	"lined-rectangle":        true,
	"win-pane":               true,
	"window-pane":            true,
	"curv-trap":              true,
	"curved-trapezoid":       true,
}

var allowedShapes = map[string]bool{
	"roundedRect":      true,
	"subroutine":       true,
	"subprocess":       true,
	"subproc":          true,
	"framed-rectangle": true,
	"lean-right":       true,
	"diamond":          true,
	"lin-doc":          true,
	"lined-document":   true,
	"hexagon":          true,
	"hex":              true,
	"connector":        true,
	"collapsedGroup":   true,
}

func resolveShapeAlias(shape string) string {
	if mapped, ok := shapeAliases[shape]; ok {
		return mapped
	}
	return shape
}

func isValidShape(name string) bool {
	return common.IsValidShape(name) || name == "constructor"
}

func normaliseNodeShapes(nodes []*graphNode, db *Model) {
	for _, node := range nodes {
		if node.IsGroup {
			continue
		}
		if node.Shape == "" || node.Shape == "squareRect" || node.Shape == "rect" {
			node.Shape = defaultShape
		}
		if removedShapes[node.Shape] {
			db.emitError(DiagShapeRemoved, `shape "`+node.Shape+`" was removed in v0.8.1, using "`+defaultShape+`"`, node.ID, "")
			node.Shape = defaultShape
		} else if !allowedShapes[node.Shape] {
			db.emitWarning(DiagShapeUnsupported, `shape "`+node.Shape+`" is not supported, using "`+defaultShape+`"`, node.ID, "")
			node.Shape = defaultShape
		}
	}
}
