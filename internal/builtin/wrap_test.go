package builtin_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
)

// wrap registers a changed copy of the flowchart until the test ends.
func wrap(t *testing.T, change func(d *pele.Diagram)) {
	t.Helper()
	d := *flowchart.Diagram
	change(&d)
	pele.Register(&d)
	t.Cleanup(func() { pele.Register(flowchart.Diagram) })
}

func TestMain(m *testing.M) {
	pele.Register(flowchart.Diagram)
	m.Run()
}

const source = "---\ntitle: T\n---\ngraph LR\nA[one two] -->|x| B[$$y$$]\nB --> C[fa:fa-car car]\nclick A \"https://example.com\"\n"

func render(t *testing.T, src string, opts pele.Options) pele.Result {
	t.Helper()
	r, err := pele.Render(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// scene renders src to a scene and compares it with the decoded SVG.
func scene(t *testing.T, src string, opts pele.Options) string {
	t.Helper()
	sc, err := pele.RenderScene(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	want, err := render(t, src, opts).Scene()
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Root) != len(want.Root) {
		t.Errorf("the scene has %d roots, the markup %d", len(sc.Root), len(want.Root))
	}
	return sc.SVG()
}

func TestWrapUnchanged(t *testing.T) {
	for _, opts := range []pele.Options{{}, {MaxWidth: 100}, {Responsive: new(bool)}} {
		want := render(t, source, opts)
		called, native := 0, false
		wrap(t, func(d *pele.Diagram) {
			d.Parse = func(in pele.ParseInput) (any, error) { called++; return flowchart.Diagram.Parse(in) }
			d.Render = func(m any, in pele.RenderInput) (pele.Rendered, error) {
				called++
				out, err := flowchart.Diagram.Render(m, in)
				native = out.Scene != nil
				return out, err
			}
		})
		got := render(t, source, opts)
		if called != 2 {
			t.Fatalf("called %d times", called)
		}
		if got.SVG != want.SVG || got.MermaidType != want.MermaidType || got.Links[0] != want.Links[0] {
			t.Errorf("options %+v draw differently", opts)
		}
		if scene(t, source, opts) != want.SVG {
			t.Errorf("options %+v give another scene", opts)
		}
		if _, err := pele.RenderScene(source, opts); err != nil || !native {
			t.Errorf("options %+v: the scene is read from the markup", opts)
		}
		pele.Register(flowchart.Diagram)
	}
}

func TestWrapOptions(t *testing.T) {
	want := render(t, source, pele.Options{FontSize: 24, Padding: new(float64)})
	wrap(t, func(d *pele.Diagram) {
		d.Render = func(m any, in pele.RenderInput) (pele.Rendered, error) {
			in.Options.FontSize = 24
			in.Options.Padding = new(float64)
			return flowchart.Diagram.Render(m, in)
		}
	})
	if got := render(t, source, pele.Options{}); got.SVG != want.SVG || got.Width != want.Width {
		t.Error("the changed options are not those drawn with")
	}
	if scene(t, source, pele.Options{}) != want.SVG {
		t.Error("the scene does not have the changed options")
	}
}

func TestWrapMarkup(t *testing.T) {
	wrap(t, func(d *pele.Diagram) {
		d.Render = func(m any, in pele.RenderInput) (pele.Rendered, error) {
			out, err := flowchart.Diagram.Render(m, in)
			out.SVG = strings.TrimSuffix(out.SVG, "</svg>") + `<rect class="mark" x="1" y="2" width="3" height="4"/></svg>`
			return out, err
		}
	})
	if !strings.Contains(scene(t, source, pele.Options{}), "mark") {
		t.Error("the change is lost")
	}
	sc, err := pele.RenderScene(source)
	if err != nil {
		t.Fatal(err)
	}
	if n := sc.Root[len(sc.Root)-1]; n.Class != "mark" || n.W != 3 {
		t.Errorf("the scene ends with %+v", n)
	}
}

func TestWrapSyntaxError(t *testing.T) {
	const bad = "---\ntitle: T\n---\n%% note\ngraph TD\nA --> B[#quot;x\n"
	_, want := pele.Parse(bad)
	var seen error
	wrap(t, func(d *pele.Diagram) {
		d.Parse = func(in pele.ParseInput) (any, error) {
			m, err := flowchart.Diagram.Parse(in)
			seen = err
			if m != nil {
				t.Errorf("a model of type %T comes with the error", m)
			}
			return m, err
		}
	})
	_, got := pele.Parse(bad)
	var a, b, c *pele.Error
	if !errors.As(want, &a) || !errors.As(got, &b) || !errors.As(seen, &c) {
		t.Fatalf("errors %v, %v and %v", want, got, seen)
	}
	if a.Message != b.Message || a.Line != b.Line || a.Column != b.Column || a.Snippet != b.Snippet || a.MermaidType != b.MermaidType {
		t.Errorf("got %+v\nwant %+v", b, a)
	}
	if c.Line != 6 || !strings.Contains(c.Message, "#quot;") {
		t.Errorf("the extension sees %+v", c)
	}
}

func TestZeroInput(t *testing.T) {
	want := render(t, "graph LR\nA[one] --> B[two]\n", pele.Options{})
	m, err := flowchart.Diagram.Parse(pele.ParseInput{Source: "graph LR\nA[one] --> B[two]"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := flowchart.Diagram.Render(m, pele.RenderInput{})
	if err != nil {
		t.Fatal(err)
	}
	if got.SVG != want.SVG {
		t.Error("zero input draws differently")
	}
	var pe *pele.Error
	if _, err := flowchart.Diagram.Parse(pele.ParseInput{}); !errors.As(err, &pe) {
		t.Errorf("no text gives %v", err)
	}
	if _, err := flowchart.Diagram.Parse(pele.ParseInput{Source: "graph TD\nA["}); !errors.As(err, &pe) || pe.Line != 2 {
		t.Errorf("an open label gives %v", err)
	}
	if _, err := flowchart.Diagram.Render("text", pele.RenderInput{}); !errors.As(err, &pe) {
		t.Errorf("another model gives %v", err)
	}
	if e := (pele.ParseInput{Source: "a\nbc"}).SyntaxError(3, "no"); e.Line != 2 || e.Column != 2 {
		t.Errorf("position %d:%d", e.Line, e.Column)
	}
	if (pele.RenderInput{}).Icon("x") != "" || (pele.RenderInput{}).TypesetMath("x", 1) != nil {
		t.Error("zero input resolves something")
	}
}

// Results of icon and math resolvers are cached for a render call, including
// concurrent calls by a wrapper.
func TestResolversAreShared(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]int{}
	ask := func(key string) {
		mu.Lock()
		defer mu.Unlock()
		asked[key]++
	}
	opts := pele.Options{
		MaxWidth: 80,
		Icons:    func(name string) string { ask(name); return "<path/>" },
		Math: func(tex string, size float64) *pele.MathMarkup {
			ask(tex)
			return &pele.MathMarkup{SVG: "<g/>", Width: 9, Height: 9}
		},
	}
	want := render(t, source, opts)
	for _, name := range []string{"fa:fa-car", "y"} {
		if asked[name] != 1 {
			t.Errorf("%s: asked %d times", name, asked[name])
		}
	}
	clear(asked)
	wrap(t, func(d *pele.Diagram) {
		d.Render = func(m any, in pele.RenderInput) (pele.Rendered, error) {
			if in.Icon("fa:fa-car") == "" || in.TypesetMath("y", 16) == nil {
				t.Error("the extension cannot resolve")
			}
			var wait sync.WaitGroup
			for range 4 {
				wait.Go(func() {
					if out, err := flowchart.Diagram.Render(m, in); err != nil || out.SVG != want.SVG {
						t.Error("one of several drawings differs")
					}
				})
			}
			wait.Wait()
			return flowchart.Diagram.Render(m, in)
		}
	})
	if got := render(t, source, opts); got.SVG != want.SVG {
		t.Error("draws differently")
	}
	for _, name := range []string{"fa:fa-car", "y"} {
		if asked[name] != 1 {
			t.Errorf("%s: asked %d times by the extension", name, asked[name])
		}
	}
	// A resolver that is replaced by the wrapper does not use the cache.
	wrap(t, func(d *pele.Diagram) {
		d.Render = func(m any, in pele.RenderInput) (pele.Rendered, error) {
			in.Icon("fa:fa-car")
			in.Options.Icons = func(string) string { return `<path class="own"/>` }
			return flowchart.Diagram.Render(m, in)
		}
	})
	if got := render(t, source, opts); !strings.Contains(got.SVG, "own") {
		t.Error("the extension's icon is not drawn")
	}
}

// Options.Math is only available if Diagram.Math is true.
func TestMathSwitch(t *testing.T) {
	opts := pele.Options{Math: func(string, float64) *pele.MathMarkup {
		return &pele.MathMarkup{SVG: `<g class="tex"/>`, Width: 9, Height: 9}
	}}
	for _, on := range []bool{true, false} {
		wrap(t, func(d *pele.Diagram) {
			d.Math = on
			d.Render = func(m any, in pele.RenderInput) (pele.Rendered, error) {
				if (in.TypesetMath("y", 16) != nil) != on {
					t.Errorf("math %v: wrong for the extension", on)
				}
				return flowchart.Diagram.Render(m, in)
			}
		})
		if strings.Contains(render(t, source, opts).SVG, `class="tex"`) != on {
			t.Errorf("math %v: wrong in the drawing", on)
		}
	}
}

// A formula without a size is treated as not typeset.
func TestMathWithoutSize(t *testing.T) {
	want := render(t, source, pele.Options{Math: func(string, float64) *pele.MathMarkup { return nil }})
	got := render(t, source, pele.Options{Math: func(string, float64) *pele.MathMarkup {
		return &pele.MathMarkup{SVG: `<g class="tex"/>`}
	}})
	if got.SVG != want.SVG {
		t.Error("the formula is drawn")
	}
}
