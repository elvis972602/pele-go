package fontmeasure_test

import (
	"fmt"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
	"github.com/elvis972602/pele-go/fontmeasure"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

// This example lays out a diagram for the Go fonts. To use a font file, read it
// with os.ReadFile.
func Example() {
	regular, err := opentype.Parse(goregular.TTF)
	if err != nil {
		fmt.Println(err)
		return
	}
	bold, err := opentype.Parse(gobold.TTF)
	if err != nil {
		fmt.Println(err)
		return
	}
	measurer, err := fontmeasure.New(fontmeasure.Fonts{
		Text: []fontmeasure.Family{{Regular: regular, Bold: bold}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}

	pele.Register(flowchart.Diagram)
	const src = "flowchart LR\n  A[Illicit]"
	arial, err := pele.Render(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	goFont, err := pele.Render(src, pele.Options{
		Measurer:   measurer,
		FontFamily: "Go, sans-serif",
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Arial:", arial.Width)
	fmt.Println("Go:", goFont.Width)
	// Output:
	// Arial: 84
	// Go: 88
}
