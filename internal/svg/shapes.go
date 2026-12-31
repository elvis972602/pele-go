package svg

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/internal/layout"
)

// ShapeSize is the outer bounding box and vertical label offset for a node shape.
type ShapeSize struct {
	W  float64
	H  float64
	Dy float64
}

const (
	PadX        = 18.0
	PadY        = 12.0
	shapeCorner = 12.0
)

type sizerFn func(tw, th float64) ShapeSize
type drawerFn func(w, h float64, a, line string) string
type insetFn func(w, h float64, side int, t float64) float64
type spanFn func(w, h float64, sideways bool) float64

type shapeDef struct {
	size    sizerFn
	draw    drawerFn
	inset   insetFn
	span    spanFn
	noLabel bool
	bare    bool
}

func flatSpan(w, h float64, sideways bool) float64 {
	if sideways {
		return h - 2*shapeCorner
	}
	return w - 2*shapeCorner
}

func flatAcross(cut func(h float64) float64) spanFn {
	return func(w, h float64, sideways bool) float64 {
		if sideways {
			return 0
		}
		return w - 2*cut(h) - 2*shapeCorner
	}
}

func bulge(t, half, depth float64) float64 {
	k := math.Min(1, math.Abs(t)/half)
	return depth * (1 - math.Sqrt(1-k*k))
}

func roundInset(w, h float64, side int, t float64) float64 {
	if (side & 1) != 0 {
		return bulge(t, h/2, w/2)
	}
	return bulge(t, w/2, h/2)
}

func roundSpan(w, h float64, sideways bool) float64 {
	if sideways {
		return h * 0.6
	}
	return w * 0.6
}

func capInset(w, _ float64, side int, t float64) float64 {
	if (side & 1) != 0 {
		return 0
	}
	return bulge(t, w/2, math.Min(12, math.Max(6, w/14)))
}

func fixedSize(w, h float64) sizerFn {
	return func(_, _ float64) ShapeSize { return ShapeSize{W: w, H: h} }
}

func triSize(tw, th float64, flip bool) ShapeSize {
	w := math.Max(1.6*tw+40, 80)
	h := (th + 10) / (1 - (tw+8)/w)
	dy := h/2 - 10 - th/2
	if flip {
		dy = -dy
	}
	return ShapeSize{W: w, H: h, Dy: dy}
}

func leanInset(_, h float64, side int, _ float64) float64 {
	if (side & 1) != 0 {
		return h / 8
	}
	return 0
}

func boxSize(tw, th float64) ShapeSize {
	return ShapeSize{W: math.Max(tw+2*PadX, 2*PadX+12), H: th + 2*PadY}
}

func pathEl(d, a string) string {
	return `<path d="` + d + `"` + a + `/>`
}

func polyEl(points []float64, a string) string {
	var d strings.Builder
	for i := 0; i < len(points); i += 2 {
		if i > 0 {
			d.WriteByte(' ')
		}
		d.WriteString(Num(points[i]))
		d.WriteByte(',')
		d.WriteString(Num(points[i+1]))
	}
	return `<polygon points="` + d.String() + `"` + a + `/>`
}

func rectEl(w, h float64, a, rx string) string {
	return `<rect x="` + Num(-w/2) + `" y="` + Num(-h/2) + `" width="` + Num(w) + `" height="` + Num(h) + `"` + rx + a + `/>`
}

func bracePath(x, h, dir float64, line string) string {
	y := h / 2
	k := 6 * dir
	return `<path d="M` + Num(x) + `,` + Num(-y) + `q` + Num(k) + `,0 ` + Num(k) + `,6V-6q0,6 ` + Num(k) + `,6q` + Num(-k) + `,0 ` + Num(-k) + `,6V` + Num(y-6) + `q0,6 ` + Num(-k) + `,6" fill="none"` + line + `/>`
}

func wavePath(w, h float64, a string) string {
	x := w / 2
	top := -h / 2
	base := h/2 - 10
	q := w / 4
	return `<path d="M` + Num(-x) + `,` + Num(top) + `H` + Num(x) + `V` + Num(base) + `q` + Num(-q) + `,-12 ` + Num(-2*q) + `,0t` + Num(-2*q) + `,0Z"` + a + `/>`
}

