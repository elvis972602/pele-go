package block

import (
	"strconv"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

type nodeInfo struct {
	id         string
	label      string
	typeStr    string
	directions []string
}

type parseFrame struct {
	list      []*Block
	header    *Block
	hasHeader bool
}

const statementStart = "'NODE_ID', 'COLUMNS', 'SPACE_BLOCK', 'BLOCK_DIAGRAM_KEY', 'id-block', 'classDef', 'class', 'style'"

// parseBlock parses a block diagram source string into db.
func parseBlock(src string, db *Model, origin *srcpos.Origin) {
	toks := tokenize(src)
	i := 0

	fail := func(expected string) {
		t := toks.types[i]
		if t == tokERROR {
			perr.Throw(perr.SyntaxError(origin, "block", src, toks.starts[i], "", true))
		}
		perr.Throw(perr.SyntaxError(origin, "block", src, toks.starts[i], "Expecting "+expected+", got '"+tokenNames[t]+"'", false))
	}

	expect := func(typ int) string {
		if toks.types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		s := toks.texts[i]
		i++
		return s
	}

	node := func() nodeInfo {
		id := expect(tokNodeID)
		if toks.types[i] == tokNodeDStart {
			open := toks.texts[i]
			i++
			label := expect(tokSTR)
			return nodeInfo{id: id, label: label, typeStr: open + expect(tokNodeDEnd)}
		}
		if toks.types[i] == tokBlockArrowStart {
			open := toks.texts[i]
			i++
			label := expect(tokSTR)
			dirs := []string{expect(tokDIR)}
			for toks.types[i] == tokDIR {
				dirs = append(dirs, toks.texts[i])
				i++
			}
			return nodeInfo{id: id, label: label, typeStr: open + expect(tokBlockArrowEnd), directions: dirs}
		}
		return nodeInfo{id: id}
	}

	nodeStatement := func() []*Block {
		first := node()
		size := 1
		if toks.types[i] == tokSIZE {
			v, _ := strconv.Atoi(toks.texts[i])
			size = v
			i++
		}
		from := &Block{
			ID:             first.id,
			Label:          first.label,
			Type:           typeStr2Type(first.typeStr),
			Directions:     first.directions,
			WidthInColumns: size,
			HasWidthInCols: true,
		}
		var chain []*Block
		for toks.types[i] == tokLINK || toks.types[i] == tokStartLink {
			label := ""
			typ := toks.types[i]
			i++
			if typ == tokStartLink {
				expect(tokLinkLabel)
				label = expect(tokSTR)
				expect(tokLINK)
			}
			link := toks.texts[i-1]
			to := node()
			arrowTypeEnd := edgeStrToEdgeData(link)
			arrowTypeStart := edgeStrToEdgeStartData(link)
			thickness := edgeStrToThickness(link)
			pattern := edgeStrToPattern(link)
			if chain == nil {
				chain = []*Block{{
					ID:         from.ID,
					Label:      from.Label,
					Type:       from.Type,
					Directions: from.Directions,
				}}
			}
			from = &Block{
				ID:         to.id,
				Label:      to.label,
				Type:       typeStr2Type(to.typeStr),
				Directions: to.directions,
			}
			prevID := chain[len(chain)-1].ID
			chain = append(chain,
				&Block{
					ID:             prevID + "-" + to.id,
					Start:          prevID,
					End:            to.id,
					Label:          label,
					Type:           "edge",
					Thickness:      thickness,
					Pattern:        pattern,
					Directions:     to.directions,
					ArrowTypeEnd:   arrowTypeEnd,
					ArrowTypeStart: arrowTypeStart,
				},
				from,
			)
		}
		if chain != nil {
			return chain
		}
		return []*Block{from}
	}

	expect(tokKEY)
	var open []parseFrame
	var list []*Block
	for {
		switch toks.types[i] {
		case tokNodeID:
			list = append(list, nodeStatement()...)
		case tokCOLUMNS:
			v, _ := strconv.Atoi(toks.texts[i])
			i++
			list = append(list, &Block{Type: "column-setting", Columns: v, HasColumns: true})
		case tokSpaceBlock:
			w, _ := strconv.Atoi(toks.texts[i])
			i++
			list = append(list, &Block{ID: db.generateID(), Type: "space", Width: w, HasWidth: true})
		case tokKEY:
			i++
			open = append(open, parseFrame{list: list})
			list = nil
		case tokIDBlock:
			i++
			if toks.types[i] != tokNodeID {
				fail("'NODE_ID'")
			}
			hdr := nodeStatement()
			header := hdr[0]
			if len(hdr) > 1 {
				// The header is a chain of links, which names no block.
				header = &Block{}
			}
			open = append(open, parseFrame{list: list, header: header, hasHeader: true})
			list = nil
		case tokEnd:
			if len(open) == 0 || len(list) == 0 {
				fail(statementStart)
			}
			frame := open[len(open)-1]
			open = open[:len(open)-1]
			i++
			children := list
			list = frame.list
			id := db.generateID()
			if !frame.hasHeader {
				list = append(list, &Block{ID: id, Type: "composite", Children: children})
			} else {
				cp := *frame.header
				cp.Type = "composite"
				cp.Children = children
				list = append(list, &cp)
			}
		case tokCLASSDEF:
			i++
			id := jsstr.Trim(expect(tokClassdefID))
			css := jsstr.Trim(expect(tokClassdefStyleopts))
			list = append(list, &Block{Type: "classDef", ID: id, CSS: css})
		case tokCLASS:
			i++
			id := jsstr.Trim(expect(tokClassentityIDs))
			cls := jsstr.Trim(expect(tokSTYLECLASS))
			list = append(list, &Block{Type: "applyClass", ID: id, StyleClass: cls})
		case tokSTYLE:
			i++
			id := jsstr.Trim(expect(tokStyleEntityIDs))
			st := jsstr.Trim(expect(tokStyleDefinitionData))
			list = append(list, &Block{Type: "applyStyles", ID: id, StylesStr: st})
		case tokEOF:
			if len(open) > 0 {
				fail(statementStart + ", 'end'")
			}
			if len(list) == 0 {
				fail(statementStart)
			}
			db.setHierarchy(list)
			return
		default:
			if len(list) == 0 {
				fail(statementStart)
			} else if len(open) > 0 {
				fail(statementStart + ", 'end'")
			} else {
				fail(statementStart + ", 'EOF'")
			}
		}
	}
}
