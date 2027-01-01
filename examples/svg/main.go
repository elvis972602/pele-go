// Command svg renders a Mermaid file to SVG.
//
//	go run ./examples/svg [-theme name] [-values] [-css file] [-width px] [file.mmd] > diagram.svg
//
// It reads standard input if no file is given.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

func main() {
	theme := flag.String("theme", "", "theme of the SVG: light, dark, or auto for both")
	values := flag.Bool("values", false, "write colors without CSS variables")
	css := flag.String("css", "", "stylesheet to embed in the SVG")
	width := flag.Float64("width", 0, "available width in pixels, or 0 for no limit")
	flag.Parse()

	opts := pele.Options{MaxWidth: *width}
	switch *theme {
	case "":
	case "light":
		opts.Theme = pele.LightTheme()
	case "dark":
		opts.Theme = pele.DarkTheme()
	case "auto":
		opts.Theme, opts.DarkTheme = pele.LightTheme(), pele.DarkTheme()
	default:
		fmt.Fprintf(os.Stderr, "unknown theme %q\n", *theme)
		os.Exit(2)
	}
	if *values {
		opts.Colors = pele.ColorValues
	}

	if err := run(flag.Arg(0), *css, opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path, css string, opts pele.Options) error {
	var src []byte
	var err error
	if path == "" {
		src, err = io.ReadAll(os.Stdin)
	} else {
		src, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	result, err := pele.Render(string(src), opts)
	if err != nil {
		return err
	}
	svg := result.SVG
	if css != "" {
		sheet, err := os.ReadFile(css)
		if err != nil {
			return err
		}
		// The stylesheet applies to the root element, which has the class "pele".
		root := strings.IndexByte(svg, '>') + 1
		svg = svg[:root] + "<style><![CDATA[" + string(sheet) + "]]></style>" + svg[root:]
	}
	_, err = fmt.Println(svg)
	return err
}
