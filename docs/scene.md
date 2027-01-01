# Scenes

`pele.RenderScene` returns a `*scene.Scene`: a tree of groups, shapes, paths and text with absolute path commands and resolved positions. Use it to draw a diagram without an SVG renderer.

```go
sc, err := pele.RenderScene(src)
```

[`examples/scene`](../examples/scene) is a complete renderer for the HTML canvas.

## Drawing

Draw `Scene.Root` in order. For each node:

1. Apply `Transform`, and clip to `Scene.Clips[ClipPath]` if it is set.
2. Combine `Paint` with that of the parent. An empty string, a negative opacity or stroke width, and a font size of zero mean that the value is inherited.
3. Draw the shape or text, or the children.

The initial values are a fill of `Scene.Fill`, no stroke, a stroke width of 1, and the fonts and font size of the scene. `Opacity` applies to a node and its children and is not inherited.

A text node consists of spans. A span with `HasX` or `HasY` starts at a new position. Other spans continue the line. `TextAnchor` applies to the whole line.

## Theme

If `Options.Theme` is set, the scene contains the values of the theme. `Scene.Fill` is then the initial fill, and rectangles have the corner radius of the theme. `Options.DarkTheme` is ignored: to draw a dark diagram, use it as `Theme`.

Without a theme, colors, font weights and fonts can refer to CSS variables, such as `var(--_fg)` or `var(--pele-series-1,#4c78a8)`. The renderer replaces them with the values of its theme. Names that start with `--_` have a public counterpart:

| Variable | Counterpart | Default |
| --- | --- | --- |
| `--_bg` | `--pele-bg` | `#fff` |
| `--_fg` | `--pele-fg` | `#1f1f1f` |
| `--_m` | `--pele-muted` | `#6e6e6e` |
| `--_l` | `--pele-line` | `#1f1f1f` |
| `--_s` | `--pele-surface` | `#f3f3f3` |
| `--_a` | `--pele-surface-alt` | `#e6e6e6` |
| `--_b` | `--pele-border` | `#8a8a8a` |
| `--_c` | `--pele-accent` | `#5b7bd5` |
| `--_tw` | `--pele-title-weight` | `bold` |
| `--_hw` | `--pele-heading-weight` | `bold` |
| `--_w` | `--pele-bold-weight` | `bold` |
| `--_fm` | `--pele-font-mono` | `monospace` |

The outline of a subgraph title that is crossed by an edge is a mixture of two variables, such as `color-mix(in srgb,var(--_a) 50%,var(--_bg))`.

Colors that are set in the source of a diagram are not changed, with or without a theme. They can be any CSS color, such as `grey` or `rgb(191, 223, 255)`. `scene.ParseColor` converts them to a `color.NRGBA`.

Rectangles with `Paint.ThemeRadius` use the corner radius `--pele-radius`, which is 4 by default. `Scene.Series` contains series colors that are set by the diagram.

## Hit testing

`Scene.HitTest` returns the topmost node, edge, label or link at a point, and `Scene.HitAll` returns all of them. `Scene.Lookup` finds an element by its ID in the source.

## Performance

- Parse once with `pele.Parse` and call `pele.RenderParsedScene` for each width or theme. A parsed diagram can be rendered by several goroutines at once.
- Use `RenderScene` instead of `Result.Scene`, which decodes the SVG.
- With `Options.Theme`, `Options.Icons` or `Options.Math`, and for custom diagram types that return only SVG, `RenderScene` also decodes the SVG.
