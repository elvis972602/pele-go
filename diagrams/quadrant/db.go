package quadrant

import (
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
)

// QuadrantText is a label text with optional markdown flag.
type QuadrantText struct {
	Text string
	Type string // "text" or "markdown"
}

// PointStyle holds optional style overrides for a point or classDef.
type PointStyle struct {
	Radius      int
	HasRadius   bool
	Color       string
	StrokeColor string
	StrokeWidth string
}

// QuadrantPoint is a plotted point on the quadrant chart.
type QuadrantPoint struct {
	X         float64
	Y         float64
	Text      QuadrantText
	ClassName string
	PointStyle
}

// Model is a parsed quadrant chart.
//
// It corresponds to QuadrantModel and QuadrantDb in upstream Pele.
type Model struct {
	Title       string
	AccTitle    string
	AccDescr    string
	Quadrants   [4]*QuadrantText // 1..4: top right, top left, bottom left, bottom right
	XAxisLeft   *QuadrantText
	XAxisRight  *QuadrantText
	YAxisBottom *QuadrantText
	YAxisTop    *QuadrantText
	Points      []QuadrantPoint
	Classes     map[string]PointStyle
}

// newModel creates an empty quadrant chart model.
func newModel() *Model {
	return &Model{
		Classes: make(map[string]PointStyle),
	}
}

var (
	reNumber    = jsstr.Regexp(`^\d+$`)
	reHex       = jsstr.Regexp(`^#?([\dA-Fa-f]{6}|[\dA-Fa-f]{3})$`)
	rePixels    = jsstr.Regexp(`^\d+px$`)
	reLeadingWS = jsstr.Regexp(`^\s+`)
	reNewlineWS = jsstr.Regexp(`\n\s+`)
)

func invalidStyle(style, value, kind string) *core.Error {
	return perr.Of("quadrantChart", perr.New("value for "+style+" "+value+" is invalid, please use a valid "+kind, core.ErrSemantic))
}

func keyValue(style string) (string, string) {
	s := jsstr.Trim(style)
	colon := strings.IndexByte(s, ':')
	if colon == -1 {
		return s, "undefined"
	}
	rest := jsstr.TrimStart(s[colon+1:])
	next := strings.IndexByte(rest, ':')
	if next == -1 {
		return jsstr.TrimEnd(s[:colon]), rest
	}
	return jsstr.TrimEnd(s[:colon]), jsstr.TrimEnd(rest[:next])
}

func parseStyles(styles []string) (PointStyle, error) {
	var out PointStyle
	for _, style := range styles {
		key, value := keyValue(style)
		switch key {
		case "radius":
			if !reNumber.MatchString(value) {
				return out, invalidStyle(key, value, "number")
			}
			r, _ := strconv.Atoi(value)
			out.Radius = r
			out.HasRadius = true
		case "color":
			if !reHex.MatchString(value) {
				return out, invalidStyle(key, value, "hex code")
			}
			out.Color = value
		case "stroke-color":
			if !reHex.MatchString(value) {
				return out, invalidStyle(key, value, "hex code")
			}
			out.StrokeColor = value
		case "stroke-width":
			if !rePixels.MatchString(value) {
				return out, invalidStyle(key, value, "number of pixels (eg. 10px)")
			}
			out.StrokeWidth = value
		default:
			return out, perr.Of("quadrantChart", perr.New("style named "+key+" is not supported.", core.ErrSemantic))
		}
	}
	return out, nil
}

func trimmedText(label QuadrantText) *QuadrantText {
	return &QuadrantText{Text: jsstr.Trim(label.Text), Type: label.Type}
}

func (db *Model) setQuadrantText(idx int, label QuadrantText) {
	db.Quadrants[idx] = trimmedText(label)
}

func (db *Model) setXAxisLeftText(label QuadrantText)  { db.XAxisLeft = trimmedText(label) }
func (db *Model) setXAxisRightText(label QuadrantText) { db.XAxisRight = trimmedText(label) }
func (db *Model) setYAxisBottomText(label QuadrantText) {
	db.YAxisBottom = trimmedText(label)
}
func (db *Model) setYAxisTopText(label QuadrantText) { db.YAxisTop = trimmedText(label) }

func (db *Model) addPoint(label QuadrantText, className, xStr, yStr string, styles []string) error {
	st, err := parseStyles(styles)
	if err != nil {
		return err
	}
	db.Points = append(db.Points, QuadrantPoint{
		X:          jsstr.ToNumber(xStr),
		Y:          jsstr.ToNumber(yStr),
		Text:       *trimmedText(label),
		ClassName:  className,
		PointStyle: st,
	})
	return nil
}

func (db *Model) addClass(className string, styles []string) error {
	st, err := parseStyles(styles)
	if err != nil {
		return err
	}
	db.Classes[className] = st
	return nil
}

func (db *Model) setDiagramTitle(text string) { db.Title = text }
func (db *Model) setAccTitle(text string)     { db.AccTitle = reLeadingWS.ReplaceAllString(text, "") }
func (db *Model) setAccDescription(text string) {
	db.AccDescr = reNewlineWS.ReplaceAllString(text, "\n")
}
