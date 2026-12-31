package jsstr

import (
	"regexp"
	"strings"
	"sync"
)

// The ranges of JavaScript's \s, which holds more than the ASCII blanks of
// Go's, and of its complement \S. Both go inside a character class.
const (
	spaceRanges    = `\t-\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`
	nonSpaceRanges = `\x{0}-\x{8}\x{e}-\x{1f}\x{21}-\x{9f}\x{a1}-\x{167f}\x{1681}-\x{1fff}\x{200b}-\x{2027}` +
		`\x{202a}-\x{202e}\x{2030}-\x{205e}\x{2060}-\x{2fff}\x{3001}-\x{fefe}\x{ff00}-\x{10ffff}`
)

// Regexp compiles pattern with \s, \S and the dot as JavaScript defines them.
// Every pattern ported from upstream goes through it, also one that has none of
// them, so that an edit cannot bring Go's narrower meaning back.
//
// The diagram types have many patterns in common, which are compiled once.
func Regexp(pattern string) *regexp.Regexp {
	if re, ok := compiled.Load(pattern); ok {
		return re.(*regexp.Regexp)
	}
	re := regexp.MustCompile(translate(pattern))
	compiled.Store(pattern, re)
	return re
}

var (
	compiled sync.Map // by the pattern as written
	// A class with \S that has no letters of its own.
	caselessClass = regexp.MustCompile(`^\[\^?(?:\\[srnt])*\\S(?:\\[sSrnt])*\]`)
)

func translate(pattern string) string {
	var b strings.Builder
	class := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			i++
			switch d := pattern[i]; {
			case d == 's' && class:
				b.WriteString(spaceRanges)
			case d == 's':
				b.WriteString(`[` + spaceRanges + `]`)
			case d == 'S' && class:
				b.WriteString(nonSpaceRanges)
			case d == 'S':
				b.WriteString(`[^` + spaceRanges + `]`)
			default:
				b.WriteByte(c)
				b.WriteByte(d)
			}
			continue
		}
		if c == '.' && !class {
			b.WriteString(`[^\n\r\x{2028}\x{2029}]`)
			continue
		}
		if c == '[' && !class {
			// Under (?i) Go would look for the other case of each character in \S.
			if m := caselessClass.FindString(pattern[i:]); m != "" {
				b.WriteString(`(?-i:`)
				for j := range m {
					if m[j] == '\\' {
						switch m[j+1] {
						case 's':
							b.WriteString(spaceRanges)
						case 'S':
							b.WriteString(nonSpaceRanges)
						default:
							b.WriteString(m[j : j+2])
						}
					} else if j == 0 || m[j-1] != '\\' {
						b.WriteByte(m[j])
					}
				}
				b.WriteByte(')')
				i += len(m) - 1
				continue
			}
			class = true
		} else if c == ']' {
			class = false
		}
		b.WriteByte(c)
	}
	return b.String()
}
