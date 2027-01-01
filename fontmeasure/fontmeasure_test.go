package fontmeasure_test

import (
	"math"
	"sync"
	"testing"

	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/fontmeasure"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

func parse(tb testing.TB, data []byte) *sfnt.Font {
	tb.Helper()
	f, err := opentype.Parse(data)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

func measurer(tb testing.TB, fonts fontmeasure.Fonts) *fontmeasure.Measurer {
	tb.Helper()
	m, err := fontmeasure.New(fonts)
	if err != nil {
		tb.Fatal(err)
	}
	return m
}

func goFonts(tb testing.TB) fontmeasure.Fonts {
	return fontmeasure.Fonts{
		Text: []fontmeasure.Family{{
			Regular:    parse(tb, goregular.TTF),
			Bold:       parse(tb, gobold.TTF),
			Italic:     parse(tb, goitalic.TTF),
			BoldItalic: parse(tb, gobolditalic.TTF),
		}},
		Mono: []fontmeasure.Family{{Regular: parse(tb, gomono.TTF)}},
	}
}

// TestWidth compares widths with the advances in the fonts, which have 2048 units
// per em and no kerning.
func TestWidth(t *testing.T) {
	m := measurer(t, goFonts(t))
	for _, tc := range []struct {
		name, text string
		style      int
		units      float64
	}{
		{"empty", "", 0, 0},
		{"regular", "Hi", 0, 1479 + 505},
		{"bold", "Hi", pele.StyleBold, 1479 + 592},
		{"monospace", "Hi", pele.StyleMono, 2 * 1229},
		{"bold monospace", "Hi", pele.StyleMono | pele.StyleBold, 2 * 1229},
		{"subscript", "Hi", pele.StyleSub, (1479 + 505) / 1.2},
		{"underline", "Hi", pele.StyleUnderline, 1479 + 505},
		{"control characters", "H\n\ti", 0, 1479 + 505},
		{"invisible characters", "H\u00ad\u200bi", 0, 1479 + 505},
		{"missing character", "H漢i", 0, 1479 + 2048 + 505},
	} {
		if got, want := m.Width(tc.text, 20, tc.style), tc.units*20/2048; math.Abs(got-want) > 1e-9 {
			t.Errorf("%s: the width is %v, want %v", tc.name, got*2048/20, tc.units)
		}
	}
}

func TestFallback(t *testing.T) {
	regular, mono := parse(t, goregular.TTF), parse(t, gomono.TTF)
	// Styles that are not set use the regular font.
	m := measurer(t, fontmeasure.Fonts{Text: []fontmeasure.Family{{Regular: regular}, {Regular: mono}}})
	if m.Width("Hi", 16, pele.StyleBold|pele.StyleItalic) != m.Width("Hi", 16, 0) {
		t.Error("the style is not measured with the regular font")
	}
	// Without monospace fonts, the default measurer is used.
	if got, want := m.Width("Hi", 16, pele.StyleMono), pele.MetricsMeasurer.Width("Hi", 16, pele.StyleMono); math.Abs(got-want) > 1e-9 {
		t.Errorf("the monospace width is %v, want %v", got, want)
	}
}

func TestNewErrors(t *testing.T) {
	for name, fonts := range map[string]fontmeasure.Fonts{
		"no fonts":        {},
		"no regular font": {Text: []fontmeasure.Family{{Bold: parse(t, gobold.TTF)}}},
	} {
		if _, err := fontmeasure.New(fonts); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	m := measurer(t, goFonts(t))
	const text = "Größe Ωμέγα"
	want := m.Width(text, 16, 0)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 200 {
				if got := m.Width(text, 16, 0); got != want {
					t.Errorf("the width is %v, want %v", got, want)
					return
				}
			}
		})
	}
	wait.Wait()
}

func BenchmarkWidth(b *testing.B) {
	m := measurer(b, goFonts(b))
	for _, text := range []string{"Render the diagram", "Größe Ωμέγα"} {
		b.Run(text, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				m.Width(text, 16, 0)
			}
		})
	}
}
