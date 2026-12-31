// Package wardley implements Wardley maps.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package wardley

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Node represents a Wardley map node.
type Node struct {
	ID               string
	Label            string
	X                float64
	Y                float64
	HasCoord         bool
	ClassName        string
	LabelOffsetX     float64
	HasLabelOffsetX  bool
	LabelOffsetY     float64
	HasLabelOffsetY  bool
	InPipeline       bool
	IsPipelineParent bool
	Inertia          bool
	SourceStrategy   string
}

// Link represents a directed/undirected link between two nodes.
type Link struct {
	Source string
	Target string
	Dashed bool
	Label  string
	Flow   string
}

// Trend represents an evolution arrow from a node to targetX.
type Trend struct {
	NodeID  string
	TargetX float64
	TargetY float64
}

// Pipeline groups sub-components under a parent node.
type Pipeline struct {
	NodeID       string
	ComponentIDs []string
}

// Annotation marks a numbered point on the map.
type Annotation struct {
	Number      int
	Coordinates [][2]float64
	Text        string
}

// Note is freeform text on the map.
type Note struct {
	Text string
	X    float64
	Y    float64
}

// Force is an accelerator or deaccelerator arrow.
type Force struct {
	Name string
	X    float64
	Y    float64
}

// AxesConfig holds axis labels and evolution stages.
type AxesConfig struct {
	XLabel          string
	YLabel          string
	Stages          []string
	StageBoundaries []float64
}

// Size holds explicit map width/height.
type Size struct {
	Width  int
	Height int
}

// Model is a parsed Wardley map.
//
// It corresponds to WardleyModel in upstream Pele.
type Model struct {
	Title          string
	AccTitle       string
	AccDescr       string
	Nodes          []*Node
	Links          []Link
	Trends         []Trend
	Pipelines      []Pipeline
	Annotations    []Annotation
	Notes          []Note
	Accelerators   []Force
	Deaccelerators []Force
	AnnotationsBox *[2]float64
	Axes           AxesConfig
	Size           *Size
}

type builder struct {
	nodes          *core.Map[string, *Node]
	labels         map[string]string
	links          []Link
	trends         *core.Map[string, Trend]
	pipelines      *core.Map[string, *Pipeline]
	annotations    []Annotation
	notes          []Note
	accelerators   []Force
	deaccelerators []Force
	annotationsBox *[2]float64
	axes           AxesConfig
	size           *Size
}

func newBuilder() *builder {
	return &builder{
		nodes:     core.NewMap[string, *Node](),
		trends:    core.NewMap[string, Trend](),
		pipelines: core.NewMap[string, *Pipeline](),
	}
}

func (b *builder) addNode(n Node) {
	existing, ok := b.nodes.Get(n.ID)
	if ok {
		cp := n
		if cp.ClassName == "" {
			cp.ClassName = existing.ClassName
		}
		if !cp.HasLabelOffsetX {
			cp.LabelOffsetX = existing.LabelOffsetX
			cp.HasLabelOffsetX = existing.HasLabelOffsetX
		}
		if !cp.HasLabelOffsetY {
			cp.LabelOffsetY = existing.LabelOffsetY
			cp.HasLabelOffsetY = existing.HasLabelOffsetY
		}
		b.nodes.Set(n.ID, &cp)
	} else {
		cp := n
		b.nodes.Set(n.ID, &cp)
	}
	b.labels = nil
}

func (b *builder) resolveNodeID(name string) string {
	if b.nodes.Has(name) {
		return name
	}
	if b.labels == nil {
		b.labels = make(map[string]string)
		for _, e := range b.nodes.Entries() {
			if _, exists := b.labels[e.Value.Label]; !exists {
				b.labels[e.Value.Label] = e.Key
			}
		}
	}
	if id, ok := b.labels[name]; ok {
		return id
	}
	return name
}

