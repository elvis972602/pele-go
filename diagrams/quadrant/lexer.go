package quadrant

import (
	"github.com/elvis972602/pele-go/internal/jsstr"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
)

type tokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	sINITIAL = iota
	sTitle
	sAccTitle
	sAccDescr
	sAccDescrMultiline
	sString
	sMdString
	sClassName
	sPointStart
	sPointX
	sPointY
)

var atEnd = [...]int{tEOF, tTitleValue, tAccTitleValue, tAccDescrValue, tAccDescrMultilineValue, tSTR}

var singleTok [128]int

func init() {
	pairs := []struct {
		chars string
		typ   int
	}{
		{":", tCOLON},
		{"+", tPLUS},
		{",", tCOMMA},
		{"=", tEQUALS},
		{"*", tMULT},
		{"#", tBRKT},
		{"_", tUNDERSCORE},
		{".", tDOT},
		{"&", tAMP},
		{"-", tMINUS},
		{" \t\v\f", tSPACE},
		{";", tSEMI},
		{"!$%'`?\\/", tPUNCTUATION},
	}
	for _, p := range pairs {
		for k := 0; k < len(p.chars); k++ {
			singleTok[p.chars[k]] = p.typ
		}
	}
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isWord(c byte) bool   { return isLetter(c) || isDigit(c) || c == '_' }

func tokenize(src string) tokens {
	n := len(src)
	var tok tokens
	var stack []int
	state := sINITIAL
	p := 0
	spaceFrom, spaceTo := 0, 0
	dashFrom, dashTo := 0, 0
	wsFrom, wsTo := 0, 0
	gapFrom, gapTo := 0, 0

	emit := func(typ, s, e int) {
		tok.types = append(tok.types, typ)
		tok.texts = append(tok.texts, src[s:e])
		tok.starts = append(tok.starts, s)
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
	lineEnd := func(q int) int {
		e := strings.IndexByte(src[q:], '\n')
		if e == -1 {
			return n
		}
		return q + e
	}
	spaces := func(q int) int {
		for q < n && src[q] == ' ' {
			q++
		}
		return q
	}
	run := func(q int) int {
		q = jsstr.SkipSpace(src, q)
		return q
	}
	coordinate := func(q int) int {
		if q >= n {
			return -1
		}
		c := src[q]
		if c == '1' {
			return q + 1
		}
		if c != '0' {
			return -1
		}
		e := q + 1
		// Upstream takes any one character here for the decimal point.
		if r, w := utf8.DecodeRuneInString(src[e:]); e+w < n && !jsstr.IsLineEnd(r) && isDigit(src[e+w]) {
			e += w + 1
			for e < n && isDigit(src[e]) {
				e++
			}
		}
		return e
	}

lexing:
	for p < n {
		c := src[p]
		var next byte
		if p+1 < n {
			next = src[p+1]
		}

		switch state {
		case sINITIAL:
		case sTitle, sAccTitle, sAccDescr:
			emit(atEnd[state], p, lineEnd(p))
			pop()
			continue
		case sAccDescrMultiline:
			if c == '}' {
				p++
				pop()
			} else {
				e := strings.IndexByte(src[p:], '}')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tAccDescrMultilineValue, p, e)
			}
			continue
		case sString:
			if c == '"' {
				p++
				pop()
			} else {
				e := strings.IndexByte(src[p:], '"')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tSTR, p, e)
			}
			continue
		case sMdString:
			if c == '`' && next == '"' {
				p += 2
				pop()
				continue
			}
			if c != '`' && c != '"' {
				e := p + 1
				for e < n && src[e] != '`' && src[e] != '"' {
					e++
				}
				emit(tMdStr, p, e)
				continue
			}
			break lexing
		case sClassName:
			if isWord(c) {
				e := p + 1
				for e < n && isWord(src[e]) {
					e++
				}
				emit(tClassName, p, e)
				pop()
				continue
			}
			break lexing
		case sPointStart:
			e := coordinate(p)
			if e != -1 {
				emit(tPointX, p, e)
				push(sPointX)
				continue
			}
			k := run(p)
			if k < n && src[k] == ']' {
				p = spaces(k + 1)
				pop()
				continue
			}
			break lexing
		case sPointX:
			k := run(p)
			if k < n && src[k] == ',' {
				p = run(k + 1)
				state = sPointY
				continue
			}
			break lexing
		case sPointY:
			e := coordinate(p)
			if e != -1 {
				emit(tPointY, p, e)
				pop()
				continue
			}
			break lexing
		}

		if c == '%' && next == '%' {
			p = lineEnd(p + 2)
			continue
		}
		if c == '\n' || c == '\r' {
			e := p + 1
			for e < n && (src[e] == '\n' || src[e] == '\r') {
				e++
			}
			emit(tNEWLINE, p, e)
			continue
		}

		lower := c | 32
		if lower == 't' && common.WordAt(src, p, "title") && (p+5 >= n || !isWord(src[p+5])) {
			emit(tTitle, p, p+5)
			push(sTitle)
			continue
		}
		if lower == 'a' && common.WordAt(src, p, "acc") {
			descr := common.WordAt(src, p+3, "descr")
			if descr || common.WordAt(src, p+3, "title") {
				k := run(p + 8)
				var d byte
				if k < n {
					d = src[k]
				}
				if d == ':' {
					typ := tAccTitle
					st := sAccTitle
					if descr {
						typ = tAccDescr
						st = sAccDescr
					}
					emit(typ, p, run(k+1))
					push(st)
					continue
				}
				if d == '{' && descr {
					p = run(k + 1)
					push(sAccDescrMultiline)
					continue
				}
			}
		}

		j := p
		if c == ' ' {
			if p < spaceFrom || p >= spaceTo {
				spaceFrom = p
				spaceTo = spaces(p)
			}
			j = spaceTo
		}
		var d byte
		if j < n {
			d = src[j]
		}
		dl := d | 32
		typ := 0
		end := 0
		if dl == 'x' && common.WordAt(src, j, "x-axis") {
			typ = tXAxis
			end = j + 6
		} else if dl == 'y' && common.WordAt(src, j, "y-axis") {
			typ = tYAxis
			end = j + 6
		} else if d == '-' {
			if j < dashFrom || j >= dashTo {
				dashFrom = j
				dashTo = j
				for dashTo < n && src[dashTo] == '-' {
					dashTo++
				}
			}
			if dashTo-j >= 2 && dashTo < n && src[dashTo] == '>' {
				typ = tDELIMITER
				end = dashTo + 1
			}
		} else if dl == 'q' && common.WordAt(src, j, "quadrant") {
			if j+9 < n && src[j+8] == '-' && src[j+9] >= '1' && src[j+9] <= '4' {
				typ = tQuadrant1 + int(src[j+9]-'1')
				end = j + 10
			} else if common.WordAt(src, j+8, "chart") {
				typ = tQUADRANT
				end = j + 13
			}
		}
		if typ != 0 {
			emit(typ, p, spaces(end))
			continue
		}

		if lower == 'c' && common.WordAt(src, p, "classdef") && (p+8 >= n || !isWord(src[p+8])) {
			emit(tCLASSDEF, p, p+8)
			continue
		}
		if c == '"' {
			if next == '`' {
				p += 2
				push(sMdString)
			} else {
				p++
				push(sString)
			}
			continue
		}
		if c == ':' && next == ':' && p+2 < n && src[p+2] == ':' {
			p += 3
			push(sClassName)
			continue
		}
		if c == ':' || jsstr.SpaceAt(src, p) > 0 {
			k := p
			if c != ':' {
				if p < wsFrom || p >= wsTo {
					wsFrom = p
					wsTo = run(p)
				}
				k = wsTo
			}
			if k < n && src[k] == ':' {
				if k+1 < gapFrom || k+1 >= gapTo {
					gapFrom = k + 1
					gapTo = run(k + 1)
				}
				if gapTo < n && src[gapTo] == '[' {
					emit(tPointStart, p, run(gapTo+1))
					push(sPointStart)
					continue
				}
			}
		}

		if isLetter(c) {
			e := p + 1
			for e < n && isLetter(src[e]) {
				e++
			}
			emit(tALPHA, p, e)
			continue
		}
		if c >= 128 {
			e := p + 1
			for e < n && src[e] >= 128 {
				e++
			}
			emit(tUnicodeText, p, e)
			continue
		}
		if isDigit(c) {
			e := p + 1
			for e < n && isDigit(src[e]) {
				e++
			}
			emit(tNUM, p, e)
			continue
		}
		if c < 128 && singleTok[c] != 0 {
			emit(singleTok[c], p, p+1)
			continue
		}
		break
	}

	if p < n {
		tok.types = append(tok.types, tERROR)
		tok.texts = append(tok.texts, "")
		tok.starts = append(tok.starts, p)
		return tok
	}
	if state < len(atEnd) {
		tok.types = append(tok.types, atEnd[state])
		tok.texts = append(tok.texts, "")
		tok.starts = append(tok.starts, n)
	}
	tok.types = append(tok.types, tEND)
	tok.texts = append(tok.texts, "")
	tok.starts = append(tok.starts, n)
	return tok
}
