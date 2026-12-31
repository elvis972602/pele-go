package engine

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/detect"
	"github.com/elvis972602/pele-go/internal/draw"
	"github.com/elvis972602/pele-go/internal/drawing"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/preprocess"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/scene"
)

const (
	DefaultLimit       = 50000
	DefaultOutputLimit = 4_000_000
)

var (
	regMu    sync.RWMutex
	diagrams = make(map[core.DiagramType]*core.Diagram)
	// extensions contains the registered diagrams that have a Detect function,
	// in order of registration. The slice is replaced and never modified.
	extensions []*core.Diagram
)

// Register makes one or more diagram types available to Parse and Render.
func Register(list ...*core.Diagram) {
	regMu.Lock()
	defer regMu.Unlock()
	for _, d := range list {
		if d == nil {
			panic("pele: Register of a nil diagram")
		}
		if d.Type == "" || d.Parse == nil || d.Render == nil {
			panic(fmt.Sprintf("pele: diagram %q needs a Type, Parse and Render", d.Type))
		}
		if d.Detect == nil && !detect.Known(d.Type) {
			panic(fmt.Sprintf("pele: diagram %q is not a built-in type and needs a Detect function", d.Type))
		}
		own := *d
		diagrams[d.Type] = &own
		same := func(e *core.Diagram) bool { return e.Type == own.Type }
		next := slices.Clone(extensions)
		if i := slices.IndexFunc(next, same); own.Detect == nil {
			next = slices.DeleteFunc(next, same)
		} else if i >= 0 {
			next[i] = &own
		} else {
			next = append(next, &own)
		}
		extensions = next
	}
}

// Registered reports whether a diagram type is registered.
func Registered(t core.DiagramType) bool {
	regMu.RLock()
	defer regMu.RUnlock()
	return diagrams[t] != nil
}

// find detects the type of preprocessed text. The returned Diagram is nil if the
// type is not registered.
func find(text string) (types.Detected, *core.Diagram, bool) {
	found, ok := detect.DetectDiagram(text)
	regMu.RLock()
	diagram, own := diagrams[found.Type], extensions
	regMu.RUnlock()
	for _, d := range own {
		if d.Detect(text) {
			if !ok || found.Type != d.Type {
				found = types.Detected{Type: d.Type, MermaidType: core.MermaidType(d.Type)}
			}
			return found, d, true
		}
	}
	return found, diagram, ok
}

// RenderResult is the complete output of Render.
type RenderResult struct {
	Scene       *scene.Scene
	Type        core.DiagramType
	MermaidType core.MermaidType
	SVG         string
	Width       int
	Height      int
	Links       []core.LinkInfo
}

func tagError(found types.Detected, err error) error {
	if err == nil {
		return nil
	}
	var pe *core.Error
	if errors.As(err, &pe) {
		perr.Of(found.Type, pe)
		if pe.MermaidType == "" {
			pe.MermaidType = found.MermaidType
		}
		return builtin.Written(err)
	}
	return err
}

func makeOrigin(rawText, parsedText string, keepComments bool) *srcpos.Origin {
	var once sync.Once
	var steps [][]srcpos.Edit
	var source string
	return &srcpos.Origin{
		Parsed: parsedText,
		Find: func(at int) (string, int) {
			once.Do(func() {
				pre, _ := preprocess.Preprocess(rawText, &steps)
				srcForEnc := pre.WithComments
				if !keepComments {
					srcForEnc = preprocess.CleanupComments(pre.WithComments, &steps)
				}
				preprocess.EncodeEntities(srcForEnc, &steps)
				source = preprocess.NormalizeLineBreaks(rawText) + "\n"
			})
			return source, srcpos.InputOffset(steps, at)
		},
	}
}

// DetectType returns the detected DiagramType for source, or empty string if unrecognized.
func DetectType(src string) core.DiagramType {
	pre, err := preprocess.Preprocess(src, nil)
	if err != nil {
		return ""
	}
	found, _, _ := find(pre.Text)
	return found.Type
}

// Supports reports whether source is a recognized and registered diagram type.
func Supports(src string) bool {
	t := DetectType(src)
	return t != "" && Registered(t)
}

