package svg

import (
	"math"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

// TitleLabel lays out a diagram title as plain bold text (without math).
func TitleLabel(title string, hasTitle bool, measurer core.TextMeasurer, size, maxWidth float64, rc *types.RenderContext) text.Label {
	var lbl text.Label
	rc.WithoutMath(func() {
		lbl = text.LayoutLabel(title, hasTitle, false, measurer, size, maxWidth, text.StyleBold, rc)
	})
	return lbl
}

// WithTitle places a diagram title above content that was laid out without one.
func WithTitle(title string, hasTitle bool, measurer core.TextMeasurer, size, pad float64, width, height int, content *Layer, rc *types.RenderContext) (int, int, *Layer) {
	label := TitleLabel(title, hasTitle, measurer, size, 4000, rc)
	if label.Height == 0 {
		return width, height, content
	}
	shift := label.Height + 12
	full := int(math.Max(float64(width), math.Ceil(label.Width+2*pad)))
	out := NewLayer(rc)
	out.Label(label, float64(full)/2, pad+label.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	out.Group(` transform="translate(`+Num(float64(full-width)/2)+`,`+Num(shift)+`)"`, content)
	return full, int(math.Ceil(float64(height) + shift)), out
}
