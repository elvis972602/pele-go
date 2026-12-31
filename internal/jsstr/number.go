package jsstr

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// FormatNumber writes v as JavaScript's String(v) does.
func FormatNumber(v float64) string {
	switch abs := math.Abs(v); {
	case v == 0:
		return "0"
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case abs >= 1e21 || abs < 1e-6:
		return shortExponent(strconv.FormatFloat(v, 'e', -1, 64))
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// shortExponent drops the zero Go pads a one-digit exponent with.
func shortExponent(s string) string {
	if n := len(s); n >= 4 && s[n-2] == '0' && (s[n-3] == '+' || s[n-3] == '-') {
		return s[:n-2] + s[n-1:]
	}
	return s
}

// ToFixed matches v.toFixed(digits). A tie rounds up, not to even as in Go.
func ToFixed(v float64, digits int) string {
	if math.Abs(v) >= 1e21 || math.IsNaN(v) {
		return FormatNumber(v)
	}
	if v < 0 {
		if s := ToFixed(-v, digits); strings.Trim(s, "0.") != "" {
			return "-" + s
		}
		return "-" + strconv.FormatFloat(0, 'f', digits, 64)
	}
	if t := math.Ldexp(v, digits+1); t == math.Trunc(t) {
		// Few enough binary places for v to lie halfway between two results.
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
		r := new(big.Rat).SetFloat64(v)
		r.Mul(r, new(big.Rat).SetInt(scale)).Add(r, big.NewRat(1, 2))
		n := new(big.Int).Quo(r.Num(), r.Denom())
		return new(big.Rat).SetFrac(n, scale).FloatString(digits)
	}
	return strconv.FormatFloat(v, 'f', digits, 64)
}

// ToExponential matches v.toExponential(digits).
func ToExponential(v float64, digits int) string {
	return shortExponent(strconv.FormatFloat(v, 'e', digits, 64))
}

var (
	reDecimal = regexp.MustCompile(`^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?`)
	reInteger = regexp.MustCompile(`^[+-]?\d+`)
)

// ParseFloat matches parseFloat: the number s starts with, or NaN.
func ParseFloat(s string) float64 {
	m := reDecimal.FindString(TrimStart(s))
	if m == "" {
		return math.NaN()
	}
	v, _ := strconv.ParseFloat(m, 64) // out of range is ±Inf, as in JavaScript
	return v
}

// ParseInt matches parseInt for decimal text: the integer s starts with. It
// saturates where JavaScript goes on with a rounded number.
func ParseInt(s string) (int, bool) {
	m := reInteger.FindString(TrimStart(s))
	if m == "" {
		return 0, false
	}
	v, _ := strconv.Atoi(m)
	return v, true
}

// ToNumber matches Number(s), which takes all of s or gives NaN.
func ToNumber(s string) float64 {
	s = Trim(s)
	switch s {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' {
		if base := map[byte]int{'x': 16, 'o': 8, 'b': 2}[s[1]|32]; base != 0 {
			n, ok := new(big.Int).SetString(s[2:], base)
			if !ok || s[2] == '+' || s[2] == '-' {
				return math.NaN()
			}
			v, _ := new(big.Float).SetInt(n).Float64()
			return v
		}
	}
	if len(reDecimal.FindString(s)) != len(s) {
		return math.NaN()
	}
	return ParseFloat(s)
}
