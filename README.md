<div align="center">

<img src="docs/images/icon.svg" width="128" height="128" alt="">

# pele-go

[English](README.md) | [繁體中文](README.zh-TW.md) | [简体中文](README.zh-CN.md)

[![Go Reference](https://pkg.go.dev/badge/github.com/elvis972602/pele-go.svg)](https://pkg.go.dev/github.com/elvis972602/pele-go)

</div>

pele-go renders [Mermaid](https://mermaid.js.org) diagrams to SVG in pure Go. It needs no browser, JavaScript runtime or third-party module. Try it in the [playground](https://elvis972602.github.io/pele-go/), which runs in the browser.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.svg">
  <img src="docs/images/overview-light.svg" alt="Flowchart: Mermaid text is parsed into a model, which is rendered as SVG for web pages or as a scene for canvases and GUIs.">
</picture>

It is an unofficial port of [Pele](https://github.com/obsidianmd/pele) 1.13.0 by kepano, and is not affiliated with Pele, Obsidian or Mermaid. Diagrams use Pele's layout and visual style, which differ from those of Mermaid.js.

The API may change before v1.

## Install

```sh
go get github.com/elvis972602/pele-go
```

Go 1.26 or later is required.

## Usage

```go
package main

import (
	"fmt"
	"log"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

func main() {
	result, err := pele.Render("flowchart LR\n  A[Mermaid text] --> B[SVG]")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.SVG)
}
```

Importing `all` registers every diagram type. To include only some of them, register them individually:

```go
import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
	"github.com/elvis972602/pele-go/diagrams/pie"
)

func init() {
	pele.Register(flowchart.Diagram, pie.Diagram)
}
```

`Register` changes the default registry, which is shared by the whole program. To use a separate set of types, create a registry and pass it in the options. Package `diagrams` lists the built-in types without registering them:

```go
registry := pele.NewRegistry(diagrams.All()...)
result, err := pele.Render(src, pele.Options{Registry: registry})
```

`Render` accepts optional [`Options`](https://pkg.go.dev/github.com/elvis972602/pele-go/core#Options), such as the available width, fonts, icons and limits. To render a diagram more than once, call `Parse` and pass the result to `RenderParsed`.

To convert a file on the command line:

```sh
go run github.com/elvis972602/pele-go/examples/svg@latest diagram.mmd > diagram.svg
```

## Diagram types

<table>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/sequence-dark.svg">
        <img src="docs/images/sequence-light.svg" alt="Sequence diagram">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/class-dark.svg">
        <img src="docs/images/class-light.svg" alt="Class diagram">
      </picture>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/gantt-dark.svg">
        <img src="docs/images/gantt-light.svg" alt="Gantt chart">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/mindmap-dark.svg">
        <img src="docs/images/mindmap-light.svg" alt="Mindmap">
      </picture>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/git-dark.svg">
        <img src="docs/images/git-light.svg" alt="Git graph">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/xychart-dark.svg">
        <img src="docs/images/xychart-light.svg" alt="XY chart">
      </picture>
    </td>
  </tr>
</table>

The sources are in [`examples/diagrams`](examples/diagrams).

| Diagram | Keyword | Package |
| --- | --- | --- |
| Agentflow | `agentflow-beta` | `agentflow` |
| Architecture | `architecture-beta` | `architecture` |
| Block | `block` | `block` |
| C4 | `C4Context`, `C4Container`, `C4Component`, `C4Dynamic`, `C4Deployment` | `c4` |
| Class | `classDiagram` | `class` |
| Cynefin | `cynefin-beta` | `cynefin` |
| Entity relationship | `erDiagram` | `er` |
| Event modeling | `eventmodeling` | `eventmodeling` |
| Flowchart | `flowchart`, `graph` | `flowchart` |
| Gantt | `gantt` | `gantt` |
| Git graph | `gitGraph` | `git` |
| Info | `info` | `info` |
| Ishikawa | `ishikawa` | `ishikawa` |
| Kanban | `kanban` | `kanban` |
| Mindmap | `mindmap` | `mindmap` |
| Packet | `packet` | `packet` |
| Pie | `pie` | `pie` |
| Quadrant | `quadrantChart` | `quadrant` |
| Radar | `radar-beta` | `radar` |
| Railroad | `railroad-beta`, `railroad-ebnf-beta`, `railroad-abnf-beta`, `railroad-peg-beta` | `railroad` |
| Requirement | `requirementDiagram` | `requirement` |
| Sankey | `sankey` | `sankey` |
| Sequence | `sequenceDiagram` | `sequence` |
| State | `stateDiagram-v2` | `state` |
| Swimlane | `swimlane-beta` | `swimlane` |
| Timeline | `timeline` | `timeline` |
| Tree view | `treeView-beta` | `treeview` |
| Treemap | `treemap` | `treemap` |
| Use case | `usecase-beta` | `usecase` |
| User journey | `journey` | `journey` |
| Venn | `venn-beta` | `venn` |
| Wardley map | `wardley-beta` | `wardley` |
| XY chart | `xychart` | `xychart` |

## Theming

Colors and fonts are CSS variables. Set them on the SVG or on any element around it:

```css
.pele {
  --pele-bg: #fffcf0;
  --pele-fg: #100f0f;
  --pele-surface: #f2f0e5;
  --pele-border: #cecdc3;
  --pele-font: sans-serif;
}
```

An SVG that is used as an image cannot inherit variables from the page. Set the colors in Go instead. With two themes, the image follows the color scheme of the page:

```go
result, err := pele.Render(src, pele.Options{
	Theme:     &pele.Theme{Background: "#fffcf0", Foreground: "#100f0f"},
	DarkTheme: pele.DarkTheme(),
})
```

For software without support for CSS variables, set `Options.Colors` to `pele.ColorValues`. See [Theming](docs/theming.md) for all variables and options.

Labels are measured before layout. The default measurer uses the character widths of Arial. For other fonts, set `Options.FontFamily` and `Options.Measurer`. The separate module [`fontmeasure`](fontmeasure) provides a measurer for TrueType and OpenType fonts.

## Scenes

`RenderScene` returns the shapes, paths and text of a diagram instead of SVG, together with hit testing, for programs that draw on a canvas or in a native window. See [Scenes](docs/scene.md) and [`examples/scene`](examples/scene).

## Editors

`ParseTolerant` and `RenderPreview` recover from many syntax errors, and report source ranges and suggested edits. See [Editor support](docs/editors.md).

## Extending

A program can replace or wrap a built-in diagram type, or add its own. This example sets the font size of all flowcharts:

```go
d := *flowchart.Diagram
d.Render = func(model any, in pele.RenderInput) (pele.Rendered, error) {
	in.Options.FontSize = 32
	return flowchart.Diagram.Render(model, in)
}
pele.Register(&d)
```

The [package documentation](https://pkg.go.dev/github.com/elvis972602/pele-go) has an example of a new type.

## Security

Text from the diagram is escaped, and links, images and styles are filtered. Links are limited to `http`, `https`, `mailto` and `tel`, and images to `http` and `https`, unless `Options` says otherwise. The length of the source and the SVG, and the number of edges in flowcharts and agentflow diagrams, are also limited.

The caller is responsible for the following:

- Markup returned by `Options.Icons` and `Options.Math` is inserted without filtering.
- Error messages can quote the diagram and must be escaped before they are inserted into HTML.
- Links with `Internal` set contain a note name, not a filtered URL.

## Differences from Pele

The SVG is tested to be identical to that of Pele 1.13.0 for the 522 examples in `testdata` and for randomly modified inputs. Known differences:

- Error messages about invalid JSON have different wording.
- Dates that do not match `dateFormat` are only accepted in common formats. Pele passes them to JavaScript's `Date`.
- Internationalized domain names are converted without the full IDNA tables.
- On platforms where Go uses fused multiply-add instructions, such as arm64, rounding can differ in rare cases, usually by 0.01 pixels.
- The browser features of Pele, such as `mount` and zooming, are not included.

The following are additions to Pele: scenes, tolerant parsing, themes in Go, new diagram types, and two layout options for flowcharts, which are off by default:

- `Options.EnhancedLayout` tries other node orders to reduce edge crossings, and separates overlapping edge labels.
- `Options.Orthogonal` draws edges as rounded steps, unless the diagram specifies a curve.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for how to test changes and compare the output with Pele. Changes are listed in the [changelog](CHANGELOG.md).

## License

[MIT](LICENSE). pele-go is derived from Pele, Copyright (c) 2026 kepano. The origin of the test data is described in [`testdata`](testdata/README.md).

The [icon](docs/images/icon.svg) is adapted from [a drawing by Egon Elbre](https://github.com/egonelbre/gophers/blob/master/vector/superhero/standing.svg) (CC0). The [Go gopher](https://go.dev/blog/gopher) was designed by Renée French and is licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
