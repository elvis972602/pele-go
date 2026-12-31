package er

import (
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type tokenStream struct {
	types  []int
	texts  []string
	starts []int
}

const (
	stateInitial = iota
	stateBlock
	stateBlockBQ
	stateAccTitle
	stateAccDescr
	stateAccDescrMultiline
	stateStyle
)

const (
	clsText      uint8 = 1
	clsStyleText uint8 = 2
	clsAttrStart uint8 = 4
	clsAttrRest  uint8 = 8
)

var charClass = func() [128]uint8 {
	var t [128]uint8
	for c := 0; c < 128; c++ {
		word := (c >= 48 && c <= 57) || (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || c == 95
		letter := word && (c < 48 || c > 57)
		if word {
			t[c] |= clsText | clsStyleText | clsAttrRest
		}
		if letter {
			t[c] |= clsAttrStart
		}
	}
	for _, ch := range "-*" {
		t[ch] |= clsText | clsStyleText | clsAttrRest
	}
	t[46] |= clsText | clsAttrRest
	t[42] |= clsAttrStart
	for _, ch := range "[]()," {
		t[ch] |= clsAttrRest
	}
	return t
}()

func isAttr(r rune, kind uint8) bool {
	if r < 128 {
		return (charClass[r] & kind) != 0
	}
	return r >= 0xc0 || r == 0xb5
}

func runeAt(src string, q int) (rune, int) {
	if q < 0 || q >= len(src) {
		return -1, 0
	}
	if src[q] < utf8.RuneSelf {
		return rune(src[q]), 1
	}
	return utf8.DecodeRuneInString(src[q:])
}

func byteAt(src string, q int) int {
	if q < 0 || q >= len(src) {
		return -1
	}
	return int(src[q])
}

func matchAcc(src string, p int, keyword string, delim byte) int {
	n := len(src)
	if p+len(keyword) > n {
		return -1
	}
	for i := 0; i < len(keyword); i++ {
		c := src[p+i]
		k := keyword[i]
		if c != k && (c|32) != (k|32) {
			return -1
		}
	}
	q := p + len(keyword)
	for q < n {
		r, sz := runeAt(src, q)
		if !jsstr.IsSpace(r) {
			break
		}
		q += sz
	}
	if q >= n || src[q] != delim {
		return -1
	}
	q++
	for q < n {
		r, sz := runeAt(src, q)
		if !jsstr.IsSpace(r) {
			break
		}
		q += sz
	}
	return q
}

func findNextLineEnd(src string, q int) int {
	n := len(src)
	for q < n {
		if src[q] < utf8.RuneSelf {
			if src[q] == '\n' || src[q] == '\r' {
				return q
			}
			q++
			continue
		}
		r, sz := utf8.DecodeRuneInString(src[q:])
		if r == 0x2028 || r == 0x2029 {
			return q
		}
		q += sz
	}
	return n
}

func findDirWord(src string, from int) int {
	const word = "direction"
	n := len(src)
	for i := from; i+len(word) <= n; i++ {
		if (src[i] | 32) != 'd' {
			continue
		}
		ok := true
		for k := 1; k < len(word); k++ {
			if (src[i+k] | 32) != word[k] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// matchDirectionLine checks `.*direction\s+(TB|BT|RL|LR)[^\n]*` (case-insensitive) starting at p on the current line.
// In JS regex, `.` does not cross [\n\r\u2028\u2029], and greedy `.*` tries the rightmost match for each direction in order TB, BT, RL, LR.
func matchDirectionLine(src string, p, lineEnd int) (int, int) {
	n := len(src)
	dirs := [4][2]byte{{'t', 'b'}, {'b', 't'}, {'r', 'l'}, {'l', 'r'}}
	for idx, pair := range dirs {
		// The greedy `.*` finds the last "direction" on the line that a direction follows.
		for pos := lineEnd - 9; pos >= p; pos-- {
			if pos+9 > n {
				continue
			}
			if (src[pos] | 32) != 'd' {
				continue
			}
			const word = "direction"
			ok := true
			for k := 1; k < 9; k++ {
				if (src[pos+k] | 32) != word[k] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			q := pos + 9
			wsStart := q
			for q < n {
				r, sz := runeAt(src, q)
				if !jsstr.IsSpace(r) {
					break
				}
				q += sz
			}
			if q == wsStart || q+2 > n {
				continue
			}
			if (src[q]|32) == pair[0] && (src[q+1]|32) == pair[1] {
				end := q + 2
				for end < n && src[end] != '\n' {
					end++
				}
				return tokDirectionTB + idx, end
			}
		}
	}
	return -1, -1
}

func tokenize(src string) tokenStream {
	n := len(src)
	var types []int
	var texts []string
	var starts []int
	state := stateInitial
	p := 0
	dirNext := -2
	dirFailed := 0
	lineEnd := -1
	tildeNext := -2
	tildeLine := -1
	tildeLast := -1
	wsNext := -1

	emit := func(typ, s, e int) {
		types = append(types, typ)
		texts = append(texts, src[s:e])
		starts = append(starts, s)
		p = e
	}

	kw := func(word string) bool {
		if p+len(word) > n {
			return false
		}
		for i := 0; i < len(word); i++ {
			k := word[i]
			c := src[p+i]
			if c != k && (k < 'a' || k > 'z' || (c|32) != k) {
				return false
			}
		}
		return true
	}

	kwb := func(word string) bool {
		if !kw(word) {
			return false
		}
		if p+len(word) >= n {
			return true
		}
		return !jsstr.IsWord(rune(src[p+len(word)]))
	}

	lowerByte := func(q int) int {
		if q < 0 || q >= n {
			return -1
		}
		c := src[q]
		if c >= 'A' && c <= 'Z' {
			return int(c + 32)
		}
		return int(c)
	}

	digits := func(q int) int {
		for q < n && jsstr.IsDigit(rune(src[q])) {
			q++
		}
		return q
	}

	direction := func() bool {
		if dirNext == -1 {
			return false
		}
		if dirNext < p {
			dirNext = findDirWord(src, p)
			if dirNext == -1 {
				return false
			}
		}
		if p < dirFailed {
			return false
		}
		if lineEnd < p {
			lineEnd = findNextLineEnd(src, p)
		}
		if dirNext >= lineEnd {
			return false
		}
		tok, end := matchDirectionLine(src, p, lineEnd)
		if tok >= 0 {
			emit(tok, p, end)
			return true
		}
		dirFailed = lineEnd
		return false
	}

	quoted := func() {
		rel := strings.IndexByte(src[p+1:], '"')
		if rel == -1 {
			emit(tokChar, p, p+1)
			return
		}
		e := p + 1 + rel
		name := e > p+1
		for q := p + 1; name && q < e; q++ {
			c := src[q]
			if c == 37 || c == 92 || c == 13 || c == 10 || c == 11 || c == 8 {
				name = false
			}
		}
		if name {
			emit(tokEntityName, p, e+1)
		} else {
			emit(tokWord, p, e+1)
		}
	}

	number := func(c byte) {
		d := byteAt(src, p+1)
		if d == '+' && (c == '1' || c == '0') {
			if c == '1' {
				emit(tokOneOrMore, p, p+2)
			} else {
				emit(tokZeroOrMore, p, p+2)
			}
			return
		}
		q := digits(p + 1)
		if byteAt(src, q) == '.' && q+1 < n && jsstr.IsDigit(rune(src[q+1])) {
			emit(tokDecimalNum, p, digits(q+2))
			return
		}
		if c == '1' {
			r1, sz1 := runeAt(src, p+1)
			if sz1 > 0 && jsstr.IsSpace(r1) {
				r := p + 1 + sz1
				for r < n {
					rr, ssz := runeAt(src, r)
					if !jsstr.IsSpace(rr) {
						break
					}
					r += ssz
				}
				f := byteAt(src, r)
				if (f >= 0 && jsstr.IsWord(rune(f))) || f == '"' || f == '\'' {
					emit(tokOnlyOne, p, p+1)
					return
				}
			} else if d == '-' || d == '.' {
				f := byteAt(src, p+2)
				if f == '-' || f == '.' {
					emit(tokOnlyOne, p, p+1)
					return
				}
			}
			if d < 0 || !jsstr.IsWord(rune(d)) {
				emit(tokEntityOne, p, p+1)
				return
			}
		}
		emit(tokNum, p, q)
	}

	keyword := func(lc int) bool {
		d := byteAt(src, p+1)
		switch lc {
		case 'e':
			if kwb("erdiagram") {
				emit(tokErDiagram, p, p+9)
			} else if kwb("end") {
				e := p + 3
				for e < n {
					r, sz := runeAt(src, e)
					if !jsstr.IsSpace(r) {
						break
					}
					e += sz
				}
				emit(tokEndKw, p, e)
			} else {
				return false
			}
			return true
		case 's':
			if kwb("style") {
				state = stateStyle
				emit(tokStyle, p, p+5)
			} else if kwb("subgraph") {
				emit(tokSubgraph, p, p+8)
			} else {
				return false
			}
			return true
		case 'c':
			if kwb("classdef") {
				state = stateStyle
				emit(tokClassDef, p, p+8)
			} else if kwb("class") {
				emit(tokClass, p, p+5)
			} else {
				return false
			}
			return true
		case 'o':
			if kwb("one or zero") {
				emit(tokZeroOrOne, p, p+11)
			} else if kwb("one or more") || kwb("one or many") {
				emit(tokOneOrMore, p, p+11)
			} else if kwb("one") {
				emit(tokOnlyOne, p, p+3)
			} else if kwb("only one") {
				emit(tokOnlyOne, p, p+8)
			} else if d == '|' {
				emit(tokZeroOrOne, p, p+2)
			} else if d == '{' {
				emit(tokZeroOrMore, p, p+2)
			} else if kwb("optionally to") {
				emit(tokNonIdentifying, p, p+13)
			} else {
				return false
			}
			return true
		case 'z':
			if kwb("zero or one") {
				emit(tokZeroOrOne, p, p+11)
			} else if kwb("zero or more") || kwb("zero or many") {
				emit(tokZeroOrMore, p, p+12)
			} else {
				return false
			}
			return true
		case 'm':
			if kw("many(0)") {
				emit(tokZeroOrMore, p, p+7)
			} else if kw("many(1)") {
				emit(tokOneOrMore, p, p+7)
			} else if kwb("many") {
				emit(tokZeroOrMore, p, p+4)
			} else {
				return false
			}
			return true
		case 't':
			if !kwb("to") {
				return false
			}
			emit(tokIdentifying, p, p+2)
			return true
		case 'u':
			if d != '.' && d != '-' && d != '|' {
				return false
			}
			emit(tokMDParent, p, p+1)
			return true
		case '|':
			if lowerByte(p+1) == 'o' && (p+2 >= n || !jsstr.IsWord(rune(src[p+2]))) {
				emit(tokZeroOrOne, p, p+2)
			} else if d == '|' {
				emit(tokOnlyOne, p, p+2)
			} else if d == '{' {
				emit(tokOneOrMore, p, p+2)
			} else {
				return false
			}
			return true
		case '}':
			if lowerByte(p+1) == 'o' && (p+2 >= n || !jsstr.IsWord(rune(src[p+2]))) {
				emit(tokZeroOrMore, p, p+2)
			} else if d == '|' {
				emit(tokOneOrMore, p, p+2)
			} else {
				return false
			}
			return true
		case '.':
			if d != '.' && d != '-' {
				return false
			}
			emit(tokNonIdentifying, p, p+2)
			return true
		case '-':
			if d == '-' {
				emit(tokIdentifying, p, p+2)
			} else if d == '.' {
				emit(tokNonIdentifying, p, p+2)
			} else {
				return false
			}
			return true
		}
		return false
	}

	initial := func(c byte) {
		if (c == 'a' || c == 'A') && kw("acc") {
			if e := matchAcc(src, p, "accTitle", ':'); e >= 0 {
				state = stateAccTitle
				emit(tokAccTitle, p, e)
				return
			}
			if e := matchAcc(src, p, "accDescr", ':'); e >= 0 {
				state = stateAccDescr
				emit(tokAccDescr, p, e)
				return
			}
			if e := matchAcc(src, p, "accDescr", '{'); e >= 0 {
				state = stateAccDescrMultiline
				p = e
				return
			}
		}
		if direction() {
			return
		}

		switch c {
		case ' ', '\t', '\r':
			e := p + 1
			for e < n && (src[e] == ' ' || src[e] == '\t' || src[e] == '\r') {
				e++
			}
			p = e
			return
		case '\n':
			e := p + 1
			for e < n && src[e] == '\n' {
				e++
			}
			emit(tokNewline, p, e)
			return
		case '"':
			quoted()
			return
		case '{':
			state = stateBlock
			emit(tokBlockStart, p, p+1)
			return
		case '#':
			emit(tokBrkt, p, p+1)
			return
		case ',':
			emit(tokComma, p, p+1)
			return
		case ':':
			if byteAt(src, p+1) == ':' && byteAt(src, p+2) == ':' {
				emit(tokStyleSeparator, p, p+3)
			} else {
				emit(tokColon, p, p+1)
			}
			return
		case '[':
			emit(tokSQS, p, p+1)
			return
		case ']':
			emit(tokSQE, p, p+1)
			return
		}
		if jsstr.IsDigit(rune(c)) {
			number(c)
			return
		}
		lc := int(c)
		if c >= 'A' && c <= 'Z' {
			lc = int(c + 32)
		}
		if keyword(lc) {
			return
		}
		if c >= 128 || (charClass[c]&clsText) != 0 {
			e := p + 1
			for e < n && (src[e] >= 128 || (charClass[src[e]]&clsText) != 0) {
				e++
			}
			emit(tokUnicodeText, p, e)
			return
		}
		emit(tokChar, p, p+1)
	}

	generic := func() bool {
		if tildeNext == -1 {
			return false
		}
		if tildeNext < p {
			rel := strings.IndexByte(src[p:], '~')
			if rel == -1 {
				tildeNext = -1
				return false
			}
			tildeNext = p + rel
		}
		if wsNext < p {
			q := p
			for q < n {
				r, sz := runeAt(src, q)
				if jsstr.IsSpace(r) {
					break
				}
				q += sz
			}
			wsNext = q
		}
		if tildeNext >= wsNext {
			return false
		}
		if tildeLine < p {
			tildeLine = findNextLineEnd(src, p)
			tildeLast = strings.LastIndexByte(src[:tildeLine], '~')
		}
		if tildeLast <= tildeNext {
			return false
		}
		e := tildeLast + 1
		for e < n {
			r, sz := runeAt(src, e)
			if jsstr.IsSpace(r) {
				break
			}
			e += sz
		}
		emit(tokAttributeWord, p, e)
		return true
	}

	block := func() {
		r, sz := runeAt(src, p)
		if jsstr.IsSpace(r) {
			p += sz
			for p < n {
				rr, ssz := runeAt(src, p)
				if !jsstr.IsSpace(rr) {
					break
				}
				p += ssz
			}
			return
		}
		c := src[p]
		lc := c | 32
		if (lc == 'p' || lc == 'f' || lc == 'u') && (byteAt(src, p+1)|32) == 'k' && (p+2 >= n || !jsstr.IsWord(rune(src[p+2]))) {
			emit(tokAttributeKey, p, p+2)
			return
		}
		if generic() {
			return
		}
		if isAttr(r, clsAttrStart) {
			e := p + sz
			for e < n {
				rr, ssz := runeAt(src, e)
				if !isAttr(rr, clsAttrRest) {
					break
				}
				e += ssz
			}
			emit(tokAttributeWord, p, e)
			return
		}
		if c == '`' {
			state = stateBlockBQ
			p++
			return
		}
		if c == '"' {
			if rel := strings.IndexByte(src[p+1:], '"'); rel != -1 {
				emit(tokComment, p, p+1+rel+1)
				return
			}
		} else if c == '}' {
			state = stateInitial
			emit(tokBlockStop, p, p+1)
			return
		}
		emit(tokChar, p, p+sz)
	}

	for p < n {
		c := src[p]
		switch state {
		case stateInitial:
			initial(c)

		case stateBlock:
			block()

		case stateBlockBQ:
			if c == '`' {
				state = stateBlock
				p++
			} else {
				rel := strings.IndexByte(src[p:], '`')
				e := n
				if rel != -1 {
					e = p + rel
				}
				emit(tokAttributeWord, p, e)
			}

		case stateAccTitle, stateAccDescr:
			rel := strings.IndexByte(src[p:], '\n')
			e := n
			if rel != -1 {
				e = p + rel
			}
			if state == stateAccTitle {
				emit(tokAccTitleValue, p, e)
			} else {
				emit(tokAccDescrValue, p, e)
			}
			state = stateInitial

		case stateAccDescrMultiline:
			if c == '}' {
				state = stateInitial
				p++
			} else {
				rel := strings.IndexByte(src[p:], '}')
				e := n
				if rel != -1 {
					e = p + rel
				}
				emit(tokAccDescrMultilineValue, p, e)
			}

		case stateStyle:
			if c == '\n' {
				e := p + 1
				for e < n && src[e] == '\n' {
					e++
				}
				state = stateInitial
				emit(tokNewline, p, e)
			} else {
				r, sz := runeAt(src, p)
				if jsstr.IsSpace(r) {
					p += sz
					for p < n {
						rr, ssz := runeAt(src, p)
						if !jsstr.IsSpace(rr) {
							break
						}
						p += ssz
					}
				} else if c == ':' {
					emit(tokColon, p, p+1)
				} else if c == ',' {
					emit(tokComma, p, p+1)
				} else if c == '#' {
					emit(tokBrkt, p, p+1)
				} else if c == ';' {
					emit(tokSemi, p, p+1)
				} else if c >= 128 || (charClass[c]&clsStyleText) != 0 {
					e := p + 1
					for e < n && (src[e] >= 128 || (charClass[src[e]]&clsStyleText) != 0) {
						e++
					}
					emit(tokStyleText, p, e)
				} else {
					types = append(types, tokError)
					texts = append(texts, "")
					starts = append(starts, p)
					return tokenStream{types: types, texts: texts, starts: starts}
				}
			}
		}
	}

	last := -1
	switch state {
	case stateInitial:
		last = tokEOF
	case stateAccTitle:
		last = tokAccTitleValue
	case stateAccDescr:
		last = tokAccDescrValue
	case stateAccDescrMultiline:
		last = tokAccDescrMultilineValue
	}
	if last != -1 {
		types = append(types, last)
		texts = append(texts, "")
		starts = append(starts, n)
	}
	types = append(types, tokEnd)
	texts = append(texts, "")
	starts = append(starts, n)
	return tokenStream{types: types, texts: texts, starts: starts}
}
