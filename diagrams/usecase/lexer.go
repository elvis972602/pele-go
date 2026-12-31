package usecase

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

type tokens struct {
	types  []int
	starts []int
	ends   []int
}

const (
	ccWord  = 1
	ccPunct = 2
)

var charClass = func() [128]byte {
	var cls [128]byte
	for c := '0'; c <= '9'; c++ {
		cls[c] = ccWord
	}
	for c := 'A'; c <= 'Z'; c++ {
		cls[c] = ccWord
		cls[c+32] = ccWord
	}
	cls['_'] = ccWord
	for _, ch := range "!#$&*+/=?^|~`" {
		if ch != '`' {
			cls[ch] = ccPunct
		}
	}
	return cls
}()

var keywordLength = [...]int{0, 12, 5, 14, 3, 9, 2, 2, 2, 2, 2, 4, 3, 4, 8, 5, 5, 7, 6, 4, 5}

func isWordByte(c byte) bool {
	return c < 128 && (charClass[c]&ccWord) != 0
}

func isBlankByte(c byte) bool {
	return c == ' ' || c == '\t'
}

func isDigitByte(c byte) bool {
	return c >= '0' && c <= '9'
}

func isLetterByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isHexByte(c byte) bool {
	return isDigitByte(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func startsWithNoCase(src string, at int, word string) bool {
	if at+len(word) > len(src) {
		return false
	}
	for k := 0; k < len(word); k++ {
		if (src[at+k] | 32) != word[k] {
			return false
		}
	}
	return true
}

func keywordAt(src string, at int, c byte) int {
	rest := src[at:]
	switch c {
	case 'a':
		if strings.HasPrefix(rest, "actor") {
			return tActor
		}
	case 's':
		if strings.HasPrefix(rest, "systemBoundary") {
			return tSystemBoundary
		}
		if strings.HasPrefix(rest, "style") {
			return tStyle
		}
	case 'e':
		if strings.HasPrefix(rest, "end") {
			return tEnd
		}
		if startsWithNoCase(src, at, "extend") {
			return tExtend
		}
	case 'E':
		if startsWithNoCase(src, at, "extend") {
			return tExtend
		}
	case 'd':
		if strings.HasPrefix(rest, "direction") {
			return tDirection
		}
	case 'T':
		if strings.HasPrefix(rest, "TD") {
			return tTD
		}
		if strings.HasPrefix(rest, "TB") {
			return tTB
		}
	case 'B':
		if strings.HasPrefix(rest, "BT") {
			return tBT
		}
	case 'L':
		if strings.HasPrefix(rest, "LR") {
			return tLR
		}
	case 'R':
		if strings.HasPrefix(rest, "RL") {
			return tRL
		}
	case 'n':
		if strings.HasPrefix(rest, "note") {
			return tNote
		}
	case 'f':
		if strings.HasPrefix(rest, "for") {
			return tFor
		}
		if strings.HasPrefix(rest, "false") {
			return tFalse
		}
	case 'j':
		if strings.HasPrefix(rest, "json") {
			return tJSON
		}
	case 'c':
		if strings.HasPrefix(rest, "classDef") {
			return tClassDef
		}
		if strings.HasPrefix(rest, "class") {
			return tClass
		}
	case 'i', 'I':
		if startsWithNoCase(src, at, "include") {
			return tInclude
		}
	case 't':
		if strings.HasPrefix(rest, "true") {
			return tTrue
		}
	case 'u':
		if strings.HasPrefix(rest, "usecase-beta") {
			return tUsecase
		}
	}
	return 0
}

func lineColumn(origin *srcpos.Origin, src string, offset int) (int, int) {
	src, offset = origin.Written(src, offset)
	if offset < 0 {
		offset = 0
	}
	if offset > len(src) {
		offset = len(src)
	}
	line := 1
	lineStart := 0
	for i := 0; i < offset; i++ {
		c := src[i]
		if c != '\n' && c != '\r' {
			continue
		}
		if c == '\r' && i+1 < offset && src[i+1] == '\n' {
			i++
		}
		line++
		lineStart = i + 1
	}
	return line, jsstr.UTF16Len(src[lineStart:offset]) + 1
}

// writtenOffset maps an offset to the original source, in UTF-16 units.
func writtenOffset(origin *srcpos.Origin, src string, offset int) int {
	src, offset = origin.Written(src, offset)
	return jsstr.ByteOffsetToUTF16(src, offset)
}

func locationText(origin *srcpos.Origin, src string, start, end int) string {
	line, col := lineColumn(origin, src, start)
	from, to := writtenOffset(origin, src, start), writtenOffset(origin, src, end)
	return fmt.Sprintf("line %d, column %d [%d,%d)", line, col, from, to)
}

func stringEnd(src string, at int, quote byte) int {
	for k := at + 1; k < len(src); k++ {
		c := src[k]
		if c == quote {
			return k + 1
		}
		if c == '\n' || c == '\r' {
			return -1
		}
	}
	return -1
}

func startsToken(src string, at int) bool {
	c := src[at]
	if c != '"' && c != '\'' {
		return true
	}
	return (c == '"' && at+1 < len(src) && src[at+1] == '`') || stringEnd(src, at, c) != -1
}

func lexError(origin *srcpos.Origin, src string, offset, length int) *core.Error {
	line, col := lineColumn(origin, src, offset)
	from, to := writtenOffset(origin, src, offset), writtenOffset(origin, src, offset+length)
	ch := ""
	if offset < len(src) {
		r, _ := utf8.DecodeRuneInString(src[offset:])
		ch = string(r)
	}
	err := perr.New(
		fmt.Sprintf("Error lexing usecase diagram: unexpected character: ->%s<- at offset: %d, skipped %d characters. at line %d, column %d [%d,%d)",
			ch, from, to-from, line, col, from, to),
		core.ErrSyntax,
	)
	err.Type = "usecase"
	err.Line = line
	err.Column = col
	return err
}

func tokenize(src string, origin *srcpos.Origin) tokens {
	var out tokens
	n := len(src)
	i := 0
	lineStart := true
	noBrace := false

	byteAt := func(idx int) byte {
		if idx >= 0 && idx < n {
			return src[idx]
		}
		return 0
	}

	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' {
			i++
			continue
		}
		var typ int
		end := i + 1
		fresh := false

		if c < 128 && (charClass[c]&ccWord) != 0 {
			typ = 0
			if c == 'a' && lineStart && strings.HasPrefix(src[i:], "acc") {
				descr := i+3 <= n && strings.HasPrefix(src[i+3:], "Descr")
				if descr || (i+3 <= n && strings.HasPrefix(src[i+3:], "Title")) {
					j := i + 8
					for j < n && isBlankByte(src[j]) {
						j++
					}
					next := byteAt(j)
					if next == ':' {
						if descr {
							typ = tAccDescrLine
						} else {
							typ = tAccTitleLine
						}
						end = j + 1
						for end < n && src[end] != '\n' && src[end] != '\r' {
							end++
						}
					} else if next == '{' && descr && !noBrace {
						closeIdx := strings.IndexByte(src[j+1:], '}')
						if closeIdx == -1 {
							noBrace = true
						} else {
							typ = tAccDescrBlock
							end = j + 1 + closeIdx + 1
						}
					}
				}
			} else if c == 'j' && strings.HasPrefix(src[i:], "json") && isBlankByte(byteAt(i+4)) {
				j := i + 5
				for j < n && isBlankByte(src[j]) {
					j++
				}
				idStart := j
				for j < n && isWordByte(src[j]) {
					j++
				}
				if j > idStart {
					for j < n && isBlankByte(src[j]) {
						j++
					}
					if byteAt(j) == '@' {
						j++
						for j < n && isBlankByte(src[j]) {
							j++
						}
						if byteAt(j) == '{' {
							out.types = append(out.types, tJSONDeclarationStart)
							out.starts = append(out.starts, i)
							out.ends = append(out.ends, j)
							i = j
							depth := 0
							quoted := false
							escaped := false
							k := j
							for ; k < n; k++ {
								ch := src[k]
								if quoted {
									if escaped {
										escaped = false
									} else if ch == '\\' {
										escaped = true
									} else if ch == '"' {
										quoted = false
									}
								} else if ch == '"' {
									quoted = true
								} else if ch == '{' {
									depth++
								} else if ch == '}' {
									depth--
									if depth == 0 {
										break
									}
								}
							}
							if k < n {
								out.types = append(out.types, tJSONObjectLiteral)
								out.starts = append(out.starts, j)
								i = k + 1
								out.ends = append(out.ends, i)
							} else {
								out.types = append(out.types, tUnclosedJSONObjectLiteral)
								out.starts = append(out.starts, j)
								i = n
								out.ends = append(out.ends, i)
							}
							lineStart = false
							continue
						}
					}
				}
			}
			if typ == 0 {
				for end < n && isWordByte(src[end]) {
					end++
				}
				kw := keywordAt(src, i, c)
				if kw != 0 {
					if kw == tUsecase || end-i == keywordLength[kw] {
						typ = kw
						end = i + keywordLength[kw]
					} else {
						typ = tIdentifier
					}
				} else if (c == 'o' || c == 'x') && byteAt(i+1) == '-' && byteAt(i+2) == '-' {
					if c == 'o' {
						typ = tBackwardCircle
					} else {
						typ = tBackwardCross
					}
					end = i + 3
				} else if isDigitByte(c) {
					digits := i + 1
					for digits < n && isDigitByte(src[digits]) {
						digits++
					}
					if byteAt(digits) == '.' && isDigitByte(byteAt(digits+1)) {
						typ = tNumber
						end = digits + 2
						for end < n && isDigitByte(src[end]) {
							end++
						}
						for end < n && isLetterByte(src[end]) {
							end++
						}
					} else {
						typ = tIdentifier
					}
				} else {
					typ = tIdentifier
					for byteAt(end) == '-' && isWordByte(byteAt(end+1)) {
						typ = tCSSIdentifier
						end += 2
						for end < n && isWordByte(src[end]) {
							end++
						}
					}
				}
			}
		} else if c == '\n' {
			typ = tNewline
			fresh = true
		} else if c == '\r' {
			typ = tNewline
			fresh = true
			if byteAt(end) == '\n' {
				end++
			}
		} else if c == '"' || c == '\'' {
			if c == '"' && byteAt(i+1) == '`' {
				closeIdx := strings.Index(src[i+2:], "`\"")
				if closeIdx == -1 {
					typ = tUnclosedMarkdownString
					end = n
				} else {
					typ = tMarkdownString
					end = i + 2 + closeIdx + 2
				}
			} else {
				typ = tPlainString
				end = stringEnd(src, i, c)
				if end == -1 {
					resume := i + 1
					for resume < n && !startsToken(src, resume) {
						resume++
					}
					perr.Throw(lexError(origin, src, i, resume-i))
				}
			}
		} else if c == '%' {
			if lineStart && byteAt(end) == '%' {
				typ = tComment
				for end < n && src[end] != '\n' && src[end] != '\r' {
					end++
				}
			} else {
				typ = tPercent
			}
		} else if c == '-' {
			if byteAt(end) != '-' {
				typ = tDash
			} else {
				for byteAt(end) == '-' {
					end++
				}
				next := byteAt(end)
				two := end-i == 2
				if two && next == '|' && byteAt(end+1) == '>' {
					typ = tGeneralization
					end += 2
				} else if next == '>' {
					typ = tForwardSolid
					end++
				} else if two && (next == 'o' || next == 'x') {
					if next == 'o' {
						typ = tForwardCircle
					} else {
						typ = tForwardCross
					}
					end++
				} else {
					typ = tMarkerlessSolid
				}
			}
		} else if c == '.' {
			next := byteAt(end)
			if next == '.' && byteAt(end+1) == '>' {
				typ = tDependencyArrow
				end += 2
			} else if isDigitByte(next) {
				typ = tNumber
				for isDigitByte(byteAt(end)) {
					end++
				}
				for isLetterByte(byteAt(end)) {
					end++
				}
			} else {
				typ = tDot
			}
		} else if c == '<' {
			if byteAt(end) == '<' {
				out.types = append(out.types, tStereotypeStart)
				out.starts = append(out.starts, i)
				out.ends = append(out.ends, i+2)
				lineStart = false
				i += 2
				if i >= n {
					break
				}
				if byteAt(i) == '>' && byteAt(i+1) == '>' {
					typ = tStereotypeEnd
					end = i + 2
				} else {
					closeIdx := i
					found := false
					for ; closeIdx < n; closeIdx++ {
						ch := src[closeIdx]
						if ch == '\n' || ch == '\r' {
							break
						}
						if ch == '>' && byteAt(closeIdx+1) == '>' {
							found = true
							break
						}
					}
					if found && jsstr.Trim(src[i:closeIdx]) != "" {
						out.types = append(out.types, tStereotypeText)
						out.starts = append(out.starts, i)
						out.ends = append(out.ends, closeIdx)
						typ = tStereotypeEnd
						i = closeIdx
						end = closeIdx + 2
					} else {
						for closeIdx < n && src[closeIdx] != '\n' && src[closeIdx] != '\r' {
							closeIdx++
						}
						if closeIdx == i {
							for closeIdx < n && (src[closeIdx] == '\n' || src[closeIdx] == '\r') {
								closeIdx++
							}
							perr.Throw(lexError(origin, src, i, closeIdx-i))
						}
						typ = tUnclosedStereotypeText
						end = closeIdx
					}
				}
			} else if byteAt(end) == '-' && byteAt(end+1) == '-' {
				typ = tBackwardSolid
				end += 2
				for byteAt(end) == '-' {
					end++
				}
			} else {
				typ = tLabelPunctuation
			}
		} else if c == ':' {
			if byteAt(end) == ':' && byteAt(end+1) == ':' {
				typ = tClassSeparator
				end += 2
			} else {
				typ = tColon
			}
		} else if c == '@' {
			if byteAt(end) == '{' {
				typ = tMetadataStart
				end++
			} else {
				typ = tAt
			}
		} else if c == '{' {
			typ = tLBrace
		} else if c == '}' {
			typ = tRBrace
		} else if c == '[' {
			typ = tLBracket
		} else if c == ']' {
			typ = tRBracket
		} else if c == '(' {
			typ = tLParen
		} else if c == ')' {
			typ = tRParen
		} else if c == ',' {
			typ = tComma
		} else if c == '#' {
			for isHexByte(byteAt(end)) {
				end++
			}
			if end > i+1 {
				typ = tHashColor
			} else {
				typ = tCSSPunctuation
			}
		} else if c == '\\' {
			if byteAt(end) == ',' {
				typ = tCSSEscapedComma
				end++
			} else {
				typ = tLabelPunctuation
			}
		} else if c < 127 && c > 32 {
			if (charClass[c] & ccPunct) != 0 {
				typ = tCSSPunctuation
			} else {
				typ = tLabelPunctuation
			}
		} else {
			typ = tLabelSymbol
			for end < n {
				ch := src[end]
				if (ch >= 32 && ch < 127) || ch == '\t' || ch == '\n' || ch == '\r' {
					break
				}
				end++
			}
		}

		out.types = append(out.types, typ)
		out.starts = append(out.starts, i)
		out.ends = append(out.ends, end)
		i = end
		lineStart = fresh
	}

	for k := 0; k < 3; k++ {
		out.types = append(out.types, tEOF)
		out.starts = append(out.starts, n)
		out.ends = append(out.ends, n)
	}
	return out
}
