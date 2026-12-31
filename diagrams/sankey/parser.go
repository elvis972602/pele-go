package sankey

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
)

var (
	reLineBreaks = jsstr.Regexp(`[\n\r]+`)
)

func isBlank(c rune) bool {
	if c == '\n' || c == '\r' {
		return false
	}
	if c < 128 {
		return c == ' ' || c == '\t' || c == '\v' || c == '\f'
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

func trimRows(s string, edits *[]srcpos.Edit) string {
	end := len(s)
	for end > 0 {
		r, sz := utf8.DecodeLastRuneInString(s[:end])
		if !isBlank(r) {
			break
		}
		end -= sz
	}
	var out strings.Builder
	kept := 0
	quoted := false
	for i := 0; i < end; {
		c := s[i]
		if quoted {
			if c == '"' {
				if i+1 < end && s[i+1] == '"' {
					i++
				} else {
					quoted = false
				}
			}
			i++
			continue
		}
		if c == '"' {
			quoted = true
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:end])
		if isBlank(r) {
			j := i + sz
			for j < end {
				r2, sz2 := utf8.DecodeRuneInString(s[j:end])
				if !isBlank(r2) {
					break
				}
				j += sz2
			}
			var p byte
			if i > 0 {
				p = s[i-1]
			}
			var q byte
			if j < len(s) {
				q = s[j]
			}
			if i == 0 || q == '\n' || q == '\r' || ((p == '\n' || p == '\r') && q != ',') {
				out.WriteString(s[kept:i])
				*edits = append(*edits, srcpos.Edit{From: i, To: j})
				kept = j
			}
			i = j
		} else {
			i += sz
		}
	}
	if end < len(s) {
		*edits = append(*edits, srcpos.Edit{From: end, To: len(s)})
	}
	out.WriteString(s[kept:end])
	return out.String()
}

// prepareTextForParsing trims the rows of s. The steps it returns map an
// offset in the result back to s.
func prepareTextForParsing(s string) (string, [][]srcpos.Edit) {
	var edits, breaks []srcpos.Edit
	rows := trimRows(s, &edits)
	for _, m := range reLineBreaks.FindAllStringIndex(rows, -1) {
		breaks = append(breaks, srcpos.Edit{From: m[0], To: m[1], Length: 1})
	}
	collapsed := reLineBreaks.ReplaceAllString(rows, "\n")
	trimmed := jsstr.Trim(collapsed)
	lead := len(collapsed) - len(jsstr.TrimStart(collapsed))
	return trimmed, [][]srcpos.Edit{edits, breaks, {{From: 0, To: lead}, {From: lead + len(trimmed), To: len(collapsed)}}}
}

// parseSankey reports errors at their place in source, as it was before its rows were trimmed.
func parseSankey(source string, db *Model, origin *srcpos.Origin) error {
	src, steps := prepareTextForParsing(source)
	toks := tokenize(src)
	i := 0

	syntaxErr := func(at int, detail string) {
		if at > 0 && at >= len(src) {
			at = srcpos.InputOffset(steps, len(src)-1) + 1
		} else {
			at = srcpos.InputOffset(steps, at)
		}
		perr.Throw(perr.SyntaxError(origin, "sankey", source, at, detail, false))
	}

	fail := func(expected string) {
		t := toks.types[i]
		got := tokenNames[t]
		if t == tSTUCK && i > 0 {
			got = tokenNames[toks.types[i-1]]
		}
		syntaxErr(toks.starts[i], "Expecting "+expected+", got '"+got+"'")
	}

	expect := func(typ int, also string) {
		if toks.types[i] != typ {
			fail("'" + tokenNames[typ] + "'" + also)
		}
		i++
	}

	field := func() string {
		if toks.types[i] == tNonEscapedText {
			s := toks.texts[i]
			i++
			return s
		}
		if toks.types[i] != tDQUOTE {
			fail("'DQUOTE', 'NON_ESCAPED_TEXT'")
		}
		i++
		if toks.types[i] != tEscapedText {
			fail("'ESCAPED_TEXT'")
		}
		s := toks.texts[i]
		i++
		expect(tDQUOTE, "")
		return s
	}

	name := func() string {
		start := toks.starts[i]
		txt := strings.ReplaceAll(jsstr.Trim(field()), `""`, `"`)
		if svg.HasInvalidXML(strings.ReplaceAll(entity.DecodeEntities(txt), "\x7f", "")) {
			syntaxErr(start, "Invalid XML character in node name")
		}
		return txt
	}

	expect(tSANKEY, "")
	expect(tNEWLINE, "")
	for {
		from := name()
		expect(tCOMMA, ", 'NEWLINE', 'EOF'")
		to := name()
		expect(tCOMMA, ", 'NEWLINE', 'EOF'")
		start := toks.starts[i]
		val := jsstr.ParseFloat(field())
		if math.IsNaN(val) || math.IsInf(val, 0) {
			syntaxErr(start, "Expecting a number")
		}
		source := db.findOrCreateNode(from)
		target := db.findOrCreateNode(to)
		db.addLink(source, target, val)
		if toks.types[i] != tNEWLINE {
			break
		}
		i++
	}
	if toks.types[i] == tEOF {
		i++
	}
	if toks.types[i] != tEND {
		fail("'NEWLINE', 'EOF'")
	}
	return nil
}
