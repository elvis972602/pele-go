// Package csscolor parses CSS colors.
package csscolor

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

var (
	reHex    = jsstr.Regexp(`(?i)^#(?:[\da-f]{3,4}|[\da-f]{6}|[\da-f]{8})$`)
	reFunc   = jsstr.Regexp(`(?i)^(rgba?|hsla?)\(([^()]*)\)$`)
	reNumber = jsstr.Regexp(`(?i)^[+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:e[+-]?\d+)?(%|deg|grad|rad|turn)?$`)
	reComma  = jsstr.Regexp(`\s*,\s*`)
	reSpace  = jsstr.Regexp(`\s+`)
)

// Parse returns the components of a color name, transparent, or a hexadecimal, rgb() or
// hsl() color, from 0 to 1.
func Parse(raw string) (r, g, b, alpha float64, ok bool) {
	value := strings.ToLower(jsstr.Trim(raw))
	if value == "transparent" {
		return 0, 0, 0, 0, true
	}
	if rgb, ok := names[value]; ok {
		return float64(rgb>>16) / 255, float64(rgb>>8&0xff) / 255, float64(rgb&0xff) / 255, 1, true
	}
	return Components(value)
}

// IsHex reports whether value is a hexadecimal color.
func IsHex(value string) bool { return reHex.MatchString(value) }

// Amount parses a number or percentage and returns its share of full, from 0 to 1. It
// returns NaN for other values.
func Amount(raw string, full float64) float64 {
	m := reNumber.FindStringSubmatch(raw)
	if m == nil || (m[1] != "" && m[1] != "%") {
		return math.NaN()
	}
	denom := full
	if m[1] == "%" {
		denom = 100
	}
	return jsmath.Clamp(jsstr.ParseFloat(raw)/denom, 0, 1)
}

func hue(raw string) float64 {
	m := reNumber.FindStringSubmatch(raw)
	if m == nil || m[1] == "%" {
		return math.NaN()
	}
	n := jsstr.ParseFloat(raw)
	switch strings.ToLower(m[1]) {
	case "turn":
		return n * 360
	case "rad":
		return (n * 180) / math.Pi
	case "grad":
		return n * 0.9
	default:
		return n
	}
}

func args(body string, hsl bool) []string {
	legacy := strings.ContainsRune(body, ',')
	var mainPart, alpha string
	hasAlpha := false
	if legacy {
		mainPart = body
	} else {
		parts := strings.Split(body, "/")
		if len(parts) > 2 {
			return nil
		}
		mainPart = parts[0]
		if len(parts) == 2 {
			alpha = parts[1]
			hasAlpha = true
		}
	}
	trimmed := jsstr.Trim(mainPart)
	var list []string
	if legacy {
		list = reComma.Split(trimmed, -1)
		if len(list) < 3 || len(list) > 4 {
			return nil
		}
	} else {
		list = reSpace.Split(trimmed, -1)
		if len(list) != 3 {
			return nil
		}
	}
	if hasAlpha {
		list = append(list, jsstr.Trim(alpha))
	}
	if !legacy {
		for i, c := range list {
			if c == "none" {
				list[i] = "0"
			}
		}
		return list
	}
	start := 0
	if hsl {
		start = 1
	}
	percent := 0
	for i := start; i < 3; i++ {
		if strings.HasSuffix(list[i], "%") {
			percent++
		}
	}
	expected := 3
	if hsl {
		expected = 2
	}
	if percent == expected || (!hsl && percent == 0) {
		return list
	}
	return nil
}

// Components returns the components of a hexadecimal, rgb() or hsl() color, from 0 to
// 1. It does not support color names.
func Components(raw string) (r, g, b, alpha float64, ok bool) {
	value := strings.ToLower(jsstr.Trim(raw))
	if reHex.MatchString(value) {
		digits := value[1:]
		if len(digits) < 6 {
			var expanded strings.Builder
			for i := 0; i < len(digits); i++ {
				expanded.WriteByte(digits[i])
				expanded.WriteByte(digits[i])
			}
			digits = expanded.String()
		}
		hexCh := func(i int) float64 {
			v, _ := strconv.ParseUint(digits[2*i:2*i+2], 16, 8)
			return float64(v) / 255.0
		}
		a := 1.0
		if len(digits) == 8 {
			a = hexCh(3)
		}
		return hexCh(0), hexCh(1), hexCh(2), a, true
	}
	fn := reFunc.FindStringSubmatch(value)
	if fn == nil {
		return 0, 0, 0, 0, false
	}
	hsl := strings.HasPrefix(fn[1], "hsl")
	list := args(fn[2], hsl)
	if list == nil {
		return 0, 0, 0, 0, false
	}
	a := 1.0
	if len(list) == 4 {
		a = Amount(list[3], 1)
	}
	if !hsl {
		r = Amount(list[0], 255)
		g = Amount(list[1], 255)
		b = Amount(list[2], 255)
	} else {
		h := math.Mod(math.Mod(hue(list[0]), 360)+360, 360) / 30
		s := Amount(list[1], 100)
		l := Amount(list[2], 100)
		amp := s * math.Min(l, 1-l)
		ch := func(k float64) float64 {
			t := math.Mod(k+h, 12)
			return l - amp*math.Max(-1, math.Min(t-3, math.Min(9-t, 1)))
		}
		r, g, b = ch(0), ch(8), ch(4)
	}
	return r, g, b, a, !math.IsNaN(r + g + b + a)
}
