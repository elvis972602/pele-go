# scene

Draws a diagram on an HTML canvas. The command calls `pele.RenderScene`, walks the scene, and writes a page with the equivalent canvas calls. It shows how to draw diagrams without an SVG renderer.

## Usage

```sh
go run ./examples/scene examples/diagrams/overview.mmd > overview.html
```

Without a file, the command reads standard input.

## Porting to another backend

| Code | Purpose | What to change |
| --- | --- | --- |
| `theme`, `resolve` | Replace CSS variables with values | Use the colors and fonts of the application |
| `style.with` | Inherit paint from parent nodes | Nothing |
| `canvas.node` | Apply transforms and clips, and draw children | Replace the drawing calls |
| `canvas.outline`, `canvas.paint` | Draw shapes and paths | Replace the drawing calls |
| `canvas.text` and `text` in the page | Position and draw lines of text | Measure and draw with the text API of the backend |

Set `Options.Measurer` to a measurer for the font that the backend uses. Otherwise labels may not fit their shapes.

The structure of a scene is described in [Scenes](../../docs/scene.md).

## Limitations

Icons, images, formulas, underlines, and superscript and subscript offsets are not drawn.
