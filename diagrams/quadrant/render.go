package quadrant

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	gap     = 4.0
	careful = 300
)

type dot struct {
	cx    float64
	cy    float64
	reach float64
	label text.Label
}

func setting(cfg core.Config, key string) (any, bool) {
	sec := types.ConfigRecord(cfg, "quadrantChart")
	return types.ConfigGet(sec, key)
}

func cfgLength(cfg core.Config, key string, fallback, maxVal float64) float64 {
	sec := types.ConfigRecord(cfg, "quadrantChart")
	if v, ok := types.ConfigNumber(sec, key); ok && v >= 0 {
		return math.Min(v, maxVal)
	}
	return fallback
}

func cfgTextSize(cfg core.Config, key string, fallback float64) float64 {
	sec := types.ConfigRecord(cfg, "quadrantChart")
	if v, ok := types.ConfigNumber(sec, key); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return math.Min(72, math.Max(4, v))
	}
	return fallback
}

func hexColor(color string) string {
	if strings.HasPrefix(color, "#") {
		return color
	}
	return "#" + color
}

func sizeAttr(own, inherited float64) string {
	if own == inherited {
		return ""
	}
	return ` font-size="` + svg.Num(own) + `"`
}

func renderQuadrant(model *Model, cfg core.Config, rc *types.RenderContext) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	titleSize := cfgTextSize(cfg, "titleFontSize", size)
	quadrantSize := cfgTextSize(cfg, "quadrantLabelFontSize", size)
	xAxisSize := cfgTextSize(cfg, "xAxisLabelFontSize", jsmath.Round(size*0.875))
	yAxisSize := cfgTextSize(cfg, "yAxisLabelFontSize", jsmath.Round(size*0.875))
	pointSize := cfgTextSize(cfg, "pointLabelFontSize", jsmath.Round(size*0.75))

	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	natural := jsmath.Round(math.Max(100, cfgLength(cfg, "chartWidth", 500, 4000)))
	width := jsmath.Round(common.CapWidth(rc, natural, 280, 0))
	height := jsmath.Round((math.Max(100, cfgLength(cfg, "chartHeight", 500, 4000)) * width) / natural)
	outer := cfgLength(cfg, "quadrantPadding", rc.Options.EffectivePadding(), 200)
	xPad := cfgLength(cfg, "xAxisLabelPadding", 5, 200)
	yPad := cfgLength(cfg, "yAxisLabelPadding", 5, 200)
	hasPoints := len(model.Points) > 0

	makeLabel := func(t *QuadrantText, fontSize, maxW float64) text.Label {
		if t == nil {
			return text.Label{}
		}
		return text.LayoutLabel(t.Text, true, t.Type == "markdown", measurer, fontSize, math.Max(maxW, 40), 0, rc)
	}

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, titleSize, math.Max(width-2*outer, 40), text.StyleBold, rc)
	titlePad := cfgLength(cfg, "titlePadding", 10, 200)
	titleSpace := 0.0
	if title.Height > 0 {
		titleSpace = title.Height + titlePad
	}

	hasX := (model.XAxisLeft != nil && model.XAxisLeft.Text != "") || (model.XAxisRight != nil && model.XAxisRight.Text != "")
	hasY := (model.YAxisBottom != nil && model.YAxisBottom.Text != "") || (model.YAxisTop != nil && model.YAxisTop.Text != "")
	xPos, _ := setting(cfg, "xAxisPosition")
	xBelow := hasPoints || xPos == "bottom"
	yPos, _ := setting(cfg, "yAxisPosition")
	yRight := yPos == "right"

	side := width - 2*outer
	xLeftMax := side
	if model.XAxisRight != nil {
		xLeftMax = side/2 - 16
	}
	xLeft := makeLabel(model.XAxisLeft, xAxisSize, xLeftMax)
	xRight := makeLabel(model.XAxisRight, xAxisSize, side/2-16)
	xHeight := math.Max(xLeft.Height, xRight.Height)
	xSpace := 0.0
	if hasX {
		xSpace = xHeight + xPad
	}
	tall := height - 2*outer - titleSpace - xSpace
	yBottomMax := tall
	if model.YAxisTop != nil {
		yBottomMax = tall/2 - 16
	}
	yBottom := makeLabel(model.YAxisBottom, yAxisSize, yBottomMax)
	yTop := makeLabel(model.YAxisTop, yAxisSize, tall/2-16)
	yHeight := math.Max(yBottom.Height, yTop.Height)
	ySpace := 0.0
	if hasY {
		ySpace = yHeight + yPad
	}

	left := outer
	if !yRight {
		left += ySpace
	}
	top := outer + titleSpace
	if !xBelow {
		top += xSpace
	}
	w := math.Max(0, side-ySpace)
	h := math.Max(0, tall)
	tileW := math.Max(0, (w-gap)/2)
	tileH := math.Max(0, (h-gap)/2)

	taken := []float64{
		left + tileW, top, left + w - tileW, top + h,
		left, top + tileH, left + w, top + h - tileH,
	}
	isClear := func(from int, x0, y0, x1, y1 float64) bool {
		for k := from; k < len(taken); k += 4 {
			if taken[k] >= taken[k+2] || taken[k+1] >= taken[k+3] {
				continue
			}
			if x0 < taken[k+2] && x1 > taken[k] && y0 < taken[k+3] && y1 > taken[k+1] {
				return false
			}
		}
		return true
	}

	textTop := cfgLength(cfg, "quadrantTextTopPadding", 5, 200)
	quadrants := svg.NewLayer(rc)
	for k := 0; k < 4; k++ {
		x := left
		if k == 0 || k == 3 {
			x = left + w - tileW
		}
		y := top + h - tileH
		if k < 2 {
			y = top
		}
		lbl := makeLabel(model.Quadrants[k], quadrantSize, tileW-16)
		cx := x + tileW/2
		cy := y + tileH/2
		if hasPoints {
			cy = y + textTop + lbl.Height/2
		}
		taken = append(taken, cx-lbl.Width/2, cy-lbl.Height/2, cx+lbl.Width/2, cy+lbl.Height/2)
		quadrants.Begin(` class="pele-quadrant" data-id="` + strconv.Itoa(k+1) + `"`)
		quadrants.Rect(x, y, tileW, tileH, 0, svg.Rounded)
		quadrants.Label(lbl, cx, cy, ` class="pele-label"`+sizeAttr(quadrantSize, size)+` fill="var(--_fg)" stroke="none"`, rc.Icons)
		quadrants.End()
	}

	axes := svg.NewLayer(rc)
	if hasX {
		y := top - xPad - xHeight/2
		if xBelow {
			y = top + h + xPad + xHeight/2
		}
		xLeftX := left + xLeft.Width/2
		if xRight.Height > 0 {
			xLeftX = left + w/4
		}
		axes.Label(xLeft, xLeftX, y, "", rc.Icons)
		axes.Label(xRight, left+(w*3)/4, y, "", rc.Icons)
	}
	if hasY {
		x := left - yPad - yHeight/2
		if yRight {
			x = left + w + yPad + yHeight/2
		}
		turned := func(lbl text.Label, y float64) string {
			if lbl.Height > 0 {
				return `<g transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `) rotate(-90)"` + sizeAttr(yAxisSize, xAxisSize) + `>` +
					svg.LabelSVG(lbl, 0, 0, "", rc.Icons) + `</g>`
			}
			return ""
		}
		yBotY := top + h - yBottom.Width/2
		if yTop.Height > 0 {
			yBotY = top + (h*3)/4
		}
		axes.Raw(turned(yBottom, yBotY))
		axes.Raw(turned(yTop, top+h/4))
	}

	radius := cfgLength(cfg, "pointRadius", 5, 200)
	textPad := cfgLength(cfg, "pointTextPadding", 5, 200)
	fill := svg.SeriesColor(0)
	var dots []dot
	var circles []string
	for _, point := range model.Points {
		if !(point.X >= 0 && point.X <= 1 && point.Y >= 0 && point.Y <= 1) {
			continue
		}
		shared, hasShared := model.Classes[point.ClassName]
		rVal := radius
		if point.HasRadius {
			rVal = float64(point.Radius)
		} else if hasShared && shared.HasRadius {
			rVal = float64(shared.Radius)
		}
		r := math.Min(rVal, 2000)
		color := point.Color
		if color == "" && hasShared {
			color = shared.Color
		}
		strokeColor := point.StrokeColor
		if strokeColor == "" && hasShared {
			strokeColor = shared.StrokeColor
		}
		strokeWidth := point.StrokeWidth
		if strokeWidth == "" && hasShared {
			strokeWidth = shared.StrokeWidth
		}
		var styles []string
		if color != "" {
			styles = append(styles, "fill:"+hexColor(color))
		}
		if strokeWidth != "" {
			if strokeColor != "" {
				styles = append(styles, "stroke:"+hexColor(strokeColor))
			}
			styles = append(styles, "stroke-width:"+strokeWidth)
		}
		cx := left + point.X*w
		cy := top + (1-point.Y)*h
		reach := r
		if strokeWidth != "" {
			sw, _ := strconv.Atoi(strings.TrimSuffix(strokeWidth, "px"))
			reach += math.Min(float64(sw), 400) / 2
		}
		dots = append(dots, dot{
			cx:    cx,
			cy:    cy,
			reach: reach,
			label: makeLabel(&point.Text, pointSize, w),
		})
		strokeAttr := ""
		if strokeWidth != "" && strokeColor == "" {
			strokeAttr = ` stroke="` + fill + `"`
		}
		circles = append(circles, `<circle class="pele-point`+svg.ClassNames(point.ClassName)+`" data-id="`+svg.EscText(point.Text.Text)+`" cx="`+svg.Num(cx)+`" cy="`+svg.Num(cy)+`" r="`+svg.Num(r)+`"`+strokeAttr+svg.ResolveStyle(styles).Shape+`/>`)
	}

	isCareful := len(dots) <= careful
	if isCareful {
		for _, d := range dots {
			taken = append(taken, d.cx-d.reach, d.cy-d.reach, d.cx+d.reach, d.cy+d.reach)
		}
	}
	labels := svg.NewLayer(rc)
	for _, d := range dots {
		halfW := d.label.Width / 2
		halfH := d.label.Size*0.6 + (d.label.Height-d.label.LineHeight)/2
		away := d.reach + textPad
		inset := math.Min(away, math.Max(0, (tileW-d.label.Width)/2))
		qIdx := 3
		if d.cx < left+w/2 {
			if d.cy < top+h/2 {
				qIdx = 1
			} else {
				qIdx = 2
			}
		} else if d.cy < top+h/2 {
			qIdx = 0
		}
		heading := 8 + 4*qIdx
		below := math.Max(d.cy+away, taken[heading+3]+textPad) + halfH
		spots := [10]float64{
			d.cx, d.cy + away + halfH,
			d.cx, d.cy - away - halfH,
			d.cx + away + halfW, d.cy,
			d.cx - away - halfW, d.cy,
			d.cx, below,
		}
		tx := d.cx
		ty := spots[1]
		found := false
		for k := 0; k < 20; k += 2 {
			spot := k % 10
			margin := 0.0
			if spot == 8 {
				margin = inset
			}
			x := spots[spot]
			if (spot < 4 || spot == 8) && d.label.Width < w {
				x = math.Min(math.Max(x, left+halfW+margin), left+w-halfW-margin)
			}
			y := spots[spot+1]
			if x-halfW < left || x+halfW > left+w || y-halfH < top || y+halfH > top+h {
				continue
			}
			from := 8
			if k < 10 {
				from = 0
			}
			free := !isCareful || isClear(from, x-halfW, y-halfH, x+halfW, y+halfH)
			if !found || free {
				tx = x
				ty = y
				found = true
			}
			if free {
				break
			}
		}
		if isCareful {
			taken = append(taken, tx-halfW, ty-halfH, tx+halfW, ty+halfH)
		}
		labels.Label(d.label, tx, ty, ` class="pele-label"`, rc.Icons)
	}

	circlesRev := svg.NewLayer(rc)
	for i := len(circles) - 1; i >= 0; i-- {
		circlesRev.Raw(circles[i])
	}

	content := svg.NewLayer(rc)
	content.Label(title, width/2, titlePad/2+title.Height/2, ` class="pele-title"`+sizeAttr(titleSize, size)+` font-weight="var(--_tw)"`, rc.Icons)
	content.Group(` class="pele-quadrants" fill="var(--_s)" stroke="var(--_b)"`, quadrants)
	if axes.Len() > 0 {
		content.Group(` class="pele-axis-labels" font-size="`+svg.Num(xAxisSize)+`" fill="var(--_m)"`, axes)
	}
	if len(dots) > 0 {
		content.Group(` class="pele-points" fill="`+fill+`"`, circlesRev)
		content.Group(` class="pele-point-labels" font-size="`+svg.Num(pointSize)+`"`, labels)
	}

	wi := int(width)
	hi := int(height)
	return content.Document("quadrantChart", wi, hi, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
}
