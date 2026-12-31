package class

import "github.com/elvis972602/pele-go/internal/svg"

const (
	markerTriangle = 12.0
	markerDiamond  = 16.0
	markerHalf     = 6.0
	markerRing     = 5.0
)

func classMarkerTrim(typ string) float64 {
	switch typ {
	case "extension":
		return markerTriangle
	case "composition", "aggregation":
		return markerDiamond
	case "lollipop":
		return 2 * markerRing
	case "dependency":
		return svg.MarkerTrim("arrow_point")
	}
	return 0
}

func classMarker(typ string, x, y, dx, dy float64, color string) string {
	nx, ny := -dy, dx
	switch typ {
	case "extension":
		bx := x - dx*markerTriangle
		by := y - dy*markerTriangle
		return `<path class="pele-marker" d="M` + svg.Num(x) + `,` + svg.Num(y) +
			`L` + svg.Num(bx+nx*markerHalf) + `,` + svg.Num(by+ny*markerHalf) +
			`L` + svg.Num(bx-nx*markerHalf) + `,` + svg.Num(by-ny*markerHalf) +
			`Z" stroke-linejoin="round"/>`
	case "composition", "aggregation":
		mx := x - (dx*markerDiamond)/2
		my := y - (dy*markerDiamond)/2
		half := markerHalf - 1
		fill := ""
		if typ == "composition" {
			fill = ` fill="` + color + `"`
		}
		return `<path class="pele-marker" d="M` + svg.Num(x) + `,` + svg.Num(y) +
			`L` + svg.Num(mx+nx*half) + `,` + svg.Num(my+ny*half) +
			`L` + svg.Num(x-dx*markerDiamond) + `,` + svg.Num(y-dy*markerDiamond) +
			`L` + svg.Num(mx-nx*half) + `,` + svg.Num(my-ny*half) +
			`Z" stroke-linejoin="round"` + fill + `/>`
	case "lollipop":
		return `<circle class="pele-marker" cx="` + svg.Num(x-dx*markerRing) + `" cy="` + svg.Num(y-dy*markerRing) + `" r="` + svg.Num(markerRing) + `"/>`
	case "dependency":
		return svg.Marker("arrow_point", x, y, dx, dy, color, "")
	}
	return ""
}
