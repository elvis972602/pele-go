package requirement

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var keywordValues = [...]string{
	reqRequirement,
	reqFunctionalRequirement,
	reqInterfaceRequirement,
	reqPerformanceRequirement,
	reqPhysicalRequirement,
	reqDesignConstraint,
	riskLow,
	riskMed,
	riskHi,
	verifyAnalysis,
	verifyDemonstration,
	verifyInspection,
	verifyTest,
	"",
	relContains,
	relCopies,
	relDerives,
	relSatisfies,
	relVerifies,
	relRefines,
	relTraces,
}

func isStylePart(t int) bool {
	return t == tAlpha || t == tColon || t == tBrkt || t == tMinus || t == tSemicolon
}

// parseRequirement parses a requirement diagram source into db.
func parseRequirement(src string, db *Model, origin *srcpos.Origin) {
	toks := tokenize(src)
	types := toks.types
	texts := toks.texts
	starts := toks.starts
	i := 0
	var fields []int
	var values []string

	fail := func(from, to int, others ...int) {
		t := types[i]
		if t == tError {
			perr.Throw(perr.SyntaxError(origin, "requirement", src, starts[i], "", true))
		}
		all := make([]int, 0, (to-from+1)+len(others))
		for k := from; k <= to; k++ {
			all = append(all, k)
		}
		all = append(all, others...)
		parts := make([]string, len(all))
		for idx, typ := range all {
			parts[idx] = "'" + tokenNames[typ] + "'"
		}
		perr.Throw(perr.SyntaxError(origin, "requirement", src, starts[i],
			"Expecting "+strings.Join(parts, ", ")+", got '"+tokenNames[t]+"'", false))
	}

	expect := func(typ int) string {
		if types[i] != typ {
			fail(typ, typ)
		}
		s := texts[i]
		i++
		return s
	}

	keyword := func(from, to int) string {
		t := types[i]
		if t < from || t > to {
			fail(from, to)
		}
		i++
		return keywordValues[t-tRequirement]
	}

	readString := func() string {
		t := types[i]
		if t != tUnqString && t != tQString {
			fail(tQString, tUnqString)
		}
		s := texts[i]
		i++
		return s
	}

	directive := func() bool {
		switch types[i] {
		case tAccTitle:
			i++
			db.setAccTitle(jsstr.Trim(expect(tAccTitleValue)))
		case tAccDescr:
			i++
			db.setAccDescription(jsstr.Trim(expect(tAccDescrValue)))
		case tAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(texts[i]))
			i++
		default:
			return false
		}
		return true
	}

	idList := func() []string {
		var list []string
		for {
			t := types[i]
			if t != tAlpha && t != tUnqString && t != tQString {
				fail(tQString, tUnqString, tAlpha)
			}
			list = append(list, texts[i])
			i++
			if types[i] != tComma {
				return list
			}
			i++
		}
	}

	stylesOpt := func() []string {
		var styles []string
		for {
			if !isStylePart(types[i]) {
				fail(tAlpha, tSemicolon, tMinus, tBrkt)
			}
			var sb strings.Builder
			sb.WriteString(texts[i])
			i++
			for isStylePart(types[i]) {
				sb.WriteString(texts[i])
				i++
			}
			styles = append(styles, sb.String())
			if types[i] != tComma {
				return styles
			}
			i++
		}
	}

	classList := func() []string {
		var classes []string
		if types[i] == tStyleSeparator {
			i++
			classes = idList()
			expect(tStructStart)
		} else if types[i] == tStructStart {
			i++
		} else {
			fail(tStructStart, tStructStart, tStyleSeparator)
		}
		expect(tNewline)
		return classes
	}

	body := func(isReq bool) {
		fields = fields[:0]
		values = values[:0]
		for {
			t := types[i]
			if t == tStructStop {
				i++
				break
			}
			if t == tNewline {
				i++
				continue
			}
			if isReq {
				if t < tID || t > tVerifyMthd {
					fail(tID, tVerifyMthd, tNewline, tStructStop)
				}
			} else {
				if t != tType && t != tDocRef {
					fail(tType, tDocRef, tNewline, tStructStop)
				}
			}
			i++
			expect(tColonSep)
			var val string
			switch t {
			case tRisk:
				val = keyword(tLowRisk, tHighRisk)
			case tVerifyMthd:
				val = keyword(tVerifyAnalysis, tVerifyTest)
			default:
				val = readString()
			}
			values = append(values, val)
			fields = append(fields, t)
			expect(tNewline)
		}
		for k := len(fields) - 1; k >= 0; k-- {
			val := values[k]
			switch fields[k] {
			case tID:
				db.setNewReqID(val)
			case tText:
				db.setNewReqText(val)
			case tRisk:
				db.setNewReqRisk(val)
			case tVerifyMthd:
				db.setNewReqVerifyMethod(val)
			case tType:
				db.setNewElementType(val)
			default:
				db.setNewElementDocRef(val)
			}
		}
	}

	for directive() {
		if types[i] == tNewline {
			i++
		}
	}
	if types[i] != tRD {
		fail(tRD, tRD, tAccTitle, tAccDescr, tAccDescrMultilineValue)
	}
	i++
	expect(tNewline)

	for {
		t := types[i]
		if t == tEOF {
			return
		}
		switch {
		case t == tNewline:
			i++
		case directive():
		case t >= tDirectionTB && t <= tDirectionLR:
			i++
			switch t {
			case tDirectionTB:
				db.setDirection("TB")
			case tDirectionBT:
				db.setDirection("BT")
			case tDirectionRL:
				db.setDirection("RL")
			default:
				db.setDirection("LR")
			}
		case t >= tRequirement && t <= tDesignConstraint:
			typ := keyword(tRequirement, tDesignConstraint)
			name := readString()
			classes := classList()
			body(true)
			db.addRequirement(name, typ)
			if len(classes) > 0 {
				db.setClass([]string{name}, classes)
			}
		case t == tElement:
			i++
			name := readString()
			classes := classList()
			body(false)
			db.addElement(name)
			if len(classes) > 0 {
				db.setClass([]string{name}, classes)
			}
		case t == tStyle:
			i++
			ids := idList()
			db.setCSSStyle(ids, stylesOpt())
		case t == tClassDef:
			i++
			ids := idList()
			db.defineClass(ids, stylesOpt())
		case t == tClass:
			i++
			ids := idList()
			db.setClass(ids, idList())
		case t == tUnqString || t == tQString:
			id := texts[i]
			i++
			next := types[i]
			switch next {
			case tStyleSeparator:
				i++
				db.setClass([]string{id}, idList())
			case tEndArrowL, tLine:
				i++
				rel := keyword(tContains, tTraces)
				if next == tLine {
					expect(tEndArrowR)
				} else {
					expect(tLine)
				}
				other := readString()
				if next == tLine {
					db.addRelationship(rel, id, other)
				} else {
					db.addRelationship(rel, other, id)
				}
			default:
				fail(tStyleSeparator, tStyleSeparator, tEndArrowL, tLine)
			}
		default:
			fail(tNewline, tEOF,
				tAccTitle, tAccDescr, tAccDescrMultilineValue,
				tDirectionTB, tDirectionBT, tDirectionRL, tDirectionLR,
				tRequirement, tFunctionalRequirement, tInterfaceRequirement,
				tPerformanceRequirement, tPhysicalRequirement, tDesignConstraint,
				tElement, tClassDef, tClass, tStyle, tUnqString, tQString)
		}
	}
}
