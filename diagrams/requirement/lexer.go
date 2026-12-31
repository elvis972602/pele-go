package requirement

import (
	"regexp"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type tokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	stateInitial = iota
	stateString
	stateStyle
	stateAccTitle
	stateAccDescr
	stateAccDescrMultiline
)

var (
	reAccTitle   = jsstr.Regexp(`(?i)^accTitle\s*:\s*`)
	reAccDescr   = jsstr.Regexp(`(?i)^accDescr\s*:\s*`)
	reAccDescrML = jsstr.Regexp(`(?i)^accDescr\s*\{\s*`)
	reDirection  = jsstr.Regexp(`(?i)direction\s+(?:(TB)|(BT)|(RL)|LR)`)
	reLineEnd    = jsstr.Regexp("[\n\r\u2028\u2029]")
)

const longestKeyword = 22

var stopChars = func() [128]bool {
	var t [128]bool
	for _, ch := range ":,\r\n{<>-=" {
		t[ch] = true
	}
	return t
}()

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func isLineEndByte(c byte) bool {
	return c == '\n' || c == '\r'
}

func isLineEndAt(src string, p int) bool {
	c := src[p]
	if isLineEndByte(c) {
		return true
	}
	// UTF-8 for \u2028 (E2 80 A8) and \u2029 (E2 80 A9)
	return c == 0xe2 && p+2 < len(src) && src[p+1] == 0x80 && (src[p+2] == 0xa8 || src[p+2] == 0xa9)
}

