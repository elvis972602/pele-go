package er

import "github.com/elvis972602/pele-go/internal/svg"

const (
	markerLength = 18.0
	markerBar    = 5.0
	markerFoot   = 6.0
	markerFootL  = 10.0
	markerRing   = 3.5
)

// erMarker draws a crow's foot cardinality marker over the end of a line meeting a box at (x, y)
// while travelling along unit vector (dx, dy).
func erMarker(typ string, x, y, dx, dy float64) string {
	at := func(back, side float64) string {
		return svg.Num(x-dx*back-dy*side) + "," + svg.Num(y-dy*back+dx*side)
	}
	bar := func(back float64) string {
		return "M" + at(back, -markerBar) + "L" + at(back, markerBar)
	}
	foot := "M" + at(0, -markerFoot) + "L" + at(markerFootL, 0) + "L" + at(0, markerFoot)
	ring := func(back float64) string {
		return `<circle class="pele-marker" cx="` + svg.Num(x-dx*back) + `" cy="` + svg.Num(y-dy*back) + `" r="3.5" fill="var(--_bg)"/>`
	}
	path := func(d string) string {
		return `<path class="pele-marker" d="` + d + `"/>`
	}

	switch typ {
	case "only_one":
		return path(bar(6) + bar(10))
	case "zero_or_one":
		return path(bar(6)) + ring(13.5)
	case "one_or_more":
		return path(foot + bar(markerFootL+3.5))
	case "zero_or_more":
		return path(foot) + ring(markerFootL+markerRing+0.5)
	case "md_parent":
		return `<path class="pele-marker" d="M` + at(0, 0) + `L` + at(6, 4) + `L` + at(12, 0) + `L` + at(6, -4) + `Z" fill="var(--_bg)"/>`
	}
	return ""
}
