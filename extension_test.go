package pele_test

import (
	"errors"
	"strings"
	"testing"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/info"
)

// notes returns a custom diagram type that renders the text after its keyword.
func notes(keyword string) *pele.Diagram {
	return &pele.Diagram{
		Type:   pele.DiagramType(keyword),
		Detect: func(src string) bool { return strings.HasPrefix(src, keyword) },
		Parse: func(in pele.ParseInput) (any, error) {
			if at := strings.Index(in.Source, "!"); at >= 0 {
				return nil, in.SyntaxError(at, "No shouting.")
			}
			_, text, _ := strings.Cut(in.Source, "\n")
			return pele.DecodeEntities(strings.TrimSpace(text)), nil
		},
		Render: func(model any, in pele.RenderInput) (pele.Rendered, error) {
			width := in.Options.Measurer.Width(model.(string), in.Options.EffectiveFontSize(), pele.StyleBold)
			if width <= 0 || in.Options.Responsive == nil {
				return pele.Rendered{}, errors.New("options are not filled in")
			}
			return pele.Rendered{SVG: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 90 20"><text x="5" y="9">` + model.(string) + `</text></svg>`, Width: 90, Height: 20}, nil
		},
	}
}

func TestOwnDiagram(t *testing.T) {
	// "infographic" starts with the built-in keyword "info".
	const src = "---\nconfig:\n  look: neo\n---\n%% note\ninfographic\n one #35; two\n"
	pele.Register(notes("infographic"))
	if got := pele.DetectType(src); got != "infographic" || !pele.Supports(src) {
		t.Fatalf("detected %q", got)
	}
	r, err := pele.Render(src)
	if err != nil {
		t.Fatal(err)
	}
	if r.Type != "infographic" || r.MermaidType != "infographic" || !strings.Contains(r.SVG, "one # two") {
		t.Errorf("drawn as %+v", r)
	}
	sc, err := pele.RenderScene(src)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Width != 90 || len(sc.Root) != 1 || sc.Root[0].Spans[0].Text != "one # two" {
		t.Errorf("the scene is %+v", sc)
	}
	_, err = pele.Parse(strings.Replace(src, "two", "two!", 1))
	var pe *pele.Error
	if !errors.As(err, &pe) || pe.Line != 7 || pe.Column != 14 || pe.Type != "infographic" {
		t.Errorf("the error is %+v", pe)
	}
	if r, err := pele.Render("info"); err != nil || r.Type != pele.TypeInfo {
		t.Errorf("info is now %q (%v)", r.Type, err)
	}
	// Detect functions are called in order of registration. Replacing a type keeps
	// its position.
	pele.Register(notes("infograph"), notes("infographic"))
	if got := pele.DetectType(src); got != "infographic" {
		t.Errorf("detected %q after another", got)
	}
}

func TestDetectForBuiltin(t *testing.T) {
	d := *info.Diagram
	d.Detect = func(src string) bool { return strings.HasPrefix(src, "about") }
	d.Parse = func(in pele.ParseInput) (any, error) {
		in.Source = "info\n"
		return info.Diagram.Parse(in)
	}
	pele.Register(&d)
	if r, err := pele.Render("about"); err != nil || r.Type != pele.TypeInfo {
		t.Errorf("another keyword gives %q (%v)", r.Type, err)
	}
	pele.Register(info.Diagram)
	if pele.Supports("about") {
		t.Error("the keyword outlives its diagram")
	}
}

func TestRegisterRefuses(t *testing.T) {
	whole := notes("whole")
	for name, change := range map[string]func(d *pele.Diagram){
		"no type":   func(d *pele.Diagram) { d.Type = "" },
		"no parser": func(d *pele.Diagram) { d.Parse = nil },
		"no render": func(d *pele.Diagram) { d.Render = nil },
		"no detect": func(d *pele.Diagram) { d.Detect = nil },
	} {
		d := *whole
		change(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: accepted", name)
				}
			}()
			pele.Register(&d)
		}()
	}
}
