package common

import (
	"regexp"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Scanner matches a token starting at byte offset `at` in `src` and returns the end offset, or -1.
type Scanner func(src string, at int, previous int) int

// TokenType defines one lexical token for Langium/Chevrotain-style grammars.
type TokenType struct {
	Name    string
	Literal string         // exact literal match (takes precedence if non-empty)
	Pattern *regexp.Regexp // anchored with ^ against src[at:]
	Hidden  bool
	Opener  *regexp.Regexp // anchored with ^; if opener matches but pattern fails, mark dead
	First   string         // ASCII first-char filter
	Longer  []*TokenType   // Chevrotain LONGER_ALT
	Scanner func() Scanner // stateful scanner factory per input
	Match   Scanner        // stateless matcher
}

// Tokens is the token stream produced by Tokenize.
type Tokens struct {
	Kinds  []int
	Starts []int
	Ends   []int
	Src    string
}

type tokenTable struct {
	starting [128][]int
	every    []int
	longer   [][]int
}

func prepareTable(types []*TokenType) *tokenTable {
	t := &tokenTable{
		every:  make([]int, len(types)),
		longer: make([][]int, len(types)),
	}
	idxMap := make(map[*TokenType]int, len(types))
	for k, typ := range types {
		t.every[k] = k
		idxMap[typ] = k
	}
	for c := 0; c < 128; c++ {
		ch := byte(c)
		for k, typ := range types {
			if typ.Literal != "" {
				if typ.Literal[0] == ch {
					t.starting[c] = append(t.starting[c], k)
				}
			} else if typ.First == "" || strings.IndexByte(typ.First, ch) != -1 {
				t.starting[c] = append(t.starting[c], k)
			}
		}
	}
	for k, typ := range types {
		if len(typ.Longer) > 0 {
			alts := make([]int, 0, len(typ.Longer))
			for _, alt := range typ.Longer {
				if idx, ok := idxMap[alt]; ok {
					alts = append(alts, idx)
				}
			}
			t.longer[k] = alts
		}
	}
	return t
}

// Tokenize lexes src according to types (first match wins, with LONGER_ALT support).
func Tokenize(src string, types []*TokenType, diagram core.DiagramType, origin *srcpos.Origin) (*Tokens, error) {
	tbl := prepareTable(types)
	var kinds, starts, ends []int
	dead := make([]uint8, len(types))
	scanners := make([]Scanner, len(types))
	n := len(src)

	match := func(k, p int) int {
		if dead[k] != 0 {
			return -1
		}
		typ := types[k]
		prev := -1
		if len(kinds) > 0 {
			prev = kinds[len(kinds)-1]
		}
		if typ.Match != nil {
			return typ.Match(src, p, prev)
		}
		if typ.Scanner != nil {
			if scanners[k] == nil {
				scanners[k] = typ.Scanner()
			}
			return scanners[k](src, p, prev)
		}
		if typ.Literal != "" {
			if strings.HasPrefix(src[p:], typ.Literal) {
				return p + len(typ.Literal)
			}
			return -1
		}
		if typ.Pattern != nil {
			if loc := typ.Pattern.FindStringIndex(src[p:]); loc != nil && loc[0] == 0 {
				return p + loc[1]
			}
			if typ.Opener != nil {
				if loc := typ.Opener.FindStringIndex(src[p:]); loc != nil && loc[0] == 0 {
					dead[k] = 1
				}
			}
		}
		return -1
	}

	p := 0
scanLoop:
	for p < n {
		c := src[p]
		cands := tbl.every
		if c < 128 {
			cands = tbl.starting[c]
		}
		for _, k := range cands {
			end := match(k, p)
			if end <= p {
				continue
			}
			kind := k
			for _, alt := range tbl.longer[k] {
				altEnd := match(alt, p)
				if altEnd > end {
					kind = alt
					end = altEnd
					break
				}
			}
			if !types[kind].Hidden {
				kinds = append(kinds, kind)
				starts = append(starts, p)
				ends = append(ends, end)
			}
			p = end
			continue scanLoop
		}
		return nil, perr.SyntaxError(origin, diagram, src, p, "", true)
	}
	kinds = append(kinds, -1)
	starts = append(starts, n)
	ends = append(ends, n)
	return &Tokens{Kinds: kinds, Starts: starts, Ends: ends, Src: src}, nil
}

// MatchAccDescr matches accDescr : ... or accDescr { ... } stopping before %%.
func MatchAccDescr(src string, at int) int {
	n := len(src)
	p := at
	for p < n && (src[p] == ' ' || src[p] == '\t') {
		p++
	}
	if !strings.HasPrefix(src[p:], "accDescr") {
		return -1
	}
	p += 8
	q := p
	for q < n && (src[q] == ' ' || src[q] == '\t') {
		q++
	}
	if q < n && src[q] == ':' {
		q++
		for q < n && src[q] != '\n' && src[q] != '\r' {
			if src[q] == '%' && q+1 < n && src[q+1] == '%' {
				break
			}
			q++
		}
		return q
	}
	q = jsstr.SkipSpace(src, q)
	if q < n && src[q] == '{' {
		closeIdx := strings.IndexByte(src[q+1:], '}')
		if closeIdx == -1 {
			return -1
		}
		return q + 1 + closeIdx + 1
	}
	return -1
}

// NewAccDescrToken returns a stateful accDescr token (caching unclosed brace detection).
func NewAccDescrToken(name string) *TokenType {
	if name == "" {
		name = "ACC_DESCR"
	}
	return &TokenType{
		Name:  name,
		First: "\t a",
		Scanner: func() Scanner {
			unclosed := false
			return func(src string, at, _ int) int {
				n := len(src)
				p := at
				for p < n && (src[p] == ' ' || src[p] == '\t') {
					p++
				}
				if !strings.HasPrefix(src[p:], "accDescr") {
					return -1
				}
				p += 8
				q := p
				for q < n && (src[q] == ' ' || src[q] == '\t') {
					q++
				}
				if q < n && src[q] == ':' {
					q++
					for q < n && src[q] != '\n' && src[q] != '\r' {
						if src[q] == '%' && q+1 < n && src[q+1] == '%' {
							break
						}
						q++
					}
					return q
				}
				q = jsstr.SkipSpace(src, q)
				if q < n && src[q] == '{' {
					if unclosed {
						return -1
					}
					closeIdx := strings.IndexByte(src[q+1:], '}')
					if closeIdx == -1 {
						unclosed = true
						return -1
					}
					return q + 1 + closeIdx + 1
				}
				return -1
			}
		},
	}
}

// Common Langium token definitions matching upstream common/tokens.ts.
var (
	TokAccDescr = &TokenType{
		Name:  "ACC_DESCR",
		First: "\t a",
		Match: func(src string, at, _ int) int { return MatchAccDescr(src, at) },
	}
	TokAccTitle = &TokenType{
		Name:  "ACC_TITLE",
		First: "\t a",
		Match: func(src string, at, _ int) int {
			n := len(src)
			p := at
			for p < n && (src[p] == ' ' || src[p] == '\t') {
				p++
			}
			if !strings.HasPrefix(src[p:], "accTitle") {
				return -1
			}
			p += 8
			for p < n && (src[p] == ' ' || src[p] == '\t') {
				p++
			}
			if p >= n || src[p] != ':' {
				return -1
			}
			p++
			for p < n && src[p] != '\n' && src[p] != '\r' {
				if src[p] == '%' && p+1 < n && src[p+1] == '%' {
					break
				}
				p++
			}
			return p
		},
	}
	TokTitle = &TokenType{
		Name:  "TITLE",
		First: "\t t",
		Match: func(src string, at, _ int) int {
			return matchTitleWith(src, at, nil)
		},
	}
	TokString = &TokenType{
		Name:    "STRING",
		Pattern: jsstr.Regexp(`^(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`),
		First:   `"'`,
	}
	TokNewline = &TokenType{
		Name:    "NEWLINE",
		Pattern: jsstr.Regexp(`^\r?\n`),
		First:   "\r\n",
	}
	TokWhitespace = &TokenType{
		Name:    "WHITESPACE",
		Pattern: jsstr.Regexp(`^[\t ]+`),
		Hidden:  true,
		First:   "\t ",
	}
	TokYAML = &TokenType{
		Name:   "YAML",
		Hidden: true,
		First:  "-",
		Opener: jsstr.Regexp(`^---[\t ]*\r?\n`),
		Match: func(src string, at, _ int) int {
			if !strings.HasPrefix(src[at:], "---") {
				return -1
			}
			p := at + 3
			for p < len(src) && (src[p] == ' ' || src[p] == '\t') {
				p++
			}
			if p < len(src) && src[p] == '\r' {
				p++
			}
			if p >= len(src) || src[p] != '\n' {
				return -1
			}
			p++
			// The pattern of upstream prefers a later fence to one that follows
			// immediately.
			for q := p; ; {
				nl := strings.IndexByte(src[q:], '\n')
				if nl == -1 {
					return fenceEnd(src, p)
				}
				q += nl + 1
				if end := fenceEnd(src, q); end != -1 {
					return end
				}
			}
		},
	}
	TokDirective = &TokenType{
		Name:   "DIRECTIVE",
		Hidden: true,
		First:  "\t %",
		Match: func(src string, at, _ int) int {
			p := at
			for p < len(src) && (src[p] == ' ' || src[p] == '\t') {
				p++
			}
			if !strings.HasPrefix(src[p:], "%%{") {
				return -1
			}
			end := strings.Index(src[p+3:], "}%%")
			if end == -1 {
				return -1
			}
			after := p + 3 + end + 3
			if after == len(src) {
				return after
			}
			if src[after] == '\r' && after+1 < len(src) && src[after+1] == '\n' {
				return after + 2
			}
			if src[after] == '\n' {
				return after + 1
			}
			if jsstr.SpaceAt(src, after) > 0 {
				return after
			}
			return -1
		},
	}
	TokSingleLineComment = &TokenType{
		Name:    "SINGLE_LINE_COMMENT",
		Pattern: jsstr.Regexp(`^[\t ]*%%[^\n\r]*`),
		First:   "\t %",
		Hidden:  true,
	}
)

// fenceEnd returns the end of the front matter fence at src[at:], including its
// line break, or -1 if there is none.
func fenceEnd(src string, at int) int {
	if !strings.HasPrefix(src[at:], "---") {
		return -1
	}
	end := at + 3
	rest := src[end:]
	switch {
	case strings.HasPrefix(rest, "\r\n"):
		return end + 2
	case strings.HasPrefix(rest, "\n"):
		return end + 1
	case rest == "" || jsstr.SpaceAt(rest, 0) > 0:
		return end
	}
	return -1
}

func matchTitleWith(src string, at int, forbiddenNext *regexp.Regexp) int {
	n := len(src)
	p := at
	for p < n && (src[p] == ' ' || src[p] == '\t') {
		p++
	}
	if !strings.HasPrefix(src[p:], "title") {
		return -1
	}
	p += 5
	if p < n && (src[p] == ' ' || src[p] == '\t') {
		p++
		for p < n && src[p] != '\n' && src[p] != '\r' {
			if src[p] == '%' && p+1 < n && src[p+1] == '%' {
				break
			}
			p++
		}
		return p
	}
	if forbiddenNext != nil && p < n && forbiddenNext.MatchString(src[p:]) {
		return -1
	}
	return p
}

// TitleBefore returns a TITLE token that does not split longer names matching rest.
func TitleBefore(rest string) *TokenType {
	re := jsstr.Regexp(`^(?:` + rest + `)`)
	return &TokenType{
		Name:  "TITLE",
		First: "\t t",
		Match: func(src string, at, _ int) int { return matchTitleWith(src, at, re) },
	}
}

// Keyword builds a Langium keyword token ending at whitespace, `%%`, or EOF.
func Keyword(word string) *TokenType {
	return &TokenType{
		Name:  word,
		First: string(word[0]),
		Match: func(src string, at, _ int) int {
			if !strings.HasPrefix(src[at:], word) {
				return -1
			}
			end := at + len(word)
			if end == len(src) || jsstr.SpaceAt(src, end) > 0 || strings.HasPrefix(src[end:], "%%") {
				return end
			}
			return -1
		},
	}
}

var (
	reMultiBlank  = jsstr.Regexp(`[\t ]{2,}`)
	reMultiNL     = jsstr.Regexp(`[\n\r]{2,}`)
	reLineLeadWS  = jsstr.Regexp(`(?m)^\s*`)
	reLineTrailWS = jsstr.Regexp(`(?m)\s+$`)
)

func collapseSingle(s string) string {
	return reMultiBlank.ReplaceAllString(jsstr.Trim(s), " ")
}

// TitleValue extracts the normalized title value from a TITLE token.
func TitleValue(s string) string {
	idx := strings.Index(s, "title")
	if idx < 0 {
		return ""
	}
	return collapseSingle(s[idx+5:])
}

// AccTitleValue extracts the normalized value from an ACC_TITLE token.
func AccTitleValue(s string) string {
	idx := strings.IndexByte(s, ':')
	if idx < 0 {
		return ""
	}
	return collapseSingle(s[idx+1:])
}

// AccDescrValue extracts the normalized value from an ACC_DESCR token.
func AccDescrValue(s string) string {
	idx := strings.Index(s, "accDescr")
	if idx < 0 {
		return ""
	}
	rest := jsstr.TrimStart(s[idx+8:])
	if strings.HasPrefix(rest, ":") {
		return collapseSingle(rest[1:])
	}
	open := strings.IndexByte(rest, '{')
	closeIdx := strings.LastIndexByte(rest, '}')
	if open < 0 || closeIdx <= open {
		return ""
	}
	body := rest[open+1 : closeIdx]
	body = reLineLeadWS.ReplaceAllString(body, "")
	body = reLineTrailWS.ReplaceAllString(body, "")
	body = reMultiBlank.ReplaceAllString(body, " ")
	body = reMultiNL.ReplaceAllString(body, "\n")
	return body
}

// StringValue unquotes a single- or double-quoted STRING token.
func StringValue(s string) string {
	if len(s) < 2 {
		return s
	}
	if !strings.ContainsRune(s, '\\') {
		return s[1 : len(s)-1]
	}
	var out strings.Builder
	out.Grow(len(s) - 2)
	for i := 1; i < len(s)-1; i++ {
		if s[i] == '\\' && i+1 < len(s)-1 {
			i++
			switch s[i] {
			case 'b':
				out.WriteByte('\b')
			case 'f':
				out.WriteByte('\f')
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 't':
				out.WriteByte('\t')
			case 'v':
				out.WriteByte('\v')
			case '0':
				out.WriteByte(0)
			default:
				out.WriteByte(s[i])
			}
		} else {
			out.WriteByte(s[i])
		}
	}
	return out.String()
}

// Reader reads tokens for a hand-written parser with Chevrotain-style errors.
type Reader struct {
	I       int
	Kinds   []int
	Tokens  *Tokens
	Types   []*TokenType
	Diagram core.DiagramType
	Origin  *srcpos.Origin
}

// NewReader creates a Reader over tokens.
func NewReader(tokens *Tokens, types []*TokenType, diagram core.DiagramType, origin *srcpos.Origin) *Reader {
	return &Reader{Kinds: tokens.Kinds, Tokens: tokens, Types: types, Diagram: diagram, Origin: origin}
}

func (r *Reader) Kind() int { return r.Kinds[r.I] }

func (r *Reader) TextAt(index int) string {
	return r.Tokens.Src[r.Tokens.Starts[index]:r.Tokens.Ends[index]]
}

func (r *Reader) Text() string { return r.TextAt(r.I) }

func (r *Reader) Take() string {
	s := r.TextAt(r.I)
	r.I++
	return s
}

func (r *Reader) Accept(kind int) bool {
	if r.Kinds[r.I] != kind {
		return false
	}
	r.I++
	return true
}

func (r *Reader) Expect(kind int) string {
	if r.Kinds[r.I] != kind {
		r.Fail("token of type '" + r.Types[kind].Name + "'")
	}
	return r.Take()
}

func (r *Reader) Fail(expected string) {
	found := "end of input"
	if r.Kind() != -1 {
		found = "`" + r.Text() + "`"
	}
	at := r.Tokens.Starts[r.I]
	if r.Kind() == -1 {
		k := r.I
		for k > 0 && jsstr.Trim(r.Tokens.Src[r.Tokens.Starts[k-1]:r.Tokens.Ends[k-1]]) == "" {
			k--
		}
		if k > 0 {
			at = r.Tokens.Ends[k-1]
		}
	}
	perr.Throw(perr.SyntaxError(r.Origin, r.Diagram, r.Tokens.Src, at, "Expecting "+expected+" but found "+found+".", false))
}
