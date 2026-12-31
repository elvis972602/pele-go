package state

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type tokens struct {
	types  []int
	texts  []string
	starts []int
	errMsg string
	hasErr bool
}

const (
	sInitial = iota
	sStruct
	sState
	sStateString
	sStateID
	sScale
	sAccTitle
	sAccDescr
	sAccDescrMultiline
	sClassDef
	sClassDefID
	sClass
	sClassStyle
	sStyle
	sStyleDefStyles
	sNote
	sNoteID
	sNoteText
	sFloatingNote
	sFloatingNoteID
)

var (
	reDirection  = jsstr.Regexp(`(?i)direction`)
	reStereotype = jsstr.Regexp(`(?i)<<(?:fork|join|choice)>>|\[\[(?:fork|join|choice)\]\]`)
	reLineEnd    = jsstr.Regexp("[\n\r\u2028\u2029]")
	rePercent    = jsstr.Regexp(`%%`)
	reBrace      = jsstr.Regexp(`\{`)
)

func finder(re *regexp.Regexp, src string) func(q int) int {
	from := 0
	next := -2
	return func(q int) int {
		if q >= len(src) {
			return -1
		}
		if next == -2 || q < from || (next != -1 && q > next) {
			loc := re.FindStringIndex(src[q:])
			if loc != nil {
				next = q + loc[0]
			} else {
				next = -1
			}
			from = q
		}
		return next
	}
}

