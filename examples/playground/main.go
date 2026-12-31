//go:build js && wasm

// Command playground makes pele-go available to the JavaScript code in web. It
// is compiled to WebAssembly by build.sh.
//
// It defines the global function peleRender, which takes the source of a
// diagram and returns an object with these properties:
//
//   - diagnostics: the problems in the source
//   - svg, type, width, height: the diagram, or a partial preview if there are
//     diagnostics. They are not set if there is nothing to display.
//   - panic: the message of a panic. The other properties are not set.
package main

import (
	"fmt"
	"syscall/js"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

func main() {
	js.Global().Set("peleRender", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return render(args[0].String())
	}))
	select {}
}

func render(src string) (result map[string]any) {
	// A panic that is not recovered ends the program.
	defer func() {
		if r := recover(); r != nil {
			result = map[string]any{"panic": fmt.Sprint(r)}
		}
	}()

	result = make(map[string]any)
	parsed, diagnostics := pele.ParseTolerant(src)
	if parsed != nil {
		if r, err := pele.RenderParsed(parsed); err != nil {
			diagnostics = append(diagnostics, pele.DiagnoseRender(src, err))
		} else {
			result["svg"] = r.SVG
			result["type"] = string(r.Type)
			result["width"] = r.Width
			result["height"] = r.Height
		}
	}
	list := make([]any, len(diagnostics))
	for i, d := range diagnostics {
		list[i] = diagnostic(d)
	}
	result["diagnostics"] = list
	return result
}

func diagnostic(d pele.Diagnostic) map[string]any {
	m := map[string]any{
		"message":    d.Message,
		"suggestion": d.Suggestion,
	}
	if d.Code == pele.ErrUnsupportedDiagram {
		// The suggestion of the package is for programs that use it.
		m["suggestion"] = "Check the diagram keyword."
	}
	if d.Range != nil {
		m["start"] = position(d.Range.Start)
		m["end"] = position(d.Range.End)
	}
	return m
}

func position(p pele.Position) map[string]any {
	return map[string]any{"line": p.Line, "column": p.Column}
}