// Parse parses diagram source text with optional limits and config overrides.
func Parse(src string, opts core.Options) (*core.Parsed, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	maxEdges := opts.MaxEdges
	if maxEdges <= 0 {
		maxEdges = builtin.DefaultMaxEdges
	}
	if len(src) > limit && jsstr.UTF16Len(src) > limit {
		return nil, perr.New(fmt.Sprintf("Diagram source is longer than the limit of %d characters.", limit), core.ErrLimit)
	}
	pre, err := preprocess.Preprocess(src, nil)
	if err != nil {
		return nil, err
	}
	found, diagram, ok := find(pre.Text)
	if !ok {
		return nil, perr.New("No diagram type detected for the given text.", core.ErrUnsupportedDiagram)
	}
	if diagram == nil {
		return nil, tagError(found, perr.New(fmt.Sprintf("Diagram type \"%s\" is not supported yet.", found.Type), core.ErrUnsupportedDiagram))
	}
	cfg := pre.Config
	if opts.Config != nil {
		cfg = preprocess.MergeConfig(preprocess.MergeConfig(core.NewConfig(), opts.Config), pre.Config)
	}
	rawForParse := pre.Text
	if diagram.KeepComments {
		rawForParse = pre.WithComments
	}
	parsedSrc := preprocess.EncodeEntities(rawForParse, nil) + "\n"
	origin := makeOrigin(src, parsedSrc, diagram.KeepComments)
	var model any
	parseErr := perr.Recover(func() error {
		var e error
		model, e = diagram.Parse(types.WithOrigin(core.ParseInput{
			Source:     parsedSrc,
			Config:     cfg,
			Title:      pre.Title,
			HasTitle:   pre.HasTitle,
			LineOffset: pre.LineOffset,
			MaxEdges:   maxEdges,
		}, origin))
		return e
	})
	if parseErr != nil {
		return nil, tagError(found, parseErr)
	}
	return types.WithDiagram(&core.Parsed{
		Type:        found.Type,
		MermaidType: found.MermaidType,
		Model:       model,
		Config:      cfg,
	}, diagram), nil
}

// RenderModel renders a previously parsed diagram model to SVG.
func RenderModel(pm *core.Parsed, opts core.Options) (RenderResult, error) {
	return renderModel(pm, opts, false)
}

// RenderDrawing renders pm and requests a scene. Scene is nil in the result if
// the renderer did not return one or modified the SVG afterwards.
func RenderDrawing(pm *core.Parsed, opts core.Options) (RenderResult, error) {
	r, err := renderModel(pm, opts, true)
	if err != nil || r.Scene == nil {
		return r, err
	}
	if r.Scene.RawSVG != "" && r.Scene.RawSVG != r.SVG {
		r.Scene = nil
		return r, nil
	}
	meta := scene.Meta{Type: string(r.Type), MermaidType: string(r.MermaidType), Width: r.Width, Height: r.Height, Links: r.Links}
	drawing.Finish(r.Scene, meta, r.SVG)
	return r, nil
}

func renderModel(pm *core.Parsed, opts core.Options, wantScene bool) (RenderResult, error) {
	var diagram *core.Diagram
	if pm != nil {
		diagram = types.DiagramOf(pm)
	}
	if diagram == nil {
		return RenderResult{}, perr.New("RenderModel requires a non-nil Parsed that Parse returned.", core.ErrSemantic)
	}
	responsive := builtin.Responsive(diagram, pm.Config, opts)
	opts.Responsive = &responsive
	if opts.Measurer == nil {
		opts.Measurer = text.DefaultMeasurer()
	}
	if !diagram.Math {
		opts.Math = nil
	}
	in := types.WithState(core.RenderInput{
		Config:  pm.Config,
		Options: opts,
		Palette: svg.BuildPalette(pm.Type, pm.Config),
	}, &draw.State{WantScene: wantScene})
	var rendered core.Rendered
	renderErr := perr.Recover(func() error {
		var e error
		rendered, e = diagram.Render(pm.Model, in)
		return e
	})
	if renderErr != nil {
		return RenderResult{}, tagError(types.Detected{Type: pm.Type, MermaidType: pm.MermaidType}, renderErr)
	}
	outLimit := opts.OutputLimit
	if outLimit <= 0 {
		outLimit = DefaultOutputLimit
	}
	if len(rendered.SVG) > outLimit && jsstr.UTF16Len(rendered.SVG) > outLimit {
		return RenderResult{}, tagError(types.Detected{Type: pm.Type, MermaidType: pm.MermaidType}, perr.New(fmt.Sprintf("Diagram output is longer than the limit of %d characters.", outLimit), core.ErrLimit))
	}
	for i := range rendered.Links {
		rendered.Links[i].ID = entity.DecodeEntities(rendered.Links[i].ID)
	}
	return RenderResult{
		Scene:       rendered.Scene,
		Type:        pm.Type,
		MermaidType: pm.MermaidType,
		SVG:         rendered.SVG,
		Width:       rendered.Width,
		Height:      rendered.Height,
		Links:       rendered.Links,
	}, nil
}

// Render parses and renders Mermaid text to SVG.
func Render(src string, opts core.Options) (RenderResult, error) {
	pm, err := Parse(src, opts)
	if err != nil {
		return RenderResult{}, err
	}
	return RenderModel(pm, opts)
}
