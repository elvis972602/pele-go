package agentflow

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/util"
)

type tokens struct {
	types  []int
	texts  []string
	starts []int
	locs   []int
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
	sClick
	sCallbackname
	sCallbackargs
	sShapeData
	sShapeDataStr
)

var nodeChar [128]bool

func init() {
	for _, ch := range `ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!"#$%&'*+.` + "`" + `?\_/` {
		nodeChar[ch] = true
	}
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

var (
	reAccTitle  = jsstr.Regexp(`^accTitle\s*:\s*`)
	reAccDescr  = jsstr.Regexp(`^accDescr\s*:\s*`)
	reAccDescrM = jsstr.Regexp(`^accDescr\s*\{\s*`)
	reCall      = jsstr.Regexp(`^call\s+`)
	reClick     = jsstr.Regexp(`^click\s+`)
	reNodir     = jsstr.Regexp(`^(?:\r?\n)*\s*\n`)
	reDir       = jsstr.Regexp(`^\s*(?:LR|RL|TB|BT|TD|BR)\b`)
	reDirSym    = jsstr.Regexp(`^\s*[<>^]`)
	reDirV      = jsstr.Regexp(`^\s*v\b`)
	reDirection = [5]*regexp.Regexp{
		jsstr.Regexp(`^.*direction\s+TB[^\n]*`),
		jsstr.Regexp(`^.*direction\s+BT[^\n]*`),
		jsstr.Regexp(`^.*direction\s+RL[^\n]*`),
		jsstr.Regexp(`^.*direction\s+LR[^\n]*`),
		jsstr.Regexp(`^.*direction\s+TD[^\n]*`),
	}
	reEmptyCall = jsstr.Regexp(`^\(\s*\)`)
	reBr        = jsstr.Regexp(`\n\s*`)
)

func matchAt(re *regexp.Regexp, src string, q int) int {
	if loc := re.FindStringIndex(src[q:]); loc != nil && loc[0] == 0 {
		return q + loc[1]
	}
	return -1
}

func tokenize(src string) tokens {
	n := len(src)
	var out tokens
	var stack []int
	state := sInitial
	p := 0
	line := 1
	col := 0
	firstGraph := true
	dirNext := strings.Index(src, "direction")
	atNext := strings.IndexByte(src, '@')
	lineEnd := -1
	dirFailed := 0
	runEnd := 0
	runAt := -1
	wsFrom, wsTo := -1, -1
	blankFrom, blankTo := -1, -1
	noLink, noArrow := -1, -1

	charAt := func(q int) byte {
		if q >= 0 && q < n {
			return src[q]
		}
		return 0
	}
	// advance moves p to e. Columns count UTF-16 code units. As in Jison, \r\n is
	// one line break, and the column after a break stops at U+2028 or U+2029.
	advance := func(e int) {
		brk := -1
		for k := p; k < e; k++ {
			ch := src[k]
			if ch == '\n' {
				line++
				brk = k
			} else if ch == '\r' {
				if k+1 < e && src[k+1] == '\n' {
					k++
				}
				line++
				brk = k
			}
		}
		if brk < 0 {
			col += jsstr.UTF16Len(src[p:e])
		} else {
			last := src[brk+1 : e]
			if i := strings.IndexAny(last, "\u2028\u2029"); i >= 0 {
				last = last[:i]
			}
			col = jsstr.UTF16Len(last)
		}
		p = e
	}
	emit := func(typ, e int) {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, src[p:e])
		out.starts = append(out.starts, p)
		out.locs = append(out.locs, line, col)
		advance(e)
		out.locs = append(out.locs, line, col)
	}
	// emitFlat emits a token that contains no line break.
	emitFlat := func(typ, e int) {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, src[p:e])
		out.starts = append(out.starts, p)
		out.locs = append(out.locs, line, col)
		col += jsstr.UTF16Len(src[p:e])
		p = e
		out.locs = append(out.locs, line, col)
	}
	// emitChars emits text that Jison matches one character at a time, so \r\n is
	// two line breaks.
	emitChars := func(typ, e int) {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, src[p:e])
		out.starts = append(out.starts, p)
		out.locs = append(out.locs, line, col)
		for k := p; k < e; k++ {
			if src[k] == '\n' || src[k] == '\r' {
				line++
				col = 0
				p = k + 1
			}
		}
		col += jsstr.UTF16Len(src[p:e])
		p = e
		out.locs = append(out.locs, line, col)
	}
	emitText := func(typ int, text string, e int) {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, text)
		out.starts = append(out.starts, p)
		out.locs = append(out.locs, line, col)
		advance(e)
		out.locs = append(out.locs, line, col)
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
	kw := func(word string) bool {
		return strings.HasPrefix(src[p:], word) && !isWordByte(charAt(p+len(word)))
	}
	wsEnd := func(q int) int {
		if q >= wsFrom && q <= wsTo {
			return wsTo
		}
		j := q
		j = jsstr.SkipSpace(src, j)
		wsFrom, wsTo = q, j
		return j
	}
	blankEnd := func(q int) int {
		if q >= blankFrom && q <= blankTo {
			return blankTo
		}
		j := q
		for j < n && (src[j] == ' ' || src[j] == '\t') {
			j++
		}
		blankFrom, blankTo = q, j
		return j
	}
	arrowEnd := func(q int) int {
		j := wsEnd(q)
		if j == noArrow || charAt(j) != '-' || charAt(j+1) != '-' {
			return -1
		}
		k := j + 2
		for charAt(k) == '-' {
			k++
		}
		t := charAt(k)
		if t == 'x' || t == '>' {
			return wsEnd(k + 1)
		}
		noArrow = j
		return -1
	}
	matchLink := func() bool {
		j := wsEnd(p)
		if j == noLink || charAt(j) != '-' {
			return false
		}
		d := charAt(j + 1)
		k := j + 2
		if d == '-' {
			for charAt(k) == '-' {
				k++
			}
			t := charAt(k)
			if t == 'x' || t == '>' {
				emit(tokLINK, wsEnd(k+1))
			} else {
				push(sEdgeText)
				emit(tokStartLink, wsEnd(j+2))
			}
			return true
		}
		if d == '.' {
			for charAt(k) == '.' {
				k++
			}
			if charAt(k) == '-' {
				emit(tokLINK, wsEnd(k+1))
				return true
			}
		}
		noLink = j
		return false
	}
	commentEnd := func(q int) int {
		if charAt(q) != '%' || charAt(q+1) != '%' || charAt(q+2) == '{' {
			return -1
		}
		e := strings.IndexByte(src[q+2:], '\n')
		if e == -1 {
			return n
		}
		return q + 2 + e
	}
	quote := func() {
		if charAt(p+1) == '`' {
			push(sMdString)
			advance(p + 2)
		} else {
			push(sString)
			advance(p + 1)
		}
	}
	opener := func(c byte) bool {
		d := charAt(p + 1)
		switch c {
		case '(':
			switch {
			case d == '-':
				push(sEllipseText)
				emitFlat(tokEllipseStart, p+2)
			case d == '[':
				push(sText)
				emitFlat(tokSTADIUMSTART, p+2)
			case d == '(' && charAt(p+2) == '(':
				push(sText)
				emitFlat(tokDOUBLECIRCLESTART, p+3)
			default:
				push(sText)
				emitFlat(tokPS, p+1)
			}
			return true
		case '[':
			switch d {
			case '[':
				push(sText)
				emitFlat(tokSUBROUTINESTART, p+2)
			case '(':
				push(sText)
				emitFlat(tokCYLINDERSTART, p+2)
			case '/':
				push(sTrapText)
				emitFlat(tokTRAPSTART, p+2)
			case '\\':
				push(sTrapText)
				emitFlat(tokINVTRAPSTART, p+2)
			default:
				push(sText)
				emitFlat(tokSQS, p+1)
			}
			return true
		case '|':
			push(sText)
			emitFlat(tokPIPE, p+1)
			return true
		case '{':
			push(sText)
			emitFlat(tokDiamondStart, p+1)
			return true
		}
		return false
	}
	nodeString := func() bool {
		q := p
		for q < n {
			ch := src[q]
			if ch < 128 && nodeChar[ch] {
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
		emitFlat(tokNodeString, q)
		return true
	}
	blanks := func(from int) int {
		e := from
		for e < n && (src[e] == ' ' || src[e] == '\t') {
			e++
		}
		return e
	}

	initial := func(c byte) bool {
		switch c {
		case 'a':
			if strings.HasPrefix(src[p:], "acc") {
				if e := matchAt(reAccTitle, src, p); e >= 0 {
					push(sAccTitle)
					emit(tokAccTitle, e)
					return true
				}
				if e := matchAt(reAccDescr, src, p); e >= 0 {
					push(sAccDescr)
					emit(tokAccDescr, e)
					return true
				}
				if e := matchAt(reAccDescrM, src, p); e >= 0 {
					push(sAccDescrMultiline)
					advance(e)
					return true
				}
			}
			if kw("agentflow-beta") {
				if firstGraph {
					firstGraph = false
					push(sDir)
				}
				emitFlat(tokGRAPH, p+14)
				return true
			}
		case '@':
			if charAt(p+1) == '{' {
				push(sShapeData)
				emitText(tokShapeData, "", p+2)
				return true
			}
		case 'c':
			if e := matchAt(reCall, src, p); e >= 0 {
				push(sCallbackname)
				advance(e)
				return true
			}
			if kw("classDef") {
				emitFlat(tokCLASSDEF, p+8)
				return true
			}
			if kw("class") {
				emitFlat(tokCLASS, p+5)
				return true
			}
			if e := matchAt(reClick, src, p); e >= 0 {
				push(sClick)
				advance(e)
				return true
			}
			if kw("connector") {
				emitFlat(tokConnector, p+9)
				return true
			}
		case '"':
			quote()
			return true
		case 's':
			if kw("style") {
				emitFlat(tokSTYLE, p+5)
				return true
			}
		case 'd':
			if kw("default") {
				emitFlat(tokDEFAULT, p+7)
				return true
			}
		case 'l':
			if kw("linkStyle") {
				emitFlat(tokLINKSTYLE, p+9)
				return true
			}
		case 'i':
			if kw("interpolate") {
				emitFlat(tokINTERPOLATE, p+11)
				return true
			}
		case 'h':
			if w := jsstr.SpaceAt(src, p+4); w > 0 && strings.HasPrefix(src[p:], "href") {
				emit(tokHREF, p+4+w)
				return true
			}
		case 'f':
			if kw("flow") {
				emitFlat(tokFlow, p+4)
				return true
			}
		case 'g':
			if kw("global") {
				emitFlat(tokGlobal, blanks(p+6))
				return true
			}
		case 'e':
			if kw("end") {
				emitFlat(tokEnd, blanks(p+3))
				return true
			}
		case '_':
			for _, tgt := range [4]string{"_self", "_blank", "_parent", "_top"} {
				if kw(tgt) {
					emitFlat(tokLinkTarget, p+len(tgt))
					return true
				}
			}
		}

		if dirNext != -1 && p >= dirFailed {
			if dirNext < p {
				idx := strings.Index(src[p:], "direction")
				if idx == -1 {
					dirNext = -1
				} else {
					dirNext = p + idx
				}
			}
			if dirNext != -1 {
				if lineEnd < p {
					lineEnd = jsstr.LineEnd(src, p)
				}
				if dirNext < lineEnd {
					for i := 0; i < 5; i++ {
						if e := matchAt(reDirection[i], src, p); e >= 0 {
							emit(tokDirectionTB+i, e)
							return true
						}
					}
					dirFailed = lineEnd
				}
			}
		}

		if atNext != -1 && c != '"' && jsstr.SpaceAt(src, p) == 0 {
			if p >= runEnd {
				if atNext < p {
					idx := strings.IndexByte(src[p:], '@')
					if idx == -1 {
						atNext = -1
					} else {
						atNext = p + idx
					}
				}
				q := p
				for q < n {
					ch := src[q]
					if ch == '"' || jsstr.SpaceAt(src, q) > 0 {
						break
					}
					q++
				}
				runEnd = q
				runAt = -1
				if atNext != -1 && atNext < q {
					lim := min(q, n-1) - 1
					for k := lim; k >= atNext; k-- {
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
				emitFlat(tokLinkID, runAt+1)
				return true
			}
		}

		if c >= '0' && c <= '9' {
			q := p + 1
			for q < n && src[q] >= '0' && src[q] <= '9' {
				q++
			}
			emitFlat(tokNUM, q)
			return true
		}

		switch c {
		case '#':
			emitFlat(tokBRKT, p+1)
			return true
		case ':':
			if charAt(p+1) == ':' && charAt(p+2) == ':' {
				emitFlat(tokStyleSeparator, p+3)
			} else {
				emitFlat(tokCOLON, p+1)
			}
			return true
		case '&':
			emitFlat(tokAMP, p+1)
			return true
		case ';':
			emitFlat(tokSEMI, p+1)
			return true
		case ',':
			emitFlat(tokCOMMA, p+1)
			return true
		case '*':
			emitFlat(tokMULT, p+1)
			return true
		case '<':
			emitFlat(tokTAGSTART, p+1)
			return true
		case '-':
			if matchLink() || nodeString() {
				return true
			}
			emitFlat(tokMINUS, p+1)
			return true
		case '(':
			return opener(c)
		case '[':
			if charAt(p+1) == '|' {
				emitFlat(tokVertexWithPropsStart, p+2)
				return true
			}
			return opener(c)
		case '|', '{':
			return opener(c)
		case '>':
			push(sText)
			emitFlat(tokTAGEND, p+1)
			return true
		case '^':
			emitFlat(tokUP, p+1)
			return true
		case '\\':
			if charAt(p+1) == '|' {
				emitFlat(tokSEP, p+2)
				return true
			}
			return nodeString()
		case 'v':
			if !isWordByte(charAt(p + 1)) {
				emitFlat(tokDOWN, p+1)
				return true
			}
			return nodeString()
		case '%':
			if e := commentEnd(p); e >= 0 {
				emit(tokCOMMENT, e)
				return true
			}
			return nodeString()
		}

		if jsstr.SpaceAt(src, p) > 0 {
			if matchLink() {
				return true
			}
			if c == ' ' || c == '\t' {
				if e := commentEnd(blankEnd(p)); e >= 0 {
					emit(tokCOMMENT, e)
					return true
				}
			}
			e := p
			for e < n {
				ch := src[e]
				if ch == '\n' {
					e++
				} else if ch == '\r' && charAt(e+1) == '\n' {
					e += 2
				} else {
					break
				}
			}
			if e > p {
				emit(tokNEWLINE, e)
			} else {
				emit(tokSPACE, p+jsstr.SpaceAt(src, p))
			}
			return true
		}

		if c < 128 {
			return nodeString()
		}
		r, sz := utf8.DecodeRuneInString(src[p:])
		if util.IsUnicodeLetter(r) {
			emitFlat(tokUnicodeText, p+sz)
			return true
		}
		return false
	}

	for {
		if p >= n {
			typ := -1
			switch state {
			case sInitial:
				typ = tokEOF
			case sAccTitle:
				typ = tokAccTitleValue
			case sAccDescr:
				typ = tokAccDescrValue
			case sAccDescrMultiline:
				typ = tokAccDescrMultilineValue
			case sClick:
				typ = tokCLICK
			case sCallbackname:
				typ = tokCallbackname
			case sCallbackargs:
				typ = tokCallbackargs
			}
			if typ != -1 {
				emitFlat(typ, n)
			}
			break
		}

		c := src[p]
		ok := true
		switch state {
		case sInitial:
			ok = initial(c)
		case sString:
			if c == '"' {
				if charAt(p+1) == '`' {
					push(sMdString)
					advance(p + 2)
				} else {
					pop()
					advance(p + 1)
				}
			} else {
				e := strings.IndexByte(src[p:], '"')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tokSTR, e)
			}
		case sMdString:
			if c == '`' {
				if charAt(p+1) == '"' {
					pop()
					advance(p + 2)
				} else {
					ok = false
				}
			} else if c == '"' {
				quote()
			} else {
				q := p + 1
				for q < n {
					ch := src[q]
					if ch == '`' || ch == '"' {
						break
					}
					q++
				}
				emit(tokMDStr, q)
			}
		case sAccTitle, sAccDescr:
			e := strings.IndexByte(src[p:], '\n')
			if e == -1 {
				e = n
			} else {
				e += p
			}
			typ := tokAccDescrValue
			if state == sAccTitle {
				typ = tokAccTitleValue
			}
			pop()
			emit(typ, e)
		case sAccDescrMultiline:
			if c == '}' {
				pop()
				advance(p + 1)
			} else {
				e := strings.IndexByte(src[p:], '}')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tokAccDescrMultilineValue, e)
			}
		case sDir:
			if c == '"' {
				quote()
			} else if e := matchAt(reNodir, src, p); e >= 0 {
				pop()
				emit(tokNODIR, e)
			} else if e := matchAt(reDir, src, p); e >= 0 {
				pop()
				emit(tokDIR, e)
			} else if e := matchAt(reDirSym, src, p); e >= 0 {
				pop()
				emit(tokDIR, e)
			} else if e := matchAt(reDirV, src, p); e >= 0 {
				pop()
				emit(tokDIR, e)
			} else {
				ok = opener(c)
			}
		case sText:
			d := charAt(p + 1)
			switch c {
			case '"':
				quote()
			case '(', '[', '{':
				opener(c)
			case ']':
				pop()
				switch d {
				case ')':
					emitFlat(tokSTADIUMEND, p+2)
				case ']':
					emitFlat(tokSUBROUTINEEND, p+2)
				default:
					emitFlat(tokSQE, p+1)
				}
			case ')':
				pop()
				if d == ']' {
					emitFlat(tokCYLINDEREND, p+2)
				} else if d == ')' && charAt(p+2) == ')' {
					emitFlat(tokDOUBLECIRCLEEND, p+3)
				} else {
					emitFlat(tokPE, p+1)
				}
			case '|':
				pop()
				emitFlat(tokPIPE, p+1)
			case '}':
				pop()
				emitFlat(tokDiamondStop, p+1)
			case '%':
				if e := commentEnd(p); e >= 0 {
					advance(e)
				} else {
					ok = false
				}
			default:
				q := p + 1
				for q < n {
					ch := src[q]
					if ch == '[' || ch == ']' || ch == '(' || ch == ')' || ch == '{' || ch == '}' || ch == '|' || ch == '"' || ch == '%' {
						break
					}
					q++
				}
				emit(tokTEXT, q)
			}
		case sEllipseText:
			d := charAt(p + 1)
			if c == '"' {
				quote()
			} else if c == '%' {
				if e := commentEnd(p); e >= 0 {
					advance(e)
				} else {
					ok = false
				}
			} else if (c == '-' || c == '/' || c == ')') && d == ')' {
				pop()
				emitFlat(tokEllipseEnd, p+2)
			} else if c == '(' || c == '[' || c == '{' {
				opener(c)
			} else if c == ')' || c == ']' || c == '}' {
				ok = false
			} else {
				q := p + 1
				for q < n {
					ch := src[q]
					if ch == '"' || ch == '(' || ch == ')' || ch == '[' || ch == ']' || ch == '{' || ch == '}' {
						break
					}
					if (ch == '-' || ch == '/') && charAt(q+1) == ')' {
						break
					}
					if ch == '%' && charAt(q+1) == '%' && charAt(q+2) != '{' {
						break
					}
					q++
				}
				emitChars(tokTEXT, q)
			}
		case sTrapText:
			d := charAt(p + 1)
			if c == '"' {
				quote()
				break
			}
			switch c {
			case '(':
				if d == '-' || d == '[' || (d == '(' && charAt(p+2) == '(') {
					opener(c)
				} else if d == ']' {
					pop()
					emitFlat(tokTRAPEND, p+2)
				} else {
					opener(c)
				}
			case '[', '{':
				opener(c)
			case '\\':
				if d == ']' {
					pop()
					emitFlat(tokTRAPEND, p+2)
				} else {
					emitFlat(tokTEXT, p+1)
				}
			case '/':
				if d == ']' {
					pop()
					emitFlat(tokINVTRAPEND, p+2)
				} else {
					emitFlat(tokTEXT, p+1)
				}
			case ']', ')':
				if d == ']' {
					pop()
					emitFlat(tokTRAPEND, p+2)
				} else {
					ok = false
				}
			case '}':
				ok = false
			case '%':
				if e := commentEnd(p); e >= 0 {
					advance(e)
				} else {
					ok = false
				}
			default:
				if (c == '?' || c == '=') && d == ']' {
					pop()
					emitFlat(tokTRAPEND, p+2)
					break
				}
				q := p + 1
				for q < n {
					ch := src[q]
					if ch == '\\' || ch == '[' || ch == ']' || ch == '(' || ch == ')' || ch == '{' || ch == '}' || ch == '/' || ch == '%' {
						break
					}
					q++
				}
				emit(tokTEXT, q)
			}
		case sEdgeText:
			if c == '"' {
				quote()
				break
			}
			if e := arrowEnd(p); e >= 0 {
				pop()
				emit(tokLINK, e)
				break
			}
			if c == '-' && charAt(p+1) == '-' {
				ok = false
				break
			}
			q := p + 1
			for q < n {
				ch := src[q]
				if ch == '"' {
					break
				}
				if ch == '-' {
					if charAt(q+1) == '-' {
						break
					}
				} else if jsstr.SpaceAt(src, q) > 0 && arrowEnd(q) >= 0 {
					break
				}
				q++
			}
			emitChars(tokEdgeText, q)
		case sClick:
			if c == '"' {
				quote()
			} else if w := jsstr.SpaceAt(src, p); w > 0 {
				pop()
				advance(p + w)
			} else {
				q := p + 1
				for q < n && jsstr.SpaceAt(src, q) == 0 {
					q++
				}
				emitFlat(tokCLICK, q)
			}
		case sCallbackname:
			if c == '(' {
				e := matchAt(reEmptyCall, src, p)
				pop()
				if e >= 0 {
					advance(e)
				} else {
					push(sCallbackargs)
					advance(p + 1)
				}
			} else {
				e := strings.IndexByte(src[p:], '(')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tokCallbackname, e)
			}
		case sCallbackargs:
			if c == ')' {
				pop()
				advance(p + 1)
			} else {
				e := strings.IndexByte(src[p:], ')')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tokCallbackargs, e)
			}
		case sShapeData:
			if c == '"' {
				push(sShapeDataStr)
				emitFlat(tokShapeData, p+1)
			} else if c == '}' {
				pop()
				advance(p + 1)
			} else if c == '^' {
				ok = false
			} else {
				q := p + 1
				for q < n {
					ch := src[q]
					if ch == '}' || ch == '^' || ch == '"' {
						break
					}
					q++
				}
				emit(tokShapeData, q)
			}
		case sShapeDataStr:
			if c == '"' {
				pop()
				emitFlat(tokShapeData, p+1)
			} else {
				e := strings.IndexByte(src[p:], '"')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emitText(tokShapeData, reBr.ReplaceAllString(src[p:e], "<br/>"), e)
			}
		}

		if !ok {
			out.types = append(out.types, tokERROR)
			out.texts = append(out.texts, "")
			out.starts = append(out.starts, p)
			out.locs = append(out.locs, line, col, line, col)
			return out
		}
	}

	out.types = append(out.types, tokEND)
	out.texts = append(out.texts, "")
	out.starts = append(out.starts, n)
	out.locs = append(out.locs, line, col, line, col)
	return out
}