func tokenize(src string) tokens {
	n := len(src)
	var out tokens
	var stack []int
	state := stateInitial
	p := 0

	var dirStarts [4][]int
	var dirEnds [4][]int
	var dirSeen [4]int
	anyDir := false
	lineEnd := -1

	for _, m := range reDirection.FindAllStringSubmatchIndex(src, -1) {
		kind := 3
		if m[2] >= 0 {
			kind = 0
		} else if m[4] >= 0 {
			kind = 1
		} else if m[6] >= 0 {
			kind = 2
		}
		dirStarts[kind] = append(dirStarts[kind], m[0])
		dirEnds[kind] = append(dirEnds[kind], m[1])
		anyDir = true
	}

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
	matchAt := func(re *regexp.Regexp, q int) int {
		loc := re.FindStringIndex(src[q:])
		if loc == nil {
			return -1
		}
		return q + loc[1]
	}
	lineBreak := func(q int) int {
		e := strings.IndexByte(src[q:], '\n')
		if e == -1 {
			return n
		}
		return q + e
	}

	direction := func() bool {
		if lineEnd < p {
			loc := reLineEnd.FindStringIndex(src[p:])
			if loc == nil {
				lineEnd = n
			} else {
				lineEnd = p + loc[0]
			}
			for k := 0; k < 4; k++ {
				list := dirStarts[k]
				j := dirSeen[k]
				for j < len(list) && list[j] <= lineEnd {
					j++
				}
				dirSeen[k] = j
			}
		}
		for k := 0; k < 4; k++ {
			j := dirSeen[k] - 1
			if j >= 0 && dirStarts[k][j] >= p {
				emit(tDirectionTB+k, p, lineBreak(dirEnds[k][j]))
				return true
			}
		}
		return false
	}

	initial := func(c byte) bool {
		lower := c | 32
		if w := jsstr.SpaceAt(src, p+5); lower == 't' && w > 0 && strings.EqualFold(src[p+1:p+5], "itle") {
			from := p + 5 + w
			q := from
			for q < n {
				d := src[q]
				if d == '#' || d == '\n' || d == ';' {
					break
				}
				q++
			}
			if q > from {
				emit(tTitle, p, q)
				return true
			}
		}
		if lower == 'a' && p+2 < n && (src[p+1]|32) == 'c' && (src[p+2]|32) == 'c' {
			if e := matchAt(reAccTitle, p); e >= 0 {
				push(stateAccTitle)
				emit(tAccTitle, p, e)
				return true
			}
			if e := matchAt(reAccDescr, p); e >= 0 {
				push(stateAccDescr)
				emit(tAccDescr, p, e)
				return true
			}
			if e := matchAt(reAccDescrML, p); e >= 0 {
				push(stateAccDescrMultiline)
				p = e
				return true
			}
		}
		if anyDir && !isLineEndAt(src, p) && direction() {
			return true
		}
		if c == '\n' || (c == '\r' && p+1 < n && src[p+1] == '\n') {
			q := p
			for q < n {
				d := src[q]
				if d == '\n' {
					q++
				} else if d == '\r' && q+1 < n && src[q+1] == '\n' {
					q += 2
				} else {
					break
				}
			}
			emit(tNewline, p, q)
			return true
		}
		if q := jsstr.SkipSpace(src, p); q > p {
			p = q
			return true
		}
		if c == '#' || c == '%' {
			p = lineBreak(p)
			return true
		}
		if isWordByte(c) {
			q := p + 1
			for q < n && isWordByte(src[q]) {
				q++
			}
			if q-p <= longestKeyword {
				if kw, ok := keywords[strings.ToLower(src[p:q])]; ok {
					if kw == tStyle || kw == tClassDef || kw == tClass {
						push(stateStyle)
					}
					emit(kw, p, q)
					return true
				}
			}
			for q < n {
				d := src[q]
				if d < 128 && stopChars[d] {
					break
				}
				q++
			}
			out.types = append(out.types, tUnqString)
			out.texts = append(out.texts, jsstr.Trim(src[p:q]))
			out.starts = append(out.starts, p)
			p = q
			return true
		}
		switch c {
		case '{':
			emit(tStructStart, p, p+1)
			return true
		case '}':
			emit(tStructStop, p, p+1)
			return true
		case ':':
			if p+2 < n && src[p+1] == ':' && src[p+2] == ':' {
				emit(tStyleSeparator, p, p+3)
			} else {
				emit(tColonSep, p, p+1)
			}
			return true
		case '<':
			if p+1 >= n || src[p+1] != '-' {
				return false
			}
			emit(tEndArrowL, p, p+2)
			return true
		case '-':
			if p+1 < n && src[p+1] == '>' {
				emit(tEndArrowR, p, p+2)
			} else {
				emit(tLine, p, p+1)
			}
			return true
		case '"':
			push(stateString)
			p++
			return true
		case ',':
			emit(tComma, p, p+1)
			return true
		}
		return false
	}

	style := func(c byte) bool {
		if isWordByte(c) {
			q := p + 1
			for q < n && isWordByte(src[q]) {
				q++
			}
			emit(tAlpha, p, q)
			return true
		}
		switch c {
		case ':':
			emit(tColon, p, p+1)
			return true
		case ';':
			emit(tSemicolon, p, p+1)
			return true
		case '%':
			emit(tPercent, p, p+1)
			return true
		case '-':
			emit(tMinus, p, p+1)
			return true
		case '#':
			emit(tBrkt, p, p+1)
			return true
		case ' ':
			p++
			return true
		case '"':
			push(stateString)
			p++
			return true
		case '\n':
			pop()
			p++
			return true
		case ',':
			emit(tComma, p, p+1)
			return true
		}
		return false
	}

	for p < n {
		c := src[p]
		ok := true
		switch state {
		case stateInitial:
			ok = initial(c)
		case stateStyle:
			ok = style(c)
		case stateString:
			if c == '"' {
				pop()
				p++
			} else {
				e := strings.IndexByte(src[p:], '"')
				if e == -1 {
					emit(tQString, p, n)
				} else {
					emit(tQString, p, p+e)
				}
			}
		case stateAccTitle:
			pop()
			emit(tAccTitleValue, p, lineBreak(p))
		case stateAccDescr:
			pop()
			emit(tAccDescrValue, p, lineBreak(p))
		case stateAccDescrMultiline:
			if c == '}' {
				pop()
				p++
			} else {
				e := strings.IndexByte(src[p:], '}')
				if e == -1 {
					emit(tAccDescrMultilineValue, p, n)
				} else {
					emit(tAccDescrMultilineValue, p, p+e)
				}
			}
		}
		if !ok {
			out.types = append(out.types, tError)
			out.texts = append(out.texts, "")
			out.starts = append(out.starts, p)
			return out
		}
	}

	last := -1
	switch state {
	case stateInitial:
		last = tEOF
	case stateString:
		last = tQString
	case stateAccTitle:
		last = tAccTitleValue
	case stateAccDescr:
		last = tAccDescrValue
	case stateAccDescrMultiline:
		last = tAccDescrMultilineValue
	}
	if last != -1 {
		emit(last, n, n)
	}
	emit(tEnd, n, n)
	return out
}
