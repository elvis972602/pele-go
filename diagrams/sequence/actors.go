package sequence

import (
	"math"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
)

const (
	actorPadX     = 16.0
	actorPadY     = 10.0
	actorGlyph    = 34.0
	actorGlyphGap = 4.0
	actorStack    = 5.0
	actorCap      = 6.0
	actorShape    = ` fill="var(--_s)" stroke="var(--_b)"`
	actorLine     = ` fill="none" stroke="var(--_b)"`
)

var (
	actorKinds = map[string]bool{
		"participant": true,
		"actor":       true,
		"boundary":    true,
		"control":     true,
		"entity":      true,
		"database":    true,
		"collections": true,
		"queue":       true,
	}
	actorFigures = map[string]bool{
		"actor":    true,
		"boundary": true,
		"control":  true,
		"entity":   true,
		"database": true,
	}
)

type actorSize struct {
	w float64
	h float64
}

func actorKind(typ string) string {
	if actorKinds[typ] {
		return typ
	}
	return "participant"
}

func isFigure(kind string) bool {
	return actorFigures[kind]
}

func calcActorSize(kind string, label text.Label, minW, minH, paddingX float64) actorSize {
	if isFigure(kind) {
		h := actorGlyph
		if label.Height > 0 {
			h += actorGlyphGap + label.Height
		}
		return actorSize{w: math.Max(40, label.Width+8), h: h}
	}
	extra := 0.0
	hExtra := 0.0
	if kind == "collections" {
		extra = actorStack
		hExtra = actorStack
	} else if kind == "queue" {
		extra = 2 * actorCap
	}
	return actorSize{
		w: math.Max(minW, label.Width+2*paddingX) + extra,
		h: math.Max(minH, label.Height+2*actorPadY) + hExtra,
	}
}

func drawFigure(kind string, cx, top float64) string {
	x := svg.Num(cx)
	y := func(dy float64) string { return svg.Num(top + dy) }
	switch kind {
	case "actor":
		return `<circle cx="` + x + `" cy="` + y(7) + `" r="6"` + actorShape + `/>` +
			`<path d="M` + x + `,` + y(13) + `V` + y(24) + `M` + svg.Num(cx-10) + `,` + y(17) + `H` + svg.Num(cx+10) + `M` + svg.Num(cx-8) + `,` + y(34) + `L` + x + `,` + y(24) + `L` + svg.Num(cx+8) + `,` + y(34) + `"` + actorLine + `/>`
	case "boundary":
		return `<path d="M` + svg.Num(cx-19) + `,` + y(6) + `V` + y(28) + `M` + svg.Num(cx-19) + `,` + y(17) + `H` + svg.Num(cx-8) + `"` + actorLine + `/>` +
			`<circle cx="` + svg.Num(cx+3) + `" cy="` + y(17) + `" r="11"` + actorShape + `/>`
	case "control":
		return `<circle cx="` + x + `" cy="` + y(21) + `" r="11"` + actorShape + `/>` +
			`<path d="M` + svg.Num(cx+5) + `,` + y(5) + `L` + svg.Num(cx-1) + `,` + y(10) + `L` + svg.Num(cx+5) + `,` + y(15) + `"` + actorLine + `/>`
	case "entity":
		return `<circle cx="` + x + `" cy="` + y(15) + `" r="11"` + actorShape + `/>` +
			`<path d="M` + svg.Num(cx-11) + `,` + y(30) + `H` + svg.Num(cx+11) + `"` + actorLine + `/>`
	default:
		l := svg.Num(cx - 14)
		r := svg.Num(cx + 14)
		return `<path d="M` + l + `,` + y(7) + `V` + y(27) + `A14,5 0 0 0 ` + r + `,` + y(27) + `V` + y(7) + `A14,5 0 0 0 ` + l + `,` + y(7) + `Z"` + actorShape + `/>` +
			`<path d="M` + l + `,` + y(7) + `A14,5 0 0 0 ` + r + `,` + y(7) + `"` + actorLine + `/>`
	}
}

func drawActor(kind string, cx, top float64, size actorSize, label text.Label, icons core.IconResolver, ink string) string {
	w, h := size.w, size.h
	const textAttrs = ` class="pele-label"`
	if isFigure(kind) {
		return drawFigure(kind, cx, top) + svg.LabelSVG(label, cx, top+actorGlyph+actorGlyphGap+label.Height/2, textAttrs+ink, icons)
	}
	left := cx - w/2
	if kind == "collections" {
		bw := w - actorStack
		bh := h - actorStack
		back := `<rect x="` + svg.Num(left+actorStack) + `" y="` + svg.Num(top) + `" width="` + svg.Num(bw) + `" height="` + svg.Num(bh) + `"` + actorShape + svg.Rounded + `/>`
		front := `<rect x="` + svg.Num(left) + `" y="` + svg.Num(top+actorStack) + `" width="` + svg.Num(bw) + `" height="` + svg.Num(bh) + `"` + actorShape + svg.Rounded + `/>`
		return back + front + svg.LabelSVG(label, left+bw/2, top+actorStack+bh/2, textAttrs, icons)
	}
	if kind == "queue" {
		l := svg.Num(left + actorCap)
		r := svg.Num(left + w - actorCap)
		b := svg.Num(top + h)
		ry := svg.Num(h / 2)
		return `<path d="M` + l + `,` + svg.Num(top) + `H` + r + `A` + svg.Num(actorCap) + `,` + ry + ` 0 0 1 ` + r + `,` + b + `H` + l + `A` + svg.Num(actorCap) + `,` + ry + ` 0 0 1 ` + l + `,` + svg.Num(top) + `Z"` + actorShape + `/>` +
			`<path d="M` + r + `,` + svg.Num(top) + `A` + svg.Num(actorCap) + `,` + ry + ` 0 0 0 ` + r + `,` + b + `"` + actorLine + `/>` +
			svg.LabelSVG(label, cx-actorCap/2, top+h/2, textAttrs, icons)
	}
	return `<rect x="` + svg.Num(left) + `" y="` + svg.Num(top) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"` + actorShape + svg.Rounded + `/>` +
		svg.LabelSVG(label, cx, top+h/2, textAttrs, icons)
}
