package flowchart

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/util"
)

type lexTokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	sInitial = iota
	sString
	sMdString
	sAccTitle
	sAccDescr
	sAccDescrMultiline
	sDir
	sText
	sEllipseText
	sTrapText
	sEdgeText
	sThickEdgeText
	sDottedEdgeText
	sClick
	sCallbackName
	sCallbackArgs
	sShapeData
	sShapeDataStr
)

var nodeCharTable = func() [128]uint8 {
	var t [128]uint8
	for _, ch := range "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!\"#$%&'*+.`?\\_/" {
		t[ch] = 1
	}
	return t
}()

var (
	reAccTitle   = jsstr.Regexp(`^accTitle\s*:\s*`)
	reAccDescr   = jsstr.Regexp(`^accDescr\s*:\s*`)
	reAccDescrML = jsstr.Regexp(`^accDescr\s*\{\s*`)
	reCall       = jsstr.Regexp(`^call\s+`)
	reClick      = jsstr.Regexp(`^click\s+`)
	reNoDir      = jsstr.Regexp(`^(?:\r?\n)*\s*\n`)
	reDir        = jsstr.Regexp(`^\s*(?:LR|RL|TB|BT|TD|BR)\b`)
	reDirSym     = jsstr.Regexp(`^\s*[<>^]`)
	reDirV       = jsstr.Regexp(`^\s*v\b`)
	reDirections = [5]*regexp.Regexp{
		jsstr.Regexp(`^.*direction\s+TB[^\n]*`),
		jsstr.Regexp(`^.*direction\s+BT[^\n]*`),
		jsstr.Regexp(`^.*direction\s+RL[^\n]*`),
		jsstr.Regexp(`^.*direction\s+LR[^\n]*`),
		jsstr.Regexp(`^.*direction\s+TD[^\n]*`),
	}
	reLink        = jsstr.Regexp(`^\s*[xo<]?--+[-xo>]\s*`)
	reStartLink   = jsstr.Regexp(`^\s*[xo<]?--\s*`)
	reThickLink   = jsstr.Regexp(`^\s*[xo<]?==+[=xo>]\s*`)
	reThickStart  = jsstr.Regexp(`^\s*[xo<]?==\s*`)
	reDottedLink  = jsstr.Regexp(`^\s*[xo<]?-?\.+-[xo>]?\s*`)
	reDottedStart = jsstr.Regexp(`^\s*[xo<]?-\.\s*`)
	reInvisLink   = jsstr.Regexp(`^\s*~~~+\s*`)
	reNewline     = jsstr.Regexp(`^(?:\r?\n)+`)
	reSpace       = jsstr.Regexp(`^[^\S\n\r]+`)
	reEmptyCall   = jsstr.Regexp(`^\(\s*\)`)
	reShapeBR     = jsstr.Regexp(`\n\s*`)
)

func runeAt(src string, p int) (rune, int) {
	if p >= len(src) {
		return -1, 0
	}
	if src[p] < utf8.RuneSelf {
		return rune(src[p]), 1
	}
	return utf8.DecodeRuneInString(src[p:])
}

