package pele_test

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	pele "github.com/elvis972602/pele-go"
)

const themed = "flowchart LR\n subgraph S\n A[\"var(--_fg)\"] --> B\n end\n style B fill:navy\n"

func renderThemed(t *testing.T, src string, opts pele.Options) string {
	t.Helper()
	r, err := pele.Render(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := wellFormed(r.SVG); err != nil {
		t.Fatalf("%v\n%s", err, r.SVG)
	}
	return r.SVG
}

func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		if _, err := d.Token(); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

func TestThemeVariables(t *testing.T) {
	light := &pele.Theme{Background: "ivory", Accent: "var(--brand)", Radius: new(float64)}
	dark := &pele.Theme{Background: "#111"}
	plain := renderThemed(t, themed, pele.Options{})
	body := func(svg string) string {
		_, rest, _ := strings.Cut(svg, ">")
		return rest
	}

	got := renderThemed(t, themed, pele.Options{Theme: light})
	if !strings.Contains(got, `style="--pele-bg:ivory;--pele-accent:var(--brand);--pele-radius:0px;`) {
		t.Errorf("the root element does not set the variables: %.300s", got)
	}
	if body(got) != body(plain) {
		t.Error("the theme changed more than the root element")
	}

	for name, opts := range map[string]pele.Options{
		"light": {Theme: light, ThemePlacement: pele.ThemeStylesheet},
		"both":  {Theme: light, DarkTheme: dark},
		"dark":  {DarkTheme: dark},
	} {
		got := renderThemed(t, themed, opts)
		sheet, rest, _ := strings.Cut(strings.TrimPrefix(body(got), "<style>"), "</style>")
		if rest != body(plain) {
			t.Errorf("%s: the theme changed more than the root element and the stylesheet", name)
		}
		if strings.Contains(sheet, "--pele-bg:ivory") != (opts.Theme != nil) ||
			strings.Contains(sheet, "@media (prefers-color-scheme:dark){") != (opts.DarkTheme != nil) ||
			strings.Contains(sheet, "--pele-bg:#111") != (opts.DarkTheme != nil) {
			t.Errorf("%s: unexpected stylesheet %s", name, sheet)
		}
		// The selector must not match diagrams with other themes.
		selector, _, _ := strings.Cut(strings.TrimPrefix(sheet, "@media (prefers-color-scheme:dark){"), "{")
		class := strings.TrimPrefix(selector, "svg.")
		if root, _, _ := strings.Cut(got, ">"); !strings.Contains(root, " "+class+`"`) {
			t.Errorf("%s: the selector %q does not match the root element", name, selector)
		}
		if other := renderThemed(t, themed, pele.Options{DarkTheme: pele.DarkTheme()}); strings.Contains(other, class) {
			t.Errorf("%s: another theme has the same class", name)
		}
	}
}

func TestThemeValues(t *testing.T) {
	theme := &pele.Theme{Foreground: "rgb(1, 2, 3)", Surface: "#abcdef", Background: "#000", SurfaceAlt: "white", Radius: new(float64)}
	*theme.Radius = 7.5
	got := renderThemed(t, themed, pele.Options{Theme: theme, Colors: pele.ColorValues})
	for _, want := range []string{
		`fill="rgb(1, 2, 3)" role=`, `fill="#abcdef"`, `rx="7.5"`, `fill:navy`, `font-family:sans-serif"`,
		">var(--_fg)<", // the text of a label
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the SVG does not contain %s\n%s", want, got)
		}
	}
	if strings.Count(got, "var(") != 1 || strings.Contains(got, "--_") && strings.Count(got, "--_") != 1 {
		t.Errorf("the SVG contains variables\n%s", got)
	}

	// The defaults apply without a theme.
	if got := renderThemed(t, themed, pele.Options{Colors: pele.ColorValues}); got != renderThemed(t, themed, pele.Options{Theme: pele.LightTheme(), Colors: pele.ColorValues}) {
		t.Error("the default colors differ from LightTheme")
	}
}

// TestThemeDiagramColors checks that colors in the source override the theme.
func TestThemeDiagramColors(t *testing.T) {
	const src = "---\nconfig:\n  themeVariables:\n    pie1: \"#123456\"\n    pie2: \"var(--pele-accent)\"\n    pie3: \"var(--pele-series-3)\"\n---\npie\n \"a\": 1\n \"b\": 2\n \"c\": 3\n \"d\": 4\n"
	theme := &pele.Theme{Accent: "teal", Series: [8]string{"red", "red", "red", "gold"}}
	got := renderThemed(t, src, pele.Options{Theme: theme, Colors: pele.ColorValues})
	for _, want := range []string{"#123456", "teal", "gold"} {
		if !strings.Contains(got, `"`+want+`"`) {
			t.Errorf("no slice has the color %s", want)
		}
	}
	if strings.Contains(got, `"red"`) {
		t.Error("the theme overrides the diagram")
	}
	got = renderThemed(t, src, pele.Options{Theme: theme})
	if strings.Index(got, "--pele-series-1:red") > strings.Index(got, "--pele-series-1:#123456") {
		t.Error("the theme follows the colors of the diagram")
	}
}

