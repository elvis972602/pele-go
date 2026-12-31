package sequence

import (
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type seqTokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	stInitial = iota
	stID
	stAlias
	stLine
	stConfig
	stAccTitle
	stAccDescr
	stAccDescrMultiline
)

const (
	clsActorStart uint8 = 1
	clsActorRest  uint8 = 2
	clsID         uint8 = 4
	clsIDWide     uint8 = 8
	clsLine       uint8 = 16
	clsMenu       uint8 = 32
)

var charClass [128]uint8

func init() {
	for c := 0; c < 128; c++ {
		ch := byte(c)
		ws := c == 32 || (c >= 9 && c <= 13)
		var bits uint8
		if strings.IndexByte("/\\+()<->:\n,;", ch) < 0 {
			bits |= clsActorStart
		}
		if strings.IndexByte("+<->:\n,;", ch) < 0 {
			bits |= clsActorRest
		}
		if strings.IndexByte("<>:\n,;@ ", ch) < 0 && !ws {
			bits |= clsID
		}
		if strings.IndexByte("<>:\n,;@", ch) < 0 {
			bits |= clsIDWide
		}
		if strings.IndexByte("#\n;", ch) < 0 {
			bits |= clsLine
		}
		if strings.IndexByte("/\\+()<>:\n,;-", ch) < 0 && !ws {
			bits |= clsMenu
		}
		charClass[c] = bits
	}
}

func runeAt(src string, q int) (rune, int) {
	if q >= len(src) {
		return 0, 0
	}
	b := src[q]
	if b < 128 {
		return rune(b), 1
	}
	return utf8.DecodeRuneInString(src[q:])
}

func byteAt(src string, q int) byte {
	if q >= len(src) {
		return 0
	}
	return src[q]
}

