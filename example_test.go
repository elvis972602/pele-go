package pele_test

import (
	"errors"
	"fmt"
	"html"
	"strings"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
	"github.com/elvis972602/pele-go/diagrams/pie"
)

func Example() {
	result, err := pele.Render("flowchart LR\n  A[Write] --> B[Render]")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Type, result.Width, result.Height)
	fmt.Println(result.SVG[:4])
	// Output:
	// flowchart 226 64
	// <svg
}

func ExampleRender_error() {
	_, err := pele.Render("flowchart LR\n  A[Write --> B")
	var problem *pele.Error
	if errors.As(err, &problem) {
		fmt.Println(problem.Code, problem.Line)
	}
	// Output:
	// syntax 2
}

// This example reads the model of a pie chart.
func ExampleParse() {
	parsed, err := pele.Parse("pie title Pets\n  \"Dogs\" : 3\n  \"Cats\" : 2")
	if err != nil {
		fmt.Println(err)
		return
	}
	model := parsed.Model.(*pie.Model)
	fmt.Println(model.Title)
	for _, section := range model.Sections.Entries() {
		fmt.Println(section.Key, section.Value)
	}
	// Output:
	// Pets
	// Dogs 3
	// Cats 2
}

func ExampleRenderScene() {
	scene, err := pele.RenderScene("flowchart LR\n  A --> B")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("size:", scene.Width, scene.Height)

	bounds := scene.Lookup("B").Bounds
	item := scene.HitTest(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	fmt.Println("hit:", item.ID)
	// Output:
	// size: 160 64
	// hit: B
}

// This example sets colors for an SVG that is used as an image. The image uses the
// dark theme if the color scheme of the page is dark.
func ExampleTheme() {
	light := pele.LightTheme()
	light.Accent = "#205ea6"
	result, err := pele.Render("flowchart LR\n  A --> B", pele.Options{
		Theme:     light,
		DarkTheme: pele.DarkTheme(),
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(strings.Contains(result.SVG, "@media (prefers-color-scheme:dark)"))
	// Output:
	// true
}

// This example uses a registry that only supports pie charts.
func ExampleNewRegistry() {
	opts := pele.Options{Registry: pele.NewRegistry(pie.Diagram)}
	fmt.Println(pele.Supports("pie", opts))
	fmt.Println(pele.Supports("flowchart LR", opts))
	// Output:
	// true
	// false
}

// This example changes the font size of all flowcharts.
func ExampleRegister_wrap() {
	const src = "flowchart LR\n  A --> B"
	before, _ := pele.Render(src)

	larger := *flowchart.Diagram
	larger.Render = func(model any, in pele.RenderInput) (pele.Rendered, error) {
		in.Options.FontSize = 32
		return flowchart.Diagram.Render(model, in)
	}
	pele.Register(&larger)
	defer pele.Register(flowchart.Diagram)

	after, err := pele.Render(src)
	fmt.Println(after.Height > before.Height, err)
	// Output:
	// true <nil>
}

// This example adds a diagram type.
func ExampleRegister_newType() {
	pele.Register(&pele.Diagram{
		Type:   "banner",
		Detect: func(src string) bool { return strings.HasPrefix(src, "banner") },
		Parse: func(in pele.ParseInput) (any, error) {
			text := strings.TrimSpace(strings.TrimPrefix(in.Source, "banner"))
			if text == "" {
				return nil, in.SyntaxError(len("banner"), "Expecting a text")
			}
			return pele.DecodeEntities(text), nil
		},
		Render: func(model any, in pele.RenderInput) (pele.Rendered, error) {
			text := model.(string)
			size := in.Options.EffectiveFontSize()
			width := int(in.Options.Measurer.Width(text, size, pele.StyleBold)) + 20
			svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 40"><text x="10" y="25" font-weight="bold">%s</text></svg>`,
				width, html.EscapeString(text))
			return pele.Rendered{SVG: svg, Width: width, Height: 40}, nil
		},
	})

	result, err := pele.Render("banner Fish #amp; chips")
	fmt.Println(result.Type, err)
	fmt.Println(result.SVG[strings.Index(result.SVG, ">Fish")+1 : len(result.SVG)-len("</text></svg>")])
	// Output:
	// banner <nil>
	// Fish &amp; chips
}

// gridMeasurer measures a font in which all characters have the same width.
type gridMeasurer struct{}

func (gridMeasurer) Width(text string, size float64, style int) float64 {
	width := 0.6 * size * float64(len([]rune(text)))
	if style&pele.StyleBold != 0 {
		width *= 1.1
	}
	if style&(pele.StyleSub|pele.StyleSup) != 0 {
		width /= 1.2
	}
	return width
}

func ExampleTextMeasurer() {
	const src = "flowchart LR\n  A[Illicit]"
	arial, _ := pele.Render(src)
	mono, _ := pele.Render(src, pele.Options{
		Measurer:   gridMeasurer{},
		FontFamily: "monospace",
	})
	fmt.Println("Arial:", arial.Width)
	fmt.Println("monospace:", mono.Width)
	// Output:
	// Arial: 84
	// monospace: 120
}
