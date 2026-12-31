package util

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

type incompleteErr struct{ msg string }

func (e incompleteErr) Error() string { return e.msg }

const maxYamlDepth = 64

type yamlReader struct {
	lines []string
	i     int
}

func newYamlReader(src string) *yamlReader {
	if strings.ContainsRune(src, '\r') {
		src = strings.ReplaceAll(src, "\r\n", "\n")
		src = strings.ReplaceAll(src, "\r", "\n")
	}
	return &yamlReader{lines: strings.Split(src, "\n")}
}

func (r *yamlReader) skipBlank() {
	for r.i < len(r.lines) {
		t := jsstr.Trim(r.lines[r.i])
		if t != "" && t[0] != '#' && t != "---" {
			break
		}
		r.i++
	}
}

func (r *yamlReader) indent() (int, error) {
	line := r.lines[r.i]
	k := 0
	for k < len(line) && line[k] == ' ' {
		k++
	}
	if k < len(line) && line[k] == '\t' {
		return 0, errors.New("YAML: tabs are not allowed for indentation")
	}
	return k, nil
}

var (
	reYamlInt     = jsstr.Regexp(`^[-+]?(?:0|[1-9][0-9]*)$`)
	reYamlHex     = jsstr.Regexp(`^[-+]?0x[0-9a-fA-F]+$`)
	reYamlOct     = jsstr.Regexp(`^[-+]?0o[0-7]+$`)
	reYamlBin     = jsstr.Regexp(`^[-+]?0b[01]+$`)
	reYamlFloat   = jsstr.Regexp(`^[-+]?(?:[0-9][0-9]*(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][-+]?[0-9]+)?$`)
	reYamlInf     = jsstr.Regexp(`^[-+]?\.(?:inf|Inf|INF)$`)
	reYamlNaN     = jsstr.Regexp(`^\.(?:nan|NaN|NAN)$`)
	reBlockHeader = jsstr.Regexp(`^[|>][-+0-9]*\s*(?:#.*)?$`)
	reBackslashNL = jsstr.Regexp(`\\\n[ \t]*`)
)

func isYamlBlankByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isYamlKeyStart(line string) bool {
	if jsstr.SpaceAt(line, 0) > 0 {
		return true
	}
	switch line[0] {
	case '#', ':', ',', '[', ']', '{', '}', '&', '*', '!', '|', '>', '\'', '"', '%', '@', '`':
		return true
	}
	return false
}

func splitYamlKey(line string) (key string, length int, ok bool) {
	if len(line) == 0 {
		return "", 0, false
	}
	first := line[0]
	var end, colon int
	if first == '"' || first == '\'' {
		i := 1
		for {
			if i >= len(line) {
				return "", 0, false
			}
			c := line[i]
			if first == '"' && c == '\\' {
				i += 2
			} else if c == first {
				if first == '"' || i+1 >= len(line) || line[i+1] != '\'' {
					break
				}
				i += 2
			} else {
				i++
			}
		}
		end = i + 1
		colon = end
		for colon < len(line) && isYamlBlankByte(line[colon]) {
			colon++
		}
		if colon >= len(line) || line[colon] != ':' {
			return "", 0, false
		}
	} else {
		if isYamlKeyStart(line) {
			return "", 0, false
		}
		if first == '-' && (len(line) < 2 || isYamlBlankByte(line[1]) || line[1] == ':' || line[1] == '#') {
			return "", 0, false
		}
		colon = 1
		for colon < len(line) && line[colon] != ':' && line[colon] != '#' {
			colon++
		}
		if colon >= len(line) || line[colon] != ':' {
			return "", 0, false
		}
		end = colon
		for end > 0 && isYamlBlankByte(line[end-1]) {
			end--
		}
	}
	length = colon + 1
	if length < len(line) && !isYamlBlankByte(line[length]) {
		return "", 0, false
	}
	for length < len(line) && isYamlBlankByte(line[length]) {
		length++
	}
	return line[:end], length, true
}

