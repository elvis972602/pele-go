package c4

import (
	"regexp"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type tokens struct {
	types  []int
	starts []int
	ends   []int
}

const (
	sInitial = iota
	sStruct
	sAttribute
	sString
	sStringKV
	sStringKVKey
	sStringKVValue
	sAcc
	sAccDescrMultiline
)

var c4Keywords = map[string]int{
	"C4Context":           tokC4Context,
	"C4Container":         tokC4Container,
	"C4Component":         tokC4Component,
	"C4Dynamic":           tokC4Dynamic,
	"C4Deployment":        tokC4Deployment,
	"Person":              tokPERSON,
	"Person_Ext":          tokPersonExt,
	"System":              tokSYSTEM,
	"SystemDb":            tokSystemDB,
	"SystemQueue":         tokSystemQueue,
	"System_Ext":          tokSystemExt,
	"SystemDb_Ext":        tokSystemExtDB,
	"SystemQueue_Ext":     tokSystemExtQueue,
	"Container":           tokCONTAINER,
	"ContainerDb":         tokContainerDB,
	"ContainerQueue":      tokContainerQueue,
	"Container_Ext":       tokContainerExt,
	"ContainerDb_Ext":     tokContainerExtDB,
	"ContainerQueue_Ext":  tokContainerExtQueue,
	"Component":           tokCOMPONENT,
	"ComponentDb":         tokComponentDB,
	"ComponentQueue":      tokComponentQueue,
	"Component_Ext":       tokComponentExt,
	"ComponentDb_Ext":     tokComponentExtDB,
	"ComponentQueue_Ext":  tokComponentExtQueue,
	"Enterprise_Boundary": tokEnterpriseBoundary,
	"System_Boundary":     tokSystemBoundary,
	"Boundary":            tokBOUNDARY,
	"Container_Boundary":  tokContainerBoundary,
	"Deployment_Node":     tokNODE,
	"Node":                tokNODE,
	"Node_L":              tokNodeL,
	"Node_R":              tokNodeR,
	"Rel":                 tokREL,
	"BiRel":               tokBIREL,
	"Rel_Up":              tokRelU,
	"Rel_U":               tokRelU,
	"Rel_Down":            tokRelD,
	"Rel_D":               tokRelD,
	"Rel_Left":            tokRelL,
	"Rel_L":               tokRelL,
	"Rel_Right":           tokRelR,
	"Rel_R":               tokRelR,
	"Rel_Back":            tokRelB,
	"RelIndex":            tokRelIndex,
	"UpdateElementStyle":  tokUpdateElStyle,
	"UpdateRelStyle":      tokUpdateRelStyle,
	"UpdateLayoutConfig":  tokUpdateLayoutConfig,
}

var (
	reDirection = [4]*regexp.Regexp{
		jsstr.Regexp(`^.*direction\s+TB[^\n]*`),
		jsstr.Regexp(`^.*direction\s+BT[^\n]*`),
		jsstr.Regexp(`^.*direction\s+RL[^\n]*`),
		jsstr.Regexp(`^.*direction\s+LR[^\n]*`),
	}
	reBareTitle = jsstr.Regexp(`^title[^\S\r\n]*(?:[\r\n]|$)\s*`)
)

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func tokenize(src string) tokens {
	n := len(src)
	var out tokens
	state := sInitial
	accValue := tokAccTitleValue
	p := 0
	done := false
	dirNext := -2
	lineEnd := -1
	dirFailed := 0

	charAt := func(q int) byte {
		if q >= 0 && q < n {
			return src[q]
		}
		return 0
	}
	emit := func(typ, s, e int) {
		out.types = append(out.types, typ)
		out.starts = append(out.starts, s)
		out.ends = append(out.ends, e)
		p = e
	}
	skipWs := func(q int) int {
		q = jsstr.SkipSpace(src, q)
		return q
	}
	upTo := func(ch byte, from int) int {
		q := strings.IndexByte(src[from:], ch)
		if q == -1 {
			return n
		}
		return from + q
	}
	statement := func(word string, typ int) bool {
		q := p + len(word)
		w := jsstr.SpaceAt(src, q)
		if !strings.HasPrefix(src[p:], word) || w == 0 {
			return false
		}
		q += w
		from := q
		for q < n {
			c := src[q]
			if c == '#' || c == '\n' || c == ';' {
				break
			}
			q++
		}
		if q == from {
			return false
		}
		emit(typ, p, q)
		return true
	}

	for {
		if done {
			emit(tokEND, n, n)
			break
		}
		if p >= n {
			done = true
		}
		c := charAt(p)

		if state == sInitial {
			if p >= n {
				emit(tokEOF, n, n)
				continue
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
						matched := false
						for i := 0; i < 4 && !matched; i++ {
							if loc := reDirection[i].FindStringIndex(src[p:]); loc != nil && loc[0] == 0 {
								emit(tokDirectionTB+i, p, p+loc[1])
								matched = true
							}
						}
						if matched {
							continue
						}
						dirFailed = lineEnd
					}
				}
			}
			if c == 't' {
				if loc := reBareTitle.FindStringIndex(src[p:]); loc != nil && loc[0] == 0 {
					p += loc[1]
					continue
				}
				if statement("title", tokTitle) {
					continue
				}
			}
			if c == 'a' {
				if statement("accDescription", tokAccDescription) {
					continue
				}
				isTitle := strings.HasPrefix(src[p:], "accTitle")
				if isTitle || strings.HasPrefix(src[p:], "accDescr") {
					q := skipWs(p + 8)
					d := charAt(q)
					if d == ':' {
						if isTitle {
							emit(tokAccTitle, p, skipWs(q+1))
							accValue = tokAccTitleValue
						} else {
							emit(tokAccDescr, p, skipWs(q+1))
							accValue = tokAccDescrValue
						}
						state = sAcc
						continue
					}
					if d == '{' && !isTitle {
						p = skipWs(q + 1)
						state = sAccDescrMultiline
						continue
					}
				}
			}
			if c == '%' && charAt(p+1) == '%' {
				q := upTo('\n', p+2)
				for q < n && (src[q] == '\n' || src[q] == '\r') {
					q++
				}
				p = q
				continue
			}
			if q := jsstr.SkipSpace(src, p); q > p {
				last := strings.LastIndexByte(src[p:q], '\n')
				if last != -1 {
					emit(tokNEWLINE, p, p+last+1)
				} else {
					p = q
				}
				continue
			}
			if c == '{' {
				emit(tokLBRACE, p, p+1)
				continue
			}
			if c == '}' {
				emit(tokRBRACE, p, p+1)
				continue
			}
			if isWordByte(c) {
				q := p + 1
				for q < n && isWordByte(src[q]) {
					q++
				}
				if q-p <= 19 {
					if typ, ok := c4Keywords[src[p:q]]; ok {
						if typ > tokC4Deployment {
							state = sStruct
						}
						emit(typ, p, q)
						continue
					}
				}
			}
			emit(tokERROR, p, p)
			break
		}

		if state == sStruct {
			if p >= n {
				emit(tokEOFInStruct, n, n)
			} else if c == '(' {
				q := p + 1
				for charAt(q) == ' ' {
					q++
				}
				if charAt(q) == ',' {
					emit(tokAttributeEmpty, p, q+1)
				} else {
					p++
				}
				state = sAttribute
			} else if c == ')' {
				p++
				state = sInitial
			} else {
				emit(tokERROR, p, p)
				break
			}
			continue
		}

		if state == sAttribute {
			if p >= n {
				continue
			}
			if c == ')' {
				p++
				state = sInitial
			} else if c == ',' {
				if charAt(p+1) == ',' {
					emit(tokAttributeEmpty, p, p+2)
				} else {
					p++
				}
			} else {
				q := p
				for charAt(q) == ' ' {
					q++
				}
				d := charAt(q)
				if d == '"' {
					if charAt(q+1) == '"' {
						emit(tokAttributeEmpty, p, q+2)
					} else {
						p = q + 1
						state = sString
					}
				} else if d == '$' {
					p = q + 1
					state = sStringKV
				} else {
					emit(tokSTR, p, upTo(',', p))
				}
			}
			continue
		}

		if state == sString {
			if c == '"' {
				p++
				state = sAttribute
			} else {
				emit(tokSTR, p, upTo('"', p))
			}
			continue
		}

		if state == sStringKV {
			emit(tokStrKey, p, upTo('=', p))
			state = sStringKVKey
			continue
		}

		if state == sStringKVKey {
			if p >= n {
				continue
			}
			q := p + 1
			if c == '=' {
				for charAt(q) == ' ' {
					q++
				}
			}
			if c != '=' || charAt(q) != '"' {
				emit(tokERROR, p, p)
				break
			}
			p = q + 1
			state = sStringKVValue
			continue
		}

		if state == sStringKVValue {
			if p >= n {
				continue
			}
			if c == '"' {
				p++
				state = sAttribute
			} else {
				emit(tokStrValue, p, upTo('"', p))
			}
			continue
		}

		if state == sAcc {
			emit(accValue, p, upTo('\n', p))
			state = sInitial
			continue
		}

		if c == '}' {
			p++
			state = sInitial
		} else {
			emit(tokAccDescrMultilineValue, p, upTo('}', p))
		}
	}

	return out
}
