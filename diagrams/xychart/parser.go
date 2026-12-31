package xychart

import (
	"strconv"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

func flags(tokens ...int) []bool {
	out := make([]bool, tEOF+1)
	for _, t := range tokens {
		out[t] = true
	}
	return out
}

var (
	wordFlags = flags(tAMP, tNUM, tALPHA, tPLUS, tEQUALS, tMULT, tDOT, tBRKT, tMINUS, tUNDERSCORE)
	eolFlags  = flags(tNEWLINE, tSEMI, tEOF)
)

func parseXyChart(src string, db *Model, origin *srcpos.Origin) error {
	toks := tokenize(src)
	i := 0

	fail := func(expected string) {
		t := toks.Types[i]
		if t == tERROR {
			perr.Throw(perr.SyntaxError(origin, "xychart", src, toks.Starts[i], "", true))
		}
		perr.Throw(perr.SyntaxError(origin, "xychart", src, toks.Starts[i], "Expecting "+expected+", got '"+tokenNames[t]+"'", false))
	}

	expect := func(typ int) string {
		if toks.Types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		s := toks.Texts[i]
		i++
		return s
	}

	isText := func(t int) bool {
		return t == tSTR || (t < len(wordFlags) && wordFlags[t])
	}

	readText := func() xyText {
		if !isText(toks.Types[i]) {
			fail("'STR', 'ALPHA', 'NUM'")
		}
		prev := toks.Types[i]
		s := toks.Texts[i]
		i++
		if prev != tSTR {
			for toks.Types[i] < len(wordFlags) && wordFlags[toks.Types[i]] {
				s += toks.Texts[i]
				i++
			}
		}
		return xyText{text: s, typ: "text"}
	}

	readRange := func() (float64, float64) {
		minVal, _ := strconv.ParseFloat(expect(tNumberWithDecimal), 64)
		expect(tArrowDelimiter)
		maxVal, _ := strconv.ParseFloat(expect(tNumberWithDecimal), 64)
		return minVal, maxVal
	}

	readPoints := func() []dataPoint {
		var out []dataPoint
		expect(tSquareBracesStart)
		for {
			val, _ := strconv.ParseFloat(expect(tNumberWithDecimal), 64)
			lbl := ""
			if toks.Types[i] == tSTR {
				lbl = toks.Texts[i]
				i++
			}
			out = append(out, dataPoint{value: val, label: lbl})
			if toks.Types[i] != tCOMMA {
				break
			}
			i++
		}
		expect(tSquareBracesEnd)
		return out
	}

	for {
		if toks.Types[i] < len(eolFlags) && eolFlags[toks.Types[i]] {
			i++
		} else if toks.Types[i] != tXYCHART {
			break
		} else {
			i++
			if toks.Types[i] == tChartOrientation {
				db.setOrientation(toks.Texts[i])
				i++
			}
		}
	}

	for toks.Types[i] != tEND {
		t := toks.Types[i]
		i++
		switch t {
		case tTitle:
			db.setDiagramTitle(jsstr.Trim(readText().text))
		case tXAxis, tYAxis:
			var ttl xyText
			hasTitle := false
			if isText(toks.Types[i]) {
				ttl = readText()
				hasTitle = true
			}
			if t == tXAxis && toks.Types[i] == tSquareBracesStart {
				var cats []xyText
				for {
					i++
					cats = append(cats, readText())
					if toks.Types[i] != tCOMMA {
						break
					}
				}
				expect(tSquareBracesEnd)
				db.setXAxisBand(cats)
			} else if toks.Types[i] == tNumberWithDecimal || !hasTitle {
				lo, hi := readRange()
				if t == tXAxis {
					db.setXAxisRangeData(lo, hi)
				} else {
					db.setYAxisRangeData(lo, hi)
				}
			}
			if t == tXAxis {
				db.setXAxisTitle(ttl)
			} else {
				db.setYAxisTitle(ttl)
			}
		case tLINE, tBAR:
			var ttl xyText
			if toks.Types[i] == tSquareBracesStart {
				ttl = xyText{typ: "text"}
			} else {
				ttl = readText()
			}
			data := readPoints()
			if t == tLINE {
				db.addPlot("line", ttl, data)
			} else {
				db.addPlot("bar", ttl, data)
			}
		case tAccTitle:
			db.setAccTitle(jsstr.Trim(expect(tAccTitleValue)))
		case tAccDescr:
			db.setAccDescription(jsstr.Trim(expect(tAccDescrValue)))
		case tAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(toks.Texts[i-1]))
		default:
			i--
			fail("'title', 'X_AXIS', 'Y_AXIS', 'LINE', 'BAR', 'acc_title', 'acc_descr', 'acc_descr_multiline_value'")
		}
		for toks.Types[i] < len(eolFlags) && eolFlags[toks.Types[i]] {
			i++
		}
	}
	return nil
}