func tokenize(src string) tokens {
	n := len(src)
	var types []int
	var texts []string
	var starts []int
	var stack []int
	state := sInitial
	p := 0
	var errMsg string
	hasErr := false

	nextDirection := finder(reDirection, src)
	nextStereotype := finder(reStereotype, src)
	nextLineEnd := finder(reLineEnd, src)
	nextPercent := finder(rePercent, src)
	nextBrace := finder(reBrace, src)

	dirFrom := -1
	dirTo := -1
	dirAt := [4]int{-1, -1, -1, -1}
	dirEnd := [4]int{}

	stereoFrom := -1
	stereoTo := -1
	stereoAt := [6]int{-1, -1, -1, -1, -1, -1}

	runeAt := func(q int) (rune, int) {
		if q >= n {
			return -1, 0
		}
		b := src[q]
		if b < utf8.RuneSelf {
			return rune(b), 1
		}
		return utf8.DecodeRuneInString(src[q:])
	}
	byteAt := func(q int) byte {
		if q >= n {
			return 0
		}
		return src[q]
	}
	isWordAt := func(q int) bool {
		if q >= n {
			return false
		}
		return jsstr.IsWord(rune(src[q]))
	}

	emit := func(typ, s, e int) {
		types = append(types, typ)
		texts = append(texts, src[s:e])
		starts = append(starts, s)
		p = e
	}
	emitText := func(typ int, text string, s, e int) {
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
	word := func(w string, q int) bool {
		if q+len(w) > n {
			return false
		}
		for i := 0; i < len(w); i++ {
			a := w[i]
			c := src[q+i]
			if c != a && !(a >= 'a' && a <= 'z' && c == a-32) {
				return false
			}
		}
		return true
	}
	wsEnd := func(q int) int {
		j := q
		for j < n {
			r, sz := runeAt(j)
			if !jsstr.IsSpace(r) {
				break
			}
			j += sz
		}
		return j
	}
	wordEnd := func(q int) int {
		j := q
		for j < n && jsstr.IsWord(rune(src[j])) {
			j++
		}
		return j
	}
	eol := func(q int) int {
		if q >= n {
			return n
		}
		k := strings.IndexByte(src[q:], '\n')
		if k == -1 {
			return n
		}
		return q + k
	}
	lineEnd := func(q int) int {
		k := nextLineEnd(q)
		if k == -1 {
			return n
		}
		return k
	}

	direction := func(q int) int {
		if q < dirFrom || q > dirTo {
			first := nextDirection(q)
			end := n
			if first != -1 {
				end = lineEnd(q)
			}
			dirFrom = q
			dirTo = end
			dirAt = [4]int{-1, -1, -1, -1}
			for d := first; d != -1 && d < end; d = nextDirection(d + 1) {
				w := wsEnd(d + 9)
				if w == d+9 {
					continue
				}
				kind := -1
				if word("tb", w) {
					kind = 0
				} else if word("bt", w) {
					kind = 1
				} else if word("rl", w) {
					kind = 2
				} else if word("lr", w) {
					kind = 3
				}
				if kind == -1 {
					continue
				}
				dirAt[kind] = d
				dirEnd[kind] = w + 2
			}
		}
		for kind := 0; kind < 4; kind++ {
			if dirAt[kind] >= q {
				return kind
			}
		}
		return -1
	}

	stereotype := func(q int) int {
		if q < stereoFrom || q > stereoTo {
			first := nextStereotype(q)
			end := n
			if first != -1 {
				end = lineEnd(q)
			}
			stereoFrom = q
			stereoTo = end
			stereoAt = [6]int{-1, -1, -1, -1, -1, -1}
			for d := first; d != -1 && d < end; d = nextStereotype(d + 1) {
				letter := src[d+2] | 32
				base := 3
				if src[d] == '<' {
					base = 0
				}
				off := 2
				if letter == 'f' {
					off = 0
				} else if letter == 'j' {
					off = 1
				}
				stereoAt[base+off] = d
			}
		}
		for kind := 0; kind < 6; kind++ {
			if stereoAt[kind] >= q {
				return kind
			}
		}
		return -1
	}

	emitID := func(s, e int) bool {
		at := nextPercent(s)
		if at == -1 || at+2 > e {
			emit(tokID, s, e)
			return true
		}
		if at == s {
			p = e
			return false
		}
		emit(tokID, s, at)
		return true
	}

	finish := func(typ int) tokens {
		types = append(types, typ)
		texts = append(texts, "")
		starts = append(starts, p)
		return tokens{types: types, texts: texts, starts: starts, errMsg: errMsg, hasErr: hasErr}
	}

	for {
		if p >= n {
			switch state {
			case sInitial:
				emit(tokNL, n, n)
			case sAccTitle:
				emit(tokAccTitleValue, n, n)
			case sAccDescr:
				emit(tokAccDescrValue, n, n)
			case sAccDescrMultiline:
				emit(tokAccDescrMultilineValue, n, n)
			case sClassDefID:
				emit(tokClassDefStyleOpts, n, n)
			case sClassStyle:
				emit(tokStyleClass, n, n)
			case sStyleDefStyles:
				emit(tokStyleDefStyleOpts, n, n)
			case sStateString:
				emit(tokStateDescr, n, n)
			case sFloatingNote:
				emit(tokNoteText, n, n)
			case sStateID, sFloatingNoteID:
				emit(tokID, n, n)
			}
			return finish(tokEnd)
		}

		c, csz := runeAt(p)
		switch state {
		case sInitial, sStruct:
			root := state == sInitial
			lc := c | 32
			if root {
				if lc == 'c' && word("click", p) && !isWordAt(p+5) {
					emit(tokClick, p, p+5)
					continue
				}
				if lc == 'h' && word("href", p) && !isWordAt(p+4) {
					emit(tokHref, p, p+4)
					continue
				}
				if c == '"' {
					if idx := strings.IndexByte(src[p+1:], '"'); idx != -1 {
						emit(tokString, p, p+1+idx+1)
						continue
					}
				}
				if lc == 'd' && word("default", p) && !isWordAt(p+7) {
					emit(tokDefault, p, p+7)
					continue
				}
				if kind := direction(p); kind != -1 {
					emit(tokDirectionTB+kind, p, eol(dirEnd[kind]))
					continue
				}
				if c == '\n' {
					j := p + 1
					for j < n && src[j] == '\n' {
						j++
					}
					emit(tokNL, p, j)
					continue
				}
				if jsstr.IsSpace(c) {
					p = wsEnd(p)
					continue
				}
			} else if c != '\n' && jsstr.IsSpace(c) {
				j := p + csz
				for j < n {
					r, sz := runeAt(j)
					if r == '\n' || !jsstr.IsSpace(r) {
						break
					}
					j += sz
				}
				p = j
				continue
			}
			if c == '#' || (c == '%' && byteAt(p+1) == '%' && byteAt(p+2) != '{') {
				p = eol(p)
				continue
			}
			if lc == 's' {
				if root && word("scale", p) {
					e := wsEnd(p + 5)
					if e > p+5 {
						emit(tokScale, p, e)
						push(sScale)
						continue
					}
				}
				if word("style", p) {
					e := wsEnd(p + 5)
					if e > p+5 {
						emit(tokStyle, p, e)
						push(sStyle)
						continue
					}
				}
				if word("state", p) {
					e := wsEnd(p + 5)
					if e > p+5 {
						p = e
						push(sState)
						continue
					}
					if root && word("diagram", p+5) {
						from := p + 12
						if word("-v2", p+12) {
							from = p + 15
						}
						e = wsEnd(from)
						if e > from {
							emit(tokSD, p, e)
							continue
						}
					}
				}
			} else if lc == 'c' {
				if word("class", p) {
					def := word("def", p+5)
					from := p + 5
					if def {
						from = p + 8
					}
					e := wsEnd(from)
					if e > from {
						if def {
							emit(tokClassDef, p, e)
							push(sClassDef)
						} else {
							emit(tokClass, p, e)
							push(sClass)
						}
						continue
					}
				}
			} else if lc == 'a' && root {
				if word("acctitle", p) || word("accdescr", p) {
					title := (src[p+3] | 32) == 't'
					q := wsEnd(p + 8)
					d := byteAt(q)
					if d == ':' {
						if title {
							emit(tokAccTitle, p, wsEnd(q+1))
							push(sAccTitle)
						} else {
							emit(tokAccDescr, p, wsEnd(q+1))
							push(sAccDescr)
						}
						continue
					}
					if d == '{' && !title {
						p = wsEnd(q + 1)
						push(sAccDescrMultiline)
						continue
					}
				}
			}
			if root {
				if c == '{' {
					emit(tokStructStart, p, p+1)
					push(sStruct)
					continue
				}
			} else {
				if kind := direction(p); kind != -1 {
					emit(tokDirectionTB+kind, p, eol(dirEnd[kind]))
					continue
				}
				if c == '}' {
					emit(tokStructStop, p, p+1)
					pop()
					continue
				}
				if c == '\n' {
					p++
					continue
				}
			}
			if lc == 'n' && word("note", p) {
				e := wsEnd(p + 4)
				if e > p+4 {
					emit(tokNote, p, e)
					push(sNote)
					continue
				}
			}
			if root && lc == 'h' && word("hide empty description", p) && !isWordAt(p+22) {
				emit(tokHideEmpty, p, p+22)
				continue
			}
			if c == '[' && byteAt(p+1) == '*' && byteAt(p+2) == ']' {
				emit(tokEdgeState, p, p+3)
				continue
			}
			j := p
			for j < n {
				r, sz := runeAt(j)
				if r == ':' || r == '-' || r == '{' || jsstr.IsSpace(r) {
					break
				}
				j += sz
			}
			if j > p {
				emitID(p, j)
				continue
			}
			if c == ':' {
				j = p + 1
				for j < n {
					d := src[j]
					if d == '\n' || d == ';' {
						break
					}
					if d == ':' {
						if j+1 >= n || src[j+1] == ':' || src[j+1] == '\n' || src[j+1] == ';' {
							break
						}
						j++
					}
					j++
				}
				if j > p+1 {
					emitText(tokDescr, jsstr.Trim(src[p:j]), p, j)
					continue
				}
				if byteAt(p+1) == ':' && byteAt(p+2) == ':' {
					emit(tokStyleSeparator, p, p+3)
					continue
				}
			} else if c == '-' && byteAt(p+1) == '-' {
				if byteAt(p+2) == '>' {
					emit(tokArrow, p, p+3)
					continue
				}
				if !root {
					emit(tokConcurrent, p, p+2)
					continue
				}
			}
			if !root {
				return finish(tokError)
			}
			emit(tokInvalid, p, p+csz)
			continue

		case sState:
			if c != '\n' && jsstr.IsSpace(c) {
				j := p + csz
				for j < n {
					r, sz := runeAt(j)
					if r == '\n' || !jsstr.IsSpace(r) {
						break
					}
					j += sz
				}
				p = j
				continue
			}
			if c == '#' || (c == '%' && byteAt(p+1) == '%' && byteAt(p+2) != '{') {
				p = eol(p)
				continue
			}
			if kind := stereotype(p); kind != -1 {
				at := stereoAt[kind]
				choice := kind == 2 || kind == 5
				typ := tokJoin
				if choice {
					typ = tokChoice
				} else if kind%3 == 0 {
					typ = tokFork
				}
				endLen := 8
				if choice {
					endLen = 10
				}
				emitText(typ, jsstr.Trim(src[p:at]), p, at+endLen)
				pop()
				continue
			}
			if c == '"' {
				p++
				push(sStateString)
				continue
			}
			q := p
			if c == '\n' {
				q = wsEnd(p)
			}
			if word("as", q) {
				e := wsEnd(q + 2)
				if e > q+2 {
					emit(tokAs, p, e)
					push(sStateID)
					continue
				}
			}
			if c == '\n' {
				p++
				pop()
				continue
			}
			if c == '{' {
				emit(tokStructStart, p, p+1)
				pop()
				push(sStruct)
				continue
			}
			if jsstr.IsWord(c) {
				first := wordEnd(p)
				second := wsEnd(first)
				if second > first && isWordAt(second) {
					brace := nextBrace(second + 1)
					if brace != -1 && brace < lineEnd(second) {
						errMsg = `Error: State name must be a single word. Found: "` + jsstr.Trim(src[p:brace+1]) + `"`
						hasErr = true
						return finish(tokError)
					}
				}
			}
			j := p + csz
			for j < n {
				r, sz := runeAt(j)
				if r == '{' || jsstr.IsSpace(r) {
					break
				}
				j += sz
			}
			emit(tokCompositState, p, j)
			continue

		case sStateString:
			if c == '"' {
				p++
				pop()
				continue
			}
			closeIdx := strings.IndexByte(src[p:], '"')
			if closeIdx == -1 {
				emit(tokStateDescr, p, n)
			} else {
				emit(tokStateDescr, p, p+closeIdx)
			}
			continue

		case sStateID:
			j := p
			for j < n {
				d := src[j]
				if d == '\n' || d == '{' {
					break
				}
				j++
			}
			if emitID(p, j) {
				pop()
			}
			continue

		case sScale:
			if c >= '0' && c <= '9' {
				j := p + 1
				for j < n && src[j] >= '0' && src[j] <= '9' {
					j++
				}
				emit(tokWidth, p, j)
				continue
			}
			q := wsEnd(p)
			if q > p && word("width", q) && !isWordAt(q+5) {
				p = q + 5
				pop()
				continue
			}
			return finish(tokError)

		case sAccTitle:
			emit(tokAccTitleValue, p, eol(p))
			pop()
			continue

		case sAccDescr:
			emit(tokAccDescrValue, p, eol(p))
			pop()
			continue

		case sAccDescrMultiline:
			if c == '}' {
				p++
				pop()
				continue
			}
			closeIdx := strings.IndexByte(src[p:], '}')
			if closeIdx == -1 {
				emit(tokAccDescrMultilineValue, p, n)
			} else {
				emit(tokAccDescrMultilineValue, p, p+closeIdx)
			}
			continue

		case sClassDef:
			isDefault := word("default", p) && wsEnd(p+7) > p+7
			var j int
			if isDefault {
				j = p + 7
			} else {
				j = wordEnd(p)
			}
			e := wsEnd(j)
			if j == p || e == j {
				return finish(tokError)
			}
			if isDefault {
				emit(tokDefaultClassDefID, p, e)
			} else {
				emit(tokClassDefID, p, e)
			}
			pop()
			push(sClassDefID)
			continue

		case sClassDefID:
			emit(tokClassDefStyleOpts, p, eol(p))
			pop()
			continue

		case sClass:
			j := wordEnd(p)
			if j == p {
				return finish(tokError)
			}
			for byteAt(j) == ',' {
				k := wsEnd(j + 1)
				e := wordEnd(k)
				if e == k {
					break
				}
				j = e
			}
			emit(tokClassEntityIDs, p, j)
			pop()
			push(sClassStyle)
			continue

		case sClassStyle:
			emit(tokStyleClass, p, eol(p))
			pop()
			continue

		case sStyle:
			j := p
			for j < n && (jsstr.IsWord(rune(src[j])) || src[j] == ',') {
				j++
			}
			e := wsEnd(j)
			if j == p || e == j {
				return finish(tokError)
			}
			emit(tokStyleIDs, p, e)
			pop()
			push(sStyleDefStyles)
			continue

		case sStyleDefStyles:
			emit(tokStyleDefStyleOpts, p, eol(p))
			pop()
			continue

		case sNote:
			if word("left of", p) && !isWordAt(p+7) {
				emit(tokLeftOf, p, p+7)
				pop()
				push(sNoteID)
				continue
			}
			if word("right of", p) && !isWordAt(p+8) {
				emit(tokRightOf, p, p+8)
				pop()
				push(sNoteID)
				continue
			}
			if c == '"' {
				p++
				pop()
				push(sFloatingNote)
				continue
			}
			return finish(tokError)

		case sNoteID:
			q := wsEnd(p)
			j := q
			for j < n {
				r, sz := runeAt(j)
				if r == ':' || r == '-' || jsstr.IsSpace(r) {
					break
				}
				j += sz
			}
			if j == q {
				return finish(tokError)
			}
			if emitID(p, j) {
				pop()
				push(sNoteText)
			}
			continue

		case sNoteText:
			q := wsEnd(p)
			if byteAt(q) == ':' {
				j := q + 1
				for j < n {
					d := src[j]
					if d == ':' || d == '\n' || d == ';' {
						break
					}
					j++
				}
				if j > q+1 {
					emitText(tokNoteText, jsstr.Trim(jsstr.From(src[p:j], 2)), p, j)
					pop()
					continue
				}
			}
			k := -1
			if p < n {
				if rel := strings.IndexByte(src[p:], '\n'); rel != -1 {
					k = p + rel
				}
			}
			e := -1
			for k != -1 {
				e = wsEnd(k)
				if word("end note", e) && !isWordAt(e+8) {
					break
				}
				if e < n {
					if rel := strings.IndexByte(src[e:], '\n'); rel != -1 {
						k = e + rel
					} else {
						k = -1
					}
				} else {
					k = -1
				}
			}
			if k == -1 {
				return finish(tokError)
			}
			emitText(tokNoteText, jsstr.Trim(src[p:e]), p, e+8)
			pop()
			continue

		case sFloatingNote:
			q := wsEnd(p)
			if word("as", q) {
				emit(tokAs, p, wsEnd(q+2))
				pop()
				push(sFloatingNoteID)
				continue
			}
			if c == '"' {
				p++
				continue
			}
			closeIdx := strings.IndexByte(src[p:], '"')
			if closeIdx == -1 {
				emit(tokNoteText, p, n)
			} else {
				emit(tokNoteText, p, p+closeIdx)
			}
			continue

		case sFloatingNoteID:
			if emitID(p, eol(p)) {
				pop()
			}
			continue
		}
	}
}
