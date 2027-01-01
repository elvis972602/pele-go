package scene_test

import (
	"testing"

	"github.com/elvis972602/pele-go/scene"
)

// FuzzBuildFromSVG checks that markup from custom diagram types and resolvers does
// not make the decoder or hit testing panic.
func FuzzBuildFromSVG(f *testing.F) {
	for _, src := range []string{
		`<svg width="90" height="20" style="--pele-series-1:red;font:16px Arial"><text x="5" y="9">a<tspan dy="1em">b</tspan></text></svg>`,
		`<svg><g class="pele-node" data-id="A" transform="translate(5,5) rotate(45 1 2)"><rect x="1" y="2" width="30" height="40" rx="4"/></g></svg>`,
		`<svg><g class="pele-edge" data-id="e"><path d="M0 0L10 10H5V5Q1 2 3 4T5 6C1 2 3 4 5 6S1 2 3 4A5 5 0 0 1 20 20Z"/></g></svg>`,
		`<svg><defs><clipPath id="c"><circle cx="5" cy="5" r="5"/></clipPath></defs><a href="#"><polygon points="0,0 9,0 9,9" clip-path="url(#c)"/></a></svg>`,
		`<svg><foreignObject width="9" height="9"><p>x</p></foreignObject><svg data-icon="x"><path d="m1 1"/></svg></svg>`,
	} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		sc, err := scene.BuildFromSVG(src, scene.Meta{})
		if err != nil {
			return
		}
		sc.HitTest(5, 5)
		sc.HitAll(10, 10)
	})
}
