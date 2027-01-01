package scene

import (
	"image/color"
	"math"

	"github.com/elvis972602/pele-go/internal/csscolor"
)

// ParseColor parses a CSS color: a color name, transparent, or a hexadecimal,
// rgb() or hsl() color. It returns false for other values, such as none,
// currentColor, var() and color-mix().
func ParseColor(s string) (c color.NRGBA, ok bool) {
	r, g, b, alpha, ok := csscolor.Parse(s)
	if !ok {
		return color.NRGBA{}, false
	}
	part := func(v float64) uint8 { return uint8(math.Round(v * 255)) }
	return color.NRGBA{R: part(r), G: part(g), B: part(b), A: part(alpha)}, true
}
