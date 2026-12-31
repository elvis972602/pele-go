package jsstr

import (
	"math"
	"testing"
)

// The expected values are what Node prints.
func TestNumbers(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", math.Copysign(0, -1): "0", 1234567: "1234567", 2.5e6: "2500000", 1e20: "100000000000000000000", 1e21: "1e+21",
		1e-6: "0.000001", 1e-7: "1e-7", -1.5e-9: "-1.5e-9", 1.25e-10: "1.25e-10", 0.1: "0.1", math.Inf(-1): "-Infinity",
	} {
		if got := FormatNumber(v); got != want {
			t.Errorf("FormatNumber(%g) = %q, want %q", v, got, want)
		}
	}
	for _, tc := range []struct {
		v      float64
		digits int
		want   string
	}{{0.5, 0, "1"}, {2.5, 0, "3"}, {1.005, 2, "1.00"}, {1.45, 1, "1.4"}, {8.345, 2, "8.35"}, {0.125, 2, "0.13"}, {-2.5, 0, "-3"}, {1e21, 2, "1e+21"}, {3, 2, "3.00"}} {
		if got := ToFixed(tc.v, tc.digits); got != tc.want {
			t.Errorf("ToFixed(%g, %d) = %q, want %q", tc.v, tc.digits, got, tc.want)
		}
	}
	if got := ToExponential(1e6, 2); got != "1.00e+6" {
		t.Errorf("ToExponential = %q", got)
	}
	nan := math.NaN()
	for s, want := range map[string]float64{
		"": 0, " 12 ": 12, "0x1f": 31, "0b11": 3, "0o17": 15, "1e3": 1000, "1.": 1, ".5": 0.5, "-Infinity": math.Inf(-1), "1e999": math.Inf(1),
		"1,5": nan, "0 5": nan, "inf": nan, "nan": nan, "1_000": nan, "-0x1": nan, "0x": nan, "0x_1": nan, ".": nan,
	} {
		if got := ToNumber(s); got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("ToNumber(%q) = %v, want %v", s, got, want)
		}
	}
	for s, want := range map[string]float64{"1.2.3": 1.2, "3px": 3, " 7": 7, "1_0": 1, "x": nan} {
		if got := ParseFloat(s); got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("ParseFloat(%q) = %v, want %v", s, got, want)
		}
	}
	if n, ok := ParseInt(" -12px"); n != -12 || !ok {
		t.Errorf("ParseInt = %d, %v", n, ok)
	}
	if _, ok := ParseInt("px"); ok {
		t.Error("ParseInt accepts px")
	}
}