func yamlScalar(raw string) any {
	s := jsstr.Trim(raw)
	if s == "" || s == "~" || s == "null" || s == "Null" || s == "NULL" {
		return nil
	}
	if s == "true" || s == "True" || s == "TRUE" {
		return true
	}
	if s == "false" || s == "False" || s == "FALSE" {
		return false
	}
	c := s[0]
	if c != '-' && c != '+' && c != '.' && (c < '0' || c > '9') {
		return s
	}
	if reYamlInt.MatchString(s) || reYamlFloat.MatchString(s) {
		return jsstr.ToNumber(s)
	}
	if reYamlHex.MatchString(s) || reYamlOct.MatchString(s) || reYamlBin.MatchString(s) {
		neg := s[0] == '-'
		body := s
		if neg || s[0] == '+' {
			body = s[1:]
		}
		v := jsstr.ToNumber(body)
		if neg {
			return -v
		}
		return v
	}
	if reYamlInf.MatchString(s) {
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	if reYamlNaN.MatchString(s) {
		return math.NaN()
	}
	return s
}

var yamlEscapes = map[byte]string{
	'0':  "\x00",
	'a':  "\x07",
	'b':  "\b",
	't':  "\t",
	'n':  "\n",
	'v':  "\v",
	'f':  "\f",
	'r':  "\r",
	'e':  "\x1b",
	' ':  " ",
	'"':  "\"",
	'/':  "/",
	'\\': "\\",
	'N':  "\u0085",
	'_':  "\u00a0",
	'L':  "\u2028",
	'P':  "\u2029",
}

func yamlFold(text string) string {
	if !strings.ContainsRune(text, '\n') {
		return text
	}
	lines := strings.Split(text, "\n")
	last := len(lines) - 1
	for i := 0; i <= last; i++ {
		line := lines[i]
		from := 0
		to := len(line)
		if i > 0 {
			for from < to && (line[from] == ' ' || line[from] == '\t') {
				from++
			}
		}
		if i < last {
			for to > from && (line[to-1] == ' ' || line[to-1] == '\t') {
				to--
			}
		}
		lines[i] = line[from:to]
	}
	joined := strings.Join(lines, "\n")
	var b strings.Builder
	b.Grow(len(joined))
	for i := 0; i < len(joined); {
		if joined[i] != '\n' {
			b.WriteByte(joined[i])
			i++
			continue
		}
		j := i
		for j < len(joined) && joined[j] == '\n' {
			j++
		}
		n := j - i
		if n == 1 {
			b.WriteByte(' ')
		} else {
			for k := 0; k < n-1; k++ {
				b.WriteByte('\n')
			}
		}
		i = j
	}
	return b.String()
}

func yamlUnquoteDouble(body string) (string, error) {
	if !strings.ContainsRune(body, '\\') {
		return yamlFold(body), nil
	}
	s := yamlFold(reBackslashNL.ReplaceAllString(body, ""))
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch != '\\' {
			out.WriteByte(ch)
			continue
		}
		if i+1 >= len(s) {
			return "", errors.New("YAML: unknown escape sequence")
		}
		i++
		e := s[i]
		if e == 'x' || e == 'u' || e == 'U' {
			n := 2
			if e == 'u' {
				n = 4
			} else if e == 'U' {
				n = 8
			}
			if i+1+n > len(s) {
				return "", errors.New("YAML: unknown escape sequence")
			}
			v, err := strconv.ParseUint(s[i+1:i+1+n], 16, 32)
			if err != nil {
				return "", errors.New("YAML: unknown escape sequence")
			}
			out.WriteRune(rune(v))
			i += n
		} else if rep, ok := yamlEscapes[e]; ok {
			out.WriteString(rep)
		} else {
			return "", errors.New("YAML: unknown escape sequence")
		}
	}
	return out.String(), nil
}

func yamlSkip(s string, pos int, commas bool) int {
	for pos < len(s) {
		c := s[pos]
		if c == ' ' || c == '\n' || c == '\t' || c == '\r' || (commas && c == ',') {
			pos++
		} else if c == '#' && (pos == 0 || jsstr.SpaceBefore(s, pos)) {
			nl := strings.IndexByte(s[pos:], '\n')
			if nl == -1 {
				pos = len(s)
			} else {
				pos += nl
			}
		} else {
			break
		}
	}
	return pos
}

func yamlEntryStart(ch byte, separated bool) error {
	if !separated {
		return errors.New("YAML: missed comma between flow collection entries")
	}
	if ch == ',' {
		return errors.New("YAML: expected the node content, but found ','")
	}
	return nil
}