func TestThemeScene(t *testing.T) {
	for _, opts := range []pele.Options{
		{Theme: pele.DarkTheme()},
		{Theme: pele.DarkTheme(), DarkTheme: pele.LightTheme(), ThemePlacement: pele.ThemeStylesheet},
	} {
		sc, err := pele.RenderScene("flowchart LR\n A --> B", opts)
		if err != nil {
			t.Fatal(err)
		}
		if sc.Fill != pele.DarkTheme().Foreground {
			t.Errorf("the initial fill is %q", sc.Fill)
		}
		if strings.Contains(sc.SVG(), "var(") || sc.Lookup("A") == nil {
			t.Error("the scene does not contain the values of the theme")
		}
	}
	sc, err := pele.RenderScene("flowchart LR\n A --> B")
	if err != nil || sc.Fill != "var(--_fg)" {
		t.Errorf("the initial fill without a theme is %q (%v)", sc.Fill, err)
	}
}

func TestThemeErrors(t *testing.T) {
	negative := -1.0
	nan := math.NaN()
	for name, opts := range map[string]pele.Options{
		"declaration":     {Theme: &pele.Theme{Line: "red;--pele-bg:blue"}},
		"end of rule":     {DarkTheme: &pele.Theme{Line: "red}"}},
		"markup":          {Theme: &pele.Theme{Line: "</style>"}},
		"parentheses":     {Theme: &pele.Theme{Series: [8]string{2: "rgb(1,2,3"}}},
		"weight":          {Theme: &pele.Theme{BoldWeight: "heavy"}},
		"negative radius": {Theme: &pele.Theme{Radius: &negative}},
		"NaN radius":      {Theme: &pele.Theme{Radius: &nan}},
		"variable":        {Theme: &pele.Theme{Line: "var(--brand)"}, Colors: pele.ColorValues},
		"placement":       {ThemePlacement: "page"},
		"format":          {Colors: "hex"},
		"dark attribute":  {DarkTheme: pele.DarkTheme(), ThemePlacement: pele.ThemeAttribute},
	} {
		if _, err := pele.Render("info", opts); err == nil {
			t.Errorf("%s: no error", name)
		} else if pe := (*pele.Error)(nil); errors.As(err, &pe) {
			t.Errorf("%s: the error %v is about the source", name, err)
		}
	}
}

// TestGoldenThemeValues checks that all diagrams can be drawn without variables.
func TestGoldenThemeValues(t *testing.T) {
	eachGolden(t, func(t *testing.T, tc goldenCase) {
		opts := pele.Options{Now: &goldenNow, Location: goldenZone, Theme: pele.DarkTheme(), Colors: pele.ColorValues}
		if svg := renderThemed(t, tc.Source, opts); strings.Contains(svg, "var(--") || strings.Contains(svg, "color-mix(") {
			t.Errorf("the SVG contains variables\n%s", svg)
		}
	})
}

// FuzzTheme checks that themes do not break the markup, for any color and source.
func FuzzTheme(f *testing.F) {
	for _, cases := range goldenCases(f) {
		f.Add(cases[0].Source, "#abcdef")
	}
	f.Add(themed, "rgb(1 2 3 / 50%)")
	f.Add(themed, "color-mix(in srgb, var(--a, red) 20%, blue)")
	f.Add("---\nconfig:\n  themeVariables:\n    pie1: var(--pele-series-2)\n    pie2: var(--pele-series-1)\n---\npie\n \"a\": 1\n \"b\": 2", "red")
	f.Add("flowchart LR\n A\n style A fill:var(--x,var(--pele-fg)),stroke:color-mix(in srgb,red,var(--y))", "red")
	f.Fuzz(func(t *testing.T, src, color string) {
		opts := pele.Options{Now: &goldenNow, Location: goldenZone}
		plain, err := pele.Render(src, opts)
		if err != nil || wellFormed(plain.SVG) != nil {
			return
		}
		theme := &pele.Theme{Foreground: color, Surface: color, Series: [8]string{1: color}}
		for _, set := range []pele.Options{
			{Theme: theme},
			{Theme: theme, DarkTheme: theme},
			{Theme: theme, Colors: pele.ColorValues},
			{Colors: pele.ColorValues},
		} {
			set.Now, set.Location = opts.Now, opts.Location
			r, err := pele.Render(src, set)
			if err != nil {
				continue // invalid color or output limit
			}
			if err := wellFormed(r.SVG); err != nil {
				t.Fatalf("%v\n%s", err, r.SVG)
			}
			if r.Width != plain.Width || r.Height != plain.Height {
				t.Fatal("the theme changed the layout")
			}
		}
	})
}
