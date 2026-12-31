// Package quality measures overlaps and crossings in flowcharts, for tests.
package quality

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/internal/scenelink"
	"github.com/elvis972602/pele-go/scene"
)

var flattenPath = scenelink.FlattenPath.(func([]scene.PathCmd, scene.Affine) []float64)

// Metrics counts pairs of potentially conflicting objects. Bounds
// are axis aligned and exclude clusters. Counts are screening signals, not
// a determination that any particular layout needs to change.
type Metrics struct {
	Nodes, Labels, Edges                                          int
	NodeOverlaps, LabelNodeOverlaps, LabelOverlaps, CrossingPairs int
}

// Flowchart measures a finished flowchart in world coordinates.
// It compares pairs, so call it in tests or offline, not on every paint.
// Paths use the hit tester's curve approximation. Endpoint contacts,
// arrowheads, and shared collinear segments do not count as crossings.
func Flowchart(sc *scene.Scene) Metrics {
	var m Metrics
	var nodes, labels []scene.Rect
	var edges [][]float64
	for _, item := range sc.HitItems {
		switch item.Kind {
		case scene.HitNode:
			if hasClass(item.Class, "pele-node") {
				nodes = append(nodes, item.Bounds)
			}
		case scene.HitEdgeLabel:
			labels = append(labels, item.Bounds)
		}
	}
	// A straight, unmarked line can have zero-area bounds, so traverse
	// the actual edge groups rather than relying on the hit index for paths.
	var walk func([]*scene.Node, scene.Affine)
	walk = func(list []*scene.Node, world scene.Affine) {
		for _, n := range list {
			tr := world.Mul(n.Transform)
			if hasClass(n.Class, "pele-edge") {
				for _, ch := range n.Children {
					if ch.Kind == scene.KindPath && !hasClass(ch.Class, "pele-marker") {
						edges = append(edges, flattenPath(ch.PathCmds, tr.Mul(ch.Transform)))
						break
					}
				}
			} else if len(n.Children) > 0 {
				walk(n.Children, tr)
			}
		}
	}
	walk(sc.Root, scene.Identity())
	m.Nodes, m.Labels, m.Edges = len(nodes), len(labels), len(edges)
	for i, r := range nodes {
		m.NodeOverlaps += overlapCount(r, nodes[:i])
	}
	for i, r := range labels {
		m.LabelOverlaps += overlapCount(r, labels[:i])
		m.LabelNodeOverlaps += overlapCount(r, nodes)
	}
	for i, path := range edges {
		for _, other := range edges[:i] {
			if crossPaths(path, other) {
				m.CrossingPairs++
			}
		}
	}
	return m
}

func hasClass(classes, name string) bool {
	for _, v := range strings.Fields(classes) {
		if v == name {
			return true
		}
	}
	return false
}

func overlapCount(r scene.Rect, others []scene.Rect) int {
	count := 0
	for _, s := range others {
		w := min(r.X+r.W, s.X+s.W) - max(r.X, s.X)
		h := min(r.Y+r.H, s.Y+s.H) - max(r.Y, s.Y)
		if w > 0.01 && h > 0.01 {
			count++
		}
	}
	return count
}

func crossPaths(a, b []float64) bool {
	for i := 2; i < len(a); i += 2 {
		ax, ay := a[i-2], a[i-1]
		dx, dy := a[i]-ax, a[i+1]-ay
		for j := 2; j < len(b); j += 2 {
			bx, by := b[j-2], b[j-1]
			ex, ey := b[j]-bx, b[j+1]-by
			det := dx*ey - dy*ex
			if math.IsNaN(det) || math.Abs(det) < 1e-9 {
				continue
			}
			u := ((bx-ax)*ey - (by-ay)*ex) / det
			v := ((bx-ax)*dy - (by-ay)*dx) / det
			if u <= 0 || u > 1 || v <= 0 || v > 1 {
				continue
			}
			// At an interior vertex the outgoing segment must continue to
			// the opposite side. Reject a tangency and a shared endpoint.
			if u == 1 && !continuesAcross(a, i, ex, ey, det) {
				continue
			}
			if v == 1 && !continuesAcross(b, j, dx, dy, -det) {
				continue
			}
			return true
		}
	}
	return false
}

func continuesAcross(p []float64, i int, dx, dy, det float64) bool {
	return i+3 < len(p) && ((p[i+2]-p[i])*dy-(p[i+3]-p[i+1])*dx)*det > 0
}
