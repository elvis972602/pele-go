package xychart

import (
	"github.com/elvis972602/pele-go/internal/jsstr"
	"strings"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
)

const (
	tEND = iota
	tERROR
	tNEWLINE
	tTitle
	tAccTitle
	tAccTitleValue
	tAccDescr
	tAccDescrValue
	tAccDescrMultilineValue
	tXYCHART
	tChartOrientation
	tXAxis
	tYAxis
	tArrowDelimiter
	tLINE
	tBAR
	tNumberWithDecimal
	tSquareBracesStart
	tSquareBracesEnd
	tSTR
	tALPHA
	tCOLON
	tPLUS
	tCOMMA
	tEQUALS
	tMULT
	tBRKT
	tUNDERSCORE
	tDOT
	tAMP
	tMINUS
	tNUM
	tSEMI
	tEOF
)

var tokenNames = []string{
	"$end",
	"INVALID",
	"NEWLINE",
	"title",
	"acc_title",
	"acc_title_value",
	"acc_descr",
	"acc_descr_value",
	"acc_descr_multiline_value",
	"XYCHART",
	"CHART_ORIENTATION",
	"X_AXIS",
	"Y_AXIS",
	"ARROW_DELIMITER",
	"LINE",
	"BAR",
	"NUMBER_WITH_DECIMAL",
	"SQUARE_BRACES_START",
	"SQUARE_BRACES_END",
	"STR",
	"ALPHA",
	"COLON",
	"PLUS",
	"COMMA",
	"EQUALS",
	"MULT",
	"BRKT",
	"UNDERSCORE",
	"DOT",
	"AMP",
	"MINUS",
	"NUM",
	"SEMI",
	"EOF",
}

const (
	sINITIAL = iota
	sAxisData
	sAxisBandData
	sData
	sDataInner
	sString
	sAccTitle
	sAccDescr
	sAccDescrMultiline
)

var atEnd = []int{
	tEOF, tEOF, tEOF, tEOF, tEOF, tSTR, tAccTitleValue, tAccDescrValue, tAccDescrMultilineValue,
}

var brokenRule = "`)" +
	strings.Repeat(" ", 36) +
	"{ this.pushstate(md_string); }\n<md_string>(?:(?!`\").)+" +
	strings.Repeat(" ", 18) +
	"{ return md_str; }\n<md_string>(?:`"

var singleChar [128]byte

func init() {
	singleChar[':'] = tCOLON
	singleChar['+'] = tPLUS
	singleChar[','] = tCOMMA
	singleChar['='] = tEQUALS
	singleChar['*'] = tMULT
	singleChar['#'] = tBRKT
	singleChar['_'] = tUNDERSCORE
	singleChar['.'] = tDOT
	singleChar['&'] = tAMP
	singleChar['-'] = tMINUS
	singleChar[';'] = tSEMI
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }
func isLetterByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isWordByte(c byte) bool { return isLetterByte(c) || isDigitByte(c) || c == '_' }

