package jsmath

import "math"

// Round matches JavaScript Math.round: rounds half towards +Inf, preserving -0.
func Round(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 {
		return x
	}
	if x < 0 && x >= -0.5 {
		return math.Copysign(0, -1)
	}
	return math.Floor(x + 0.5)
}

// Sign matches JavaScript Math.sign.
func Sign(x float64) float64 {
	if math.IsNaN(x) || x == 0 {
		return x
	}
	if x > 0 {
		return 1
	}
	return -1
}

// Clamp clamps x to [lo, hi].
func Clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}