func (b *builder) build(title, accTitle, accDescr string) (*Model, error) {
	nodes := make([]*Node, 0, b.nodes.Len())
	for _, e := range b.nodes.Entries() {
		if !e.Value.HasCoord {
			return nil, perr.Of("wardley", perr.New(fmt.Sprintf("Node \"%s\" is missing coordinates", e.Value.Label), core.ErrSemantic))
		}
		nodes = append(nodes, e.Value)
	}
	pipelines := make([]Pipeline, 0, b.pipelines.Len())
	for _, e := range b.pipelines.Entries() {
		pipelines = append(pipelines, *e.Value)
	}
	trends := make([]Trend, 0, b.trends.Len())
	for _, e := range b.trends.Entries() {
		trends = append(trends, e.Value)
	}
	return &Model{
		Title:          title,
		AccTitle:       accTitle,
		AccDescr:       accDescr,
		Nodes:          nodes,
		Links:          b.links,
		Trends:         trends,
		Pipelines:      pipelines,
		Annotations:    b.annotations,
		Notes:          b.notes,
		Accelerators:   b.accelerators,
		Deaccelerators: b.deaccelerators,
		AnnotationsBox: b.annotationsBox,
		Axes:           b.axes,
		Size:           b.size,
	}, nil
}

const (
	tLBracket = iota
	tComma
	tRBracket
	tAt
	tSlash
	tLParen
	tRParen
	tMinus
	tLBrace
	tRBrace
	tNumber
	tArrow
	tLinkPort
	tLinkArrow
	tLinkLabel
	tStrategy
	tWardley
	tSize
	tEvolution
	tAnchor
	tComponent
	tLabel
	tInertia
	tEvolve
	tPipeline
	tNote
	tAnnotations
	tAnnotation
	tAccelerator
	tDeaccelerator
	tName
	tWS
	tAccDescr
	tAccTitle
	tTitle
	tInt
	tString
	tID
	tNewline
)

func scanDigits(src string, from int) int {
	i := from
	for i < len(src) && src[i] >= '0' && src[i] <= '9' {
		i++
	}
	return i
}

func wardleyNumberScanner() common.Scanner {
	from, end := 0, 0
	return func(src string, p, _ int) int {
		if p < from || p >= end {
			from = p
			end = scanDigits(src, p)
		}
		if end == p || end >= len(src) || src[end] != '.' {
			return -1
		}
		stop := scanDigits(src, end+1)
		if stop > end+1 {
			return stop
		}
		return -1
	}
}

func scanNameWithSpaces(src string, at, _ int) int {
	if at >= len(src) {
		return -1
	}
	c := src[at]
	if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
		return -1
	}
	// Negative lookahead: (?!title\s|accTitle|accDescr)
	rest := src[at:]
	if strings.HasPrefix(rest, "title") && len(rest) > 5 && jsstr.SpaceAt(rest, 5) > 0 {
		return -1
	}
	if strings.HasPrefix(rest, "accTitle") || strings.HasPrefix(rest, "accDescr") {
		return -1
	}
	isNameChar := func(i int) (bool, int) {
		if i >= len(src) {
			return false, 0
		}
		b := src[i]
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' || b == '(' || b == ')' || b == '&' {
			return true, 1
		}
		if b == '-' && (i+1 >= len(src) || src[i+1] != '>') {
			return true, 1
		}
		return false, 0
	}
	i := at + 1
	for {
		ok, step := isNameChar(i)
		if !ok {
			break
		}
		i += step
	}
	for {
		j := i
		for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
			j++
		}
		if j == i || j >= len(src) {
			break
		}
		b := src[j]
		if !((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '(') {
			break
		}
		i = j + 1
		for {
			ok, step := isNameChar(i)
			if !ok {
				break
			}
			i += step
		}
	}
	return i
}

func scanInt(src string, at, _ int) int {
	if at >= len(src) {
		return -1
	}
	c := src[at]
	if c == '0' {
		if at+1 < len(src) && src[at+1] == '.' {
			return -1
		}
		return at + 1
	}
	if c < '1' || c > '9' {
		return -1
	}
	i := at + 1
	for i < len(src) && src[i] >= '0' && src[i] <= '9' {
		i++
	}
	if i < len(src) && src[i] == '.' {
		return -1
	}
	return i
}