func tokenize(src string) lexTokens {
	n := len(src)
	// Most edge statements emit about a dozen tokens. Bound the hint for
	// long labels and comments that produce very few tokens.
	hint := min(n/2+4, 12*(strings.Count(src, "\n")+1), 16384)
	out := lexTokens{types: make([]int, 0, hint), texts: make([]string, 0, hint), starts: make([]int, 0, hint)}
	var stack []int
	state := sInitial
	p := 0
	firstGraph := true
	dirNext := strings.Index(src, "direction")
	atNext := strings.IndexByte(src, '@')
	lineEnd := -1
	dirFailed := 0
	runEnd := 0
	runAt := -1
	wsFrom := -1
	wsTo := -1

	emit := func(typ, s, e int) {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, src[s:e])
		out.starts = append(out.starts, s)
		p = e
	}
	push := func(s int) {
		stack = append(stack, state)
		state = s
	}
	pop := func() {
		if len(stack) > 0 {
			state = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		}
	}
	at := func(re *regexp.Regexp, q int) int {
		if q >= n {
			return -1
		}
		if loc := re.FindStringIndex(src[q:]); loc != nil && loc[0] == 0 {
			return q + loc[1]
		}
		return -1
	}
	kw := func(word string) bool {
		if !strings.HasPrefix(src[p:], word) {
			return false
		}
		r, _ := runeAt(src, p+len(word))
		return r < 0 || !jsstr.IsWord(r)
	}
	skipWS := func(q int) int {
		if q >= wsFrom && q <= wsTo {
			return wsTo
		}
		r, sz := runeAt(src, q)
		if r >= 0 && jsstr.IsSpace(r) {
			j := q + sz
			for j < n {
				r2, sz2 := runeAt(src, j)
				if !jsstr.IsSpace(r2) {
					break
				}
				j += sz2
			}
			wsFrom = q
			wsTo = j
			return j
		}
		return q
	}
	linkChar := func(q int) byte {
		j := skipWS(q)
		if j >= n {
			return 0
		}
		d := src[j]
		if d == 'x' || d == 'o' || d == '<' {
			if j+1 < n {
				return src[j+1]
			}
			return 0
		}
		return d
	}
	invisAhead := func(q int) bool {
		j := skipWS(q)
		return j < n && src[j] == '~'
	}
	quote := func() {
		if p+1 < n && src[p+1] == '`' {
			push(sMdString)
			p += 2
		} else {
			push(sString)
			p++
		}
	}
	invisLink := func() bool {
		if !invisAhead(p) {
			return false
		}
		e := at(reInvisLink, p)
		if e < 0 {
			return false
		}
		emit(tLink, p, e)
		return true
	}
	opener := func(c byte) bool {
		var d byte
		if p+1 < n {
			d = src[p+1]
		}
		if c == '(' {
			if d == '-' {
				push(sEllipseText)
				emit(tEllipseStart, p, p+2)
			} else if d == '[' {
				push(sText)
				emit(tStadiumStart, p, p+2)
			} else if d == '(' && p+2 < n && src[p+2] == '(' {
				push(sText)
				emit(tDoubleCircleStart, p, p+3)
			} else {
				push(sText)
				emit(tPS, p, p+1)
			}
			return true
		}
		if c == '[' {
			if d == '[' {
				push(sText)
				emit(tSubroutineStart, p, p+2)
			} else if d == '(' {
				push(sText)
				emit(tCylinderStart, p, p+2)
			} else if d == '/' {
				push(sTrapText)
				emit(tTrapStart, p, p+2)
			} else if d == '\\' {
				push(sTrapText)
				emit(tInvTrapStart, p, p+2)
			} else {
				push(sText)
				emit(tSQS, p, p+1)
			}
			return true
		}
		if c == '|' {
			push(sText)
			emit(tPipe, p, p+1)
			return true
		}
		if c == '{' {
			push(sText)
			emit(tDiamondStart, p, p+1)
			return true
		}
		return false
	}
	graph := func(length int) {
		if firstGraph {
			firstGraph = false
			push(sDir)
		}
		emit(tGraph, p, p+length)
	}
	nodeString := func() bool {
		q := p
		for q < n {
			ch := src[q]
			if ch < 128 && nodeCharTable[ch] == 1 {
				q++
			} else if ch == '-' && q+1 < n {
				d := src[q+1]
				if d == '>' || d == '-' || d == '.' {
					break
				}
				q++
			} else {
				break
			}
		}
		if q == p {
			return false
		}
		emit(tNodeString, p, q)
		return true
	}
	link := func(c byte) bool {
		d := linkChar(p)
		switch d {
		case '-':
			if e := at(reLink, p); e >= 0 {
				emit(tLink, p, e)
				return true
			}
			if e := at(reStartLink, p); e >= 0 {
				push(sEdgeText)
				emit(tStartLink, p, e)
				return true
			}
			if e := at(reDottedLink, p); e >= 0 {
				emit(tLink, p, e)
				return true
			}
			if e := at(reDottedStart, p); e >= 0 {
				push(sDottedEdgeText)
				emit(tStartLink, p, e)
				return true
			}
		case '=':
			if e := at(reThickLink, p); e >= 0 {
				emit(tLink, p, e)
				return true
			}
			if e := at(reThickStart, p); e >= 0 {
				push(sThickEdgeText)
				emit(tStartLink, p, e)
				return true
			}
		case '.':
			if e := at(reDottedLink, p); e >= 0 {
				emit(tLink, p, e)
				return true
			}
		}
		return c != '-' && c != '=' && c != '.' && invisLink()
	}

	initial := func(r rune, sz int) bool {
		if r < 128 {
			c := byte(r)
			switch c {
			case 'a':
				if strings.HasPrefix(src[p:], "acc") {
					if e := at(reAccTitle, p); e >= 0 {
						push(sAccTitle)
						emit(tAccTitle, p, e)
						return true
					}
					if e := at(reAccDescr, p); e >= 0 {
						push(sAccDescr)
						emit(tAccDescr, p, e)
						return true
					}
					if e := at(reAccDescrML, p); e >= 0 {
						push(sAccDescrMultiline)
						p = e
						return true
					}
				}
			case '@':
				if p+1 < n && src[p+1] == '{' {
					push(sShapeData)
					out.types = append(out.types, tShapeData)
					out.texts = append(out.texts, "")
					out.starts = append(out.starts, p)
					p += 2
					return true
				}
			case 'c':
				if e := at(reCall, p); e >= 0 {
					push(sCallbackName)
					p = e
					return true
				}
				if kw("classDef") {
					emit(tClassDef, p, p+8)
					return true
				}
				if kw("class") {
					emit(tClass, p, p+5)
					return true
				}
				if e := at(reClick, p); e >= 0 {
					push(sClick)
					p = e
					return true
				}
			case '"':
				quote()
				return true
			case 's':
				if kw("style") {
					emit(tStyle, p, p+5)
					return true
				}
				if kw("swimlane-beta") {
					graph(13)
					return true
				}
				if kw("subgraph") {
					emit(tSubgraph, p, p+8)
					return true
				}
			case 'd':
				if kw("default") {
					emit(tDefault, p, p+7)
					return true
				}
			case 'l':
				if kw("linkStyle") {
					emit(tLinkStyle, p, p+9)
					return true
				}
			case 'i':
				if kw("interpolate") {
					emit(tInterpolate, p, p+11)
					return true
				}
			case 'h':
				if strings.HasPrefix(src[p:], "href") {
					if w := jsstr.SpaceAt(src, p+4); w > 0 {
						emit(tHref, p, p+4+w)
						return true
					}
				}
			case 'f':
				if kw("flowchart-elk") {
					graph(13)
					return true
				}
				if kw("flowchart") {
					graph(9)
					return true
				}
			case 'g':
				if kw("graph") {
					graph(5)
					return true
				}
			case 'e':
				if kw("end") {
					e := p + 3
					for e < n {
						r2, sz2 := runeAt(src, e)
						if !jsstr.IsSpace(r2) {
							break
						}
						e += sz2
					}
					emit(tSubEnd, p, e)
					return true
				}
			case '_':
				if kw("_self") {
					emit(tLinkTarget, p, p+5)
					return true
				}
				if kw("_blank") {
					emit(tLinkTarget, p, p+6)
					return true
				}
				if kw("_parent") {
					emit(tLinkTarget, p, p+7)
					return true
				}
				if kw("_top") {
					emit(tLinkTarget, p, p+4)
					return true
				}
			}
		}

		if dirNext != -1 && p >= dirFailed {
			if dirNext < p {
				if rel := strings.Index(src[p:], "direction"); rel >= 0 {
					dirNext = p + rel
				} else {
					dirNext = -1
				}
			}
			if dirNext != -1 {
				if lineEnd < p {
					lineEnd = n
					for q := p; q < n; {
						rq, szq := runeAt(src, q)
						if jsstr.IsLineEnd(rq) {
							lineEnd = q
							break
						}
						q += szq
					}
				}
				if dirNext < lineEnd {
					for i := 0; i < 5; i++ {
						if e := at(reDirections[i], p); e >= 0 {
							emit(tDirectionTB+i, p, e)
							return true
						}
					}
					dirFailed = lineEnd
				}
			}
		}

		if atNext != -1 && r != '"' && !jsstr.IsSpace(r) {
			if p >= runEnd {
				if atNext < p {
					if rel := strings.IndexByte(src[p:], '@'); rel >= 0 {
						atNext = p + rel
					} else {
						atNext = -1
					}
				}
				q := p
				for q < n {
					rq, szq := runeAt(src, q)
					if rq == '"' || jsstr.IsSpace(rq) {
						break
					}
					q += szq
				}
				runEnd = q
				runAt = -1
				if atNext != -1 && atNext < q {
					limit := q
					if limit > n-1 {
						limit = n - 1
					}
					for k := limit - 1; k >= atNext; k-- {
						if src[k] != '@' {
							continue
						}
						after := src[k+1]
						if after != '{' && after != '"' {
							runAt = k
							break
						}
					}
				}
			}
			if runAt > p {
				emit(tLinkID, p, runAt+1)
				return true
			}
		}

		if r >= '0' && r <= '9' {
			q := p + 1
			for q < n && src[q] >= '0' && src[q] <= '9' {
				q++
			}
			emit(tNum, p, q)
			return true
		}

		if r < 128 {
			c := byte(r)
			switch c {
			case '#':
				emit(tBrkt, p, p+1)
				return true
			case ':':
				if p+2 < n && src[p+1] == ':' && src[p+2] == ':' {
					emit(tStyleSeparator, p, p+3)
				} else {
					emit(tColon, p, p+1)
				}
				return true
			case '&':
				emit(tAmp, p, p+1)
				return true
			case ';':
				emit(tSemi, p, p+1)
				return true
			case ',':
				emit(tComma, p, p+1)
				return true
			case '*':
				emit(tMult, p, p+1)
				return true
			case 'x', 'o':
				return link(c) || nodeString()
			case '<':
				if link(c) {
					return true
				}
				emit(tTagStart, p, p+1)
				return true
			case '-':
				if link(c) || nodeString() {
					return true
				}
				emit(tMinus, p, p+1)
				return true
			case '=':
				return link(c)
			case '.':
				return link(c) || nodeString()
			case '~':
				return invisLink()
			case '(':
				return opener(c)
			case '[':
				if p+1 < n && src[p+1] == '|' {
					emit(tVertexWithPropsStart, p, p+2)
					return true
				}
				return opener(c)
			case '|', '{':
				return opener(c)
			case '>':
				push(sText)
				emit(tTagEnd, p, p+1)
				return true
			case '^':
				emit(tUp, p, p+1)
				return true
			case '\\':
				if p+1 < n && src[p+1] == '|' {
					emit(tSep, p, p+2)
					return true
				}
				return nodeString()
			case 'v':
				if r2, _ := runeAt(src, p+1); r2 < 0 || !jsstr.IsWord(r2) {
					emit(tDown, p, p+1)
					return true
				}
				return nodeString()
			}
		}

		if jsstr.IsSpace(r) {
			if link(0) {
				return true
			}
			if e := at(reNewline, p); e >= 0 {
				emit(tNewline, p, e)
				return true
			}
			if e := at(reSpace, p); e >= 0 {
				emit(tSpace, p, e)
				return true
			}
			return false
		}

		if r < 128 {
			return nodeString()
		}
		if util.IsUnicodeLetter(r) {
			emit(tUnicodeText, p, p+sz)
			return true
		}
		return false
	}

	edgeText := func(c byte, linkRe *regexp.Regexp, a, b byte) bool {
		if c == '"' {
			quote()
			return true
		}
		d := linkChar(p)
		if d == a || (b != 0 && d == b) {
			if e := at(linkRe, p); e >= 0 {
				pop()
				emit(tLink, p, e)
				return true
			}
		}
		if c == a && (a != '-' || (p+1 < n && src[p+1] == '-')) {
			return false
		}
		_, sz0 := runeAt(src, p)
		q := p + sz0
		for q < n {
			rq, szq := runeAt(src, q)
			if rq == '"' {
				break
			}
			if rq == rune(a) {
				if a != '-' || (q+1 < n && src[q+1] == '-') {
					break
				}
			} else if rq == 'x' || rq == 'o' || rq == '<' || (b != 0 && rq == rune(b)) || jsstr.IsSpace(rq) {
				dd := linkChar(q)
				if (dd == a || (b != 0 && dd == b)) && at(linkRe, q) >= 0 {
					break
				}
			}
			q += szq
		}
		emit(tEdgeText, p, q)
		return true
	}

	for {
		if p >= n {
			typ := -1
			switch state {
			case sInitial:
				typ = tEOF
			case sAccTitle:
				typ = tAccTitleValue
			case sAccDescr:
				typ = tAccDescrValue
			case sAccDescrMultiline:
				typ = tAccDescrMultilineValue
			case sClick:
				typ = tClick
			case sCallbackName:
				typ = tCallbackName
			case sCallbackArgs:
				typ = tCallbackArgs
			}
			if typ != -1 {
				emit(typ, n, n)
			}
			break
		}

		r, sz := runeAt(src, p)
		var c byte
		if r < 128 {
			c = byte(r)
		}
		var d byte
		if p+1 < n {
			d = src[p+1]
		}
		ok := true

		switch state {
		case sInitial:
			ok = initial(r, sz)

		case sString:
			if c == '"' {
				if d == '`' {
					push(sMdString)
					p += 2
				} else {
					pop()
					p++
				}
			} else {
				e := n
				if idx := strings.IndexByte(src[p:], '"'); idx >= 0 {
					e = p + idx
				}
				emit(tStr, p, e)
			}

		case sMdString:
			if c == '`' {
				if d == '"' {
					pop()
					p += 2
				} else {
					ok = false
				}
			} else if c == '"' {
				quote()
			} else {
				q := p + sz
				for q < n && src[q] != '`' && src[q] != '"' {
					q++
				}
				emit(tMdStr, p, q)
			}

		case sAccTitle, sAccDescr:
			e := n
			if idx := strings.IndexByte(src[p:], '\n'); idx >= 0 {
				e = p + idx
			}
			typ := tAccDescrValue
			if state == sAccTitle {
				typ = tAccTitleValue
			}
			pop()
			emit(typ, p, e)

		case sAccDescrMultiline:
			if c == '}' {
				pop()
				p++
			} else {
				e := n
				if idx := strings.IndexByte(src[p:], '}'); idx >= 0 {
					e = p + idx
				}
				emit(tAccDescrMultilineValue, p, e)
			}

		case sDir:
			if c == '"' {
				quote()
			} else if e := at(reNoDir, p); e >= 0 {
				pop()
				emit(tNoDir, p, e)
			} else if e := at(reDir, p); e >= 0 {
				pop()
				emit(tDir, p, e)
			} else if e := at(reDirSym, p); e >= 0 {
				pop()
				emit(tDir, p, e)
			} else if e := at(reDirV, p); e >= 0 {
				pop()
				emit(tDir, p, e)
			} else {
				ok = invisLink() || opener(c)
			}

		case sText:
			switch c {
			case '"':
				quote()
			case '(', '[', '{':
				opener(c)
			case ']':
				pop()
				if d == ')' {
					emit(tStadiumEnd, p, p+2)
				} else if d == ']' {
					emit(tSubroutineEnd, p, p+2)
				} else {
					emit(tSQE, p, p+1)
				}
			case ')':
				pop()
				if d == ']' {
					emit(tCylinderEnd, p, p+2)
				} else if d == ')' && p+2 < n && src[p+2] == ')' {
					emit(tDoubleCircleEnd, p, p+3)
				} else {
					emit(tPE, p, p+1)
				}
			case '|':
				pop()
				emit(tPipe, p, p+1)
			case '}':
				pop()
				emit(tDiamondStop, p, p+1)
			default:
				if (c == '~' || jsstr.IsSpace(r)) && invisLink() {
					break
				}
				q := p + sz
				for q < n {
					ch := src[q]
					if ch == '[' || ch == ']' || ch == '(' || ch == ')' || ch == '{' || ch == '}' || ch == '|' || ch == '"' {
						break
					}
					q++
				}
				emit(tText, p, q)
			}

		case sEllipseText:
			if c == '"' {
				quote()
			} else if (c == '~' || jsstr.IsSpace(r)) && invisLink() {
				// emitted
			} else if (c == '-' || c == '/' || c == ')') && d == ')' {
				pop()
				emit(tEllipseEnd, p, p+2)
			} else if c == '(' || c == '[' || c == '{' {
				opener(c)
			} else if c == ')' || c == ']' || c == '}' {
				ok = false
			} else {
				q := p + sz
				for q < n {
					rq, szq := runeAt(src, q)
					if rq == '"' || rq == '(' || rq == ')' || rq == '[' || rq == ']' || rq == '{' || rq == '}' {
						break
					}
					if (rq == '-' || rq == '/') && q+1 < n && src[q+1] == ')' {
						break
					}
					if (rq == '~' || jsstr.IsSpace(rq)) && invisAhead(q) && at(reInvisLink, q) >= 0 {
						break
					}
					q += szq
				}
				emit(tText, p, q)
			}

		case sTrapText:
			if c == '"' {
				quote()
				break
			}
			if (c == '~' || jsstr.IsSpace(r)) && invisLink() {
				break
			}
			switch c {
			case '(':
				if d == '-' || d == '[' || (d == '(' && p+2 < n && src[p+2] == '(') {
					opener(c)
				} else if d == ']' {
					pop()
					emit(tTrapEnd, p, p+2)
				} else {
					opener(c)
				}
			case '[', '{':
				opener(c)
			case '\\':
				if d == ']' {
					pop()
					emit(tTrapEnd, p, p+2)
				} else {
					emit(tText, p, p+1)
				}
			case '/':
				if d == ']' {
					pop()
					emit(tInvTrapEnd, p, p+2)
				} else {
					emit(tText, p, p+1)
				}
			case ']', ')':
				if d == ']' {
					pop()
					emit(tTrapEnd, p, p+2)
				} else {
					ok = false
				}
			case '}':
				ok = false
			default:
				if (c == '?' || c == '=') && d == ']' {
					pop()
					emit(tTrapEnd, p, p+2)
					break
				}
				q := p + sz
				for q < n {
					ch := src[q]
					if ch == '\\' || ch == '[' || ch == ']' || ch == '(' || ch == ')' || ch == '{' || ch == '}' || ch == '/' {
						break
					}
					q++
				}
				emit(tText, p, q)
			}

		case sEdgeText:
			ok = edgeText(c, reLink, '-', 0)
		case sThickEdgeText:
			ok = edgeText(c, reThickLink, '=', 0)
		case sDottedEdgeText:
			ok = edgeText(c, reDottedLink, '.', '-')

		case sClick:
			if c == '"' {
				quote()
			} else if jsstr.IsSpace(r) {
				pop()
				p += sz
			} else {
				q := p + sz
				for q < n {
					rq, szq := runeAt(src, q)
					if jsstr.IsSpace(rq) {
						break
					}
					q += szq
				}
				emit(tClick, p, q)
			}

		case sCallbackName:
			if c == '(' {
				e := at(reEmptyCall, p)
				pop()
				if e >= 0 {
					p = e
				} else {
					push(sCallbackArgs)
					p++
				}
			} else {
				e := n
				if idx := strings.IndexByte(src[p:], '('); idx >= 0 {
					e = p + idx
				}
				emit(tCallbackName, p, e)
			}

		case sCallbackArgs:
			if c == ')' {
				pop()
				p++
			} else {
				e := n
				if idx := strings.IndexByte(src[p:], ')'); idx >= 0 {
					e = p + idx
				}
				emit(tCallbackArgs, p, e)
			}

		case sShapeData:
			if c == '"' {
				push(sShapeDataStr)
				emit(tShapeData, p, p+1)
			} else if c == '}' {
				pop()
				p++
			} else if c == '^' {
				ok = false
			} else {
				q := p + sz
				for q < n && src[q] != '}' && src[q] != '^' && src[q] != '"' {
					q++
				}
				emit(tShapeData, p, q)
			}

		case sShapeDataStr:
			if c == '"' {
				pop()
				emit(tShapeData, p, p+1)
			} else {
				e := n
				if idx := strings.IndexByte(src[p:], '"'); idx >= 0 {
					e = p + idx
				}
				out.types = append(out.types, tShapeData)
				out.texts = append(out.texts, reShapeBR.ReplaceAllString(src[p:e], "<br/>"))
				out.starts = append(out.starts, p)
				p = e
			}
		}

		if !ok {
			out.types = append(out.types, tError)
			out.texts = append(out.texts, "")
			out.starts = append(out.starts, p)
			return out
		}
	}

	out.types = append(out.types, tEnd)
	out.texts = append(out.texts, "")
	out.starts = append(out.starts, n)
	return out
}
