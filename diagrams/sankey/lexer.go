package sankey

import (
	"strings"
	"unicode/utf8"
)

const (
	tEND = iota
	tSTUCK
	tSANKEY
	tNEWLINE
	tCOMMA
	tDQUOTE
	tNonEscapedText
	tEscapedText
	tEOF
)

var tokenNames = []string{
	"$end",
	"STUCK",
	"SANKEY",
	"NEWLINE",
	"COMMA",
	"DQUOTE",
	"NON_ESCAPED_TEXT",
	"ESCAPED_TEXT",
	"EOF",
}

type tokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	sINITIAL = iota
	sCSV
	sEscapedText
)

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func isTextData(c rune) bool {
	return (c >= 32 && c <= 126 && c != '"' && c != ',') ||
		(c >= 0xa0 && c <= 0xd7ff) ||
		(c >= 0xe000 && c <= 0xfffd) ||
		(c >= 0x10000 && c <= 0x10ffff)
}

func tokenize(src string) tokens {
	n := len(src)
	var out tokens
	var stack []int
	state := sINITIAL
	p := 0

	emit := func(typ, s, e int) {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, src[s:e])
		out.starts = append(out.starts, s)
		p = e
	}
	keyword := func(word string) bool {
		if p+len(word) > n {
			return false
		}
		if strings.ToLower(src[p:p+len(word)]) != word {
			return false
		}
		return p+len(word) >= n || !isWordByte(src[p+len(word)])
	}

	for p < n {
		c := src[p]
		start := p
		q := p
		if state == sEscapedText {
			if c == '"' && (p+1 >= n || src[p+1] != '"') {
				if len(stack) > 0 {
					state = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
				}
				emit(tDQUOTE, p, p+1)
				continue
			}
			for q < n {
				d, sz := utf8.DecodeRuneInString(src[q:])
				if isTextData(d) || d == ',' || d == '\r' || d == '\n' {
					q += sz
				} else if d == '"' && q+1 < n && src[q+1] == '"' {
					q += 2
				} else {
					break
				}
			}
			emit(tEscapedText, p, q)
		} else {
			if state == sINITIAL && (c|32) == 's' {
				length := 0
				if keyword("sankey-beta") {
					length = 11
				} else if keyword("sankey") {
					length = 6
				}
				if length > 0 {
					stack = append(stack, state)
					state = sCSV
					emit(tSANKEY, p, p+length)
					continue
				}
			}
			if c == '\n' || (c == '\r' && p+1 < n && src[p+1] == '\n') {
				if c == '\n' {
					emit(tNEWLINE, p, p+1)
				} else {
					emit(tNEWLINE, p, p+2)
				}
				continue
			}
			if c == ',' {
				emit(tCOMMA, p, p+1)
				continue
			}
			if c == '"' {
				stack = append(stack, state)
				state = sEscapedText
				emit(tDQUOTE, p, p+1)
				continue
			}
			for q < n {
				d, sz := utf8.DecodeRuneInString(src[q:])
				if !isTextData(d) {
					break
				}
				q += sz
			}
			emit(tNonEscapedText, p, q)
		}
		if q == start {
			emit(tSTUCK, p, p)
			return out
		}
	}

	if state == sEscapedText {
		emit(tEscapedText, n, n)
	} else {
		emit(tEOF, n, n)
	}
	emit(tEND, n, n)
	return out
}
