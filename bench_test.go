package pele_test

import (
	"fmt"
	"strings"
	"testing"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

func benchChain(n, fan int) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for i := 1; i < n; i++ {
		p := (i - 1) / fan
		fmt.Fprintf(&b, "  n%d[Node %d] --> n%d[Node %d]\n", p, p, i, i)
	}
	return b.String()
}

func benchMesh(n, extra int) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	seed := uint32(7)
	rnd := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(seed) / 4294967296.0
	}
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, "  n%d --> n%d\n", int(rnd()*float64(i)), i)
	}
	for i := 0; i < extra; i++ {
		fmt.Fprintf(&b, "  n%d -->|label %d| n%d\n", int(rnd()*float64(n)), i, int(rnd()*float64(n)))
	}
	return b.String()
}

func BenchmarkRender(b *testing.B) {
	var docs []string
	for _, tc := range goldenCases(b)["flowchart"] {
		docs = append(docs, tc.Source)
	}
	for _, w := range []struct {
		name    string
		sources []string
	}{
		{"docs", docs},
		{"tree50", []string{benchChain(50, 3)}},
		{"mesh50", []string{benchMesh(50, 20)}},
		{"tree500", []string{benchChain(500, 3)}},
		{"mesh500", []string{benchMesh(500, 200)}},
	} {
		b.Run(w.name, func(b *testing.B) {
			for b.Loop() {
				for _, src := range w.sources {
					if _, err := pele.Render(src); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// BenchmarkScenePipeline measures parsing, rendering to SVG, rendering to a
// scene, and rendering to SVG followed by decoding it into a scene.
func BenchmarkScenePipeline(b *testing.B) {
	for _, w := range []struct{ name, src string }{
		{"tree15", benchChain(15, 3)},
		{"tree50", benchChain(50, 3)},
		{"mesh500", benchMesh(500, 200)},
	} {
		b.Run(w.name, func(b *testing.B) {
			pm, err := pele.Parse(w.src)
			if err != nil {
				b.Fatal(err)
			}
			b.Run("parse", func(b *testing.B) {
				for b.Loop() {
					if _, err := pele.Parse(w.src); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("svg", func(b *testing.B) {
				for b.Loop() {
					if _, err := pele.RenderParsed(pm); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("decode", func(b *testing.B) {
				for b.Loop() {
					r, err := pele.RenderParsed(pm)
					if err != nil {
						b.Fatal(err)
					}
					if _, err := r.Scene(); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("scene", func(b *testing.B) {
				for b.Loop() {
					if _, err := pele.RenderParsedScene(pm); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
