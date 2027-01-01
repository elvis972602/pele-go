# Theming

The elements of a diagram refer to CSS variables such as `--pele-fg`. There are two ways to set them: with the stylesheet of the page, or with a `pele.Theme` in `Options`.

| The SVG is | Use |
| --- | --- |
| Part of an HTML page | The stylesheet of the page |
| An image (`<img>`, CSS background) or a file for browsers | `Options.Theme`, with `Options.DarkTheme` for dark mode |
| Converted to another format, or opened in software without support for CSS variables | `Options.Theme` and `ColorValues` |

## Themes

```go
result, err := pele.Render(src, pele.Options{
	Theme: &pele.Theme{
		Background: "#fffcf0",
		Foreground: "#100f0f",
		Accent:     "#205ea6",
	},
})
```

Fields that are not set keep the value from the page, or the default. `pele.LightTheme` returns the default colors and `pele.DarkTheme` a set of colors for dark pages. Both return a new value that can be modified.

Colors and styles in the source of a diagram take precedence over the theme. The background of the SVG is transparent: `Background` is the color that the diagram is displayed on.

To use the same theme for a page, write it to the stylesheet:

```go
css, err := theme.CSS()
if err != nil {
	return err
}
fmt.Fprintf(w, ".pele{%s}", css)
```

## Images

A page cannot set CSS variables in an SVG that is used as an image. Set `Options.Theme` instead. If the page has a dark mode, also set `Options.DarkTheme`:

```go
result, err := pele.Render(src, pele.Options{
	Theme:     pele.LightTheme(),
	DarkTheme: pele.DarkTheme(),
})
```

The SVG then contains both themes and selects one with the media query `prefers-color-scheme`. For images, browsers evaluate it with the `color-scheme` property of the `<img>` element. A page that has its own switch for dark mode can therefore select the theme:

```css
:root { color-scheme: light; }
:root.dark { color-scheme: dark; }
```

Some versions of Safari ignore `color-scheme`, or always use the light theme, in images. If this matters, render the diagram once for each theme and display one of the images.

Other variables of the page, such as a brand color, are not available in images. Pass their values to `Render`.

## Output

Two options control how a theme is written. They are independent of its colors.

`Options.Colors` selects how the elements specify colors:

| Value | Output | |
| --- | --- | --- |
| `ColorVariables` | `fill="var(--_fg)"` | Default. Colors can be changed without rendering again. |
| `ColorValues` | `fill="#1f1f1f"` | Does not require support for CSS variables. |

With `ColorValues`, the colors of the theme must be color names or hexadecimal, `rgb()` or `hsl()` colors. `DarkTheme` is ignored.

`Options.ThemePlacement` selects where the variables are set. It applies to `ColorVariables`:

| Value | Output | |
| --- | --- | --- |
| `ThemeAttribute` | `<svg style="--pele-fg:#1f1f1f;…">` | Default. Takes precedence over the stylesheets of the page. |
| `ThemeStylesheet` | `<svg><style>…</style>` | Default if `DarkTheme` is set, which requires it. HTML sanitizers often remove `style` elements. |

The rules of a stylesheet only match diagrams with the same themes, so several diagrams on a page can have different themes.

## Fonts

Fonts are not part of a theme, because labels are measured before layout. Set `Options.FontFamily` and an `Options.Measurer` for the font. Package [`fontmeasure`](https://pkg.go.dev/github.com/elvis972602/pele-go/fontmeasure) measures text with TrueType and OpenType fonts.

An SVG that is used as an image cannot use the web fonts of the page, only fonts that are installed.

## Variables

| Field | Variable | Default |
| --- | --- | --- |
| `Background` | `--pele-bg` | `#fff` |
| `Foreground` | `--pele-fg` | `#1f1f1f` |
| `ForegroundOnLight` | `--pele-fg-on-light` | `#1f1f1f` |
| `ForegroundOnDark` | `--pele-fg-on-dark` | `#fff` |
| `Muted` | `--pele-muted` | `#6e6e6e` |
| `Line` | `--pele-line` | `#1f1f1f` |
| `Surface` | `--pele-surface` | `#f3f3f3` |
| `SurfaceAlt` | `--pele-surface-alt` | `#e6e6e6` |
| `Border` | `--pele-border` | `#8a8a8a` |
| `Accent` | `--pele-accent` | `#5b7bd5` |
| `Critical` | `--pele-critical` | `#e45756` |
| `Series` | `--pele-series-1` to `--pele-series-8` | `#4c78a8`, `#f58518`, `#54a24b`, `#e45756`, `#72b7b2`, `#eeca3b`, `#b279a2`, `#9d755d` |
| `TitleWeight` | `--pele-title-weight` | `bold` |
| `HeadingWeight` | `--pele-heading-weight` | `bold` |
| `BoldWeight` | `--pele-bold-weight` | `bold` |
| `Radius` | `--pele-radius` | `4px` |

The variables and class names are the same as in Pele. Its [theming documentation](https://pele.run/theming) describes the class names, which can be used to style individual elements.