var shapesMap = map[string]shapeDef{
	"rect": {
		size: boxSize,
		span: flatSpan,
		draw: func(w, h float64, a, _ string) string { return rectEl(w, h, ApplyRounded(a), "") },
	},
	"rounded": {
		size: boxSize,
		span: flatSpan,
		draw: func(w, h float64, a, _ string) string {
			return rectEl(w, h, a, ` rx="`+Num(math.Min(12, h/2))+`"`)
		},
	},
	"stadium": {
		inset: func(_, h float64, side int, t float64) float64 {
			if (side & 1) != 0 {
				return bulge(t, h/2, h/2)
			}
			return 0
		},
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h * 0.6
			}
			return w - h
		},
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + h*0.5 + 2*PadX - 8, H: h}
		},
		draw: func(w, h float64, a, _ string) string { return rectEl(w, h, a, ` rx="`+Num(h/2)+`"`) },
	},
	"fr-rect": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 16, H: th + 2*PadY} },
		draw: func(w, h float64, a, line string) string {
			x := w/2 - 8
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(-x) + `,` + Num(-h/2) + `V` + Num(h/2) + `M` + Num(x) + `,` + Num(-h/2) + `V` + Num(h/2) + `" fill="none"` + line + `/>`
		},
	},
	"cyl": {
		inset: capInset,
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h - 2*shapeCorner - 12
			}
			return w * 0.6
		},
		size: func(tw, th float64) ShapeSize {
			w := math.Max(tw+2*PadX, 56)
			ry := math.Min(12, math.Max(6, w/14))
			return ShapeSize{W: w, H: th + 2*PadY + 2*ry, Dy: ry / 2}
		},
		draw: func(w, h float64, a, line string) string {
			rx := w / 2
			ry := math.Min(12, math.Max(6, w/14))
			top := -h/2 + ry
			bottom := h/2 - ry
			return `<path d="M` + Num(-rx) + `,` + Num(top) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 1 ` + Num(rx) + `,` + Num(top) + `V` + Num(bottom) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 1 ` + Num(-rx) + `,` + Num(bottom) + `Z"` + a + `/>` +
				`<path d="M` + Num(-rx) + `,` + Num(top) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 0 ` + Num(rx) + `,` + Num(top) + `" fill="none"` + line + `/>`
		},
	},
	"circle": {
		inset: roundInset,
		span:  roundSpan,
		size: func(tw, th float64) ShapeSize {
			d := math.Max(math.Sqrt(tw*tw+th*th)+16, 44)
			return ShapeSize{W: d, H: d}
		},
		draw: func(w, _ float64, a, _ string) string { return `<circle r="` + Num(w/2) + `"` + a + `/>` },
	},
	"dbl-circ": {
		inset: roundInset,
		span:  roundSpan,
		size: func(tw, th float64) ShapeSize {
			d := math.Max(math.Sqrt(tw*tw+th*th)+26, 54)
			return ShapeSize{W: d, H: d}
		},
		draw: func(w, _ float64, a, line string) string {
			return `<circle r="` + Num(w/2) + `"` + a + `/><circle r="` + Num(w/2-5) + `" fill="none"` + line + `/>`
		},
	},
	"ellipse": {
		inset: roundInset,
		span:  roundSpan,
		size:  func(tw, th float64) ShapeSize { return ShapeSize{W: tw*1.3 + 2*PadX, H: th*1.2 + 2*PadY} },
		draw: func(w, h float64, a, _ string) string {
			return `<ellipse rx="` + Num(w/2) + `" ry="` + Num(h/2) + `"` + a + `/>`
		},
	},
	"diam": {
		inset: func(w, h float64, side int, t float64) float64 {
			if (side & 1) != 0 {
				return (math.Abs(t) * w) / h
			}
			return (math.Abs(t) * h) / w
		},
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h * 0.6
			}
			return w * 0.6
		},
		size: func(tw, th float64) ShapeSize {
			a := tw + 16
			b := th + 8
			return ShapeSize{W: a + 1.6*b, H: a/1.6 + b}
		},
		draw: func(w, h float64, a, _ string) string {
			return polyEl([]float64{0, -h / 2, w / 2, 0, 0, h / 2, -w / 2, 0}, a)
		},
	},
	"hex": {
		inset: func(_, _ float64, side int, t float64) float64 {
			if (side & 1) != 0 {
				return math.Abs(t) / 2
			}
			return 0
		},
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h * 0.5
			}
			return w - h/2 - shapeCorner
		},
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/2, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			m := h / 4
			return polyEl([]float64{-w/2 + m, -h / 2, w/2 - m, -h / 2, w / 2, 0, w/2 - m, h / 2, -w/2 + m, h / 2, -w / 2, 0}, a)
		},
	},
	"odd": {
		inset: func(_, h float64, side int, _ float64) float64 {
			if side == 3 {
				return h / 4
			}
			return 0
		},
		span: flatAcross(func(float64) float64 { return 0 }),
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/4, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			notch := h / 4
			return polyEl([]float64{-w / 2, -h / 2, w / 2, -h / 2, w / 2, h / 2, -w / 2, h / 2, -w/2 + notch, 0}, a)
		},
	},
	"lean-r": {
		inset: leanInset,
		span:  flatAcross(func(h float64) float64 { return h / 4 }),
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/2, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			s := h / 4
			return polyEl([]float64{-w/2 + s, -h / 2, w / 2, -h / 2, w/2 - s, h / 2, -w / 2, h / 2}, a)
		},
	},
	"lean-l": {
		inset: leanInset,
		span:  flatAcross(func(h float64) float64 { return h / 4 }),
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/2, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			s := h / 4
			return polyEl([]float64{-w / 2, -h / 2, w/2 - s, -h / 2, w / 2, h / 2, -w/2 + s, h / 2}, a)
		},
	},
	"trap-b": {
		inset: leanInset,
		span:  flatAcross(func(h float64) float64 { return h / 4 }),
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/2, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			s := h / 4
			return polyEl([]float64{-w/2 + s, -h / 2, w/2 - s, -h / 2, w / 2, h / 2, -w / 2, h / 2}, a)
		},
	},
	"trap-t": {
		inset: leanInset,
		span:  flatAcross(func(h float64) float64 { return h / 4 }),
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/2, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			s := h / 4
			return polyEl([]float64{-w / 2, -h / 2, w / 2, -h / 2, w/2 - s, h / 2, -w/2 + s, h / 2}, a)
		},
	},
	"text": {
		bare: true,
		span: flatSpan,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 8, H: th + 8} },
		draw: func(w, h float64, _, _ string) string { return rectEl(w, h, ` fill="none" stroke="none"`, "") },
	},
	"sm-circ": {
		noLabel: true,
		inset:   roundInset,
		span:    roundSpan,
		size:    fixedSize(14, 14),
		draw:    func(w, _ float64, a, _ string) string { return `<circle r="` + Num(w/2) + `"` + a + `/>` },
	},
	"f-circ": {
		noLabel: true,
		inset:   roundInset,
		span:    roundSpan,
		size:    fixedSize(14, 14),
		draw: func(w, _ float64, _, line string) string {
			return `<circle r="` + Num(w/2) + `" fill="var(--_l)"` + line + `/>`
		},
	},
	"fr-circ": {
		noLabel: true,
		inset:   roundInset,
		span:    roundSpan,
		size:    fixedSize(18, 18),
		draw: func(w, _ float64, a, line string) string {
			return `<circle r="` + Num(w/2) + `"` + a + `/><circle r="` + Num(w/2-4) + `" fill="var(--_l)"` + line + `/>`
		},
	},
	"fork": {
		noLabel: true,
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h - 8
			}
			return w - 8
		},
		size: fixedSize(72, 8),
		draw: func(w, h float64, _, line string) string { return rectEl(w, h, ` fill="var(--_l)"`+line, ` rx="2"`) },
	},
	"notch-rect": {
		size: boxSize,
		span: flatSpan,
		draw: func(w, h float64, a, _ string) string {
			const c = 10.0
			return polyEl([]float64{-w/2 + c, -h / 2, w / 2, -h / 2, w / 2, h / 2, -w / 2, h / 2, -w / 2, -h/2 + c}, a)
		},
	},
	"lin-rect": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 8, H: th + 2*PadY} },
		draw: func(w, h float64, a, line string) string {
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(-w/2+8) + `,` + Num(-h/2) + `V` + Num(h/2) + `" fill="none"` + line + `/>`
		},
	},
	"div-rect": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX, H: th + 2*PadY + 8, Dy: 4} },
		draw: func(w, h float64, a, line string) string {
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(-w/2) + `,` + Num(-h/2+8) + `H` + Num(w/2) + `" fill="none"` + line + `/>`
		},
	},
	"win-pane": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 8, H: th + 2*PadY + 8, Dy: 4} },
		draw: func(w, h float64, a, line string) string {
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(-w/2+8) + `,` + Num(-h/2) + `V` + Num(h/2) + `M` + Num(-w/2) + `,` + Num(-h/2+8) + `H` + Num(w/2) + `" fill="none"` + line + `/>`
		},
	},
	"tri": {
		inset: func(w, _ float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return w / 4
			}
			return 0
		},
		size: func(tw, th float64) ShapeSize { return triSize(tw, th, false) },
		draw: func(w, h float64, a, _ string) string {
			return polyEl([]float64{0, -h / 2, w / 2, h / 2, -w / 2, h / 2}, a)
		},
	},
	"flip-tri": {
		inset: func(w, _ float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return w / 4
			}
			return 0
		},
		size: func(tw, th float64) ShapeSize { return triSize(tw, th, true) },
		draw: func(w, h float64, a, _ string) string {
			return polyEl([]float64{-w / 2, -h / 2, w / 2, -h / 2, 0, h / 2}, a)
		},
	},
	"sl-rect": {
		inset: func(_, _ float64, side int, _ float64) float64 {
			if side == 0 {
				return 5
			}
			return 0
		},
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX, H: th + 2*PadY + 10, Dy: 5} },
		draw: func(w, h float64, a, _ string) string {
			return polyEl([]float64{-w / 2, -h/2 + 10, w / 2, -h / 2, w / 2, h / 2, -w / 2, h / 2}, a)
		},
	},
	"notch-pent": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX, H: th + 2*PadY} },
		draw: func(w, h float64, a, _ string) string {
			const c = 10.0
			return polyEl([]float64{-w/2 + c, -h / 2, w/2 - c, -h / 2, w / 2, -h/2 + c, w / 2, h / 2, -w / 2, h / 2, -w / 2, -h/2 + c}, a)
		},
	},
	"hourglass": {
		noLabel: true,
		inset: func(w, _ float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return w / 2
			}
			return 0
		},
		size: fixedSize(32, 40),
		draw: func(w, h float64, a, _ string) string {
			return polyEl([]float64{-w / 2, -h / 2, w / 2, -h / 2, -w / 2, h / 2, w / 2, h / 2}, a)
		},
	},
	"delay": {
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h/4, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			r := h / 2
			return `<path d="M` + Num(-w/2) + `,` + Num(-r) + `H` + Num(w/2-r) + `A` + Num(r) + `,` + Num(r) + ` 0 0 1 ` + Num(w/2-r) + `,` + Num(r) + `H` + Num(-w/2) + `Z"` + a + `/>`
		},
	},
	"h-cyl": {
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			rx := math.Min(12, h/4)
			return ShapeSize{W: tw + 2*PadX + 2*rx, H: h}
		},
		draw: func(w, h float64, a, line string) string {
			ry := h / 2
			rx := math.Min(12, h/4)
			l := -w/2 + rx
			r := w/2 - rx
			return `<path d="M` + Num(l) + `,` + Num(-ry) + `H` + Num(r) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 1 ` + Num(r) + `,` + Num(ry) + `H` + Num(l) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 1 ` + Num(l) + `,` + Num(-ry) + `Z"` + a + `/>` +
				`<path d="M` + Num(r) + `,` + Num(-ry) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 0 ` + Num(r) + `,` + Num(ry) + `" fill="none"` + line + `/>`
		},
	},
	"cross-circ": {
		noLabel: true,
		inset:   roundInset,
		span:    roundSpan,
		size:    fixedSize(44, 44),
		draw: func(w, _ float64, a, line string) string {
			r := w / 2
			k := r * math.Sqrt2 / 2
			return `<circle r="` + Num(r) + `"` + a + `/>` +
				`<path d="M` + Num(-k) + `,` + Num(-k) + `L` + Num(k) + `,` + Num(k) + `M` + Num(k) + `,` + Num(-k) + `L` + Num(-k) + `,` + Num(k) + `" fill="none"` + line + `/>`
		},
	},
	"st-rect": {
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h - 2*shapeCorner - 8
			}
			return w - 2*shapeCorner - 8
		},
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 8, H: th + 2*PadY + 8, Dy: 4} },
		draw: func(w, h float64, a, _ string) string {
			bw, bh := w-8, h-8
			ra := ApplyRounded(a)
			var out strings.Builder
			for i := 0; i < 3; i++ {
				x := -w/2 + float64(2-i)*4
				y := -h/2 + float64(i)*4
				out.WriteString(`<rect x="` + Num(x) + `" y="` + Num(y) + `" width="` + Num(bw) + `" height="` + Num(bh) + `"` + ra + `/>`)
			}
			return out.String()
		},
	},
	"doc": {
		inset: func(_, _ float64, side int, _ float64) float64 {
			if side == 2 {
				return 10
			}
			return 0
		},
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX, H: th + 2*PadY + 10, Dy: -5} },
		draw: func(w, h float64, a, _ string) string { return wavePath(w, h, a) },
	},
	"flag": {
		inset: func(_, _ float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return 0
			}
			return 8
		},
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX, H: th + 2*PadY + 16} },
		draw: func(w, h float64, a, _ string) string {
			x := w / 2
			y := h/2 - 8
			q := w / 4
			return `<path d="M` + Num(-x) + `,` + Num(-y) + `q` + Num(q) + `,-10 ` + Num(2*q) + `,0t` + Num(2*q) + `,0V` + Num(y) + `q` + Num(-q) + `,10 ` + Num(-2*q) + `,0t` + Num(-2*q) + `,0Z"` + a + `/>`
		},
	},
	"datastore": {
		size: boxSize,
		span: flatSpan,
		draw: func(w, h float64, a, line string) string {
			return rectEl(w, h, strings.Replace(a, `stroke="var(--_b)"`, `stroke="none"`, 1), "") +
				`<path d="M` + Num(-w/2) + `,` + Num(-h/2) + `H` + Num(w/2) + `M` + Num(-w/2) + `,` + Num(h/2) + `H` + Num(w/2) + `" fill="none"` + line + `/>`
		},
	},
	"folder": {
		size: func(tw, th float64) ShapeSize {
			return ShapeSize{W: math.Max(tw+2*PadX, 64), H: th + 2*PadY + 8, Dy: 4}
		},
		draw: func(w, h float64, a, _ string) string {
			x, y := w/2, h/2
			tab := math.Min(w*0.4, 48)
			return pathEl(`M`+Num(-x)+`,`+Num(-y)+`H`+Num(-x+tab)+`L`+Num(-x+tab+8)+`,`+Num(-y+8)+`H`+Num(x)+`V`+Num(y)+`H`+Num(-x)+`Z`, a)
		},
	},
	"bucket": {
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 20, H: th + 2*PadY + 10, Dy: 3} },
		inset: func(_, h float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return h / 12
			}
			return 0
		},
		draw: func(w, h float64, a, line string) string {
			x, y := w/2, h/2
			const ry = 5.0
			taper := h / 6
			return pathEl(`M`+Num(-x)+`,`+Num(-y+ry)+`A`+Num(x)+`,`+Num(ry)+` 0 0 1 `+Num(x)+`,`+Num(-y+ry)+`L`+Num(x-taper)+`,`+Num(y-ry)+`A`+Num(x-taper)+`,`+Num(ry)+` 0 0 1 `+Num(-x+taper)+`,`+Num(y-ry)+`Z`, a) +
				`<path d="M` + Num(-x) + `,` + Num(-y+ry) + `A` + Num(x) + `,` + Num(ry) + ` 0 0 0 ` + Num(x) + `,` + Num(-y+ry) + `" fill="none"` + line + `/>`
		},
	},
	"console": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize {
			return ShapeSize{W: math.Max(tw+2*PadX, 72), H: th + 2*PadY + 12, Dy: 6}
		},
		draw: func(w, h float64, a, line string) string {
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(-w/2) + `,` + Num(-h/2+12) + `H` + Num(w/2) + `M` + Num(-w/2+7) + `,` + Num(-h/2+4) + `l3,2.5l-3,2.5M` + Num(-w/2+13) + `,` + Num(-h/2+9) + `h4" fill="none"` + line + `/>`
		},
	},
	"browser": {
		span: flatSpan,
		size: func(tw, th float64) ShapeSize {
			return ShapeSize{W: math.Max(tw+2*PadX, 72), H: th + 2*PadY + 12, Dy: 6}
		},
		draw: func(w, h float64, a, line string) string {
			var dots strings.Builder
			for i := 0; i < 3; i++ {
				dots.WriteString(`<circle cx="` + Num(-w/2+8+float64(i)*7) + `" cy="` + Num(-h/2+6) + `" r="1.5" fill="none"` + line + `/>`)
			}
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(-w/2) + `,` + Num(-h/2+12) + `H` + Num(w/2) + `" fill="none"` + line + `/>` + dots.String()
		},
	},
	"person": {
		size: func(tw, th float64) ShapeSize {
			return ShapeSize{W: math.Max(tw+2*PadX, 56), H: th + 2*PadY + 26, Dy: 13}
		},
		draw: func(w, h float64, a, _ string) string {
			top := -h / 2
			return `<rect x="` + Num(-w/2) + `" y="` + Num(top+26) + `" width="` + Num(w) + `" height="` + Num(h-26) + `" rx="12"` + a + `/>` +
				`<circle cy="` + Num(top+14) + `" r="13"` + a + `/>`
		},
	},
	"bang": {
		size:  func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 28, H: th + 2*PadY + 24} },
		inset: func(_, _ float64, _ int, _ float64) float64 { return 3 },
		draw: func(w, h float64, a, _ string) string {
			const spikes = 14
			pts := make([]float64, 0, spikes*4)
			for i := 0; i < spikes*2; i++ {
				angle := (math.Pi*float64(i))/spikes - math.Pi/2
				k := 0.82
				if i%2 == 0 {
					k = 1
				}
				pts = append(pts, math.Cos(angle)*(w/2)*k, math.Sin(angle)*(h/2)*k)
			}
			return polyEl(pts, a)
		},
	},
	"cloud": {
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 32, H: th + 2*PadY + 24} },
		inset: func(_, _ float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return 2
			}
			return 1
		},
		draw: func(w, h float64, a, _ string) string {
			x, y := w/2, h/2
			r := y * 0.55
			return pathEl(`M`+Num(-x+r)+`,`+Num(y)+`A`+Num(r)+`,`+Num(r)+` 0 0 1 `+Num(-x+r*0.6)+`,`+Num(-y*0.1)+`A`+Num(x*0.42)+`,`+Num(y*0.7)+` 0 0 1 `+Num(-x*0.1)+`,`+Num(-y*0.72)+`A`+Num(x*0.4)+`,`+Num(y*0.62)+` 0 0 1 `+Num(x*0.62)+`,`+Num(-y*0.42)+`A`+Num(r*1.05)+`,`+Num(r*1.05)+` 0 0 1 `+Num(x-r)+`,`+Num(y)+`Z`, a)
		},
	},
	"brace": {
		bare: true,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 12, H: th + 2*PadY} },
		draw: func(w, h float64, _, line string) string {
			return rectEl(w, h, ` fill="none" stroke="none"`, "") + bracePath(-w/2+12, h, -1, line)
		},
	},
	"brace-r": {
		bare: true,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 12, H: th + 2*PadY} },
		draw: func(w, h float64, _, line string) string {
			return rectEl(w, h, ` fill="none" stroke="none"`, "") + bracePath(w/2-12, h, 1, line)
		},
	},
	"braces": {
		bare: true,
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 24, H: th + 2*PadY} },
		draw: func(w, h float64, _, line string) string {
			return rectEl(w, h, ` fill="none" stroke="none"`, "") + bracePath(-w/2+12, h, -1, line) + bracePath(w/2-12, h, 1, line)
		},
	},
	"bolt": {
		noLabel: true,
		size:    fixedSize(36, 56),
		inset: func(w, _ float64, side int, _ float64) float64 {
			if (side & 1) != 0 {
				return w / 4
			}
			return 0
		},
		draw: func(w, h float64, a, _ string) string {
			return polyEl([]float64{w * 0.15, -h / 2, -w / 2, h * 0.08, -w * 0.05, h * 0.08, -w * 0.15, h / 2, w / 2, -h * 0.08, w * 0.05, -h * 0.08}, a)
		},
	},
	"lin-cyl": {
		inset: capInset,
		span: func(w, h float64, sideways bool) float64 {
			if sideways {
				return h - 2*shapeCorner - 20
			}
			return w * 0.6
		},
		size: func(tw, th float64) ShapeSize {
			w := math.Max(tw+2*PadX, 56)
			ry := math.Min(12, math.Max(6, w/14))
			return ShapeSize{W: w, H: th + 2*PadY + 2*ry + 8, Dy: ry/2 + 4}
		},
		draw: func(w, h float64, a, line string) string {
			rx := w / 2
			ry := math.Min(12, math.Max(6, w/14))
			top := -h/2 + ry
			bottom := h/2 - ry
			arc := func(y float64) string {
				return `M` + Num(-rx) + `,` + Num(y) + `A` + Num(rx) + `,` + Num(ry) + ` 0 0 0 ` + Num(rx) + `,` + Num(y)
			}
			return pathEl(`M`+Num(-rx)+`,`+Num(top)+`A`+Num(rx)+`,`+Num(ry)+` 0 0 1 `+Num(rx)+`,`+Num(top)+`V`+Num(bottom)+`A`+Num(rx)+`,`+Num(ry)+` 0 0 1 `+Num(-rx)+`,`+Num(bottom)+`Z`, a) +
				`<path d="` + arc(top) + arc(top+8) + `" fill="none"` + line + `/>`
		},
	},
	"curv-trap": {
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h*0.6, H: h}
		},
		draw: func(w, h float64, a, _ string) string {
			x, y := w/2, h/2
			k := h * 0.3
			return pathEl(`M`+Num(-x+k)+`,`+Num(-y)+`H`+Num(x-k)+`A`+Num(k)+`,`+Num(y)+` 0 0 1 `+Num(x-k)+`,`+Num(y)+`H`+Num(-x+k)+`L`+Num(-x)+`,0Z`, a)
		},
	},
	"docs": {
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 8, H: th + 2*PadY + 18, Dy: -1} },
		inset: func(_, _ float64, side int, _ float64) float64 {
			if side == 2 {
				return 10
			}
			return 0
		},
		draw: func(w, h float64, a, _ string) string {
			var out strings.Builder
			for i := 0; i < 3; i++ {
				out.WriteString(`<g transform="translate(` + Num(float64(1-i)*4) + `,` + Num(float64(i-1)*4) + `)">` + wavePath(w-8, h-8, a) + `</g>`)
			}
			return out.String()
		},
	},
	"bow-rect": {
		size: func(tw, th float64) ShapeSize {
			h := th + 2*PadY
			return ShapeSize{W: tw + 2*PadX + h*0.4, H: h}
		},
		inset: func(_, h float64, side int, _ float64) float64 {
			if side == 1 {
				return h * 0.2
			}
			return 0
		},
		draw: func(w, h float64, a, _ string) string {
			x, y := w/2, h/2
			k := h * 0.2
			return pathEl(`M`+Num(-x+k)+`,`+Num(-y)+`H`+Num(x)+`A`+Num(k)+`,`+Num(y)+` 0 0 0 `+Num(x)+`,`+Num(y)+`H`+Num(-x+k)+`A`+Num(k)+`,`+Num(y)+` 0 0 1 `+Num(-x+k)+`,`+Num(-y)+`Z`, a)
		},
	},
	"tag-rect": {
		size: boxSize,
		span: flatSpan,
		draw: func(w, h float64, a, line string) string {
			return rectEl(w, h, ApplyRounded(a), "") +
				`<path d="M` + Num(w/2-12) + `,` + Num(h/2) + `L` + Num(w/2) + `,` + Num(h/2-12) + `" fill="none"` + line + `/>`
		},
	},
	"tag-doc": {
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX, H: th + 2*PadY + 10, Dy: -5} },
		inset: func(_, _ float64, side int, _ float64) float64 {
			if side == 2 {
				return 10
			}
			return 0
		},
		draw: func(w, h float64, a, line string) string {
			return wavePath(w, h, a) +
				`<path d="M` + Num(w/2-12) + `,` + Num(h/2-14) + `L` + Num(w/2) + `,` + Num(h/2-26) + `" fill="none"` + line + `/>`
		},
	},
	"lin-doc": {
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 8, H: th + 2*PadY + 10, Dy: -5} },
		inset: func(_, _ float64, side int, _ float64) float64 {
			if side == 2 {
				return 10
			}
			return 0
		},
		draw: func(w, h float64, a, line string) string {
			return wavePath(w, h, a) +
				`<path d="M` + Num(-w/2+8) + `,` + Num(-h/2) + `V` + Num(h/2-6) + `" fill="none"` + line + `/>`
		},
	},
	"collapsedGroup": {
		size: func(tw, th float64) ShapeSize { return ShapeSize{W: tw + 2*PadX + 8, H: th + 2*PadY + 8, Dy: -2} },
		draw: func(w, h float64, a, _ string) string {
			ra := ApplyRounded(a)
			return `<rect x="` + Num(-w/2+6) + `" y="` + Num(-h/2+8) + `" width="` + Num(w-12) + `" height="` + Num(h-8) + `"` + ra + `/>` +
				`<rect x="` + Num(-w/2) + `" y="` + Num(-h/2) + `" width="` + Num(w) + `" height="` + Num(h-4) + `"` + ra + `/>`
		},
	},
}