func tokenize(src string) seqTokens {
	n := len(src)
	var types, starts []int
	var texts []string
	var stack []int
	state := stInitial
	p := 0
	nextNL := -1

	emit := func(typ, s, e int) {
		types = append(types, typ)
		texts = append(texts, src[s:e])
		starts = append(starts, s)
		p = e
	}
	emitText := func(typ, s, e int, text string) {
		types = append(types, typ)
		texts = append(texts, text)
		starts = append(starts, s)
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
	eol := func(q int) int {
		if nextNL < q {
			idx := strings.IndexByte(src[q:], '\n')
			if idx < 0 {
				nextNL = n
			} else {
				nextNL = q + idx
			}
		}
		return nextNL
	}
	has := func(q int, bit uint8) bool {
		if q >= n {
			return false
		}
		b := src[q]
		if b < 128 {
			return (charClass[b] & bit) != 0
		}
		r, _ := utf8.DecodeRuneInString(src[q:])
		if bit == clsID || bit == clsMenu {
			return !jsstr.IsSpace(r)
		}
		return true
	}
	stepChar := func(q int) int {
		if q >= n {
			return q
		}
		if src[q] < 128 {
			return q + 1
		}
		_, w := utf8.DecodeRuneInString(src[q:])
		return q + w
	}
	ci := func(q int, word string) bool {
		if q+len(word) > n {
			return false
		}
		for k := 0; k < len(word); k++ {
			w := word[k]
			c := src[q+k]
			if w >= 'a' && w <= 'z' {
				if (c | 32) != w {
					return false
				}
			} else if c != w {
				return false
			}
		}
		return true
	}
	isWordEnd := func(q int) bool {
		if q >= n {
			return true
		}
		r, _ := runeAt(src, q)
		return !jsstr.IsWord(r)
	}
	word := func(lit string) bool {
		return ci(p, lit) && isWordEnd(p+len(lit))
	}
	skipWs := func(q int) int {
		for q < n {
			r, w := runeAt(src, q)
			if !jsstr.IsSpace(r) {
				break
			}
			q += w
		}
		return q
	}
	skipSameLine := func() bool {
		q := p
		for q < n {
			r, w := runeAt(src, q)
			if r == '\n' || !jsstr.IsSpace(r) {
				break
			}
			q += w
		}
		if q == p {
			return false
		}
		p = q
		return true
	}
	lineRun := func(q int) int {
		for q < n && has(q, clsLine) {
			q = stepChar(q)
		}
		return q
	}
	begin := func(typ, length, next int) {
		emit(typ, p, p+length)
		push(next)
	}
	keyword := func(lit string, typ, next int) bool {
		if !word(lit) {
			return false
		}
		emit(typ, p, p+len(lit))
		if next >= 0 {
			push(next)
		}
		return true
	}
	menu := func(lit string, typ int) bool {
		if !ci(p, lit) {
			return false
		}
		q := p + len(lit)
		c := byteAt(src, q)
		if c != ' ' && c != '\t' {
			return false
		}
		for c == ' ' || c == '\t' {
			q++
			c = byteAt(src, q)
		}
		if q >= n || !has(q, clsMenu) {
			return false
		}
		emit(typ, p, p+len(lit))
		return true
	}

	arrowAhead := func(q int) bool {
		c := byteAt(src, q)
		d := byteAt(src, q+1)
		if c == '-' {
			if d == 'x' || d == 'X' || d == ')' || d == '\\' || d == '/' || d == '-' {
				return true
			}
			e := byteAt(src, q+2)
			return d == '|' && (e == '\\' || e == '/')
		}
		if c == '/' || c == '\\' {
			return (d == '|' || d == c) && byteAt(src, q+2) == '-'
		}
		return c == '(' && d == ')'
	}

	actor := func() {
		q := stepChar(p)
		for q < n && has(q, clsActorStart) {
			q = stepChar(q)
		}
		for q < n && !arrowAhead(q) {
			r := q
			for r < n && src[r] == '-' {
				r++
			}
			if r >= n || !has(r, clsActorRest) {
				break
			}
			r = stepChar(r)
			for r < n && has(r, clsActorRest) {
				r = stepChar(r)
			}
			q = r
		}
		emitText(tActor, p, q, jsstr.Trim(src[p:q]))
	}

	number := func() bool {
		q := p
		for q < n && jsstr.IsDigit(rune(src[q])) {
			q++
		}
		whole := q > p
		if byteAt(src, q) == '.' && q+1 < n && jsstr.IsDigit(rune(src[q+1])) {
			r := q + 2
			if r < n && jsstr.IsDigit(rune(src[r])) {
				r++
			}
			after := byteAt(src, r)
			if after == ' ' || after == '\n' {
				emit(tNum, p, r)
				return true
			}
		}
		after := byteAt(src, q)
		if whole && (after == ' ' || after == '\n') {
			emit(tNum, p, q)
			return true
		}
		return false
	}

	dash := func() {
		d := byteAt(src, p+1)
		e := byteAt(src, p+2)
		if d == '>' {
			if e == '>' {
				emit(tSolidArrow, p, p+3)
			} else {
				emit(tSolidOpenArrow, p, p+2)
			}
		} else if d == 'x' || d == 'X' {
			emit(tSolidCross, p, p+2)
		} else if d == ')' {
			emit(tSolidPoint, p, p+2)
		} else if d == '|' && e == '\\' {
			emit(tSolidArrowTop, p, p+3)
		} else if d == '|' && e == '/' {
			emit(tSolidArrowBottom, p, p+3)
		} else if d == '\\' && e == '\\' {
			emit(tStickArrowTop, p, p+3)
		} else if d == '/' && e == '/' {
			emit(tStickArrowBottom, p, p+3)
		} else if d == '-' {
			f := byteAt(src, p+3)
			if e == '>' {
				if f == '>' {
					emit(tDottedArrow, p, p+4)
				} else {
					emit(tDottedOpenArrow, p, p+3)
				}
			} else if e == 'x' || e == 'X' {
				emit(tDottedCross, p, p+3)
			} else if e == ')' {
				emit(tDottedPoint, p, p+3)
			} else if e == '|' && f == '\\' {
				emit(tSolidArrowTopDotted, p, p+4)
			} else if e == '|' && f == '/' {
				emit(tSolidArrowBottomDotted, p, p+4)
			} else if e == '\\' && f == '\\' {
				emit(tStickArrowTopDotted, p, p+4)
			} else if e == '/' && f == '/' {
				emit(tStickArrowBottomDotted, p, p+4)
			} else {
				emit(tMinus, p, p+1)
			}
		} else {
			emit(tMinus, p, p+1)
		}
	}

	reverse := func(c byte) bool {
		d := byteAt(src, p+1)
		if (d != '|' && d != c) || byteAt(src, p+2) != '-' {
			return false
		}
		dotted := byteAt(src, p+3) == '-'
		top := c == '/'
		var typ int
		if d == '|' {
			if dotted {
				if top {
					typ = tSolidArrowTopReverseDotted
				} else {
					typ = tSolidArrowBottomReverseDotted
				}
			} else {
				if top {
					typ = tSolidArrowTopReverse
				} else {
					typ = tSolidArrowBottomReverse
				}
			}
		} else if dotted {
			if top {
				typ = tStickArrowTopReverseDotted
			} else {
				typ = tStickArrowBottomReverseDotted
			}
		} else {
			if top {
				typ = tStickArrowTopReverse
			} else {
				typ = tStickArrowBottomReverse
			}
		}
		length := 3
		if dotted {
			length = 4
		}
		emit(typ, p, p+length)
		return true
	}

	title := func() bool {
		if !ci(p, "title") {
			return false
		}
		q := p + 5
		legacy := byteAt(src, q) == ':'
		if legacy {
			q++
		}
		e := q
		for e < n {
			r, w := runeAt(src, e)
			if r == '\n' || !jsstr.IsSpace(r) {
				break
			}
			e += w
		}
		if e == n || src[e] == '\n' {
			p = e
			return true
		}
		sep, w := runeAt(src, q)
		if !jsstr.IsSpace(sep) || sep == '\r' || !has(q+w, clsLine) {
			return false
		}
		typ := tTitle
		if legacy {
			typ = tLegacyTitle
		}
		emit(typ, p, lineRun(q+w))
		return true
	}

	acc := func() bool {
		descr := ci(p, "accdescr")
		if !descr && !ci(p, "acctitle") {
			return false
		}
		q := skipWs(p + 8)
		c := byteAt(src, q)
		if c == ':' {
			if descr {
				emit(tAccDescr, p, skipWs(q+1))
				push(stAccDescr)
			} else {
				emit(tAccTitle, p, skipWs(q+1))
				push(stAccTitle)
			}
			return true
		}
		if descr && c == '{' {
			p = skipWs(q + 1)
			push(stAccDescrMultiline)
			return true
		}
		return false
	}

	keywords := func(c byte) bool {
		switch c | 32 {
		case 'a':
			return keyword("actor", tParticipantActor, stID) ||
				keyword("alt", tAlt, stLine) ||
				keyword("and", tAnd, stLine) ||
				keyword("activate", tActivate, stID) ||
				acc() ||
				keyword("autonumber", tAutonumber, -1)
		case 'b':
			return keyword("box", tBox, stLine) || keyword("break", tBreak, stLine)
		case 'c':
			return keyword("create", tCreate, -1) || keyword("critical", tCritical, stLine)
		case 'd':
			return keyword("destroy", tDestroy, stID) || menu("details", tDetails) || keyword("deactivate", tDeactivate, stID)
		case 'e':
			return keyword("else", tElse, stLine) || keyword("end", tEndKw, -1)
		case 'l':
			return keyword("loop", tLoop, stLine) || keyword("left of", tLeftOf, -1) || menu("links", tLinks) || menu("link", tLink)
		case 'n':
			return keyword("note", tNote, -1)
		case 'o':
			return keyword("opt", tOpt, stLine) || keyword("option", tOption, stLine) || keyword("over", tOver, -1) || keyword("off", tOff, -1)
		case 'p':
			return keyword("participant", tParticipant, stID) ||
				keyword("par", tPar, stLine) ||
				keyword("par_over", tParOver, stLine) ||
				menu("properties", tProperties)
		case 'r':
			return keyword("rect", tRect, stLine) || keyword("right of", tRightOf, -1)
		case 's':
			return keyword("sequencediagram", tSD, -1)
		case 't':
			return title()
		default:
			return false
		}
	}

	initial := func() {
		c := src[p]
		if c == '\n' {
			q := p + 1
			for q < n && src[q] == '\n' {
				q++
			}
			emit(tNewline, p, q)
			return
		}
		r, _ := runeAt(src, p)
		if jsstr.IsSpace(r) {
			p = skipWs(stepChar(p))
			return
		}
		if c == '#' || (c == '%' && byteAt(src, p+1) != '{') {
			p = eol(p)
			return
		}
		if (jsstr.IsDigit(r) || c == '.') && number() {
			return
		}
		if c < 128 && (c|32) >= 'a' && (c|32) <= 'z' && keywords(c) {
			return
		}
		if c == ',' {
			emit(tComma, p, p+1)
		} else if c == ';' {
			emit(tNewline, p, p+1)
		} else if has(p, clsActorStart) {
			actor()
		} else if c == '-' {
			dash()
		} else if c == '<' && strings.HasPrefix(src[p:], "<<->>") {
			emit(tBidirectionalSolidArrow, p, p+5)
		} else if c == '<' && strings.HasPrefix(src[p:], "<<-->>") {
			emit(tBidirectionalDottedArrow, p, p+6)
		} else if (c == '/' || c == '\\') && reverse(c) {
			return
		} else if c == ':' {
			emit(tTxt, p, lineRun(p+1))
		} else if c == '+' {
			emit(tPlus, p, p+1)
		} else if c == '(' && byteAt(src, p+1) == ')' {
			emit(tCentral, p, p+2)
		} else {
			emit(tInvalid, p, p+1)
		}
	}

	idState := func() bool {
		if skipSameLine() {
			return true
		}
		c := src[p]
		if c == '#' {
			p = eol(p)
			return true
		}
		if c == '@' && byteAt(src, p+1) == '{' {
			begin(tConfigStart, 2, stConfig)
			return true
		}
		a := p
		for a < n && has(a, clsID) {
			a = stepChar(a)
		}
		if a > p {
			w := skipWs(a)
			if byteAt(src, w) == '@' && byteAt(src, w+1) == '{' {
				emit(tActor, p, a)
				return true
			}
			if w > a && ci(w, "as") && w+2 < n {
				r, _ := runeAt(src, w+2)
				if jsstr.IsSpace(r) {
					emit(tActor, p, a)
					push(stAlias)
					return true
				}
			}
		}
		b := a
		for b < n && has(b, clsIDWide) {
			b = stepChar(b)
		}
		if b > p {
			end := byteAt(src, b)
			cut := b
			if b < n && end != '\n' && end != ';' {
				cut--
				for cut > p && src[cut] != '#' {
					cut--
				}
			}
			if cut > p {
				emitText(tActor, p, cut, jsstr.Trim(src[p:cut]))
				pop()
				return true
			}
		}
		if byteAt(src, b) == '<' {
			emit(tInvalid, p, eol(p))
			pop()
			return true
		}
		if c != '\n' {
			e := eol(p)
			emitText(tInvalid, p, e, jsstr.Trim(src[p:e]))
			pop()
			return true
		}
		return false
	}

	step := func() bool {
		switch state {
		case stInitial:
			initial()
			return true
		case stID:
			return idState()
		case stAlias:
			if skipSameLine() {
				return true
			}
			if src[p] == '#' {
				p = eol(p)
				return true
			}
			pop()
			pop()
			if word("as") {
				begin(tAs, 2, stLine)
			} else {
				emit(tNewline, p, p)
			}
			return true
		case stLine:
			if skipSameLine() {
				return true
			}
			if src[p] == '#' {
				p = eol(p)
				return true
			}
			emit(tRestOfLine, p, lineRun(p))
			pop()
			return true
		case stConfig:
			if src[p] != '}' {
				q := strings.IndexByte(src[p:], '}')
				if q < 0 {
					q = n
				} else {
					q += p
				}
				emit(tConfigContent, p, q)
				return true
			}
			w := skipWs(p + 1)
			alias := false
			if w > p+1 && ci(w, "as") && w+2 < n {
				r, _ := runeAt(src, w+2)
				alias = jsstr.IsSpace(r)
			}
			emit(tConfigEnd, p, p+1)
			pop()
			if alias {
				push(stAlias)
			} else {
				pop()
			}
			return true
		case stAccTitle:
			emit(tAccTitleValue, p, eol(p))
			pop()
			return true
		case stAccDescr:
			emit(tAccDescrValue, p, eol(p))
			pop()
			return true
		default:
			if src[p] == '}' {
				p++
				pop()
			} else {
				q := strings.IndexByte(src[p:], '}')
				if q < 0 {
					q = n
				} else {
					q += p
				}
				emit(tAccDescrMultilineValue, p, q)
			}
			return true
		}
	}

	for p < n {
		if !step() {
			types = append(types, tError)
			texts = append(texts, "")
			starts = append(starts, p)
			return seqTokens{types: types, texts: texts, starts: starts}
		}
	}

	switch state {
	case stInitial, stAlias:
		emit(tNewline, n, n)
	case stLine:
		emit(tRestOfLine, n, n)
	case stAccTitle:
		emit(tAccTitleValue, n, n)
	case stAccDescr:
		emit(tAccDescrValue, n, n)
	case stAccDescrMultiline:
		emit(tAccDescrMultilineValue, n, n)
	}
	types = append(types, tEnd)
	texts = append(texts, "")
	starts = append(starts, n)
	return seqTokens{types: types, texts: texts, starts: starts}
}
