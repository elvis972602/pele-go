// Package venn implements venn diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package venn

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

// Subset is a set or overlap of sets with its relative area.
type Subset struct {
	Sets     []string
	Size     float64
	Label    string
	HasLabel bool
}

// TextNode is a line of text shown inside a region.
type TextNode struct {
	Sets     []string
	ID       string
	Label    string
	HasLabel bool
}

// StyleSpec holds style declarations for targets.
type StyleSpec struct {
	Targets []string
	Styles  *core.Map[string, string]
}

// Model is a parsed venn diagram.
//
// It corresponds to VennModel and VennDb in upstream Pele.
type Model struct {
	Title     string
	Subsets   []Subset
	TextNodes []TextNode
	Styles    []StyleSpec
	known     map[string]bool
	current   []string
	indent    bool
}

func normalizeText(s string) string {
	trimmed := jsstr.Trim(s)
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		return trimmed[1 : len(trimmed)-1]
	}
	return trimmed
}

func normalizeIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = normalizeText(id)
	}
	sort.Slice(out, func(i, j int) bool {
		return jsstr.Compare(out[i], out[j]) < 0
	})
	return out
}

func (m *Model) addSubsetData(ids []string, label string, hasLabel bool, size float64, hasSize bool) {
	sets := normalizeIDs(ids)
	m.current = sets
	if len(sets) == 1 {
		m.known[sets[0]] = true
	}
	sz := size
	if !hasSize {
		n := float64(len(ids))
		sz = 10 / (n * n)
	}
	lbl := ""
	if hasLabel && label != "" {
		lbl = normalizeText(label)
	}
	m.Subsets = append(m.Subsets, Subset{Sets: sets, Size: sz, Label: lbl, HasLabel: hasLabel && label != ""})
}

func (m *Model) addTextData(ids []string, id, label string, hasLabel bool) {
	lbl := ""
	if hasLabel && label != "" {
		lbl = normalizeText(label)
	}
	m.TextNodes = append(m.TextNodes, TextNode{Sets: normalizeIDs(ids), ID: normalizeText(id), Label: lbl, HasLabel: hasLabel && label != ""})
}

func (m *Model) addStyleData(ids []string, data [][2]string) {
	styles := core.NewMap[string, string]()
	for _, kv := range data {
		v := kv[1]
		if v != "" {
			v = normalizeText(v)
		}
		styles.Set(kv[0], v)
	}
	m.Styles = append(m.Styles, StyleSpec{Targets: normalizeIDs(ids), Styles: styles})
}

func (m *Model) validateUnionIdentifiers(ids []string) error {
	var unknown []string
	for _, id := range ids {
		norm := normalizeText(id)
		if !m.known[norm] {
			unknown = append(unknown, norm)
		}
	}
	if len(unknown) > 0 {
		return perr.Of("venn", perr.New("unknown set identifier: "+strings.Join(unknown, ", "), core.ErrSemantic))
	}
	return nil
}

const (
	tEnd = iota
	tError
	tEOF
	tNewline
	tVenn
	tTitle
	tSet
	tUnion
	tText
	tIndentText
	tStyle
	tBracketLabel
	tNumeric
	tHexColor
	tRGBColor
	tRGBAColor
	tIdentifier
	tString
	tComma
	tColon
)

var tokenNames = [...]string{
	"$end",
	"INVALID",
	"EOF",
	"NEWLINE",
	"VENN",
	"TITLE",
	"SET",
	"UNION",
	"TEXT",
	"INDENT_TEXT",
	"STYLE",
	"BRACKET_LABEL",
	"NUMERIC",
	"HEXCOLOR",
	"RGBCOLOR",
	"RGBACOLOR",
	"IDENTIFIER",
	"STRING",
	"COMMA",
	"COLON",
}

type keywordSpec struct {
	word string
	typ  int
}

var keywords = []keywordSpec{
	{"venn-beta", tVenn},
	{"set", tSet},
	{"union", tUnion},
	{"text", tText},
	{"style", tStyle},
}

func isWordByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func isDigitByte(c byte) bool {
	return c >= '0' && c <= '9'
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'F') || (c >= 'a' && c <= 'f')
}

type lexer struct {
	src       string
	host      *Model
	text      string
	start     int
	at        int
	lineStart bool
	ended     bool
}

func (l *lexer) byteAt(i int) byte {
	if i < 0 || i >= len(l.src) {
		return 0
	}
	return l.src[i]
}