func yamlFlow(s string, pos int, stops string, depth int) (any, int, error) {
	if depth > maxYamlDepth {
		return nil, pos, errors.New("YAML: nesting is too deep")
	}
	pos = yamlSkip(s, pos, false)
	if pos >= len(s) {
		return yamlScalar(""), pos, nil
	}
	ch := s[pos]
	if ch == '{' {
		out := core.NewMap[string, any]()
		pos++
		separated := true
		for {
			pos = yamlSkip(s, pos, false)
			if pos >= len(s) {
				return nil, pos, incompleteErr{"YAML: unexpected end of the stream within a flow collection"}
			}
			if s[pos] == '}' {
				return out, pos + 1, nil
			}
			if err := yamlEntryStart(s[pos], separated); err != nil {
				return nil, pos, err
			}
			key, nextPos, err := yamlFlow(s, pos, ":,}", depth+1)
			if err != nil {
				return nil, nextPos, err
			}
			pos = yamlSkip(s, nextPos, false)
			var val any
			if pos < len(s) && s[pos] == ':' {
				val, pos, err = yamlFlow(s, pos+1, ",}", depth+1)
				if err != nil {
					return nil, pos, err
				}
			}
			out.Set(YamlString(key), val)
			pos = yamlSkip(s, pos, false)
			separated = pos < len(s) && s[pos] == ','
			if separated {
				pos++
			}
		}
	}
	if ch == '[' {
		out := []any{}
		pos++
		separated := true
		for {
			pos = yamlSkip(s, pos, false)
			if pos >= len(s) {
				return nil, pos, incompleteErr{"YAML: unexpected end of the stream within a flow collection"}
			}
			if s[pos] == ']' {
				return out, pos + 1, nil
			}
			if err := yamlEntryStart(s[pos], separated); err != nil {
				return nil, pos, err
			}
			val, nextPos, err := yamlFlow(s, pos, ",]", depth+1)
			if err != nil {
				return nil, nextPos, err
			}
			out = append(out, val)
			pos = yamlSkip(s, nextPos, false)
			separated = pos < len(s) && s[pos] == ','
			if separated {
				pos++
			}
		}
	}
	if ch == '"' {
		end := pos + 1
		for end < len(s) && s[end] != '"' {
			if s[end] == '\\' {
				end += 2
			} else {
				end++
			}
		}
		if end >= len(s) {
			return nil, end, incompleteErr{"YAML: unexpected end of the stream within a double quoted scalar"}
		}
		unq, err := yamlUnquoteDouble(s[pos+1 : end])
		if err != nil {
			return nil, end, err
		}
		return unq, end + 1, nil
	}
	if ch == '\'' {
		end := pos + 1
		for end < len(s) {
			if s[end] == '\'' {
				if end+1 >= len(s) || s[end+1] != '\'' {
					break
				}
				end++
			}
			end++
		}
		if end >= len(s) {
			return nil, end, incompleteErr{"YAML: unexpected end of the stream within a single quoted scalar"}
		}
		return strings.ReplaceAll(yamlFold(s[pos+1:end]), "''", "'"), end + 1, nil
	}
	end := pos
	for end < len(s) {
		c := s[end]
		if strings.IndexByte(stops, c) != -1 && (c != ':' || end+1 >= len(s) || isYamlFlowDelim(s, end+1)) {
			break
		}
		if c == '#' && end > pos && jsstr.SpaceBefore(s, end) {
			nl := strings.IndexByte(s[end:], '\n')
			next := len(s)
			if nl != -1 {
				next = end + nl
			}
			return yamlScalar(yamlFold(jsstr.Trim(s[pos:end]))), next, nil
		}
		end++
	}
	return yamlScalar(yamlFold(jsstr.Trim(s[pos:end]))), end, nil
}

func isYamlFlowDelim(s string, i int) bool {
	b := s[i]
	return jsstr.SpaceAt(s, i) > 0 || b == ',' || b == '[' || b == ']' || b == '{' || b == '}'
}

// yamlLead counts the whitespace before line, a wide character as one column.
func yamlLead(line string) int {
	return jsstr.UTF16Len(line[:jsstr.SkipSpace(line, 0)])
}

func yamlStripComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		} else if c == '"' || c == '\'' {
			quote = c
		} else if c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return s[:i]
		}
	}
	return s
}

