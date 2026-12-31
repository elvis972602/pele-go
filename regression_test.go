package pele_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf8"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

// TestRegressions tests inputs for which the output once differed from upstream
// Pele. See testdata/README.md.
func TestRegressions(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "regressions.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Source, SVG, Error, Code string
		Options                        struct{ FontSize float64 }
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := pele.Render(tc.Source, pele.Options{Now: &now, Location: time.UTC, FontSize: tc.Options.FontSize})
			if tc.Error != "" {
				pe, ok := err.(*pele.Error)
				if !ok || pe.Message != tc.Error || string(pe.Code) != tc.Code {
					t.Fatalf("got  %v\nwant %s", err, tc.Error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.SVG != tc.SVG {
				at := firstDiff(got.SVG, tc.SVG)
				t.Fatalf("SVG differs at byte %d\ngot  %q\nwant %q", at, got.SVG[max(0, at-60):min(len(got.SVG), at+100)], tc.SVG[max(0, at-60):min(len(tc.SVG), at+100)])
			}
		})
	}
}

// FuzzRender checks that no input makes a renderer panic or write broken text,
// and that both outputs agree on what can be drawn.
func FuzzRender(f *testing.F) {
	for _, cases := range goldenCases(f) {
		for _, tc := range cases[:min(3, len(cases))] {
			f.Add(tc.Source)
		}
	}
	f.Add("flowchart\u3000TD\n à --> Р")
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, src string) {
		opts := pele.Options{Now: &now, Location: time.UTC}
		r, err := pele.Render(src, opts)
		sc, sceneErr := pele.RenderScene(src, opts)
		if (err == nil) != (sceneErr == nil) {
			t.Fatalf("SVG: %v, scene: %v", err, sceneErr)
		}
		if err == nil && (sc == nil || utf8.ValidString(src) && !utf8.ValidString(r.SVG)) {
			t.Fatal("the drawing is not valid text")
		}
		pele.RenderPreview(src, opts)
	})
}