func (l *lexer) word(at int, w string) bool {
	if at+len(w) > len(l.src) {
		return false
	}
	for k := 0; k < len(w); k++ {
		c := l.src[at+k]
		wc := w[k]
		if c != wc && (c+32 != wc || c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

func (l *lexer) keyword(at int, w string) bool {
	return l.word(at, w) && !isWordByte(l.byteAt(at+len(w)))
}

func (l *lexer) color(at, parts int) int {
	src := l.src
	i := at + 1
	for part := 0; part < parts; part++ {
		i = jsstr.SkipSpace(src, i)
		from := i
		for i < len(src) && (isDigitByte(src[i]) || src[i] == '.') {
			i++
		}
		if i == from {
			return -1
		}
		i = jsstr.SkipSpace(src, i)
		want := byte(',')
		if part == parts-1 {
			want = ')'
		}
		if l.byteAt(i) != want {
			return -1
		}
		i++
	}
	return i
}

func (l *lexer) afterLineFeed(at int) bool {
	k := at - 1
	for k >= 0 && (l.src[k] == ' ' || l.src[k] == '\t') {
		k--
	}
	return k >= 0 && l.src[k] == '\n'
}

func (l *lexer) lineEnd(from int) int {
	if from >= len(l.src) {
		return len(l.src)
	}
	idx := strings.IndexByte(l.src[from:], '\n')
	if idx == -1 {
		return len(l.src)
	}
	return from + idx
}

func (l *lexer) token(typ, end int) int {
	l.text = l.src[l.at:end]
	l.at = end
	return typ
}

func (l *lexer) next() int {
	src := l.src
	n := len(src)
	for {
		i := l.at
		l.start = i
		l.text = ""
		if i >= n {
			if l.ended {
				return tEnd
			}
			l.ended = true
			return tEOF
		}
		c := src[i]
		if c == '%' && l.byteAt(i+1) == '%' && l.byteAt(i+2) != '{' {
			l.at = l.lineEnd(i + 2)
			continue
		}
		if l.lineStart && l.word(i, "title") && l.afterLineFeed(i) && jsstr.Trim(src[min(i+5, n):l.lineEnd(i+5)]) == "" {
			j := l.lineEnd(i + 5)
			for j < n && (src[j] == '\n' || src[j] == '\r') {
				j++
			}
			l.at = j
			continue
		}
		if l.lineStart {
			if c == ' ' || c == '\t' {
				j := i + 1
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				l.at = j
				if l.keyword(j, "text") && l.host.indent {
					l.at = j + 4
					l.lineStart = false
					l.text = src[i:j]
					return tIndentText
				}
				continue
			}
			if c != '\n' && c != '\r' {
				l.host.indent = false
				l.lineStart = false
			}
		}
		if c == '\n' || c == '\r' {
			i++
			for i < n && (src[i] == '\n' || src[i] == '\r') {
				i++
			}
			l.lineStart = true
			return l.token(tNewline, i)
		}
		if c == '%' && l.byteAt(i+1) == '%' {
			l.at = l.lineEnd(i)
			continue
		}
		if c == ' ' || c == '\t' {
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			l.at = i
			continue
		}
		if ((c|32) >= 'a' && (c|32) <= 'z') || c == '_' {
			sep := l.byteAt(i + 5)
			if w := jsstr.SpaceAt(src, i+5); w > 0 && l.word(i, "title") && sep != '\n' && sep != '\r' {
				from := i + 5 + w
				end := from
				for end < n {
					ch := src[end]
					if ch == '#' || ch == '\n' || ch == ';' {
						break
					}
					end++
				}
				if end > from {
					return l.token(tTitle, end)
				}
			}
			for _, kw := range keywords {
				if l.keyword(i, kw.word) && l.byteAt(i+len(kw.word)) != '-' {
					return l.token(kw.typ, i+len(kw.word))
				}
			}
			if l.word(i, "rgb") {
				alpha := (l.byteAt(i+3) | 32) == 'a'
				open := i + 3
				parts := 3
				typ := tRGBColor
				if alpha {
					open = i + 4
					parts = 4
					typ = tRGBAColor
				}
				end := -1
				if l.byteAt(open) == '(' {
					end = l.color(open, parts)
				}
				if end != -1 {
					return l.token(typ, end)
				}
			}
			i++
			for i < n && (isWordByte(src[i]) || src[i] == '-') {
				i++
			}
			return l.token(tIdentifier, i)
		}
		if c == '[' {
			if l.byteAt(i+1) == '"' {
				idx := strings.IndexByte(src[i+2:], '"')
				if idx == -1 || l.byteAt(i+2+idx+1) != ']' {
					return tError
				}
				quote := i + 2 + idx
				l.at = quote + 2
				l.text = src[i+2 : quote]
				return tBracketLabel
			}
			end := i + 1
			for end < n && src[end] != ']' && src[end] != '"' {
				end++
			}
			if end == i+1 || end >= n || src[end] != ']' {
				return tError
			}
			l.at = end + 1
			l.text = jsstr.Trim(src[i+1 : end])
			return tBracketLabel
		}
		if isDigitByte(c) || c == '.' || c == '+' || c == '-' {
			if c == '+' || c == '-' {
				i++
			}
			from := i
			for i < n && isDigitByte(src[i]) {
				i++
			}
			if i > from {
				if l.byteAt(i) == '.' && isDigitByte(l.byteAt(i+1)) {
					i += 2
					for i < n && isDigitByte(src[i]) {
						i++
					}
				}
			} else if l.byteAt(i) == '.' && isDigitByte(l.byteAt(i+1)) {
				i += 2
				for i < n && isDigitByte(src[i]) {
					i++
				}
			} else {
				return tError
			}
			return l.token(tNumeric, i)
		}
		if c == '#' {
			end := i + 1
			for end < i+9 && end < n && isHexByte(src[end]) {
				end++
			}
			if end >= i+4 {
				return l.token(tHexColor, end)
			}
			return tError
		}
		if c == '"' {
			idx := strings.IndexByte(src[i+1:], '"')
			if idx == -1 {
				return tError
			}
			return l.token(tString, i+1+idx+1)
		}
		if c == ',' {
			return l.token(tComma, i+1)
		}
		if c == ':' {
			return l.token(tColon, i+1)
		}
		return tError
	}
}

func parseVenn(src string, db *Model, origin *srcpos.Origin) error {
	const (
		stmtExpected  = "'EOF', 'NEWLINE', 'TITLE', 'SET', 'UNION', 'TEXT', 'INDENT_TEXT', 'STYLE'"
		valueExpected = "'NUMERIC', 'IDENTIFIER', 'STRING', 'HEXCOLOR', 'RGBCOLOR', 'RGBACOLOR'"
	)
	lex := &lexer{src: src, host: db}
	tokType := -1
	peek := func() int {
		if tokType == -1 {
			tokType = lex.next()
		}
		return tokType
	}
	fail := func(expected string) error {
		if peek() == tError {
			return perr.SyntaxError(origin, "venn", src, lex.start, "", true)
		}
		return perr.SyntaxError(origin, "venn", src, lex.start, fmt.Sprintf("Expecting %s, got '%s'", expected, tokenNames[tokType]), false)
	}
	take := func() string {
		tokType = -1
		return lex.text
	}
	expect := func(wanted int) (string, error) {
		if peek() != wanted {
			return "", fail("'" + tokenNames[wanted] + "'")
		}
		return take(), nil
	}
	identifier := func() (string, error) {
		if peek() != tIdentifier && tokType != tString {
			return "", fail("'IDENTIFIER', 'STRING'")
		}
		return take(), nil
	}
	identifiers := func() ([]string, error) {
		first, err := identifier()
		if err != nil {
			return nil, err
		}
		list := []string{first}
		for peek() == tComma {
			take()
			next, err := identifier()
			if err != nil {
				return nil, err
			}
			list = append(list, next)
		}
		return list, nil
	}
	subset := func(ids []string, union bool) error {
		label, hasLabel := "", false
		if peek() == tBracketLabel {
			label = take()
			hasLabel = true
		}
		size, hasSize := 0.0, false
		if peek() == tColon {
			take()
			numStr, err := expect(tNumeric)
			if err != nil {
				return err
			}
			size, _ = strconv.ParseFloat(numStr, 64)
			hasSize = true
		}
		if union {
			if len(ids) < 2 {
				return perr.Of("venn", perr.New("union requires multiple identifiers", core.ErrSemantic))
			}
			if err := db.validateUnionIdentifiers(ids); err != nil {
				return err
			}
		}
		db.addSubsetData(ids, label, hasLabel, size, hasSize)
		db.indent = true
		return nil
	}
	parseText := func(getSets func() ([]string, error)) error {
		kind := peek()
		if kind != tIdentifier && kind != tString && kind != tNumeric {
			return fail("'NUMERIC', 'IDENTIFIER', 'STRING'")
		}
		id := take()
		label, hasLabel := "", false
		if kind != tNumeric && peek() == tBracketLabel {
			label = take()
			hasLabel = true
		}
		sets, err := getSets()
		if err != nil {
			return err
		}
		db.addTextData(sets, id, label, hasLabel)
		return nil
	}
	parseStyle := func() error {
		ids, err := identifiers()
		if err != nil {
			return err
		}
		var styles [][2]string
		for {
			key, err := expect(tIdentifier)
			if err != nil {
				return err
			}
			if _, err := expect(tColon); err != nil {
				return err
			}
			var value string
			if peek() == tString {
				value = take()
			} else {
				var parts []string
				for peek() == tIdentifier || (tokType >= tNumeric && tokType <= tRGBAColor) {
					parts = append(parts, take())
				}
				if len(parts) == 0 {
					return fail(valueExpected)
				}
				value = strings.Join(parts, " ")
			}
			styles = append(styles, [2]string{key, value})
			if peek() != tComma {
				break
			}
			take()
		}
		db.addStyleData(ids, styles)
		return nil
	}

	for peek() == tNewline {
		take()
	}
	if _, err := expect(tVenn); err != nil {
		return err
	}
	for {
		stmt := peek()
		if stmt == tEOF {
			return nil
		}
		if stmt < tNewline || stmt > tStyle || stmt == tVenn {
			return fail(stmtExpected)
		}
		take()
		switch stmt {
		case tTitle:
			db.Title = jsstr.From(lex.text, 6)
		case tSet:
			id, err := identifier()
			if err != nil {
				return err
			}
			if err := subset([]string{id}, false); err != nil {
				return err
			}
		case tUnion:
			ids, err := identifiers()
			if err != nil {
				return err
			}
			if err := subset(ids, true); err != nil {
				return err
			}
		case tText:
			ids, err := identifiers()
			if err != nil {
				return err
			}
			if err := parseText(func() ([]string, error) { return ids, nil }); err != nil {
				return err
			}
		case tIndentText:
			if err := parseText(func() ([]string, error) {
				if db.current == nil {
					return nil, perr.Of("venn", perr.New("text requires set", core.ErrSemantic))
				}
				return db.current, nil
			}); err != nil {
				return err
			}
		case tStyle:
			if err := parseStyle(); err != nil {
				return err
			}
		}
	}
}

type circle struct {
	id   string
	x, y float64
	r    float64
}

type spot struct {
	x, y   float64
	margin float64
}

const tau = math.Pi * 2

func jsonKey(ids []string) string {
	b, _ := json.Marshal(ids)
	return string(b)
}

func keyOf(ids []string) string {
	if len(ids) == 1 {
		return ids[0]
	}
	return jsonKey(ids)
}

func ensurePairwiseSubsets(subsets []Subset) []Subset {
	present := make(map[string]bool, len(subsets))
	sizes := make(map[string]float64)
	for _, s := range subsets {
		sorted := append([]string(nil), s.Sets...)
		sort.Slice(sorted, func(i, j int) bool { return jsstr.Compare(sorted[i], sorted[j]) < 0 })
		present[jsonKey(sorted)] = true
		if len(s.Sets) == 1 {
			sizes[s.Sets[0]] = s.Size
		}
	}
	var added []Subset
	for _, s := range subsets {
		if len(s.Sets) < 3 {
			continue
		}
		members := append([]string(nil), s.Sets...)
		sort.Slice(members, func(i, j int) bool { return jsstr.Compare(members[i], members[j]) < 0 })
		for i := 0; i < len(members)-1; i++ {
			for j := i + 1; j < len(members); j++ {
				pair := []string{members[i], members[j]}
				key := jsonKey(pair)
				if present[key] {
					continue
				}
				present[key] = true
				a, okA := sizes[pair[0]]
				b, okB := sizes[pair[1]]
				sz := 2.5
				if okA && okB {
					sz = math.Min(a, b) / 4
				}
				added = append(added, Subset{Sets: pair, Size: sz})
			}
		}
	}
	if len(added) > 0 {
		out := make([]Subset, 0, len(subsets)+len(added))
		out = append(out, subsets...)
		out = append(out, added...)
		return out
	}
	return subsets
}

func lensArea(r1, r2, d float64) float64 {
	if d >= r1+r2 {
		return 0
	}
	small := math.Min(r1, r2)
	if d <= math.Abs(r1-r2) {
		return math.Pi * small * small
	}
	a1 := r1 * r1 * math.Acos((d*d+r1*r1-r2*r2)/(2*d*r1))
	a2 := r2 * r2 * math.Acos((d*d+r2*r2-r1*r1)/(2*d*r2))
	a3 := 0.5 * math.Sqrt(math.Max((-d+r1+r2)*(d+r1-r2)*(d-r1+r2)*(d+r1+r2), 0))
	return a1 + a2 - a3
}

func distanceForOverlap(r1, r2, area float64) float64 {
	low := math.Abs(r1 - r2)
	high := r1 + r2
	if !(area > 0) {
		return high
	}
	small := math.Min(r1, r2)
	if area >= math.Pi*small*small {
		return low
	}
	for i := 0; i < 48; i++ {
		mid := (low + high) / 2
		if lensArea(r1, r2, mid) > area {
			low = mid
		} else {
			high = mid
		}
	}
	return (low + high) / 2
}

func margin(circles []circle, inside, outside []int, x, y, floor float64) float64 {
	best := math.Inf(1)
	for _, i := range inside {
		c := circles[i]
		dx := x - c.x
		dy := y - c.y
		room := c.r - math.Sqrt(dx*dx+dy*dy)
		if room < best {
			if room < floor {
				return room
			}
			best = room
		}
	}
	for _, i := range outside {
		c := circles[i]
		dx := x - c.x
		dy := y - c.y
		room := math.Sqrt(dx*dx+dy*dy) - c.r
		if room < best {
			if room < floor {
				return room
			}
			best = room
		}
	}
	return best
}

func findSpot(circles []circle, inside, outside []int) spot {
	cx, cy := 0.0, 0.0
	smallest := circles[inside[0]]
	for _, i := range inside {
		c := circles[i]
		cx += c.x / float64(len(inside))
		cy += c.y / float64(len(inside))
		if c.r < smallest.r {
			smallest = c
		}
	}
	r := smallest.r
	x, y := cx, cy
	best := margin(circles, inside, outside, x, y, math.Inf(-1))
	off := 0.0
	consider := func(px, py float64) bool {
		m := margin(circles, inside, outside, px, py, best-r*1e-9)
		if !(m > best-r*1e-9) {
			return false
		}
		dist := math.Hypot(px-cx, py-cy)
		if m > best+r*1e-9 || dist < off-r*1e-9 {
			best = m
			off = dist
			x = px
			y = py
			return true
		}
		return false
	}
	const grid = 10
	for gy := -grid; gy <= grid; gy++ {
		for gx := -grid; gx <= grid; gx++ {
			if gx*gx+gy*gy <= grid*grid {
				consider(smallest.x+(float64(gx)*r)/grid, smallest.y+(float64(gy)*r)/grid)
			}
		}
	}
	step := r / grid
	for round := 0; round < 40 && step > r*1e-6; round++ {
		moved := false
		for k := 0; k < 8; k++ {
			angle := (float64(k) * tau) / 8
			if consider(x+math.Cos(angle)*step, y+math.Sin(angle)*step) {
				moved = true
			}
		}
		if !moved {
			step /= 2
		}
	}
	return spot{x: x, y: y, margin: best}
}

func layoutCircles(subsets []Subset) []circle {
	sizes := core.NewMap[string, float64]()
	for _, s := range subsets {
		for _, id := range s.Sets {
			if !sizes.Has(id) {
				sizes.Set(id, 10)
			}
		}
	}
	for _, s := range subsets {
		if len(s.Sets) == 1 {
			sizes.Set(s.Sets[0], s.Size)
		}
	}
	index := make(map[string]int, sizes.Len())
	circles := make([]circle, 0, sizes.Len())
	largest := 0.0
	for _, e := range sizes.Entries() {
		if !math.IsNaN(e.Value) && !math.IsInf(e.Value, 0) && e.Value > largest {
			largest = e.Value
		}
	}
	if largest == 0 {
		largest = 10
	}
	widest := math.Sqrt(largest / math.Pi)
	for _, e := range sizes.Entries() {
		index[e.Key] = len(circles)
		r := 0.0
		if !math.IsNaN(e.Value) && !math.IsInf(e.Value, 0) && e.Value > 0 {
			r = math.Sqrt(e.Value / math.Pi)
		}
		circles = append(circles, circle{id: e.Key, r: math.Max(r, widest*0.3)})
	}
	n := len(circles)
	if n < 2 {
		return circles
	}
	overlaps := core.NewMap[int, float64]()
	for _, s := range ensurePairwiseSubsets(subsets) {
		if len(s.Sets) != 2 {
			continue
		}
		a := index[s.Sets[0]]
		b := index[s.Sets[1]]
		if a != b {
			lo, hi := a, b
			if a > b {
				lo, hi = b, a
			}
			overlaps.Set(lo*n+hi, s.Size)
		}
	}
	wanted := make(map[int]float64, overlaps.Len())
	for _, e := range overlaps.Entries() {
		wanted[e.Key] = distanceForOverlap(circles[e.Key/n].r, circles[e.Key%n].r, e.Value)
	}
	gap := widest * 0.15
	distance := func(a, b int) float64 {
		if w, ok := wanted[a*n+b]; ok {
			return w
		}
		return circles[a].r + circles[b].r + gap
	}
	if n == 2 {
		circles[1].x = distance(0, 1)
		return circles
	}
	if n == 3 {
		ab := distance(0, 1)
		ac := distance(0, 2)
		bc := distance(1, 2)
		triple := false
		for _, s := range subsets {
			uniq := make(map[string]bool)
			for _, id := range s.Sets {
				uniq[id] = true
			}
			if len(uniq) == 3 {
				triple = true
				break
			}
		}
		for attempt := 0; attempt < 40; attempt++ {
			x := 0.0
			if ab > 0 {
				x = (ab*ab + ac*ac - bc*bc) / (2 * ab)
			}
			circles[1].x = ab
			circles[2].x = math.Max(-ac, math.Min(ac, x))
			circles[2].y = math.Sqrt(math.Max(ac*ac-x*x, 0))
			if !triple || findSpot(circles, []int{0, 1, 2}, nil).margin > widest*0.12 {
				break
			}
			ab *= 0.94
			ac *= 0.94
			bc *= 0.94
		}
		return circles
	}
	total := 0.0
	for _, c := range circles {
		total += 2*c.r + gap
	}
	rounds := min(300, 3000000/(n*n))
	if n <= 64 {
		ring := total / tau
		for i := range circles {
			angle := (float64(i)*tau)/float64(n) - math.Pi/2
			circles[i].x = math.Cos(angle) * ring
			circles[i].y = math.Sin(angle) * ring
		}
	} else {
		cols := int(math.Ceil(math.Sqrt(float64(n))))
		cell := 2*widest + gap
		for i := range circles {
			circles[i].x = float64(i%cols) * cell
			circles[i].y = float64(i/cols) * cell
		}
	}
	dx := make([]float64, n)
	dy := make([]float64, n)
	pulls := make([]int32, n)
	for round := 0; round < rounds; round++ {
		clear(dx)
		clear(dy)
		clear(pulls)
		for a := 0; a < n; a++ {
			for b := a + 1; b < n; b++ {
				overlap, hasOverlap := wanted[a*n+b]
				apart := circles[a].r + circles[b].r + gap
				ux := circles[b].x - circles[a].x
				uy := circles[b].y - circles[a].y
				length := math.Hypot(ux, uy)
				if !hasOverlap && length >= apart {
					continue
				}
				if length < 1e-9 {
					ux = math.Cos(float64(a + b))
					uy = math.Sin(float64(a + b))
					length = 1
				}
				target := apart
				if hasOverlap {
					target = overlap
				}
				move := (length - target) / 2 / length
				dx[a] += ux * move
				dy[a] += uy * move
				dx[b] -= ux * move
				dy[b] -= uy * move
				pulls[a]++
				pulls[b]++
			}
		}
		for i := 0; i < n; i++ {
			if pulls[i] == 0 {
				continue
			}
			circles[i].x += dx[i] / float64(pulls[i])
			circles[i].y += dy[i] / float64(pulls[i])
		}
	}
	return circles
}

func regionPath(circles []circle) string {
	whole := func(c circle) string {
		r := svg.Num(c.r)
		return "M" + svg.Num(c.x-c.r) + "," + svg.Num(c.y) + "A" + r + "," + r + " 0 1 1 " + svg.Num(c.x+c.r) + "," + svg.Num(c.y) + "A" + r + "," + r + " 0 1 1 " + svg.Num(c.x-c.r) + "," + svg.Num(c.y) + "Z"
	}
	if len(circles) == 1 {
		return whole(circles[0])
	}
	within := func(x, y float64, skip, other int) bool {
		for i, c := range circles {
			if i != skip && i != other && math.Hypot(x-c.x, y-c.y) > c.r*(1+1e-9) {
				return false
			}
		}
		return true
	}
	type corner struct {
		x, y float64
		a, b int
	}
	var corners []corner
	for i := 0; i < len(circles); i++ {
		for j := i + 1; j < len(circles); j++ {
			a, b := circles[i], circles[j]
			d := math.Hypot(b.x-a.x, b.y-a.y)
			if d >= a.r+b.r || d <= math.Abs(a.r-b.r) || d == 0 {
				continue
			}
			along := (a.r*a.r - b.r*b.r + d*d) / (2 * d)
			up := math.Sqrt(math.Max(a.r*a.r-along*along, 0))
			mx := a.x + ((b.x-a.x)*along)/d
			my := a.y + ((b.y-a.y)*along)/d
			for _, sign := range [2]float64{1, -1} {
				x := mx + (sign*up*(b.y-a.y))/d
				y := my - (sign*up*(b.x-a.x))/d
				if within(x, y, i, j) {
					corners = append(corners, corner{x, y, i, j})
				}
			}
		}
	}
	if len(corners) < 2 {
		smallest := 0
		for i := 1; i < len(circles); i++ {
			if circles[i].r < circles[smallest].r {
				smallest = i
			}
		}
		sm := circles[smallest]
		for i, c := range circles {
			if i != smallest && math.Hypot(c.x-sm.x, c.y-sm.y)+sm.r > c.r*(1+1e-9) {
				return ""
			}
		}
		return whole(sm)
	}
	cx, cy := 0.0, 0.0
	for _, p := range corners {
		cx += p.x / float64(len(corners))
		cy += p.y / float64(len(corners))
	}
	sort.Slice(corners, func(i, j int) bool {
		return math.Atan2(corners[i].y-cy, corners[i].x-cx) < math.Atan2(corners[j].y-cy, corners[j].x-cx)
	})
	var d strings.Builder
	for i := 0; i < len(corners); i++ {
		from := corners[i]
		to := corners[(i+1)%len(corners)]
		if i == 0 {
			d.WriteString("M" + svg.Num(from.x) + "," + svg.Num(from.y))
		}
		arc := -1
		large := "0"
		narrowest := math.Inf(1)
		for _, ci := range [2]int{from.a, from.b} {
			if ci != to.a && ci != to.b {
				continue
			}
			c := circles[ci]
			start := math.Atan2(from.y-c.y, from.x-c.x)
			sweep := math.Atan2(to.y-c.y, to.x-c.x) - start
			if sweep <= 0 {
				sweep += tau
			}
			mx := c.x + c.r*math.Cos(start+sweep/2)
			my := c.y + c.r*math.Sin(start+sweep/2)
			w := math.Hypot(mx-(from.x+to.x)/2, my-(from.y+to.y)/2)
			if w < narrowest {
				narrowest = w
				arc = ci
				if sweep > math.Pi {
					large = "1"
				} else {
					large = "0"
				}
			}
		}
		if arc == -1 {
			d.WriteString("L" + svg.Num(to.x) + "," + svg.Num(to.y))
		} else {
			r := svg.Num(circles[arc].r)
			d.WriteString("A" + r + "," + r + " 0 " + large + " 1 " + svg.Num(to.x) + "," + svg.Num(to.y))
		}
	}
	d.WriteByte('Z')
	return d.String()
}

const (
	vennRadius = 100.0
	maxGrowth  = 1.6
)

var (
	noStyle       = svg.ResolveStyle(nil)
	reFillOpacity = jsstr.Regexp(`[";]fill-opacity:`)
)

type regionLine struct {
	id    string
	hasID bool
	raw   string
	size  float64
	base  int
	label text.Label
}

type region struct {
	sets   []string
	inside []int
	spot   spot
	lines  []regionLine
	style  svg.ResolvedStyle
	across bool
}

func renderVenn(model *Model, _ core.Config, rc *types.RenderContext) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.8125)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	circles := layoutCircles(model.Subsets)
	index := make(map[string]int, len(circles))
	for i, c := range circles {
		index[c.id] = i
	}

	styles := make(map[string]*core.Map[string, string])
	for _, spec := range model.Styles {
		key := keyOf(spec.Targets)
		merged := styles[key]
		if merged == nil {
			merged = core.NewMap[string, string]()
			styles[key] = merged
		}
		for _, e := range spec.Styles.Entries() {
			merged.Set(e.Key, e.Value)
		}
	}
	styleOf := func(key string) svg.ResolvedStyle {
		declared := styles[key]
		if declared == nil {
			return noStyle
		}
		entries := declared.Entries()
		list := make([]string, len(entries))
		for i, e := range entries {
			list[i] = e.Key + ":" + e.Value
		}
		return svg.ResolveStyle(list)
	}

	neighbors := make([][]int, len(circles))
	for a := 0; a < len(circles); a++ {
		for b := a + 1; b < len(circles); b++ {
			if math.Hypot(circles[a].x-circles[b].x, circles[a].y-circles[b].y) < circles[a].r+circles[b].r {
				neighbors[a] = append(neighbors[a], b)
				neighbors[b] = append(neighbors[b], a)
			}
		}
	}

	stated := core.NewMap[string, Subset]()
	for _, s := range model.Subsets {
		stated.Set(keyOf(s.Sets), s)
	}
	regions := core.NewMap[string, *region]()
	for _, e := range stated.Entries() {
		key, subset := e.Key, e.Value
		seen := make(map[string]bool, len(subset.Sets))
		var sets []string
		for _, id := range subset.Sets {
			if !seen[id] {
				seen[id] = true
				sets = append(sets, id)
			}
		}
		inside := make([]int, len(sets))
		within := make(map[int]bool, len(sets))
		for i, id := range sets {
			ci := index[id]
			inside[i] = ci
			within[ci] = true
		}
		smallest := inside[0]
		for _, i := range inside {
			if circles[i].r < circles[smallest].r {
				smallest = i
			}
		}
		st := styleOf(key)
		txt := ""
		hasTxt := false
		if subset.HasLabel {
			txt = subset.Label
			hasTxt = true
		} else if len(subset.Sets) == 1 {
			txt = subset.Sets[0]
			hasTxt = true
		}
		base := 0
		if st.Bold {
			base |= text.StyleBold
		}
		if st.Italic {
			base |= text.StyleItalic
		}
		var others []int
		for _, i := range neighbors[smallest] {
			if !within[i] {
				others = append(others, i)
			}
		}
		sp := findSpot(circles, inside, others)
		across := len(others) > 0 && sp.margin < circles[smallest].r*0.2
		if across {
			sp = findSpot(circles, inside, nil)
		}
		reg := &region{sets: sets, inside: inside, spot: sp, style: st, across: across}
		if hasTxt && txt != "" {
			fs := small
			if len(sets) == 1 {
				fs = size
			}
			reg.lines = append(reg.lines, regionLine{
				raw:   txt,
				size:  fs,
				base:  base,
				label: text.LayoutLabel(txt, true, false, measurer, fs, 4000, base, rc),
			})
		}
		regions.Set(key, reg)
	}
	for _, node := range model.TextNodes {
		raw := node.ID
		if node.HasLabel {
			raw = node.Label
		}
		if reg, ok := regions.Get(keyOf(node.Sets)); ok {
			reg.lines = append(reg.lines, regionLine{
				id:    node.ID,
				hasID: true,
				raw:   raw,
				size:  tiny,
				label: text.LayoutLabel(raw, true, false, measurer, tiny, 4000, 0, rc),
			})
		}
	}

	largest := 0.0
	for _, c := range circles {
		if c.r > largest {
			largest = c.r
		}
	}
	scale := 1.0
	if largest > 0 {
		scale = vennRadius / largest
	}
	growth := 1.0
	for _, e := range regions.Entries() {
		reg := e.Value
		if reg.spot.margin <= 0 {
			continue
		}
		w, h := 0.0, 0.0
		for _, line := range reg.lines {
			w = math.Max(w, line.label.Width)
			h += line.label.Height
		}
		need := math.Hypot(w, h)/2 + 4
		growth = math.Max(growth, math.Min(need/(reg.spot.margin*scale), maxGrowth))
	}
	scale *= growth

	for _, e := range regions.Entries() {
		reg := e.Value
		room := math.Max(reg.spot.margin*scale*1.8, 72)
		for i := range reg.lines {
			line := &reg.lines[i]
			if line.label.Width > room {
				line.label = text.LayoutLabel(line.raw, true, false, measurer, line.size, room, line.base, rc)
			}
		}
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, c := range circles {
		minX = math.Min(minX, (c.x-c.r)*scale)
		minY = math.Min(minY, (c.y-c.r)*scale)
		maxX = math.Max(maxX, (c.x+c.r)*scale)
		maxY = math.Max(maxY, (c.y+c.r)*scale)
	}
	for _, e := range regions.Entries() {
		reg := e.Value
		wide, tall := 0.0, 0.0
		for _, line := range reg.lines {
			wide = math.Max(wide, line.label.Width)
			tall += line.label.Height
		}
		minX = math.Min(minX, reg.spot.x*scale-wide/2)
		maxX = math.Max(maxX, reg.spot.x*scale+wide/2)
		minY = math.Min(minY, reg.spot.y*scale-tall/2)
		maxY = math.Max(maxY, reg.spot.y*scale+tall/2)
	}
	if len(circles) == 0 {
		minX, minY, maxX, maxY = 0, 0, 0, 0
	}

	titleRaw := ""
	if model.Title != "" {
		titleRaw = normalizeText(model.Title)
	}
	title := text.LayoutLabel(titleRaw, model.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(maxX-minX, title.Width)
	ox := pad + (inner-(maxX-minX))/2 - minX
	oy := pad + titleHeight - minY
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))
	placed := make([]circle, len(circles))
	for i, c := range circles {
		placed[i] = circle{id: c.id, x: c.x*scale + ox, y: c.y*scale + oy, r: c.r * scale}
	}

	setsOut := svg.NewLayer(rc)
	for i, c := range placed {
		color := svg.SeriesColor(i)
		st := noStyle
		if reg, ok := regions.Get(c.id); ok {
			st = reg.style
		}
		setsOut.Element("circle", ` class="pele-venn-set" data-id="`+svg.EscText(c.id)+`" cx="`+svg.Num(c.x)+`" cy="`+svg.Num(c.y)+`" r="`+svg.Num(c.r)+`" fill="`+color+`" fill-opacity="0.2" stroke="`+color+`"`+st.Shape)
	}

	var painted []*region
	for _, e := range regions.Entries() {
		reg := e.Value
		if len(reg.sets) > 1 && reg.style.Shape != "" {
			painted = append(painted, reg)
		}
	}
	under := func(reg *region) string {
		if reg.across {
			return ""
		}
		fill := ""
		if len(reg.sets) == 1 && reFillOpacity.MatchString(reg.style.Shape) {
			fill = reg.style.Shape
		}
		for _, other := range painted {
			allIn := true
			for _, id := range other.sets {
				found := false
				for _, rid := range reg.sets {
					if rid == id {
						found = true
						break
					}
				}
				if !found {
					allIn = false
					break
				}
			}
			if allIn {
				fill = other.style.Shape
			}
		}
		return fill
	}

	tinyStr := svg.Num(tiny)
	overlapsOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	for _, e := range regions.Entries() {
		reg := e.Value
		id := svg.EscText(strings.Join(reg.sets, "|"))
		if len(reg.sets) > 1 && reg.style.Shape != "" {
			cs := make([]circle, len(reg.inside))
			for i, idx := range reg.inside {
				cs[i] = placed[idx]
			}
			d := regionPath(cs)
			if d != "" {
				overlapsOut.Element("path", ` class="pele-venn-overlap" data-id="`+id+`" d="`+d+`" fill="none"`+reg.style.Shape)
			}
		}
		total := 0.0
		for _, line := range reg.lines {
			total += line.label.Height
		}
		if total == 0 {
			continue
		}
		x := reg.spot.x*scale + ox
		y := reg.spot.y*scale + oy - total/2
		fill := under(reg)
		var content strings.Builder
		for _, line := range reg.lines {
			own := reg.style.Text
			if line.hasID {
				own = styleOf(line.id).Text
			}
			color := svg.Ink(fill, own)
			var attrs string
			if !line.hasID {
				attrs = ` class="pele-label"`
				if line.size != size {
					attrs += ` font-size="` + svg.Num(line.size) + `"`
				}
				if color != "" {
					attrs += ` fill="` + color + `"`
				}
				attrs += own
			} else {
				c := color
				if c == "" {
					c = "var(--_m)"
				}
				attrs = ` class="pele-venn-text" data-id="` + svg.EscText(line.id) + `" font-size="` + tinyStr + `" fill="` + c + `"` + own
			}
			content.WriteString(svg.LabelSVG(line.label, x, y+line.label.Height/2, attrs, nil))
			y += line.label.Height
		}
		labelsOut.Begin(` class="pele-venn-region" data-id="` + id + `"`)
		labelsOut.Raw(content.String())
		labelsOut.End()
	}

	docContent := svg.NewLayer(rc)
	docContent.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	docContent.Group(` class="pele-venn-sets"`, setsOut)
	if overlapsOut.Len() > 0 {
		docContent.Group(` class="pele-venn-overlaps"`, overlapsOut)
	}
	if labelsOut.Len() > 0 {
		docContent.Group(` class="pele-venn-labels"`, labelsOut)
	}

	return docContent.Document("venn", width, height, size, rc, svg.Accessible{}, nil), nil
}

// Diagram is the venn diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeVenn,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		m := &Model{Title: in.Title, known: make(map[string]bool)}
		if err := parseVenn(in.Source, m, origin); err != nil {
			return nil, err
		}
		return m, nil
	},
	Render: renderVenn,
}