func yamlBlockScalar(r *yamlReader, header string, parentIndent int) string {
	folded := header[0] == '>'
	chomp := ""
	if strings.ContainsRune(header, '-') {
		chomp = "-"
	} else if strings.ContainsRune(header, '+') {
		chomp = "+"
	}
	indent := -1
	for i := 1; i < len(header); i++ {
		if header[i] >= '1' && header[i] <= '9' {
			indent = parentIndent + int(header[i]-'0')
			break
		}
	}
	var out []string
	for r.i < len(r.lines) {
		line := r.lines[r.i]
		if jsstr.Trim(line) == "" {
			out = append(out, "")
			r.i++
			continue
		}
		k := yamlLead(line)
		if indent == -1 {
			if k <= parentIndent {
				break
			}
			indent = k
		}
		if k < indent {
			break
		}
		out = append(out, jsstr.From(line, indent))
		r.i++
	}
	trailing := 0
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
		trailing++
	}
	var text string
	if folded {
		var b strings.Builder
		for i, cur := range out {
			if i > 0 {
				prev := out[i-1]
				if cur == "" {
					b.WriteByte('\n')
				} else if prev != "" {
					if (len(prev) > 0 && (prev[0] == ' ' || prev[0] == '\t')) || (len(cur) > 0 && (cur[0] == ' ' || cur[0] == '\t')) {
						b.WriteByte('\n')
					} else {
						b.WriteByte(' ')
					}
				}
			}
			b.WriteString(cur)
		}
		text = b.String()
	} else {
		text = strings.Join(out, "\n")
	}
	if len(out) == 0 {
		if chomp == "+" {
			return strings.Repeat("\n", trailing)
		}
		return ""
	}
	if chomp == "-" {
		return text
	}
	if chomp == "+" {
		return text + strings.Repeat("\n", trailing+1)
	}
	return text + "\n"
}

func yamlInlineValue(r *yamlReader, rest string, indent int) (any, error) {
	if len(rest) == 0 {
		return nil, nil
	}
	first := rest[0]
	if (first == '|' || first == '>') && reBlockHeader.MatchString(rest) {
		return yamlBlockScalar(r, rest, indent), nil
	}
	if first == '{' || first == '[' || first == '"' || first == '\'' {
		start := r.i
		text := rest
		taken := 0
		batch := 1
		for {
			val, end, err := yamlFlow(text, 0, "", 0)
			if err != nil {
				var inc incompleteErr
				if !errors.As(err, &inc) {
					return nil, err
				}
				if start+taken >= len(r.lines) {
					return nil, errors.New(inc.msg)
				}
				stop := start + taken + batch
				if stop > len(r.lines) {
					stop = len(r.lines)
				}
				more := r.lines[start+taken : stop]
				text += "\n" + strings.Join(more, "\n")
				taken += len(more)
				batch *= 2
				continue
			}
			used := strings.Count(text[:end], "\n")
			lineEnd := strings.IndexByte(text[end:], '\n')
			var tail string
			if lineEnd == -1 {
				tail = text[end:]
			} else {
				tail = text[end : end+lineEnd]
			}
			if jsstr.Trim(yamlStripComment(tail)) != "" {
				return nil, errors.New("YAML: unexpected content after a value")
			}
			r.i = start + used
			return val, nil
		}
	}
	text := jsstr.Trim(yamlStripComment(rest))
	for r.i < len(r.lines) {
		line := r.lines[r.i]
		if jsstr.Trim(line) == "" {
			j := r.i
			for j < len(r.lines) && jsstr.Trim(r.lines[j]) == "" {
				j++
			}
			if j >= len(r.lines) || yamlLead(r.lines[j]) <= indent {
				break
			}
			text += strings.Repeat("\n", j-r.i)
			r.i = j
			continue
		}
		if yamlLead(line) <= indent {
			break
		}
		more := jsstr.Trim(yamlStripComment(line))
		if strings.HasSuffix(text, "\n") {
			text += more
		} else {
			text += " " + more
		}
		r.i++
	}
	return yamlScalar(text), nil
}

