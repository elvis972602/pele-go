package class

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
}

const (
	stateInitial = iota
	stateString
	stateBQString
	stateGeneric
	stateCallbackName
	stateCallbackArgs
	stateAccTitle
	stateAccDescr
	stateAccDescrMultiline
	stateCls
	stateClassBody
	stateNamespace
	stateNamespaceBody
)

var atEndToken = [...]int{
	tEOF,
	tStr,
	tEOF,
	tGenericType,
	tCallbackName,
	tCallbackArgs,
	tAccTitleValue,
	tAccDescrValue,
	tAccDescrMultilineValue,
	tEOF,
	tEOFInStruct,
	tEOF,
	tEOFInStruct,
}

var (
	reDirection = [4]*regexp.Regexp{
		jsstr.Regexp(`^.*direction\s+TB[^\n]*`),
		jsstr.Regexp(`^.*direction\s+BT[^\n]*`),
		jsstr.Regexp(`^.*direction\s+RL[^\n]*`),
		jsstr.Regexp(`^.*direction\s+LR[^\n]*`),
	}
	reLineEnd = jsstr.Regexp("[\n\r\u2028\u2029]")
)

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func tokenize(src string) tokens {
	n := len(src)
	var out tokens
	var stack []int
	state := stateInitial
	p := 0
	dirNext := strings.Index(src, "direction")
	lineEnd := -1
	dirFailed := 0

	byteAt := func(idx int) byte {
		if idx >= 0 && idx < n {
			return src[idx]
		}
		return 0
	}
	emit := func(typ, s, e int) bool {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, src[s:e])
		out.starts = append(out.starts, s)
		p = e
		return true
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
		return strings.HasPrefix(src[p:], word) && !isWordByte(byteAt(p+len(word)))
	}
	skipWs := func(q int) int {
		q = jsstr.SkipSpace(src, q)
		return q
	}
	until := func(ch byte) int {
		idx := strings.IndexByte(src[p:], ch)
		if idx == -1 {
			return n
		}
		return p + idx
	}
	space := func(leaves bool) {
		q := jsstr.SkipSpace(src, p)
		k := strings.LastIndexByte(src[p:q], '\n')
		if k < 0 {
			p = q
			return
		}
		if leaves {
			pop()
		}
		emit(tNewline, p, p+k+1)
	}
	keyword := func(c byte) bool {
		switch c {
		case 'c':
			if kw("cssClass") {
				return emit(tCSSClass, p, p+8)
			}
			if kw("callback") {
				return emit(tCallback, p, p+8)
			}
			if kw("click") {
				return emit(tClick, p, p+5)
			}
		case 'l':
			if kw("link") {
				return emit(tLink, p, p+4)
			}
		case 'n':
			if kw("note for") {
				return emit(tNoteFor, p, p+8)
			}
			if kw("note") {
				return emit(tNote, p, p+4)
			}
		case '<':
			if byteAt(p+1) == '<' {
				return emit(tAnnotationStart, p, p+2)
			}
		case '>':
			if byteAt(p+1) == '>' {
				return emit(tAnnotationEnd, p, p+2)
			}
		case 'h':
			if kw("href") {
				return emit(tHref, p, p+4)
			}
		}
		return false
	}
	common := func(c byte) bool {
		if keyword(c) {
			return true
		}
		d := byteAt(p + 1)
		switch c {
		case '"':
			push(stateString)
			p++
			return true
		case '~':
			push(stateGeneric)
			p++
			return true
		case '`':
			push(stateBQString)
			p++
			return true
		case '_':
			if kw("_self") {
				return emit(tLinkTarget, p, p+5)
			}
			if kw("_blank") {
				return emit(tLinkTarget, p, p+6)
			}
			if kw("_parent") {
				return emit(tLinkTarget, p, p+7)
			}
			if kw("_top") {
				return emit(tLinkTarget, p, p+4)
			}
		case '<':
			if d == '|' {
				return emit(tExtension, p, p+2)
			}
			return emit(tDependency, p, p+1)
		case '|':
			if d == '>' {
				return emit(tExtension, p, p+2)
			}
			return false
		case '>':
			return emit(tDependency, p, p+1)
		case '*':
			return emit(tComposition, p, p+1)
		case 'o':
			if !isWordByte(d) {
				return emit(tAggregation, p, p+1)
			}
		case '(':
			if d == ')' {
				return emit(tLollipop, p, p+2)
			}
			return false
		case '-':
			if d == '-' {
				return emit(tLine, p, p+2)
			}
			return emit(tMinus, p, p+1)
		case '.':
			if d == '.' {
				return emit(tDottedLine, p, p+2)
			}
			return emit(tDot, p, p+1)
		case ':':
			q := p + 1
			for q < n {
				ch := src[q]
				if ch == ':' || ch == '\n' || ch == ';' {
					break
				}
				q++
			}
			if q > p+1 {
				return emit(tLabel, p, q)
			}
			if d == ':' && byteAt(p+2) == ':' {
				return emit(tStyleSeparator, p, p+3)
			}
			return false
		case '+':
			return emit(tPlus, p, p+1)
		case '%':
			return emit(tPct, p, p+1)
		case '=':
			return emit(tEquals, p, p+1)
		case '[':
			return emit(tSQS, p, p+1)
		case ']':
			return emit(tSQE, p, p+1)
		case '!', '#', '$', '&', '\'', ',', '?', '\\', '/':
			return emit(tPunctuation, p, p+1)
		}
		if isWordByte(c) {
			q := p + 1
			for q < n && isWordByte(src[q]) {
				q++
			}
			return emit(tAlpha, p, q)
		}
		if c >= utf8.RuneSelf {
			r, sz := utf8.DecodeRuneInString(src[p:])
			if util.IsUnicodeLetter(r) {
				return emit(tUnicodeText, p, p+sz)
			}
		}
		return false
	}
	direction := func() bool {
		if dirNext == -1 || p < dirFailed {
			return false
		}
		if dirNext < p {
			idx := strings.Index(src[p:], "direction")
			if idx == -1 {
				dirNext = -1
				return false
			}
			dirNext = p + idx
		}
		if lineEnd < p {
			loc := reLineEnd.FindStringIndex(src[p:])
			if loc == nil {
				lineEnd = n
			} else {
				lineEnd = p + loc[0]
			}
		}
		if dirNext >= lineEnd {
			return false
		}
		for i := 0; i < 4; i++ {
			if loc := reDirection[i].FindStringIndex(src[p:]); loc != nil {
				return emit(tDirectionTB+i, p, p+loc[1])
			}
		}
		dirFailed = lineEnd
		return false
	}
	initial := func(c byte) bool {
		if direction() {
			return true
		}
		if jsstr.SpaceAt(src, p) > 0 {
			space(false)
			return true
		}
		switch c {
		case '%':
			if byteAt(p+1) == '%' {
				e := until('\n')
				for e < n && (src[e] == '\n' || src[e] == '\r') {
					e++
				}
				p = e
				return true
			}
		case 'a':
			title := strings.HasPrefix(src[p:], "accTitle")
			if !title && !strings.HasPrefix(src[p:], "accDescr") {
				break
			}
			q := skipWs(p + 8)
			d := byteAt(q)
			if d == ':' {
				if title {
					emit(tAccTitle, p, skipWs(q+1))
					push(stateAccTitle)
				} else {
					emit(tAccDescr, p, skipWs(q+1))
					push(stateAccDescr)
				}
				return true
			}
			if d == '{' && !title {
				p = skipWs(q + 1)
				push(stateAccDescrMultiline)
				return true
			}
		case 'c':
			if kw("classDiagram-v2") {
				return emit(tClassDiagram, p, p+15)
			}
			if kw("classDiagram") {
				return emit(tClassDiagram, p, p+12)
			}
			if strings.HasPrefix(src[p:], "call") && jsstr.SpaceAt(src, p+4) > 0 {
				p = skipWs(p + 4)
				push(stateCallbackName)
				return true
			}
			if kw("classDef") {
				return emit(tClassDef, p, p+8)
			}
			if kw("class") {
				push(stateCls)
				return emit(tClass, p, p+5)
			}
		case '[':
			if strings.HasPrefix(src[p+1:], "*]") {
				return emit(tEdgeState, p, p+3)
			}
		case 's':
			if kw("style") {
				return emit(tStyle, p, p+5)
			}
		case 'n':
			if kw("namespace") {
				push(stateNamespace)
				return emit(tNamespace, p, p+9)
			}
		case ',':
			return emit(tComma, p, p+1)
		case '#':
			return emit(tBrkt, p, p+1)
		}
		if common(c) {
			return true
		}
		return c == ':' && emit(tColon, p, p+1)
	}

	for {
		if p >= n {
			out.types = append(out.types, atEndToken[state])
			out.texts = append(out.texts, "")
			out.starts = append(out.starts, n)
			break
		}
		c := src[p]
		ok := true
		switch state {
		case stateInitial:
			ok = initial(c)
		case stateCls:
			switch {
			case jsstr.SpaceAt(src, p) > 0:
				space(true)
			case c == '}':
				pop()
				pop()
				emit(tStructStop, p, p+1)
			case c == '{':
				push(stateClassBody)
				emit(tStructStart, p, p+1)
			default:
				ok = common(c)
			}
		case stateClassBody:
			switch {
			case c == '"':
				push(stateString)
				p++
			case c == '}':
				pop()
				emit(tStructStop, p, p+1)
			case c == '[' && strings.HasPrefix(src[p+1:], "*]"):
				emit(tEdgeState, p, p+3)
			case c == '{':
				emit(tOpenInStruct, p, p+1)
			case c == '\n':
				p++
			default:
				q := p + 1
				for q < n {
					ch := src[q]
					if ch == '{' || ch == '}' || ch == '\n' {
						break
					}
					q++
				}
				emit(tMember, p, q)
			}
		case stateNamespace:
			switch {
			case jsstr.SpaceAt(src, p) > 0:
				space(true)
			case c == '{':
				push(stateNamespaceBody)
				emit(tStructStart, p, p+1)
			case c == '}':
				pop()
			case c == 'n' && kw("namespace"):
				push(stateNamespace)
				emit(tNamespace, p, p+9)
			default:
				ok = common(c)
			}
		case stateNamespaceBody:
			switch {
			case jsstr.SpaceAt(src, p) > 0:
				space(false)
			case c == '}':
				pop()
				emit(tStructStop, p, p+1)
			case c == 'n' && kw("namespace"):
				push(stateNamespace)
				emit(tNamespace, p, p+9)
			case c == '[' && strings.HasPrefix(src[p+1:], "*]"):
				emit(tEdgeState, p, p+3)
			case c == 'c' && kw("class"):
				push(stateCls)
				emit(tClass, p, p+5)
			default:
				ok = common(c)
			}
		case stateString:
			if c == '"' {
				pop()
				p++
			} else {
				emit(tStr, p, until('"'))
			}
		case stateGeneric:
			if c == '"' {
				push(stateString)
				p++
			} else if keyword(c) {
			} else if c == '~' {
				pop()
				p++
			} else {
				emit(tGenericType, p, until('~'))
			}
		case stateBQString:
			if c == '"' {
				push(stateString)
				p++
			} else if keyword(c) {
			} else if c == '~' {
				push(stateGeneric)
				p++
			} else if c == '`' {
				pop()
				p++
			} else {
				emit(tBQuoteStr, p, until('`'))
			}
		case stateCallbackName:
			if c == '(' {
				q := skipWs(p + 1)
				pop()
				if byteAt(q) == ')' {
					p = q + 1
				} else {
					push(stateCallbackArgs)
					p++
				}
			} else {
				emit(tCallbackName, p, until('('))
			}
		case stateCallbackArgs:
			if c == ')' {
				pop()
				p++
			} else {
				emit(tCallbackArgs, p, until(')'))
			}
		case stateAccTitle, stateAccDescr:
			if state == stateAccTitle {
				emit(tAccTitleValue, p, until('\n'))
			} else {
				emit(tAccDescrValue, p, until('\n'))
			}
			pop()
		case stateAccDescrMultiline:
			if c == '}' {
				pop()
				p++
			} else {
				emit(tAccDescrMultilineValue, p, until('}'))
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
