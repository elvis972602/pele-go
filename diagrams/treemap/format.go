package treemap

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

var (
	reSpec      = jsstr.Regexp(`^(?:.?[<>=^])?([-+( ])?(\$)?0?\d*(,)?(?:\.(\d+))?(~)?([a-zA-Z%])?$`)
	reTrimZeros = jsstr.Regexp(`\.?0+$`)
)

func groupDigits(digits string) string {
	out := ""
	for i := len(digits); i > 0; i -= 3 {
		start := i - 3
		if start < 0 {
			start = 0
		}
		if out != "" {
			out = digits[start:i] + "," + out
		} else {
			out = digits[start:i]
		}
	}
	return out
}

// toPrecision matches String(Number(abs.toPrecision(prec))).
func toPrecision(abs float64, prec int) string {
	if abs == 0 || math.IsInf(abs, 0) || math.IsNaN(abs) {
		return jsstr.FormatNumber(abs)
	}
	s := strconv.FormatFloat(abs, 'e', -1, 64)
	exp, _ := strconv.Atoi(s[strings.IndexByte(s, 'e')+1:])
	if digits := prec - 1 - exp; digits >= 0 {
		return jsstr.FormatNumber(jsstr.ToNumber(jsstr.ToFixed(abs, digits)))
	} else {
		unit := math.Pow(10, float64(-digits))
		return jsstr.FormatNumber(jsmath.Round(abs/unit) * unit)
	}
}

func newFormatter(spec string) func(float64) string {
	if spec == "$0,0" {
		spec = "$,"
	}
	m := reSpec.FindStringSubmatch(spec)
	if m == nil {
		m = reSpec.FindStringSubmatch(",")
	}
	plus := m[1] == "+"
	dollar := m[2]
	comma := m[3] != ""
	hasPrec := m[4] != ""
	prec := 0
	if hasPrec {
		p, _ := strconv.Atoi(m[4])
		if p > 20 {
			p = 20
		}
		prec = p
	}
	trim := m[5] != ""
	typ := m[6]

	return func(value float64) string {
		abs := math.Abs(value)
		var body string
		suffix := ""
		switch typ {
		case "f":
			p := 6
			if hasPrec {
				p = prec
			}
			body = jsstr.ToFixed(abs, p)
		case "%":
			p := 6
			if hasPrec {
				p = prec
			}
			body = jsstr.ToFixed(abs*100, p)
			suffix = "%"
		case "d":
			body = jsstr.ToFixed(jsmath.Round(abs), 0)
		case "e":
			p := 6
			if hasPrec {
				p = prec
			}
			body = jsstr.ToExponential(abs, p)
		default:
			p := 12
			if hasPrec {
				p = prec
			}
			if p < 1 {
				p = 1
			}
			body = toPrecision(abs, p)
		}
		if trim && strings.ContainsRune(body, '.') && !strings.ContainsRune(body, 'e') {
			body = reTrimZeros.ReplaceAllString(body, "")
		}
		if comma && !strings.ContainsRune(body, 'e') {
			dot := strings.IndexByte(body, '.')
			if dot == -1 {
				body = groupDigits(body)
			} else {
				body = groupDigits(body[:dot]) + body[dot:]
			}
		}
		sign := ""
		if value < 0 {
			sign = "-"
		} else if plus {
			sign = "+"
		}
		return sign + dollar + body + suffix
	}
}