func getShape(name string) shapeDef {
	if def, ok := shapesMap[name]; ok {
		return def
	}
	return shapesMap["rect"]
}

// ComputeShapeSize returns the size and vertical label offset for shape.
func ComputeShapeSize(shape string, tw, th float64) ShapeSize {
	return getShape(shape).size(tw, th)
}

// DrawShape returns the SVG elements for shape centered at (0,0).
func DrawShape(shape string, w, h float64, a, line string) string {
	return getShape(shape).draw(w, h, a, line)
}

// ShapeInset returns the distance from the bounding box to shape's outline on side.
func ShapeInset(shape string, w, h float64, side int, t float64) float64 {
	if def, ok := shapesMap[shape]; ok && def.inset != nil {
		return def.inset(w, h, side, t)
	}
	return 0
}

// ShapeSpan returns how much of a side edges may spread along.
func ShapeSpan(shape string, w, h float64, sideways bool) float64 {
	if def, ok := shapesMap[shape]; ok && def.span != nil {
		return math.Max(0, def.span(w, h, sideways))
	}
	return 0
}

// ShapeHasLabel reports whether shape renders a text label.
func ShapeHasLabel(shape string) bool {
	if def, ok := shapesMap[shape]; ok {
		return !def.noLabel
	}
	return true
}

