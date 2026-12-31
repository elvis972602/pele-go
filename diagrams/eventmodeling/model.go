package eventmodeling

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// EmLane represents a swimlane in the event model.
type EmLane struct {
	Index     int
	Label     string
	Group     string
	Namespace string
}

// EmBox represents a placed frame box.
type EmBox struct {
	ID        string
	Kind      string // "ui", "processor", "command", "readmodel", "event"
	Entity    string
	Name      string
	Namespace string
	Reset     bool
	Lane      *EmLane
	Data      string
	HasData   bool
	DataType  string
}

// EmRelation connects a source box to a target box.
type EmRelation struct {
	Source *EmBox
	Target *EmBox
}

// EmNote is a note attached to a frame.
type EmNote struct {
	Frame    string
	Text     string
	DataType string
}

// EmSpecification is a Given/When/Then block attached to a frame.
type EmSpecification struct {
	Frame string
	Given []string
	When  []string
	Then  []string
}

// Model is a parsed event model.
//
// It corresponds to EventModelingModel in upstream Pele.
type Model struct {
	Title          string
	AccTitle       string
	AccDescr       string
	Boxes          []*EmBox
	Lanes          []*EmLane
	Relations      []EmRelation
	Notes          []EmNote
	Specifications []EmSpecification
	Entities       []string
}

var kindMap = map[string]string{
	"ui":        "ui",
	"pcr":       "processor",
	"processor": "processor",
	"rmo":       "readmodel",
	"readmodel": "readmodel",
	"cmd":       "command",
	"command":   "command",
	"evt":       "event",
	"event":     "event",
}

type groupSpec struct {
	first  int
	label  string
	prefix string
}

var groupSpecs = map[string]groupSpec{
	"trigger": {0, "UI/Automation", "UI/A: "},
	"state":   {100, "Command/Read Model", "C/RM: "},
	"stream":  {200, "Events", "Stream: "},
}

func groupOf(kind string) string {
	switch kind {
	case "ui", "processor":
		return "trigger"
	case "event":
		return "stream"
	default:
		return "state"
	}
}

