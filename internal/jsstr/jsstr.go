package jsstr

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// IsSpace matches JavaScript \s on a rune / UTF-16 code unit.
func IsSpace(c rune) bool {
	if c < 128 {
		return c == 32 || (c >= 9 && c <= 13)
	}
	return c == 0xa0 ||
		c == 0x1680 ||
		(c >= 0x2000 && c <= 0x200a) ||
		c == 0x2028 ||
		c == 0x2029 ||
		c == 0x202f ||
		c == 0x205f ||
		c == 0x3000 ||
		c == 0xfeff
}

// SpaceAt returns the width in bytes of the whitespace character at s[i:], or
// 0 if there is none. A single byte of a longer character is never whitespace.
func SpaceAt(s string, i int) int {
	if i < 0 || i >= len(s) {
		return 0
	}
	if c := s[i]; c < utf8.RuneSelf {
		if c == ' ' || (c >= 9 && c <= 13) {
			return 1
		}
		return 0
	}
	if r, w := utf8.DecodeRuneInString(s[i:]); IsSpace(r) {
		return w
	}
	return 0
}

// LineEnd returns the offset of the first line terminator at or after i, or len(s).
func LineEnd(s string, i int) int {
	if n := strings.IndexAny(s[i:], "\n\r\u2028\u2029"); n >= 0 {
		return i + n
	}
	return len(s)
}

// SkipSpace returns the end of the run of whitespace that starts at s[i:].
func SkipSpace(s string, i int) int {
	for {
		w := SpaceAt(s, i)
		if w == 0 {
			return i
		}
		i += w
	}
}

// SpaceBefore reports whether the character that ends at s[:i] is whitespace.
func SpaceBefore(s string, i int) bool {
	r, w := utf8.DecodeLastRuneInString(s[:i])
	return w > 0 && IsSpace(r)
}

// From returns s without its first n UTF-16 code units, as s.substring(n).
func From(s string, n int) string { return s[UTF16ToByteOffset(s, n):] }

// IsLineEnd matches JS line terminators (\n, \r, U+2028, U+2029).
func IsLineEnd(c rune) bool { return c == '\n' || c == '\r' || c == 0x2028 || c == 0x2029 }

// IsDigit matches ASCII 0-9.
func IsDigit(c rune) bool { return c >= '0' && c <= '9' }

// IsWord matches JS \w (ASCII letter, digit, or underscore).
func IsWord(c rune) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

// Trim matches JS String.prototype.trim.
func Trim(s string) string {
	return strings.TrimFunc(s, IsSpace)
}

// TrimStart matches JS String.prototype.trimStart.
func TrimStart(s string) string {
	return strings.TrimLeftFunc(s, IsSpace)
}

// TrimEnd matches JS String.prototype.trimEnd.
func TrimEnd(s string) string {
	return strings.TrimRightFunc(s, IsSpace)
}

// UTF16Len returns the JS string .length (UTF-16 code unit count).
func UTF16Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}

// ByteOffsetToUTF16 converts a UTF-8 byte offset in s to a UTF-16 code unit offset.
func ByteOffsetToUTF16(s string, byteOff int) int {
	if byteOff <= 0 {
		return 0
	}
	if byteOff > len(s) {
		byteOff = len(s)
	}
	return UTF16Len(s[:byteOff])
}

// UTF16ToByteOffset converts a UTF-16 code unit offset to a UTF-8 byte offset in s.
func UTF16ToByteOffset(s string, u16Off int) int {
	if u16Off <= 0 {
		return 0
	}
	u := 0
	for i := 0; i < len(s); {
		if u >= u16Off {
			return i
		}
		if s[i] < utf8.RuneSelf {
			u++
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			u += 2
		} else {
			u++
		}
		i += size
	}
	return len(s)
}

// Quote returns s as a JSON string, as JSON.stringify does. Unlike
// encoding/json, it does not escape HTML characters, U+2028 or U+2029.
func Quote(s string) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < ' ' {
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&15])
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// EncodeUTF16 encodes a string into UTF-16 code units.
func EncodeUTF16(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for _, r := range s {
		if r <= 0xFFFF {
			out = append(out, uint16(r))
		} else {
			r1, r2 := utf16.EncodeRune(r)
			out = append(out, uint16(r1), uint16(r2))
		}
	}
	return out
}

// Compare compares two strings in UTF-16 code-unit order (matching JS a < b).
func Compare(a, b string) int {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i] < utf8.RuneSelf && b[j] < utf8.RuneSelf {
			if a[i] != b[j] {
				if a[i] < b[j] {
					return -1
				}
				return 1
			}
			i++
			j++
			continue
		}
		ra, sa := utf8.DecodeRuneInString(a[i:])
		rb, sb := utf8.DecodeRuneInString(b[j:])
		if ra != rb {
			var ca, cb uint16
			if ra >= 0x10000 {
				r1, _ := utf16.EncodeRune(ra)
				ca = uint16(r1)
			} else {
				ca = uint16(ra)
			}
			if rb >= 0x10000 {
				r1, _ := utf16.EncodeRune(rb)
				cb = uint16(r1)
			} else {
				cb = uint16(rb)
			}
			if ca != cb {
				if ca < cb {
					return -1
				}
				return 1
			}
			if ra < rb {
				return -1
			}
			return 1
		}
		i += sa
		j += sb
	}
	if i < len(a) {
		return 1
	}
	if j < len(b) {
		return -1
	}
	return 0
}