var (
	reLinkPort  = jsstr.Regexp(`^(?:\+<>|\+>|\+<)`)
	reLinkArrow = jsstr.Regexp(`^(?:-->|-\.->|>|\+'[^']*'<>|\+'[^']*'<|\+'[^']*'>)`)
	reLinkLabel = jsstr.Regexp(`^;[^\n\r]+`)
	reStrategy  = jsstr.Regexp(`^(?:build|buy|outsource|market)`)
	reWS        = jsstr.Regexp(`^[ \t]+`)
	reID        = jsstr.Regexp(`^\w(?:[-\w]*\w)?`)
	tokArrow    = &common.TokenType{Name: "ARROW", Literal: "->"}
	tokLinkArr  = &common.TokenType{Name: "LINK_ARROW", Pattern: reLinkArrow, First: "->+"}
)

func kwTok(name, txt string) *common.TokenType {
	return &common.TokenType{Name: name, Literal: txt}
}

var wardleyTokens = []*common.TokenType{
	{Name: "[", Literal: "["},
	{Name: ",", Literal: ","},
	{Name: "]", Literal: "]"},
	{Name: "@", Literal: "@"},
	{Name: "/", Literal: "/"},
	{Name: "(", Literal: "("},
	{Name: ")", Literal: ")"},
	{Name: "-", Literal: "-", Longer: []*common.TokenType{tokArrow, tokLinkArr, common.TokYAML}},
	{Name: "{", Literal: "{"},
	{Name: "}", Literal: "}"},
	{Name: "WARDLEY_NUMBER", Scanner: wardleyNumberScanner, First: "0123456789"},
	tokArrow,
	{Name: "LINK_PORT", Pattern: reLinkPort, First: "+"},
	tokLinkArr,
	{Name: "LINK_LABEL", Pattern: reLinkLabel, First: ";"},
	{Name: "STRATEGY", Pattern: reStrategy, First: "bom"},
	kwTok("KW_WARDLEY", "wardley-beta"),
	kwTok("KW_SIZE", "size"),
	kwTok("KW_EVOLUTION", "evolution"),
	kwTok("KW_ANCHOR", "anchor"),
	kwTok("KW_COMPONENT", "component"),
	kwTok("KW_LABEL", "label"),
	kwTok("KW_INERTIA", "inertia"),
	kwTok("KW_EVOLVE", "evolve"),
	kwTok("KW_PIPELINE", "pipeline"),
	kwTok("KW_NOTE", "note"),
	kwTok("KW_ANNOTATIONS", "annotations"),
	kwTok("KW_ANNOTATION", "annotation"),
	kwTok("KW_ACCELERATOR", "accelerator"),
	kwTok("KW_DEACCELERATOR", "deaccelerator"),
	{Name: "NAME_WITH_SPACES", Match: scanNameWithSpaces, First: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"},
	{Name: "WS", Pattern: reWS, Hidden: true, First: "\t "},
	common.TokAccDescr,
	common.TokAccTitle,
	common.TokTitle,
	{Name: "INT", Match: scanInt, First: "0123456789"},
	common.TokString,
	{Name: "ID", Pattern: reID, First: "_0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"},
	common.TokNewline,
	common.TokWhitespace,
	common.TokYAML,
	common.TokDirective,
	common.TokSingleLineComment,
}

type labelAst struct {
	negX    bool
	offsetX int
	negY    bool
	offsetY int
}

type stageAst struct {
	name        string
	boundary    float64
	hasBoundary bool
	secondName  string
}

type componentAst struct {
	name       string
	visibility float64
	evolution  float64
	label      *labelAst
	strategy   string
	inertia    bool
}

type pipelineCompAst struct {
	name      string
	evolution float64
	label     *labelAst
}

type linkAst struct {
	from      string
	fromPort  string
	arrow     string
	to        string
	toPort    string
	linkLabel string
}

type wardleyAst struct {
	title    string
	accTitle string
	accDescr string
	size     *Size
	stages   []stageAst
	anchors  []struct {
		name                  string
		visibility, evolution float64
	}
	components []componentAst
	links      []linkAst
	evolves    []struct {
		component string
		target    float64
	}
	pipelines []struct {
		parent     string
		components []pipelineCompAst
	}
	notes []struct {
		text                  string
		visibility, evolution float64
	}
	annotations [][2]float64
	annotation  []struct {
		number int
		x, y   float64
		text   string
	}
	accelerators []struct {
		name string
		x, y float64
	}
	deaccelerators []struct {
		name string
		x, y float64
	}
}

func parseWardley(src string, origin *srcpos.Origin) (wardleyAst, error) {
	toks, err := common.Tokenize(src, wardleyTokens, "wardley", origin)
	if err != nil {
		return wardleyAst{}, err
	}
	var ast wardleyAst
	err = perr.Recover(func() error {
		r := common.NewReader(toks, wardleyTokens, "wardley", origin)
		at := func(kind int) bool { return r.Kind() == kind }
		isName := func() bool { return at(tString) || at(tID) || at(tName) }
		readName := func() string {
			if at(tString) {
				return common.StringValue(r.Take())
			}
			if at(tID) || at(tName) {
				return r.Take()
			}
			r.Fail("a name")
			return ""
		}
		readNumber := func() float64 {
			v, _ := strconv.ParseFloat(r.Expect(tNumber), 64)
			return v
		}
		readInt := func() int {
			v, _ := strconv.Atoi(r.Expect(tInt))
			return v
		}
		readCoord := func() float64 {
			if at(tNumber) {
				v, _ := strconv.ParseFloat(r.Take(), 64)
				return v
			}
			return float64(readInt())
		}
		endOfLine := func() {
			if at(-1) {
				return
			}
			if !at(tNewline) {
				r.Fail("a line break or the end of input")
			}
			for at(tNewline) {
				r.I++
			}
		}
		readPair := func(fn func() float64) (float64, float64) {
			r.Expect(tLBracket)
			a := fn()
			r.Expect(tComma)
			b := fn()
			r.Expect(tRBracket)
			return a, b
		}
		readLabel := func() *labelAst {
			r.Expect(tLabel)
			r.Expect(tLBracket)
			negX := r.Accept(tMinus)
			ox := readInt()
			r.Expect(tComma)
			negY := r.Accept(tMinus)
			oy := readInt()
			r.Expect(tRBracket)
			return &labelAst{negX: negX, offsetX: ox, negY: negY, offsetY: oy}
		}
		readStage := func() stageAst {
			s := stageAst{name: readName()}
			if r.Accept(tAt) {
				s.boundary = readNumber()
				s.hasBoundary = true
			}
			if r.Accept(tSlash) {
				s.secondName = readName()
			}
			return s
		}

		for at(tNewline) {
			r.I++
		}
		r.Expect(tWardley)
		for !at(-1) {
			switch r.Kind() {
			case tNewline:
				r.I++
			case tAccDescr:
				ast.accDescr = common.AccDescrValue(r.Take())
				endOfLine()
			case tAccTitle:
				ast.accTitle = common.AccTitleValue(r.Take())
				endOfLine()
			case tTitle:
				ast.title = common.TitleValue(r.Take())
				endOfLine()
			case tSize:
				r.I++
				r.Expect(tLBracket)
				w := readInt()
				r.Expect(tComma)
				h := readInt()
				r.Expect(tRBracket)
				endOfLine()
				ast.size = &Size{Width: w, Height: h}
			case tEvolution:
				r.I++
				stages := []stageAst{readStage()}
				r.Expect(tArrow)
				stages = append(stages, readStage())
				for r.Accept(tArrow) {
					stages = append(stages, readStage())
				}
				endOfLine()
				ast.stages = stages
			case tAnchor:
				r.I++
				nm := readName()
				v, e := readPair(readNumber)
				endOfLine()
				ast.anchors = append(ast.anchors, struct {
					name                  string
					visibility, evolution float64
				}{nm, v, e})
			case tComponent:
				r.I++
				c := componentAst{name: readName()}
				c.visibility, c.evolution = readPair(readNumber)
				if at(tLabel) {
					c.label = readLabel()
				}
				if at(tLParen) && r.I+1 < len(r.Kinds) && r.Kinds[r.I+1] == tStrategy {
					r.I++
					c.strategy = r.Take()
					r.Expect(tRParen)
				}
				if r.Accept(tInertia) {
					c.inertia = true
				} else if r.Accept(tLParen) {
					r.Expect(tInertia)
					r.Expect(tRParen)
					c.inertia = true
				}
				endOfLine()
				ast.components = append(ast.components, c)
			case tEvolve:
				r.I++
				nm := readName()
				tgt := readNumber()
				endOfLine()
				ast.evolves = append(ast.evolves, struct {
					component string
					target    float64
				}{nm, tgt})
			case tPipeline:
				r.I++
				parent := readName()
				r.Expect(tLBrace)
				r.Expect(tNewline)
				for at(tNewline) {
					r.I++
				}
				var comps []pipelineCompAst
				for {
					r.Expect(tComponent)
					pc := pipelineCompAst{name: readName()}
					r.Expect(tLBracket)
					pc.evolution = readNumber()
					r.Expect(tRBracket)
					if at(tLabel) {
						pc.label = readLabel()
					}
					endOfLine()
					comps = append(comps, pc)
					if !at(tComponent) {
						break
					}
				}
				r.Expect(tRBrace)
				endOfLine()
				ast.pipelines = append(ast.pipelines, struct {
					parent     string
					components []pipelineCompAst
				}{parent, comps})
			case tNote:
				r.I++
				txt := common.StringValue(r.Expect(tString))
				v, e := readPair(readNumber)
				endOfLine()
				ast.notes = append(ast.notes, struct {
					text                  string
					visibility, evolution float64
				}{txt, v, e})
			case tAnnotations:
				r.I++
				x, y := readPair(readCoord)
				endOfLine()
				ast.annotations = append(ast.annotations, [2]float64{x, y})
			case tAnnotation:
				r.I++
				n := readInt()
				r.Expect(tComma)
				x, y := readPair(readCoord)
				txt := common.StringValue(r.Expect(tString))
				endOfLine()
				ast.annotation = append(ast.annotation, struct {
					number int
					x, y   float64
					text   string
				}{n, x, y, txt})
			case tAccelerator, tDeaccelerator:
				slow := r.Kind() == tDeaccelerator
				r.I++
				nm := readName()
				x, y := readPair(readNumber)
				endOfLine()
				if slow {
					ast.deaccelerators = append(ast.deaccelerators, struct {
						name string
						x, y float64
					}{nm, x, y})
				} else {
					ast.accelerators = append(ast.accelerators, struct {
						name string
						x, y float64
					}{nm, x, y})
				}
			default:
				if !isName() {
					r.Fail("a statement")
				}
				lk := linkAst{from: readName()}
				if at(tLinkPort) {
					lk.fromPort = r.Take()
				}
				if at(tLinkArrow) || at(tArrow) {
					lk.arrow = r.Take()
				}
				lk.to = readName()
				if at(tLinkPort) {
					lk.toPort = r.Take()
				}
				if at(tLinkLabel) {
					lk.linkLabel = jsstr.Trim(r.Take()[1:])
				}
				endOfLine()
				ast.links = append(ast.links, lk)
			}
		}
		return nil
	})
	return ast, err
}

func toPercent(v float64, ctx string) (float64, error) {
	norm := v
	if v <= 1 {
		norm = v * 100
	}
	if norm < 0 || norm > 100 || math.IsNaN(norm) {
		return 0, perr.Of("wardley", perr.New(fmt.Sprintf("%s must be between 0-1 (decimal) or 0-100 (percentage). Received: %s", ctx, jsstr.FormatNumber(v)), core.ErrSemantic))
	}
	return norm, nil
}

func toCoords(vis, evo float64, ctx string) (float64, float64, error) {
	x, err := toPercent(evo, ctx+" evolution")
	if err != nil {
		return 0, 0, err
	}
	y, err := toPercent(vis, ctx+" visibility")
	if err != nil {
		return 0, 0, err
	}
	return x, y, nil
}

func flowFromPort(port string) string {
	switch port {
	case "+<>":
		return "bidirectional"
	case "+<":
		return "backward"
	case "+>":
		return "forward"
	default:
		return ""
	}
}

func flowFromArrow(arrow string) (flow, label string) {
	if !strings.HasPrefix(arrow, "+") {
		return "", ""
	}
	if len(arrow) > 2 && arrow[1] == '\'' {
		if end := strings.IndexByte(arrow[2:], '\''); end != -1 {
			label = arrow[2 : 2+end]
		}
	}
	switch {
	case strings.Contains(arrow, "<>"):
		flow = "bidirectional"
	case strings.Contains(arrow, "<"):
		flow = "backward"
	case strings.Contains(arrow, ">"):
		flow = "forward"
	}
	return flow, label
}

func offsets(l *labelAst) (ox float64, hasX bool, oy float64, hasY bool) {
	if l == nil {
		return 0, false, 0, false
	}
	ox = float64(l.offsetX)
	if l.negX {
		ox = -ox
	}
	oy = float64(l.offsetY)
	if l.negY {
		oy = -oy
	}
	return ox, true, oy, true
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func buildWardley(ast wardleyAst, title string) (*Model, error) {
	db := newBuilder()
	if ast.size != nil {
		db.size = ast.size
	}
	if len(ast.stages) > 0 {
		stages := make([]string, len(ast.stages))
		var boundaries []float64
		for i, s := range ast.stages {
			if s.secondName != "" {
				stages[i] = jsstr.Trim(s.name) + " / " + jsstr.Trim(s.secondName)
			} else {
				stages[i] = jsstr.Trim(s.name)
			}
			if s.hasBoundary {
				boundaries = append(boundaries, s.boundary)
			}
		}
		db.axes.Stages = stages
		db.axes.StageBoundaries = boundaries
	}
	for _, a := range ast.anchors {
		x, y, err := toCoords(a.visibility, a.evolution, fmt.Sprintf("Anchor \"%s\"", a.name))
		if err != nil {
			return nil, err
		}
		db.addNode(Node{ID: a.name, Label: a.name, X: x, Y: y, HasCoord: true, ClassName: "anchor"})
	}
	for _, c := range ast.components {
		x, y, err := toCoords(c.visibility, c.evolution, fmt.Sprintf("Component \"%s\"", c.name))
		if err != nil {
			return nil, err
		}
		ox, hasX, oy, hasY := offsets(c.label)
		db.addNode(Node{
			ID: c.name, Label: c.name, X: x, Y: y, HasCoord: true, ClassName: "component",
			LabelOffsetX: ox, HasLabelOffsetX: hasX, LabelOffsetY: oy, HasLabelOffsetY: hasY,
			Inertia: c.inertia, SourceStrategy: c.strategy,
		})
	}
	for _, n := range ast.notes {
		x, y, err := toCoords(n.visibility, n.evolution, fmt.Sprintf("Note \"%s\"", n.text))
		if err != nil {
			return nil, err
		}
		db.notes = append(db.notes, Note{Text: n.text, X: x, Y: y})
	}
	for _, p := range ast.pipelines {
		parent, ok := db.nodes.Get(p.parent)
		if !ok || !parent.HasCoord {
			return nil, perr.Of("wardley", perr.New(fmt.Sprintf("Pipeline \"%s\" must reference an existing component with coordinates.", p.parent), core.ErrSemantic))
		}
		y := parent.Y
		pl := &Pipeline{NodeID: p.parent}
		db.pipelines.Set(p.parent, pl)
		parent.IsPipelineParent = true
		for _, c := range p.components {
			id := p.parent + "_" + c.name
			ox, hasX, oy, hasY := offsets(c.label)
			x, err := toPercent(c.evolution, fmt.Sprintf("Pipeline component \"%s\" evolution", c.name))
			if err != nil {
				return nil, err
			}
			db.addNode(Node{
				ID: id, Label: c.name, X: x, Y: y, HasCoord: true, ClassName: "pipeline-component",
				LabelOffsetX: ox, HasLabelOffsetX: hasX, LabelOffsetY: oy, HasLabelOffsetY: hasY,
			})
			pl.ComponentIDs = append(pl.ComponentIDs, id)
			if nd, ok := db.nodes.Get(id); ok {
				nd.InPipeline = true
			}
		}
	}
	for _, lk := range ast.links {
		dashed := strings.Contains(lk.arrow, "-.->") || strings.Contains(lk.arrow, ".-.")
		arrFlow, arrLbl := flowFromArrow(lk.arrow)
		flow := flowFromPort(lk.fromPort)
		if flow == "" {
			flow = flowFromPort(lk.toPort)
		}
		if flow == "" {
			flow = arrFlow
		}
		lbl := arrLbl
		if lbl == "" {
			lbl = lk.linkLabel
		}
		db.links = append(db.links, Link{
			Source: db.resolveNodeID(lk.from),
			Target: db.resolveNodeID(lk.to),
			Dashed: dashed,
			Label:  lbl,
			Flow:   flow,
		})
	}
	for _, ev := range ast.evolves {
		if nd, ok := db.nodes.Get(ev.component); ok && nd.HasCoord {
			tx, err := toPercent(ev.target, fmt.Sprintf("Evolve target for \"%s\"", ev.component))
			if err != nil {
				return nil, err
			}
			db.trends.Set(ev.component, Trend{NodeID: ev.component, TargetX: tx, TargetY: nd.Y})
		}
	}
	if len(ast.annotations) > 0 {
		x, y, err := toCoords(ast.annotations[0][0], ast.annotations[0][1], "Annotations box")
		if err != nil {
			return nil, err
		}
		db.annotationsBox = &[2]float64{x, y}
	}
	for _, a := range ast.annotation {
		x, y, err := toCoords(a.x, a.y, fmt.Sprintf("Annotation %d", a.number))
		if err != nil {
			return nil, err
		}
		db.annotations = append(db.annotations, Annotation{Number: a.number, Coordinates: [][2]float64{{x, y}}, Text: a.text})
	}
	for _, a := range ast.accelerators {
		x, y, err := toCoords(a.x, a.y, fmt.Sprintf("Accelerator \"%s\"", a.name))
		if err != nil {
			return nil, err
		}
		db.accelerators = append(db.accelerators, Force{Name: a.name, X: x, Y: y})
	}
	for _, d := range ast.deaccelerators {
		x, y, err := toCoords(d.x, d.y, fmt.Sprintf("Deaccelerator \"%s\"", d.name))
		if err != nil {
			return nil, err
		}
		db.deaccelerators = append(db.deaccelerators, Force{Name: d.name, X: x, Y: y})
	}
	t := ast.title
	if t == "" {
		t = title
	}
	accT := ""
	if ast.accTitle != "" {
		accT = reLeadWS.ReplaceAllString(ast.accTitle, "")
	}
	accD := ""
	if ast.accDescr != "" {
		accD = reLineLead.ReplaceAllString(ast.accDescr, "\n")
	}
	return db.build(t, accT, accD)
}

// Diagram is the wardley map diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type:    core.TypeWardley,
	Section: "wardley-beta",
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseWardley(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildWardley(ast, in.Title)
	},
	Render: renderWardley,
}
