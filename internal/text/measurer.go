package text

import (
	"strconv"
	"sync"
	"unicode/utf16"

	"github.com/elvis972602/pele-go/core"
)

// Style bitflags matching upstream src/text/measurer.ts Style enum.
const (
	StyleBold      = core.StyleBold
	StyleItalic    = core.StyleItalic
	StyleMono      = core.StyleMono
	StyleSub       = core.StyleSub
	StyleSup       = core.StyleSup
	StyleUnderline = core.StyleUnderline
)

const smallerDivisor = 1.2

// Exact Arial advance tables packed in base-36 from upstream src/text/metrics.ts.
const (
	metricsRegularPacked = "7q7q9vfgfgopij5b9999atg87q997q7qfgfgfgfgfgfgfgfgfgfg7q7qg8g8g8fgs7ijijk2k2ijgzlmk27qdwijfgn5k2lmijlmk2ijgzk2ijq8ijijgz7q7q7qd1fg99fgfgdwfgfg7qfgfg6666dw66n5fgfgfgfg99dw7qfgdwk2dwdwdw9a789ag8"
	metricsBoldPacked    = "7q99d6fgfgopk26m9999atg87q997q7qfgfgfgfgfgfgfgfgfgfg9999g8g8g8gzr3k2k2k2k2ijgzlmk27qfgk2gzn5k2lmijlmk2ijgzk2ijq8ijijgz997q99g8fg99fggzfggzfg99gzgz7q7qfg7qopgzgzgzgzatfg99gzfglmfgfgdwat7satg8"
)

func unpackMetrics(packed string) [95]uint16 {
	var out [95]uint16
	for i := 0; i < 95; i++ {
		v, _ := strconv.ParseUint(packed[i*2:i*2+2], 36, 16)
		out[i] = uint16(v)
	}
	return out
}

var (
	regularTable = sync.OnceValue(func() [95]uint16 { return unpackMetrics(metricsRegularPacked) })
	boldTable    = sync.OnceValue(func() [95]uint16 { return unpackMetrics(metricsBoldPacked) })
)

func isWideCodeUnit(c uint16) bool {
	return (c >= 0x1100 && c <= 0x115f) ||
		(c >= 0x2e80 && c <= 0xa4cf) ||
		(c >= 0xac00 && c <= 0xd7a3) ||
		(c >= 0xf900 && c <= 0xfaff) ||
		(c >= 0xfe30 && c <= 0xfe4f) ||
		(c >= 0xff00 && c <= 0xff60) ||
		(c >= 0xffe0 && c <= 0xffe6) ||
		(c >= 0xd800 && c <= 0xdbff)
}

func isZeroWidthCodeUnit(c uint16) bool {
	return c == 0xad ||
		(c >= 0x300 && c <= 0x36f) ||
		(c >= 0x200b && c <= 0x200f) ||
		(c >= 0xdc00 && c <= 0xdfff) ||
		(c >= 0xfe00 && c <= 0xfe0f) ||
		c == 0xfeff
}

type metricsMeasurerImpl struct{}

// MetricsMeasurer estimates widths from upstream Pele's exact Arial advance table.
var MetricsMeasurer core.TextMeasurer = metricsMeasurerImpl{}

func (metricsMeasurerImpl) Width(s string, size float64, style int) float64 {
	mono := (style & StyleMono) != 0
	eff := size
	if (style & (StyleSub | StyleSup)) != 0 {
		eff = size / smallerDivisor
	}
	var table [95]uint16
	if (style & StyleBold) != 0 {
		table = boldTable()
	} else {
		table = regularTable()
	}
	units := 0
	for _, r := range s {
		if r < 127 {
			if r < 32 {
				continue
			}
			if mono {
				units += 600
			} else {
				units += int(table[r-32])
			}
			continue
		}
		if r >= 0x10000 {
			// Surrogate pair in JS UTF-16: high surrogate is wide (0xd800-0xdbff), low is zero-width.
			r1, r2 := utf16.EncodeRune(r)
			for _, cu := range [2]uint16{uint16(r1), uint16(r2)} {
				if isZeroWidthCodeUnit(cu) {
					continue
				}
				if isWideCodeUnit(cu) {
					if mono {
						units += 1200
					} else {
						units += 1000
					}
				} else if mono {
					units += 600
				} else {
					units += 580
				}
			}
			continue
		}
		cu := uint16(r)
		if isZeroWidthCodeUnit(cu) {
			continue
		}
		if isWideCodeUnit(cu) {
			if mono {
				units += 1200
			} else {
				units += 1000
			}
		} else if mono {
			units += 600
		} else {
			units += 580
		}
	}
	return float64(float64(units)*eff) / 1000
}

// DefaultMeasurer returns the metrics measurer (matching Node.js upstream Pele).
func DefaultMeasurer() core.TextMeasurer {
	return MetricsMeasurer
}
