package common

import (
	"regexp"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Outline token constants shared by mindmap and kanban.
const (
	OutlineEnd = iota
	OutlineError
	OutlineSpaceline
	OutlineNL
	OutlineEOF
	OutlineKeyword
	OutlineSpacelist
	OutlineIcon
	OutlineClass
	OutlineNodeDStart
	OutlineNodeID
	OutlineNodeDescr
	OutlineNodeDEnd
	OutlineShapeData
)

var outlineNames = []string{
	"1", "INVALID", "SPACELINE", "NL", "EOF", "",
	"SPACELIST", "ICON", "CLASS", "NODE_DSTART", "NODE_ID", "NODE_DESCR", "NODE_DEND", "SHAPE_DATA",
}

func outlineTokenName(typ int, kanban bool) string {
	if typ == OutlineKeyword {
		if kanban {
			return "KANBAN"
		}
		return "MINDMAP"
	}
	return outlineNames[typ]
}

// OutlineNodeType constants matching Mermaid mindmap/kanban node types.
const (
	OutlineTypeDefault     = 0
	OutlineTypeNoBorder    = 0
	OutlineTypeRoundedRect = 1
	OutlineTypeRect        = 2
	OutlineTypeCircle      = 3
	OutlineTypeCloud       = 4
	OutlineTypeBang        = 5
	OutlineTypeHexagon     = 6
)

// OutlineGetType maps opening/closing delimiters to OutlineNodeType.
func OutlineGetType(start, end string) int {
	switch start {
	case "[":
		return OutlineTypeRect
	case "(":
		if end == ")" {
			return OutlineTypeRoundedRect
		}
		return OutlineTypeCloud
	case "((":
		return OutlineTypeCircle
	case ")":
		return OutlineTypeCloud
	case "))":
		return OutlineTypeBang
	case "{{":
		return OutlineTypeHexagon
	default:
		return OutlineTypeDefault
	}
}

// OutlineDb receives parsed outline nodes and decorations.
type OutlineDb interface {
	GetType(start, end string) int
	AddNode(level int, id, descr string, typ int, shapeData string, hasShapeData bool)
	DecorateNode(icon string, hasIcon bool, class string, hasClass bool)
}

var (
	reOutlineSpace    = jsstr.Regexp(`^\s+`)
	reOutlineLine     = jsstr.Regexp(`^.+`)
	reOutlineID       = jsstr.Regexp(`^[^([\n){}]+`)
	reOutlineIDKanban = jsstr.Regexp(`^[^([\n){}@]+`)
	reOutlineDescr    = jsstr.Regexp(`^[^)\](}]+`)
	reOutlineMD       = jsstr.Regexp("^[^`\"]+")
	reOutlineData     = jsstr.Regexp(`^[^}^"]+`)
	reOutlineBR       = jsstr.Regexp(`\n\s*`)
)

func outlineLetters(src string, p int, word string) bool {
	if p+len(word) > len(src) {
		return false
	}
	for k := 0; k < len(word); k++ {
		if (src[p+k] | 32) != word[k] {
			return false
		}
	}
	return true
}

func tokenizeOutline(src string, kanban bool) ScanTokens {
	n := len(src)
	var out ScanTokens
	keyword := "mindmap"
	reID := reOutlineID
	if kanban {
		keyword = "kanban"
		reID = reOutlineIDKanban
	}
	const (
		sInitial = iota
		sClass
		sIcon
		sNode
		sNStr
		sNStr2
		sData
		sDataStr
	)
	state := sInitial
	p := 0
	nextBreak := -1

	put := func(typ int, txt string, end int) {
		out.Types = append(out.Types, typ)
		out.Texts = append(out.Texts, txt)
		out.Starts = append(out.Starts, p)
		p = end
	}
	emit := func(typ, end, next int) {
		put(typ, src[p:end], end)
		state = next
	}
	at := func(re *regexp.Regexp, from int) int {
		if from >= n {
			return -1
		}
		if loc := re.FindStringIndex(src[from:]); loc != nil && loc[0] == 0 {
			return from + loc[1]
		}
		return -1
	}
	upTo := func(ch byte) int {
		idx := strings.IndexByte(src[p:], ch)
		if idx == -1 {
			return n
		}
		return p + idx
	}

	for p < n {
		c := src[p]
		var d byte
		if p+1 < n {
			d = src[p+1]
		}
		switch state {
		case sInitial:
			w := p
			if c <= 32 || c >= 160 {
				if e := at(reOutlineSpace, p); e > w {
					w = e
				}
			}
			if kanban && c == '@' && d == '{' {
				put(OutlineShapeData, "", p+2)
				state = sData
			} else if w+1 < n && src[w] == '%' && src[w+1] == '%' {
				emit(OutlineSpaceline, at(reOutlineLine, w), sInitial)
			} else if w > p {
				if nextBreak < p {
					nextBreak = upTo('\n')
				}
				if nextBreak >= w {
					emit(OutlineSpacelist, w, sInitial)
				} else if e := strings.LastIndexByte(src[:w], '\n'); e > p {
					emit(OutlineSpaceline, e+1, sInitial)
				} else {
					emit(OutlineNL, p+1, sInitial)
				}
			} else if outlineLetters(src, p, keyword) && (p+len(keyword) >= n || !jsstr.IsWord(rune(src[p+len(keyword)]))) {
				emit(OutlineKeyword, p+len(keyword), sInitial)
			} else if c == ':' && d == ':' && p+2 < n && src[p+2] == ':' {
				p += 3
				state = sClass
			} else if c == ':' && d == ':' && outlineLetters(src, p+2, "icon") && p+6 < n && src[p+6] == '(' {
				p += 7
				state = sIcon
			} else if (c == '-' && d == ')') || (c == '(' && (d == '-' || d == '(')) || ((c == ')' || c == '{') && d == c) {
				emit(OutlineNodeDStart, p+2, sNode)
			} else if c == ')' || c == '(' || c == '[' {
				emit(OutlineNodeDStart, p+1, sNode)
			} else if e := at(reID, p); e != -1 {
				emit(OutlineNodeID, e, sInitial)
			} else {
				goto done
			}
		case sNode:
			if c == '"' {
				if d == '`' {
					state = sNStr2
					p += 2
				} else {
					state = sNStr
					p++
				}
			} else if c == ')' || c == '(' {
				if d == c || (c == '(' && d == '-') {
					emit(OutlineNodeDEnd, p+2, sInitial)
				} else {
					emit(OutlineNodeDEnd, p+1, sInitial)
				}
			} else if c == ']' {
				emit(OutlineNodeDEnd, p+1, sInitial)
			} else if (c == '}' && d == '}') || (c == '-' && d == ')') {
				emit(OutlineNodeDEnd, p+2, sInitial)
			} else {
				re := reOutlineDescr
				if c == '}' {
					re = reOutlineLine
				}
				emit(OutlineNodeDescr, at(re, p), sNode)
			}
		case sNStr:
			if c == '"' {
				p++
				state = sNode
			} else {
				emit(OutlineNodeDescr, upTo('"'), sNStr)
			}
		case sNStr2:
			if c == '`' && d == '"' {
				p += 2
				state = sNode
			} else if e := at(reOutlineMD, p); e != -1 {
				emit(OutlineNodeDescr, e, sNStr2)
			} else {
				goto done
			}
		case sClass:
			if e := at(reOutlineLine, p); e != -1 {
				emit(OutlineClass, e, sInitial)
			} else if c == '\n' {
				p++
				state = sInitial
			} else {
				goto done
			}
		case sIcon:
			if c == ')' {
				p++
				state = sInitial
			} else {
				emit(OutlineIcon, upTo(')'), sIcon)
			}
		case sData:
			if c == '"' {
				emit(OutlineShapeData, p+1, sDataStr)
			} else if c == '}' {
				p++
				state = sInitial
			} else if e := at(reOutlineData, p); e != -1 {
				emit(OutlineShapeData, e, sData)
			} else {
				goto done
			}
		case sDataStr:
			if c == '"' {
				emit(OutlineShapeData, p+1, sData)
			} else {
				e := upTo('"')
				put(OutlineShapeData, reOutlineBR.ReplaceAllString(src[p:e], "<br/>"), e)
			}
		}
	}
done:
	if p < n {
		put(OutlineError, "", p)
	} else {
		if state == sInitial {
			put(OutlineEOF, "", n)
		}
		put(OutlineEnd, "", n)
	}
	return out
}

func isOutlineStop(typ int) bool {
	return typ == OutlineSpaceline || typ == OutlineNL || typ == OutlineEOF
}

// ParseOutline parses a mindmap or kanban outline into db.
func ParseOutline(src string, db OutlineDb, kanban bool, origin *srcpos.Origin) error {
	diagram := core.TypeMindmap
	if kanban {
		diagram = core.TypeKanban
	}
	toks := tokenizeOutline(src, kanban)
	const stopStr = "'SPACELINE', 'NL', 'EOF'"
	dataStr := ""
	if kanban {
		dataStr = ", 'SHAPE_DATA'"
	}
	i := 0
	fail := func(expected string) error {
		t := toks.Types[i]
		if t == OutlineError {
			return perr.SyntaxError(origin, diagram, src, toks.Starts[i], "", true)
		}
		return perr.SyntaxError(origin, diagram, src, toks.Starts[i], "Expecting "+expected+", got '"+outlineTokenName(t, kanban)+"'", false)
	}
	kw := "'" + outlineTokenName(OutlineKeyword, kanban) + "'"
	if toks.Types[i] == OutlineSpaceline {
		i++
		for toks.Types[i] == OutlineSpaceline || toks.Types[i] == OutlineNL {
			i++
		}
		if toks.Types[i] != OutlineKeyword {
			return fail("'SPACELINE', 'NL', " + kw)
		}
	} else if toks.Types[i] != OutlineKeyword {
		return fail("'SPACELINE', " + kw)
	}
	i++
	first := "'SPACELINE', 'NL', 'SPACELIST', 'ICON', 'CLASS', 'NODE_DSTART', 'NODE_ID'"
	if toks.Types[i] == OutlineNL {
		i++
		first = "'SPACELINE', 'SPACELIST', 'ICON', 'CLASS', 'NODE_DSTART', 'NODE_ID'"
	}
	for {
		t := toks.Types[i]
		level := 0
		indented := t == OutlineSpacelist
		if indented {
			level = jsstr.UTF16Len(toks.Texts[i])
			i++
			t = toks.Types[i]
		}
		if t == OutlineNodeID || t == OutlineNodeDStart {
			id := ""
			hasID := false
			var descr string
			nodeType := 0
			if t == OutlineNodeID {
				id = toks.Texts[i]
				hasID = true
				i++
			}
			if toks.Types[i] == OutlineNodeDStart {
				start := toks.Texts[i]
				i++
				if toks.Types[i] != OutlineNodeDescr {
					return fail("'NODE_DESCR'")
				}
				descr = toks.Texts[i]
				i++
				if toks.Types[i] != OutlineNodeDEnd {
					return fail("'NODE_DEND'")
				}
				end := toks.Texts[i]
				i++
				if !isOutlineStop(toks.Types[i]) && toks.Types[i] != OutlineShapeData {
					return fail(stopStr + dataStr)
				}
				nodeType = db.GetType(start, end)
			} else {
				if !isOutlineStop(toks.Types[i]) && toks.Types[i] != OutlineShapeData {
					return fail(stopStr + ", 'NODE_DSTART'" + dataStr)
				}
				descr = id
			}
			nodeID := descr
			if hasID {
				nodeID = id
			}
			if toks.Types[i] == OutlineShapeData {
				var sb strings.Builder
				for toks.Types[i] == OutlineShapeData {
					sb.WriteString(toks.Texts[i])
					i++
				}
				if !isOutlineStop(toks.Types[i]) {
					return fail(stopStr + dataStr)
				}
				db.AddNode(level, nodeID, descr, nodeType, sb.String(), true)
			} else {
				db.AddNode(level, nodeID, descr, nodeType, "", false)
			}
		} else if t == OutlineIcon || t == OutlineClass {
			txt := toks.Texts[i]
			i++
			if !isOutlineStop(toks.Types[i]) {
				return fail(stopStr)
			}
			if t == OutlineIcon {
				db.DecorateNode(txt, true, "", false)
			} else {
				db.DecorateNode("", false, txt, true)
			}
		} else if indented {
			if !isOutlineStop(t) {
				return fail(stopStr + ", 'ICON', 'CLASS', 'NODE_DSTART', 'NODE_ID'")
			}
		} else if t == OutlineSpaceline {
			i++
			if !isOutlineStop(toks.Types[i]) {
				return fail(stopStr)
			}
		} else {
			return fail(first)
		}

		i++
		for toks.Types[i] == OutlineNL || toks.Types[i] == OutlineEOF {
			i++
		}
		if toks.Types[i] == OutlineEnd {
			return nil
		}
		nt := toks.Types[i]
		if nt != OutlineSpaceline && nt != OutlineSpacelist && nt != OutlineIcon && nt != OutlineClass && nt != OutlineNodeDStart && nt != OutlineNodeID {
			return fail(stopStr + ", 'SPACELIST', 'ICON', 'CLASS', 'NODE_DSTART', 'NODE_ID'")
		}
	}
}
