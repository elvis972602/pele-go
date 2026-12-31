package preprocess

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

// Preprocessed holds the cleaned diagram text, frontmatter title, merged config, and line offset.
type Preprocessed struct {
	Text         string
	Title        string
	HasTitle     bool
	Config       core.Config
	WithComments string
	LineOffset   int
}

var (
	reHTMLTag = jsstr.Regexp(`<(\w+)([^>]*)>`)
	reAttr    = jsstr.Regexp(`="([^"]*)"`)
	reEntity  = jsstr.Regexp(`#\w+;`)
	reInt     = jsstr.Regexp(`^\+?\d+$`)
)

var unsafeKeys = map[string]bool{
	"__proto__":   true,
	"constructor": true,
	"prototype":   true,
}

// NormalizeLineBreaks replaces \r\n and \r with \n.
func NormalizeLineBreaks(text string) string {
	if !strings.ContainsRune(text, '\r') {
		return text
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

// CleanupComments strips `%%` comment lines (excluding `%%{` directives) and leading whitespace.
func CleanupComments(text string, steps *[][]srcpos.Edit) string {
	if strings.Contains(text, "%%") {
		text = removeCommentLines(text, steps)
	}
	trimmed := jsstr.TrimStart(text)
	if steps != nil {
		*steps = append(*steps, []srcpos.Edit{{From: 0, To: len(text) - len(trimmed), Length: 0}})
	}
	return trimmed
}

// removeCommentLines removes what /^\s*%%(?!{)[^\n]+\n?/gm matches. The blank
// lines before a comment go with it.
func removeCommentLines(text string, steps *[][]srcpos.Edit) string {
	var out strings.Builder
	var edits []srcpos.Edit
	last := 0
	for pos := 0; pos < len(text); {
		at := jsstr.SkipSpace(text, pos)
		body := at + 2
		if strings.HasPrefix(text[at:], "%%") && body < len(text) && text[body] != '{' && text[body] != '\n' {
			end := len(text)
			if nl := strings.IndexByte(text[body:], '\n'); nl != -1 {
				end = body + nl + 1
			}
			out.WriteString(text[last:pos])
			if steps != nil {
				edits = append(edits, srcpos.Edit{From: pos, To: end})
			}
			last, pos = end, end
			continue
		}
		// Every line that starts within the blanks leads to the same place.
		n := strings.IndexAny(text[at:], "\n\r\u2028\u2029")
		if n == -1 {
			break
		}
		_, w := utf8.DecodeRuneInString(text[at+n:])
		pos = at + n + w
	}
	if steps != nil {
		*steps = append(*steps, edits)
	}
	out.WriteString(text[last:])
	return out.String()
}

type frontMatter struct {
	indent string
	body   string
	length int
}

func matchFrontMatter(text string) (frontMatter, bool) {
	cursor := 0
	for w := jsstr.SpaceAt(text, 0); w > 0 && text[cursor] != '\n' && text[cursor] != '\r'; w = jsstr.SpaceAt(text, cursor) {
		cursor += w
	}
	indent := text[:cursor]
	if !strings.HasPrefix(text[cursor:], "---") {
		return frontMatter{}, false
	}

	var openingEnds []int
	for i, end := cursor+3, jsstr.SkipSpace(text, cursor+3); i < end; i++ {
		if text[i] == '\n' || text[i] == '\r' {
			openingEnds = append(openingEnds, i)
		}
	}
	if len(openingEnds) == 0 {
		return frontMatter{}, false
	}

	fence := indent + "---"
	closingEnd := func(i int) int {
		if (text[i] != '\n' && text[i] != '\r') || !strings.HasPrefix(text[i+1:], fence) {
			return -1
		}
		last := -1
		from := i + 1 + len(fence)
		for j, end := from, jsstr.SkipSpace(text, from); j < end; j++ {
			if text[j] == '\n' || text[j] == '\r' {
				last = j
			}
		}
		return last
	}

	needle := "\n" + fence
	lastFence := -1
	searchEnd := len(text)
	for {
		idx := strings.LastIndex(text[:searchEnd], needle)
		if idx <= openingEnds[0] {
			break
		}
		if closingEnd(idx) != -1 {
			lastFence = idx
			break
		}
		searchEnd = idx
	}
	if lastFence == -1 {
		return frontMatter{}, false
	}

	openingEnd := openingEnds[0]
	for _, cand := range openingEnds {
		if cand < lastFence {
			openingEnd = cand
		}
	}

	bodyStart := openingEnd + 1
	firstAt := 0
	if bodyStart > 0 {
		firstAt = bodyStart - 1
	}
	for pos := firstAt; pos <= lastFence; {
		rel := strings.Index(text[pos:], needle)
		if rel == -1 {
			break
		}
		i := pos + rel
		if i > lastFence {
			break
		}
		if i >= bodyStart {
			if end := closingEnd(i); end != -1 {
				return frontMatter{indent: indent, body: text[bodyStart:i], length: end + 1}, true
			}
		}
		pos = i + 1
	}
	return frontMatter{}, false
}

// MergeConfig deep-merges src into dst (ignoring prototype-pollution keys).
func MergeConfig(dst, src core.Config) core.Config {
	if dst == nil {
		dst = core.NewConfig()
	}
	if src == nil {
		return dst
	}
	for _, e := range src.Entries() {
		if unsafeKeys[e.Key] {
			continue
		}
		if srcMap, ok := e.Value.(core.Config); ok {
			if cur, exists := dst.Get(e.Key); exists {
				if curMap, ok2 := cur.(core.Config); ok2 {
					MergeConfig(curMap, srcMap)
					continue
				}
			}
			dst.Set(e.Key, MergeConfig(core.NewConfig(), srcMap))
		} else {
			dst.Set(e.Key, e.Value)
		}
	}
	return dst
}

// parseJSON decodes text into ordered Configs. Unlike a Go map they keep the
// order of the keys, on which the drawing of some diagrams depends.
func parseJSON(text string) (any, error) {
	if !json.Valid([]byte(text)) {
		return nil, errors.New("invalid JSON")
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	return readJSON(dec)
}

func readJSON(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Number:
		return jsstr.ToNumber(t.String()), nil
	case json.Delim:
		if t == '[' {
			list := []any{}
			for dec.More() {
				v, err := readJSON(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
		m := core.NewConfig()
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := readJSON(dec)
			if err != nil {
				return nil, err
			}
			m.Set(key.(string), v)
		}
		_, err := dec.Token()
		return m, err
	}
	return tok, nil
}

type directive struct {
	end  int // of the whole match
	name string
	args string
}

// matchDirective matches upstream's pattern at text[at:], which starts with "%%{":
//
//	%{2}{\s*(?:(\w+)\s*:|(\w+))\s*(?:(\w+)|((?:(?!}%{2}).|\r?\n)*))?\s*(?:}%{2})?
//
// A closing "}%%" is not required, and a bare word as the argument ends it early.
func matchDirective(text string, at int) (directive, bool) {
	word := func(from int) int {
		for from < len(text) && jsstr.IsWord(rune(text[from])) {
			from++
		}
		return from
	}
	from := jsstr.SkipSpace(text, at+3)
	i := word(from)
	if i == from {
		return directive{}, false
	}
	d := directive{name: text[from:i]}
	if j := jsstr.SkipSpace(text, i); j < len(text) && text[j] == ':' {
		i = j + 1
	}
	i = jsstr.SkipSpace(text, i)
	if j := word(i); j > i {
		i = j
	} else {
		from = i
		for i < len(text) && !strings.HasPrefix(text[i:], "}%%") {
			r, w := utf8.DecodeRuneInString(text[i:])
			if r != '\n' && jsstr.IsLineEnd(r) && !strings.HasPrefix(text[i:], "\r\n") {
				break
			}
			i += w
		}
		d.args = text[from:i]
	}
	i = jsstr.SkipSpace(text, i)
	if strings.HasPrefix(text[i:], "}%%") {
		i += 3
	}
	d.end = i
	return d, true
}

func parseDirectives(text string, cfg core.Config, steps *[][]srcpos.Edit) string {
	if !strings.Contains(text, "%%{") {
		return text
	}
	var out strings.Builder
	var edits []srcpos.Edit
	last := 0
	for pos := 0; ; {
		rel := strings.Index(text[pos:], "%%{")
		if rel == -1 {
			break
		}
		start := pos + rel
		d, ok := matchDirective(text, start)
		if !ok {
			pos = start + 1
			continue
		}
		if d.name == "wrap" {
			cfg.Set("wrap", true)
		} else if (d.name == "init" || d.name == "initialize") && d.args != "" {
			// Mermaid ignores an init directive whose body is not valid JSON.
			if raw, err := parseJSON(jsstr.Trim(strings.ReplaceAll(d.args, "'", `"`))); err == nil {
				if m, ok := raw.(core.Config); ok {
					MergeConfig(cfg, m)
				}
			}
		}
		out.WriteString(text[last:start])
		if steps != nil {
			edits = append(edits, srcpos.Edit{From: start, To: d.end})
		}
		last, pos = d.end, d.end
	}
	if steps != nil {
		*steps = append(*steps, edits)
	}
	out.WriteString(text[last:])
	return out.String()
}

// Preprocess matches upstream src/preprocess.ts preprocess().
func Preprocess(source string, steps *[][]srcpos.Edit) (Preprocessed, error) {
	text := NormalizeLineBreaks(source)
	lastClose := -1
	if strings.ContainsRune(text, '<') {
		lastClose = strings.LastIndexByte(text, '>')
	}
	if lastClose > 0 {
		prefix := reHTMLTag.ReplaceAllStringFunc(text[:lastClose+1], func(m string) string {
			sub := reHTMLTag.FindStringSubmatch(m)
			return "<" + sub[1] + reAttr.ReplaceAllString(sub[2], "='$1'") + ">"
		})
		text = prefix + text[lastClose+1:]
	}

	cfg := core.NewConfig()
	var title string
	var hasTitle bool
	lineOffset := 0

	if strings.Contains(text, "---") {
		if front, ok := matchFrontMatter(text); ok {
			body := front.body
			if front.indent != "" {
				lines := strings.Split(body, "\n")
				for i, l := range lines {
					if strings.HasPrefix(l, front.indent) {
						lines[i] = l[len(front.indent):]
					}
				}
				body = strings.Join(lines, "\n")
			}
			parsed, err := util.ParseYaml(body)
			if err != nil {
				return Preprocessed{}, perr.New("Front matter is not valid YAML. "+err.Error(), core.ErrSyntax)
			}
			if rec, ok := parsed.(core.Config); ok {
				if tv, ok := rec.Get("title"); ok && types.Truthy(tv) {
					title = util.YamlString(tv)
					hasTitle = true
				}
				if cv, ok := rec.Get("config"); ok {
					if cmap, ok := cv.(core.Config); ok {
						MergeConfig(cfg, cmap)
					}
				}
				if dm, ok := rec.Get("displayMode"); ok && types.Truthy(dm) {
					gantt := types.ConfigRecord(cfg, "gantt")
					if gantt == nil {
						gantt = core.NewConfig()
						cfg.Set("gantt", gantt)
					}
					gantt.Set("displayMode", util.YamlString(dm))
				}
			}
			lineOffset = strings.Count(text[:front.length], "\n")
			text = text[front.length:]
			if steps != nil {
				*steps = append(*steps, []srcpos.Edit{{From: 0, To: front.length, Length: 0}})
			}
		}
	}

	text = parseDirectives(text, cfg, steps)
	return Preprocessed{
		Text:         CleanupComments(text, nil),
		Title:        title,
		HasTitle:     hasTitle,
		Config:       cfg,
		WithComments: text,
		LineOffset:   lineOffset,
	}, nil
}

func dropColorSemicolons(text, keyword string, steps *[][]srcpos.Edit) string {
	var edits []srcpos.Edit
	from := strings.Index(text, keyword)
	if from == -1 {
		if steps != nil {
			*steps = append(*steps, edits)
		}
		return text
	}
	var out strings.Builder
	last := 0
	for from != -1 {
		lineEnd := len(text)
		for idx := from; idx < len(text); idx++ {
			b := text[idx]
			if b == '\n' || b == '\r' {
				lineEnd = idx
				break
			}
			// Check U+2028 / U+2029 (UTF-8: E2 80 A8 / E2 80 A9)
			if b == 0xe2 && idx+2 < len(text) && text[idx+1] == 0x80 && (text[idx+2] == 0xa8 || text[idx+2] == 0xa9) {
				lineEnd = idx
				break
			}
		}
		afterColon := false
		hash := -1
		for j := from + len(keyword); j < lineEnd; j++ {
			c := text[j]
			if c == ':' {
				afterColon = true
			} else if c == '#' {
				if afterColon {
					hash = j
					break
				}
			} else if jsstr.SpaceAt(text, j) > 0 {
				afterColon = false
			}
		}
		if hash != -1 {
			semi := strings.LastIndexByte(text[:lineEnd], ';')
			if semi > hash {
				if steps != nil {
					edits = append(edits, srcpos.Edit{From: semi, To: semi + 1, Length: 0})
				}
				out.WriteString(text[last:semi])
				last = semi + 1
			}
		}
		if lineEnd >= len(text) {
			break
		}
		next := strings.Index(text[lineEnd+1:], keyword)
		if next == -1 {
			break
		}
		from = lineEnd + 1 + next
	}
	if steps != nil {
		*steps = append(*steps, edits)
	}
	if last == 0 {
		return text
	}
	out.WriteString(text[last:])
	return out.String()
}

// EncodeEntities hides `#name;` entity codes behind Mermaid's placeholders.
func EncodeEntities(text string, steps *[][]srcpos.Edit) string {
	if !strings.ContainsRune(text, '#') {
		return text
	}
	text = dropColorSemicolons(dropColorSemicolons(text, "style", steps), "classDef", steps)
	var edits []srcpos.Edit
	matches := reEntity.FindAllStringIndex(text, -1)
	if len(matches) == 0 {
		if steps != nil {
			*steps = append(*steps, edits)
		}
		return text
	}
	var out strings.Builder
	out.Grow(len(text) + len(matches)*8)
	last := 0
	for _, m := range matches {
		at, end := m[0], m[1]
		inner := text[at+1 : end-1]
		var code string
		if reInt.MatchString(inner) {
			code = "ﬂ°°" + inner + "¶ß"
		} else {
			code = "ﬂ°" + inner + "¶ß"
		}
		if steps != nil {
			edits = append(edits, srcpos.Edit{From: at, To: end, Length: len(code), Text: code})
		}
		out.WriteString(text[last:at])
		out.WriteString(code)
		last = end
	}
	if steps != nil {
		*steps = append(*steps, edits)
	}
	out.WriteString(text[last:])
	return out.String()
}
