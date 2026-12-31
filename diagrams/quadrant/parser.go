package quadrant

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

func tokenFlags(list ...int) [tEOF + 1]bool {
	var out [tEOF + 1]bool
	for _, t := range list {
		out[t] = true
	}
	return out
}

var (
	wordFlags  = tokenFlags(tPUNCTUATION, tAMP, tNUM, tALPHA, tCOMMA, tPLUS, tEQUALS, tMULT, tDOT, tBRKT, tUNDERSCORE, tUnicodeText)
	idFlags    = tokenFlags(tALPHA, tNUM, tMINUS, tCOMMA, tCOLON, tAMP, tBRKT, tMULT, tUnicodeText)
	styleFlags = tokenFlags(tALPHA, tNUM, tCOLON, tSPACE, tBRKT, tMINUS)
	eolFlags   = tokenFlags(tNEWLINE, tSEMI, tEOF)
)

const textTokensDesc = "'STR', 'MD_STR', 'ALPHA', 'NUM', 'UNICODE_TEXT', 'PUNCTUATION'"

func parseQuadrant(src string, db *Model, origin *srcpos.Origin) error {
	tok := tokenize(src)
	types := tok.types
	texts := tok.texts
	starts := tok.starts
	i := 0

	fail := func(expected string) *core.Error {
		t := types[i]
		if t == tERROR {
			return perr.SyntaxError(origin, "quadrantChart", src, starts[i], "", true)
		}
		return perr.SyntaxError(origin, "quadrantChart", src, starts[i], "Expecting "+expected+", got '"+tokenNames[t]+"'", false)
	}

	expect := func(typ int) (string, error) {
		if types[i] != typ {
			return "", fail("'" + tokenNames[typ] + "'")
		}
		s := texts[i]
		i++
		return s, nil
	}

	isText := func(t int) bool { return t == tSTR || t == tMdStr || wordFlags[t] }

	readText := func() (QuadrantText, error) {
		first := types[i]
		if !isText(first) {
			return QuadrantText{}, fail(textTokensDesc)
		}
		s := texts[i]
		i++
		for wordFlags[types[i]] || types[i] == tSPACE || types[i] == tMINUS {
			s += texts[i]
			i++
		}
		typ := "text"
		if first == tMdStr {
			typ = "markdown"
		}
		return QuadrantText{Text: s, Type: typ}, nil
	}

	readStyles := func() ([]string, error) {
		var out []string
		for {
			if !styleFlags[types[i]] {
				return nil, fail("'ALPHA', 'NUM', 'COLON', 'SPACE', 'BRKT', 'MINUS'")
			}
			s := texts[i]
			i++
			for styleFlags[types[i]] {
				s += texts[i]
				i++
			}
			out = append(out, jsstr.Trim(s))
			if types[i] != tCOMMA {
				return out, nil
			}
			i++
		}
	}

	for eolFlags[types[i]] || types[i] == tSPACE {
		i++
	}
	if _, err := expect(tQUADRANT); err != nil {
		return err
	}

	for types[i] != tEND {
		for types[i] == tSPACE {
			i++
		}
		t := types[i]
		switch t {
		case tCLASSDEF:
			i++
			if _, err := expect(tSPACE); err != nil {
				return err
			}
			if !idFlags[types[i]] {
				return fail("'ALPHA', 'NUM', 'UNICODE_TEXT'")
			}
			id := texts[i]
			i++
			for idFlags[types[i]] {
				id += texts[i]
				i++
			}
			if _, err := expect(tSPACE); err != nil {
				return err
			}
			st, err := readStyles()
			if err != nil {
				return err
			}
			if err := db.addClass(id, st); err != nil {
				return err
			}
		case tXAxis, tYAxis:
			i++
			from, err := readText()
			if err != nil {
				return err
			}
			var to *QuadrantText
			if types[i] == tDELIMITER {
				i++
				if isText(types[i]) {
					v, err := readText()
					if err != nil {
						return err
					}
					to = &v
				} else {
					from.Text += " \u27f6 "
				}
			}
			if t == tXAxis {
				db.setXAxisLeftText(from)
				if to != nil {
					db.setXAxisRightText(*to)
				}
			} else {
				db.setYAxisBottomText(from)
				if to != nil {
					db.setYAxisTopText(*to)
				}
			}
		case tQuadrant1, tQuadrant2, tQuadrant3, tQuadrant4:
			i++
			lbl, err := readText()
			if err != nil {
				return err
			}
			db.setQuadrantText(t-tQuadrant1, lbl)
		case tTitle:
			i++
			v, err := expect(tTitleValue)
			if err != nil {
				return err
			}
			db.setDiagramTitle(jsstr.Trim(v))
		case tAccTitle:
			i++
			v, err := expect(tAccTitleValue)
			if err != nil {
				return err
			}
			db.setAccTitle(jsstr.Trim(v))
		case tAccDescr:
			i++
			v, err := expect(tAccDescrValue)
			if err != nil {
				return err
			}
			db.setAccDescription(jsstr.Trim(v))
		case tAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(texts[i]))
			i++
		default:
			if isText(t) {
				lbl, err := readText()
				if err != nil {
					return err
				}
				className := ""
				if types[i] == tClassName {
					className = texts[i]
					i++
				}
				if _, err := expect(tPointStart); err != nil {
					return err
				}
				x, err := expect(tPointX)
				if err != nil {
					return err
				}
				y, err := expect(tPointY)
				if err != nil {
					return err
				}
				var st []string
				if styleFlags[types[i]] {
					st, err = readStyles()
					if err != nil {
						return err
					}
				}
				if err := db.addPoint(lbl, className, x, y, st); err != nil {
					return err
				}
			}
		}
		if !eolFlags[types[i]] {
			return fail("'NEWLINE', 'SEMI', 'EOF'")
		}
		i++
	}
	return nil
}