func blockText(raw string) string {
	open := strings.IndexByte(raw, '{')
	closeIdx := strings.LastIndexByte(raw, '}')
	inner := ""
	if open != -1 && closeIdx > open {
		inner = raw[open+1 : closeIdx]
	} else if open == -1 && len(raw) >= 2 {
		inner = raw[1 : len(raw)-1]
	}
	lines := strings.Split(strings.ReplaceAll(inner, "\r", ""), "\n")
	for len(lines) > 0 && jsstr.Trim(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && jsstr.Trim(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	indent := math.MaxInt
	for _, line := range lines {
		if jsstr.Trim(line) == "" {
			continue
		}
		d := jsstr.UTF16Len(line) - jsstr.UTF16Len(jsstr.TrimStart(line))
		if d < indent {
			indent = d
		}
	}
	if indent == math.MaxInt {
		indent = 0
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = jsstr.TrimEnd(jsstr.From(line, indent))
	}
	return strings.Join(out, "\n")
}

var (
	reLeadingWS = jsstr.Regexp(`^\s+`)
	reNewlineWS = jsstr.Regexp(`\n\s+`)
)

func buildEventModel(ast *eventModelAst, title string) (*Model, error) {
	ids := make(map[string]struct{}, len(ast.Frames))
	for _, frame := range ast.Frames {
		if _, dup := ids[frame.Name]; dup {
			loc := srcpos.Locate(ast.Origin, ast.Source, frame.Offset)
			pe := perr.Of("eventmodeling", perr.New(`Duplicate event modeling frame ID "`+frame.Name+`" on line `+strconv.Itoa(loc.Line), core.ErrSemantic))
			pe.Line = loc.Line
			return nil, pe
		}
		ids[frame.Name] = struct{}{}
	}

	dataMap := make(map[string]string, len(ast.DataEntities))
	for _, entity := range ast.DataEntities {
		if _, ok := dataMap[entity.Name]; !ok {
			dataMap[entity.Name] = entity.DataBlockValue
		}
	}

	laneOf := make(map[string]*EmLane)
	var lanes []*EmLane
	nextIdx := make(map[string]int)
	getLane := func(kind, namespace string, hasNS bool) *EmLane {
		group := groupOf(kind)
		key := group
		if hasNS {
			key = group + " " + namespace
		}
		if found, ok := laneOf[key]; ok {
			return found
		}
		gs := groupSpecs[group]
		index := gs.first
		label := gs.label
		if hasNS {
			if n, ok := nextIdx[group]; ok {
				index = n
			} else {
				index = gs.first + 1
			}
			nextIdx[group] = index + 1
			label = gs.prefix + namespace
		}
		l := &EmLane{Index: index, Label: label, Group: group, Namespace: namespace}
		laneOf[key] = l
		lanes = append(lanes, l)
		return l
	}

	boxes := make([]*EmBox, 0, len(ast.Frames))
	var relations []EmRelation
	for idx, frame := range ast.Frames {
		parts := strings.Split(frame.EntityIdentifier, ".")
		hasNS := len(parts) == 2
		ns := ""
		name := frame.EntityIdentifier
		if hasNS {
			ns = parts[0]
			name = parts[1]
		}
		kind, ok := kindMap[frame.ModelEntityType]
		if !ok {
			kind = "event"
		}
		dataText := ""
		hasData := frame.HasDataInline
		if hasData {
			dataText = blockText(frame.DataInlineValue)
		}
		if frame.DataReference != nil {
			if block, ok := dataMap[frame.DataReference.RefText]; ok {
				dataText = blockText(block)
				hasData = true
			}
		}
		box := &EmBox{
			ID:        frame.Name,
			Kind:      kind,
			Entity:    frame.EntityIdentifier,
			Name:      name,
			Namespace: ns,
			Reset:     frame.Type == "EmResetFrame",
			Lane:      getLane(kind, ns, hasNS),
			Data:      dataText,
			HasData:   hasData,
			DataType:  frame.DataType,
		}
		boxes = append(boxes, box)

		if len(frame.SourceFrames) > 0 {
			wanted := make(map[string]struct{}, len(frame.SourceFrames))
			for _, ref := range frame.SourceFrames {
				wanted[ref.RefText] = struct{}{}
			}
			for _, src := range boxes {
				if _, ok := wanted[src.ID]; ok {
					relations = append(relations, EmRelation{Source: src, Target: box})
				}
			}
		} else if idx > 0 && !box.Reset {
			for i := idx - 1; i >= 0; i-- {
				if boxes[i].Lane != box.Lane {
					relations = append(relations, EmRelation{Source: boxes[i], Target: box})
					break
				}
			}
		}
	}

	sort.Slice(lanes, func(i, j int) bool {
		return lanes[i].Index < lanes[j].Index
	})

	notes := make([]EmNote, len(ast.NoteEntities))
	for i, n := range ast.NoteEntities {
		notes[i] = EmNote{Frame: n.SourceFrame.RefText, Text: blockText(n.DataBlockValue), DataType: n.DataType}
	}
	extractNames := func(stmts []emGwtStatement) []string {
		out := make([]string, len(stmts))
		for i, s := range stmts {
			out[i] = s.EntityIdentifier.RefText
		}
		return out
	}
	specs := make([]EmSpecification, len(ast.GwtEntities))
	for i, g := range ast.GwtEntities {
		specs[i] = EmSpecification{
			Frame: g.SourceFrame.RefText,
			Given: extractNames(g.GivenStatements),
			When:  extractNames(g.WhenStatements),
			Then:  extractNames(g.ThenStatements),
		}
	}

	outTitle := title
	if ast.HasTitle {
		if tv := common.TitleValue(ast.Title); tv != "" {
			outTitle = tv
		}
	}
	accTitle := ""
	if ast.HasAccTitle {
		accTitle = reLeadingWS.ReplaceAllString(common.AccTitleValue(ast.AccTitle), "")
	}
	accDescr := ""
	if ast.HasAccDescr {
		accDescr = reNewlineWS.ReplaceAllString(common.AccDescrValue(ast.AccDescr), "\n")
	}

	return &Model{
		Title:          outTitle,
		AccTitle:       accTitle,
		AccDescr:       accDescr,
		Boxes:          boxes,
		Lanes:          lanes,
		Relations:      relations,
		Notes:          notes,
		Specifications: specs,
		Entities:       ast.ModelEntities,
	}, nil
}
