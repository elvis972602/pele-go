package xychart

import (
	"math"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type xyText struct {
	text string
	typ  string
}

type dataPoint struct {
	value float64
	label string
}

// AxisType identifies band vs linear axes.
type AxisType string

// Axis types.
const (
	AxisBand   AxisType = "band"
	AxisLinear AxisType = "linear"
)

// XAxis is either a band axis (categories) or a linear axis (min..max).
type XAxis struct {
	Type       AxisType
	Title      string
	Categories []string
	Min        float64
	Max        float64
}

// LinearAxis is a numeric axis with min and max.
type LinearAxis struct {
	Title string
	Min   float64
	Max   float64
}

// Datum pairs a category/x-label with an optional value.
type Datum struct {
	Label    string
	Value    float64
	HasValue bool
}

// Plot is a single bar or line series.
type Plot struct {
	Type        string // "line" | "bar"
	Title       string
	Data        []Datum
	PointLabels []string
}

// Model is a parsed XY chart.
//
// It corresponds to XyChartModel and XyChartDb in upstream Pele.
type Model struct {
	Title       string
	AccTitle    string
	AccDescr    string
	Orientation string // "" | "vertical" | "horizontal"
	XAxis       XAxis
	YAxis       LinearAxis
	HasSetXAxis bool
	HasSetYAxis bool
	Plots       []Plot
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func newModel() *Model {
	return &Model{
		XAxis: XAxis{Type: AxisBand},
		YAxis: LinearAxis{Min: math.Inf(1), Max: math.Inf(-1)},
	}
}

func (m *Model) setOrientation(orientation string) {
	if orientation == "horizontal" {
		m.Orientation = "horizontal"
	} else {
		m.Orientation = "vertical"
	}
}

func (m *Model) setXAxisTitle(title xyText) {
	m.XAxis.Title = jsstr.Trim(title.text)
}

func (m *Model) setXAxisRangeData(minVal, maxVal float64) {
	m.XAxis = XAxis{Type: AxisLinear, Title: m.XAxis.Title, Min: minVal, Max: maxVal}
	m.HasSetXAxis = true
}

func (m *Model) setXAxisBand(categories []xyText) {
	cats := make([]string, len(categories))
	for i, c := range categories {
		cats[i] = jsstr.Trim(c.text)
	}
	m.XAxis = XAxis{Type: AxisBand, Title: m.XAxis.Title, Categories: cats}
	m.HasSetXAxis = true
}

func (m *Model) setYAxisTitle(title xyText) {
	m.YAxis.Title = jsstr.Trim(title.text)
}

func (m *Model) setYAxisRangeData(minVal, maxVal float64) {
	m.YAxis = LinearAxis{Title: m.YAxis.Title, Min: minVal, Max: maxVal}
	m.HasSetYAxis = true
}

func (m *Model) plotData(values []float64) []Datum {
	if len(values) == 0 {
		return nil
	}
	if !m.HasSetXAxis {
		m.setXAxisRangeData(1, float64(len(values)))
	}
	x := m.XAxis
	if x.Type == AxisBand && len(values) > len(x.Categories) {
		values = values[:len(x.Categories)]
	}
	if !m.HasSetYAxis {
		lo, hi := m.YAxis.Min, m.YAxis.Max
		for _, v := range values {
			if v < lo {
				lo = v
			}
			if v > hi {
				hi = v
			}
		}
		m.YAxis = LinearAxis{Title: m.YAxis.Title, Min: lo, Max: hi}
	}
	if x.Type == AxisBand {
		out := make([]Datum, len(x.Categories))
		for i, cat := range x.Categories {
			if i < len(values) {
				out[i] = Datum{Label: cat, Value: values[i], HasValue: true}
			} else {
				out[i] = Datum{Label: cat, HasValue: false}
			}
		}
		return out
	}
	if len(values) == 1 {
		return []Datum{{Label: jsstr.FormatNumber(x.Min), Value: values[0], HasValue: true}}
	}
	step := (x.Max - x.Min) / float64(len(values)-1)
	out := make([]Datum, len(values))
	for i, v := range values {
		out[i] = Datum{Label: jsstr.FormatNumber(x.Min + float64(i)*step), Value: v, HasValue: true}
	}
	return out
}

func (m *Model) addPlot(typ string, title xyText, data []dataPoint) {
	vals := make([]float64, len(data))
	for i, d := range data {
		vals[i] = d.value
	}
	plot := Plot{
		Type:  typ,
		Title: jsstr.Trim(title.text),
		Data:  m.plotData(vals),
	}
	if typ == "line" {
		hasLabel := false
		for _, d := range data {
			if jsstr.Trim(d.label) != "" {
				hasLabel = true
				break
			}
		}
		if hasLabel {
			labels := make([]string, len(data))
			for i, d := range data {
				labels[i] = jsstr.Trim(d.label)
			}
			plot.PointLabels = labels
		}
	}
	m.Plots = append(m.Plots, plot)
}

func (m *Model) setDiagramTitle(text string) {
	m.Title = text
}

func (m *Model) setAccTitle(text string) {
	m.AccTitle = reLeadWS.ReplaceAllString(text, "")
}

func (m *Model) setAccDescription(text string) {
	m.AccDescr = reLineLead.ReplaceAllString(text, "\n")
}
