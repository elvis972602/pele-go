package scene_test

import (
	"image/color"
	"testing"

	"github.com/elvis972602/pele-go/scene"
)

func TestParseColor(t *testing.T) {
	for s, want := range map[string]color.NRGBA{
		"grey":                   {R: 128, G: 128, B: 128, A: 255},
		" Gray ":                 {R: 128, G: 128, B: 128, A: 255},
		"transparent":            {},
		"#1af":                   {R: 17, G: 170, B: 255, A: 255},
		"#11AAFF80":              {R: 17, G: 170, B: 255, A: 128},
		"rgb(191, 223, 255)":     {R: 191, G: 223, B: 255, A: 255},
		"rgba(255, 0, 0, 0.5)":   {R: 255, A: 128},
		"rgb(100% 0% 0% / 50%)":  {R: 255, A: 128},
		"rgb(300, -20, 0)":       {R: 255, A: 255},
		"hsl(120, 100%, 50%)":    {G: 255, A: 255},
		"hsl(-120deg 100% 50%)":  {B: 255, A: 255},
		"hsla(0, 0%, 100%, 0.2)": {R: 255, G: 255, B: 255, A: 51},
	} {
		if got, ok := scene.ParseColor(s); !ok || got != want {
			t.Errorf("ParseColor(%q) = %v, %v, want %v", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "none", "currentColor", "nocolor", "#12", "#ggg", "rgb(1, 2)", "rgb(a, b, c)", "var(--_fg)", "color-mix(in srgb,red,blue)"} {
		if got, ok := scene.ParseColor(s); ok || got != (color.NRGBA{}) {
			t.Errorf("ParseColor(%q) = %v, %v, want false", s, got, ok)
		}
	}
}
