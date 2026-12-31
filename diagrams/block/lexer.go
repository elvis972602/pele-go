package block

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type tokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	sInitial = iota
	sString
	sMdString
	sNode
	sBlockArrow
	sArrowDir
	sLLabel
	sClassDef
	sClassDefID
	sClass
	sClassStyle
	sStyleStmnt
	sStyleDefinition
	sAccTitle
	sAccDescr
	sAccDescrMultiline
)

var arrowDirections = [...]string{"right", "left", "x", "y", "up", "down"}

var idStop [128]bool

func init() {
	for _, c := range []byte{9, 10, 11, 12, 13, 32, 40, 41, 45, 58, 60, 61, 62, 91, 123, 125} {
		idStop[c] = true
	}
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func tokenize(src string) tokens {
	n := len(src)
	var out tokens
	var stack []int
	state := sInitial
	p := 0

	charAt := func(q int) byte {
		if q >= 0 && q < n {
			return src[q]
		}
		return 0
	}
	put := func(typ int, text string, end int) bool {
		out.types = append(out.types, typ)
		out.texts = append(out.texts, text)
		out.starts = append(out.starts, p)
		p = end
		return true
	}
	emit := func(typ, end int) bool {
		return put(typ, src[p:end], end)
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
	ws := func(q int) int {
		q = jsstr.SkipSpace(src, q)
		return q
	}
	digits := func(q int) int {
		for q < n {
			c := src[q]
			if c < '0' || c > '9' {
				break
			}
			q++
		}
		return q
	}
	word := func(q int) int {
		for q < n && isWordByte(src[q]) {
			q++
		}
		return q
	}
	keyword := func(text string) bool {
		return strings.HasPrefix(src[p:], text) && !isWordByte(charAt(p+len(text)))
	}
	quote := func() bool {
		if charAt(p+1) == '`' {
			push(sMdString)
			p += 2
		} else {
			push(sString)
			p++
		}
		return true
	}
	dotted := func(q int) int {
		if charAt(q) != '.' {
			return -1
		}
		for {
			q++
			if charAt(q) != '.' {
				break
			}
		}
		if charAt(q) != '-' {
			return -1
		}
		c := charAt(q + 1)
		if c == 'x' || c == 'o' || c == '>' {
			return q + 2
		}
		return q + 1
	}
	linkEnd := func(q int) int {
		c := charAt(q)
		if c == 'x' || c == 'o' || c == '<' {
			q++
		}
		line := charAt(q)
		if line == '.' {
			return dotted(q)
		}
		if line != '-' && line != '=' {
			return -1
		}
		k := q + 1
		for charAt(k) == line {
			k++
		}
		if k-q == 1 {
			if line == '-' {
				return dotted(k)
			}
			return -1
		}
		head := charAt(k)
		if head == 'x' || head == 'o' || head == '>' {
			return k + 1
		}
		if k-q >= 3 {
			return k
		}
		return -1
	}
	matchLink := func() bool {
		e := linkEnd(p)
		if e >= 0 {
			return emit(tokLINK, ws(e))
		}
		q := p
		if charAt(p) == '<' {
			q = p + 1
		}
		a := charAt(q)
		b := charAt(q + 1)
		if (a == '-' && (b == '-' || b == '.')) || (a == '=' && b == '=') {
			push(sLLabel)
			return emit(tokStartLink, ws(q+2))
		}
		return false
	}
	lineState := func(typ int) bool {
		e := strings.IndexByte(src[p:], '\n')
		if e == -1 {
			e = n
		} else {
			e += p
		}
		pop()
		return emit(typ, e)
	}
	idList := func(typ, next int) bool {
		k := word(p)
		if k == p {
			return false
		}
		for charAt(k) == ',' {
			from := ws(k + 1)
			to := word(from)
			if to == from {
				break
			}
			k = to
		}
		state = next
		return emit(typ, k)
	}

	initial := func(c byte) bool {
		if jsstr.SpaceAt(src, p) > 0 {
			p = ws(p)
			return true
		}
		switch c {
		case 'b':
			if strings.HasPrefix(src[p:], "block") {
				if keyword("block-beta") {
					return emit(tokKEY, p+10)
				}
				if charAt(p+5) == ':' {
					return emit(tokIDBlock, p+6)
				}
				if !isWordByte(charAt(p + 5)) {
					return emit(tokKEY, p+5)
				}
			}
		case 'c':
			if strings.HasPrefix(src[p:], "columns") {
				q := ws(p + 7)
				if q > p+7 {
					if strings.HasPrefix(src[q:], "auto") && !isWordByte(charAt(q+4)) {
						return put(tokCOLUMNS, "-1", q+4)
					}
					e := digits(q)
					if e > q {
						return put(tokCOLUMNS, src[q:e], e)
					}
				}
			} else if strings.HasPrefix(src[p:], "class") {
				def := strings.HasPrefix(src[p+5:], "Def")
				from := p + 5
				if def {
					from = p + 8
				}
				q := ws(from)
				if q > from {
					if def {
						push(sClassDef)
						return emit(tokCLASSDEF, q)
					}
					push(sClass)
					return emit(tokCLASS, q)
				}
			}
		case '"':
			return quote()
		case 's':
			if strings.HasPrefix(src[p:], "space") {
				if charAt(p+5) == ':' {
					e := digits(p + 6)
					if e > p+6 {
						return put(tokSpaceBlock, src[p+6:e], e)
					}
				}
				if !isWordByte(charAt(p + 5)) {
					return put(tokSpaceBlock, "1", p+5)
				}
			} else if strings.HasPrefix(src[p:], "style") {
				q := ws(p + 5)
				if q > p+5 {
					push(sStyleStmnt)
					return emit(tokSTYLE, q)
				}
			}
		case 'd':
			if keyword("default") {
				return emit(tokDEFAULT, p+7)
			}
		case 'l':
			if keyword("linkStyle") {
				return emit(tokLINKSTYLE, p+9)
			}
		case 'i':
			if keyword("interpolate") {
				return emit(tokINTERPOLATE, p+11)
			}
		case 'a':
			if strings.HasPrefix(src[p:], "accTitle") {
				q := ws(p + 8)
				if charAt(q) == ':' {
					push(sAccTitle)
					return emit(tokAccTitle, ws(q+1))
				}
			} else if strings.HasPrefix(src[p:], "accDescr") {
				q := ws(p + 8)
				d := charAt(q)
				if d == ':' {
					push(sAccDescr)
					return emit(tokAccDescr, ws(q+1))
				}
				if d == '{' {
					push(sAccDescrMultiline)
					p = ws(q + 1)
					return true
				}
			}
		case 'e':
			if keyword("end") {
				return emit(tokEnd, ws(p+3))
			}
		case '-':
			if charAt(p+1) == ')' {
				push(sNode)
				return emit(tokNodeDStart, p+2)
			}
			return matchLink()
		case '=':
			return matchLink()
		case '<':
			if charAt(p+1) == '[' {
				push(sBlockArrow)
				return emit(tokBlockArrowStart, p+2)
			}
			return matchLink()
		case '(':
			d := charAt(p + 1)
			length := 1
			if d == '-' || d == '[' {
				length = 2
			} else if d == '(' {
				if charAt(p+2) == '(' {
					length = 3
				} else {
					length = 2
				}
			}
			push(sNode)
			return emit(tokNodeDStart, p+length)
		case ')', '{':
			push(sNode)
			length := 1
			if charAt(p+1) == c {
				length = 2
			}
			return emit(tokNodeDStart, p+length)
		case '>':
			push(sNode)
			return emit(tokNodeDStart, p+1)
		case '[':
			d := charAt(p + 1)
			push(sNode)
			length := 1
			if d == '[' || d == '|' || d == '(' || d == '\\' || d == '/' {
				length = 2
			}
			return emit(tokNodeDStart, p+length)
		case ':':
			e := digits(p + 1)
			if e > p+1 {
				return put(tokSIZE, src[p+1:e], e)
			}
			return false
		}

		q := p
		for q < n {
			ch := src[q]
			if ch < 128 {
				if idStop[ch] {
					break
				}
			} else if jsstr.SpaceAt(src, q) > 0 {
				break
			}
			q++
		}
		if q > p {
			return emit(tokNodeID, q)
		}
		return false
	}

	nodeEnd := func(c byte) bool {
		d := charAt(p + 1)
		length := 0
		switch c {
		case '"':
			return quote()
		case '(':
			if d == '-' {
				length = 2
			} else if d == '(' {
				if charAt(p+2) == '(' {
					length = 3
				} else {
					length = 2
				}
			} else {
				length = 1
			}
		case ')':
			if d == ')' {
				if charAt(p+2) == ')' {
					length = 3
				} else {
					length = 2
				}
			} else if d == ']' {
				length = 2
			} else {
				length = 1
			}
		case '}':
			if d == '}' {
				length = 2
			} else {
				length = 1
			}
		case '-':
			if d == ')' {
				length = 2
			}
		case ']':
			if d == ']' || d == ')' || d == '>' {
				length = 2
			} else {
				length = 1
			}
		case '\\', '/':
			if d == ']' {
				length = 2
			}
		}
		if length == 0 {
			return false
		}
		pop()
		return emit(tokNodeDEnd, p+length)
	}

	arrowDir := func(c byte) bool {
		if c == ')' {
			pop()
			pop()
			return put(tokBlockArrowEnd, "]>", ws(p+1))
		}
		from := p
		if c == ',' {
			from = p + 1
		}
		from = ws(from)
		for _, dir := range arrowDirections {
			if strings.HasPrefix(src[from:], dir) {
				e := ws(from + len(dir))
				start := p
				if c == ',' {
					start = from
				}
				return put(tokDIR, src[start:e], e)
			}
		}
		return false
	}

	for {
		if p >= n {
			typ := -1
			switch state {
			case sInitial:
				typ = tokEOF
			case sString:
				typ = tokSTR
			case sClassDefID:
				typ = tokClassdefStyleopts
			case sClassStyle:
				typ = tokSTYLECLASS
			case sStyleDefinition:
				typ = tokStyleDefinitionData
			case sAccTitle:
				typ = tokAccTitleValue
			case sAccDescr:
				typ = tokAccDescrValue
			case sAccDescrMultiline:
				typ = tokAccDescrMultilineValue
			}
			p = n
			if typ != -1 {
				put(typ, "", n)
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
				pop()
				p++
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
				ok = charAt(p+1) == '"'
				if ok {
					pop()
					p += 2
				}
			} else if c == '"' {
				ok = false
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
		case sNode:
			ok = nodeEnd(c)
		case sBlockArrow:
			if c == '"' {
				quote()
			} else if c == ']' && charAt(p+1) == '>' {
				q := ws(p + 2)
				ok = charAt(q) == '('
				if ok {
					push(sArrowDir)
					p = q + 1
				}
			} else {
				ok = false
			}
		case sArrowDir:
			ok = arrowDir(c)
		case sLLabel:
			if c == '"' {
				if charAt(p+1) == '`' {
					quote()
				} else {
					emit(tokLinkLabel, p+1)
					push(sString)
				}
			} else {
				e := linkEnd(ws(p))
				ok = e >= 0
				if ok {
					pop()
					emit(tokLINK, ws(e))
				}
			}
		case sClassDef:
			typ := tokDefaultClassdefID
			k := p
			if strings.HasPrefix(src[p:], "DEFAULT") {
				k = p + 7
			}
			q := ws(k)
			if k == p || q == k {
				typ = tokClassdefID
				k = word(p)
				q = ws(k)
			}
			ok = k > p && q > k
			if ok {
				state = sClassDefID
				emit(typ, q)
			}
		case sClassDefID:
			lineState(tokClassdefStyleopts)
		case sClass:
			ok = idList(tokClassentityIDs, sClassStyle)
		case sClassStyle:
			lineState(tokSTYLECLASS)
		case sStyleStmnt:
			ok = idList(tokStyleEntityIDs, sStyleDefinition)
		case sStyleDefinition:
			lineState(tokStyleDefinitionData)
		case sAccTitle:
			lineState(tokAccTitleValue)
		case sAccDescr:
			lineState(tokAccDescrValue)
		case sAccDescrMultiline:
			if c == '}' {
				pop()
				p++
			} else {
				e := strings.IndexByte(src[p:], '}')
				if e == -1 {
					e = n
				} else {
					e += p
				}
				emit(tokAccDescrMultilineValue, e)
			}
		}

		if !ok {
			out.types = append(out.types, tokERROR)
			out.texts = append(out.texts, "")
			out.starts = append(out.starts, p)
			return out
		}
	}

	out.types = append(out.types, tokEND)
	out.texts = append(out.texts, "")
	out.starts = append(out.starts, n)
	return out
}