func yamlBlock(r *yamlReader, minIndent, depth int) (any, error) {
	if depth > maxYamlDepth {
		return nil, errors.New("YAML: nesting is too deep")
	}
	r.skipBlank()
	if r.i >= len(r.lines) {
		return nil, nil
	}
	indent, err := r.indent()
	if err != nil {
		return nil, err
	}
	if indent < minIndent {
		return nil, nil
	}
	line := r.lines[r.i][indent:]

	if line == "-" || strings.HasPrefix(line, "- ") {
		out := []any{}
		for r.i < len(r.lines) {
			r.skipBlank()
			if r.i >= len(r.lines) {
				break
			}
			k, err := r.indent()
			if err != nil {
				return nil, err
			}
			if k != indent {
				break
			}
			cur := r.lines[r.i][indent:]
			if cur != "-" && !strings.HasPrefix(cur, "- ") {
				break
			}
			rest := cur[1:]
			pad := yamlLead(rest) + 1
			body := jsstr.Trim(yamlStripComment(rest))
			if body == "" {
				r.i++
				v, err := yamlBlock(r, indent+1, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			} else if _, _, ok := splitYamlKey(body); ok {
				r.lines[r.i] = strings.Repeat(" ", indent+pad) + jsstr.TrimStart(rest)
				v, err := yamlBlock(r, indent+pad, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			} else {
				r.i++
				v, err := yamlInlineValue(r, jsstr.Trim(rest), indent)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
		}
		return out, nil
	}

	if _, _, ok := splitYamlKey(line); !ok {
		r.i++
		return yamlInlineValue(r, jsstr.Trim(line), indent-1)
	}

	out := core.NewMap[string, any]()
	for r.i < len(r.lines) {
		r.skipBlank()
		if r.i >= len(r.lines) {
			break
		}
		k, err := r.indent()
		if err != nil {
			return nil, err
		}
		if k < indent {
			break
		}
		if k > indent {
			return nil, errors.New("YAML: bad indentation of a mapping entry")
		}
		cur := r.lines[r.i][indent:]
		rawKey, keyLen, ok := splitYamlKey(cur)
		if !ok {
			return nil, errors.New("YAML: can not read a block mapping entry")
		}
		kv, _, err := yamlFlow(rawKey, 0, "", 0)
		if err != nil {
			return nil, err
		}
		key := YamlString(kv)
		rest := cur[keyLen:]
		r.i++
		if jsstr.Trim(yamlStripComment(rest)) == "" {
			r.skipBlank()
			if r.i < len(r.lines) {
				next, err := r.indent()
				if err != nil {
					return nil, err
				}
				nextLine := r.lines[r.i][next:]
				seq := nextLine == "-" || strings.HasPrefix(nextLine, "- ")
				if next > indent || (seq && next == indent) {
					minI := indent + 1
					if seq {
						minI = indent
					}
					v, err := yamlBlock(r, minI, depth+1)
					if err != nil {
						return nil, err
					}
					out.Set(key, v)
				} else {
					out.Set(key, nil)
				}
			} else {
				out.Set(key, nil)
			}
		} else {
			v, err := yamlInlineValue(r, jsstr.Trim(rest), indent)
			if err != nil {
				return nil, err
			}
			out.Set(key, v)
		}
	}
	return out, nil
}

// ParseYaml parses a YAML document covering what Mermaid feeds to js-yaml.
func ParseYaml(src string) (any, error) {
	trimmed := jsstr.Trim(src)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		val, end, err := yamlFlow(trimmed, 0, "", 0)
		if err != nil {
			var inc incompleteErr
			if errors.As(err, &inc) {
				return nil, errors.New(inc.msg)
			}
			return nil, err
		}
		if yamlSkip(trimmed, end, false) == len(trimmed) {
			return val, nil
		}
	}
	r := newYamlReader(src)
	val, err := yamlBlock(r, 0, 0)
	if err != nil {
		return nil, err
	}
	r.skipBlank()
	if r.i < len(r.lines) && jsstr.Trim(r.lines[r.i]) != "..." {
		return nil, errors.New("YAML: end of the stream or a document separator is expected")
	}
	return val, nil
}

// YamlString matches String(v) for a parsed YAML value.
func YamlString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return jsstr.FormatNumber(x)
	case int:
		return strconv.Itoa(x)
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			if item != nil {
				parts[i] = YamlString(item)
			}
		}
		return strings.Join(parts, ",")
	case *core.Map[string, any]:
		return "[object Object]"
	default:
		return ""
	}
}

// YamlNumber matches Number(v) for a parsed YAML value.
func YamlNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	case float64:
		return x
	case int:
		return float64(x)
	default:
		return jsstr.ToNumber(YamlString(v))
	}
}

// YamlJSON matches JSON.stringify(v) for a parsed YAML value.
func YamlJSON(v any) string {
	switch x := v.(type) {
	case string:
		return jsstr.Quote(x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "null"
		}
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = YamlJSON(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *core.Map[string, any]:
		entries := propertyOrder(x.Entries())
		parts := make([]string, len(entries))
		for i, e := range entries {
			parts[i] = jsstr.Quote(e.Key) + ":" + YamlJSON(e.Value)
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return YamlString(v)
}

// propertyOrder returns entries in the order in which JavaScript lists the
// properties of an object: array indexes in ascending order, then other keys in
// insertion order.
func propertyOrder(entries []core.Entry[string, any]) []core.Entry[string, any] {
	out := slices.Clone(entries)
	slices.SortStableFunc(out, func(a, b core.Entry[string, any]) int {
		return cmp.Compare(arrayIndex(a.Key), arrayIndex(b.Key))
	})
	return out
}

// arrayIndex returns the array index that key stands for, or math.MaxUint32,
// which is not an array index, if there is none.
func arrayIndex(key string) uint64 {
	n, err := strconv.ParseUint(key, 10, 32)
	if err != nil || strconv.FormatUint(n, 10) != key {
		return math.MaxUint32
	}
	return n
}