// ShapeFilled reports whether shape accepts background fills.
func ShapeFilled(shape string) bool {
	return !getShape(shape).bare
}

// EndSide returns which side of c's layout box route[at..at+1] lies on (0 top, 1 right, 2 bottom, 3 left, -1 none).
func EndSide(route []float64, at int, c *layout.CNode) int {
	dx := route[at] - c.X
	dy := route[at+1] - c.Y
	if math.Abs(math.Abs(dy)-c.H/2) < 0.5 {
		if dy < 0 {
			return 0
		}
		return 2
	}
	if math.Abs(math.Abs(dx)-c.W/2) < 0.5 {
		if dx < 0 {
			return 3
		}
		return 1
	}
	return -1
}

// InsetRoute moves a route endpoint from c's layout box onto the shape's outline.
func InsetRoute(route []float64, at int, shape string, vw, vh float64, c *layout.CNode) {
	if c.IsGroup {
		return
	}
	side := EndSide(route, at, c)
	if side == 0 || side == 2 {
		amount := ShapeInset(shape, vw, vh, side, route[at]-c.X) + (c.H-vh)/2
		if side == 0 {
			route[at+1] += amount
		} else {
			route[at+1] -= amount
		}
	} else if side >= 0 {
		amount := ShapeInset(shape, vw, vh, side, route[at+1]-c.Y) + (c.W-vw)/2
		if side == 3 {
			route[at] += amount
		} else {
			route[at] -= amount
		}
	}
}