func tokenize(src string) common.ScanTokens {
	n := len(src)
	var out common.ScanTokens
	var stack []int
	state := sINITIAL
	p := 0

	emit := func(typ, s, e int) {
		out.Types = append(out.Types, typ)
		out.Texts = append(out.Texts, src[s:e])
		out.Starts = append(out.Starts, s)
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
	run := func(q int) int {
		q = jsstr.SkipSpace(src, q)
		return q
	}
	digits := func(q int) int {
		for q < n && isDigitByte(src[q]) {
			q++
		}
		return q
	}
	charAt := func(idx int) byte {
		if idx >= 0 && idx < n {
			return src[idx]
		}
		return 0
	}
	keyword := func(word string) bool {
		return common.WordAt(src, p, word) && (p+len(word) >= n || !isWordByte(src[p+len(word)]))
	}

	for p < n {
		c := src[p]

		if state == sString {
			if c == '"' {
				p++
				pop()
			} else {
				e := strings.IndexByte(src[p:], '"')
				if e == -1 {
					emit(tSTR, p, n)
				} else {
					emit(tSTR, p, p+e)
				}
			}
			continue
		}
		if state == sAccTitle || state == sAccDescr {
			emit(atEnd[state], p, lineEnd(p))
			pop()
			continue
		}
		if state == sAccDescrMultiline {
			if c == '}' {
				p++
				pop()
			} else {
				e := strings.IndexByte(src[p:], '}')
				if e == -1 {
					emit(tAccDescrMultilineValue, p, n)
				} else {
					emit(tAccDescrMultilineValue, p, p+e)
				}
			}
			continue
		}

		next := charAt(p + 1)
		if c == '%' && next == '%' {
			p = lineEnd(p + 2)
			continue
		}
		if c == '\n' || c == '\r' {
			if (state == sAxisData || state == sData) && (c == '\n' || next == '\n') {
				if c == '\n' {
					emit(tNEWLINE, p, p+1)
				} else {
					emit(tNEWLINE, p, p+2)
				}
				pop()
				continue
			}
			e := p + 1
			for e < n && (src[e] == '\n' || src[e] == '\r') {
				e++
			}
			emit(tNEWLINE, p, e)
			continue
		}

		switch c | 32 {
		case 't':
			if keyword("title") {
				emit(tTitle, p, p+5)
				continue
			}
		case 'a':
			if common.WordAt(src, p, "acc") {
				descr := common.WordAt(src, p+3, "descr")
				if descr || common.WordAt(src, p+3, "title") {
					k := run(p + 8)
					d := charAt(k)
					if d == ':' {
						if descr {
							emit(tAccDescr, p, run(k+1))
							push(sAccDescr)
						} else {
							emit(tAccTitle, p, run(k+1))
							push(sAccTitle)
						}
						continue
					}
					if d == '{' && descr {
						p = run(k + 1)
						push(sAccDescrMultiline)
						continue
					}
				}
			}
		case 'x':
			if keyword("xychart-beta") {
				emit(tXYCHART, p, p+12)
				continue
			}
			if keyword("xychart") {
				emit(tXYCHART, p, p+7)
				continue
			}
			if keyword("x-axis") {
				emit(tXAxis, p, p+6)
				push(sAxisData)
				continue
			}
		case 'y':
			if keyword("y-axis") {
				emit(tYAxis, p, p+6)
				push(sAxisData)
				continue
			}
		case 'v':
			if common.WordAt(src, p, "vertical") {
				emit(tChartOrientation, p, p+8)
				continue
			}
		case 'h':
			if common.WordAt(src, p, "horizontal") {
				emit(tChartOrientation, p, p+10)
				continue
			}
		case 'l':
			if keyword("line") {
				emit(tLINE, p, p+4)
				push(sData)
				continue
			}
		case 'b':
			if keyword("bar") {
				emit(tBAR, p, p+3)
				push(sData)
				continue
			}
		}

		if c == '[' {
			if state == sAxisData {
				push(sAxisBandData)
			} else if state == sData {
				push(sDataInner)
			}
			emit(tSquareBracesStart, p, p+1)
			continue
		}
		if c == ']' {
			if state == sDataInner || state == sAxisBandData {
				pop()
			}
			emit(tSquareBracesEnd, p, p+1)
			continue
		}
		if state == sAxisData && c == '-' && next == '-' && charAt(p+2) == '>' {
			emit(tArrowDelimiter, p, p+3)
			continue
		}
		if state == sAxisData || state == sDataInner {
			q := p
			if c == '+' || c == '-' {
				q = p + 1
			}
			d := charAt(q)
			e := -1
			if isDigitByte(d) {
				e = digits(q + 1)
				if charAt(e) == '.' && isDigitByte(charAt(e+1)) {
					e = digits(e + 2)
				}
			} else if d == '.' && isDigitByte(charAt(q+1)) {
				e = digits(q + 2)
			}
			if e != -1 {
				emit(tNumberWithDecimal, p, e)
				continue
			}
		}
		if c == '`' && common.WordAt(src, p, brokenRule) {
			p += len(brokenRule)
			pop()
			continue
		}
		if c == '"' {
			p++
			push(sString)
			continue
		}
		if isLetterByte(c) {
			e := p + 1
			for e < n && isLetterByte(src[e]) {
				e++
			}
			emit(tALPHA, p, e)
			continue
		}
		if isDigitByte(c) {
			emit(tNUM, p, digits(p+1))
			continue
		}
		if jsstr.SpaceAt(src, p) > 0 {
			p = run(p)
			continue
		}
		if c < 128 && singleChar[c] != 0 {
			emit(int(singleChar[c]), p, p+1)
			continue
		}
		break
	}

	if p < n {
		out.Types = append(out.Types, tERROR)
		out.Texts = append(out.Texts, "")
		out.Starts = append(out.Starts, p)
		return out
	}
	out.Types = append(out.Types, atEnd[state], tEND)
	out.Texts = append(out.Texts, "", "")
	out.Starts = append(out.Starts, n, n)
	return out
}
