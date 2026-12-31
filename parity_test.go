package pele_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
	"github.com/elvis972602/pele-go/internal/engine"
)

type goldenCase struct {
	Index       int             `json:"index"`
	Source      string          `json:"source"`
	Type        string          `json:"type"`
	MermaidType string          `json:"mermaidType"`
	Width       int             `json:"width"`
	Height      int             `json:"height"`
	Links       []pele.LinkInfo `json:"links"`
	SVG         string          `json:"svg"`
}

// The golden files were generated at this time and in this time zone.
var (
	goldenNow  = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	goldenZone = time.FixedZone("UTC+8", 8*60*60)
)

// goldenCases returns the cases in testdata/golden by file name without extension.
func goldenCases(tb testing.TB) map[string][]goldenCase {
	tb.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "golden", "*.json"))
	if err != nil {
		tb.Fatal(err)
	}
	if len(files) == 0 {
		tb.Fatal("no golden files")
	}
	out := make(map[string][]goldenCase, len(files))
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			tb.Fatal(err)
		}
		var cases []goldenCase
		if err := json.Unmarshal(raw, &cases); err != nil {
			tb.Fatalf("%s: %v", file, err)
		}
		if len(cases) == 0 {
			tb.Fatalf("%s is empty", file)
		}
		out[strings.TrimSuffix(filepath.Base(file), ".json")] = cases
	}
	return out
}

func eachGolden(t *testing.T, test func(t *testing.T, tc goldenCase)) {
	for name, cases := range goldenCases(t) {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%d", name, tc.Index), func(t *testing.T) { test(t, tc) })
		}
	}
}

// TestGoldenSVG compares the output with that of upstream Pele.
func TestGoldenSVG(t *testing.T) {
	eachGolden(t, func(t *testing.T, tc goldenCase) {
		res, err := pele.Render(tc.Source, pele.Options{Now: &goldenNow, Location: goldenZone})
		if err != nil {
			t.Fatalf("%v\nsource:\n%s", err, tc.Source)
		}
		if string(res.Type) != tc.Type || string(res.MermaidType) != tc.MermaidType {
			t.Errorf("type = %q, %q, want %q, %q", res.Type, res.MermaidType, tc.Type, tc.MermaidType)
		}
		if res.Width != tc.Width || res.Height != tc.Height {
			t.Errorf("size = %dx%d, want %dx%d", res.Width, res.Height, tc.Width, tc.Height)
		}
		if !slices.Equal(res.Links, tc.Links) {
			t.Errorf("links = %+v, want %+v", res.Links, tc.Links)
		}
		if res.SVG != tc.SVG {
			at := firstDiff(res.SVG, tc.SVG)
			t.Errorf("SVG differs at byte %d\ngot  %q\nwant %q", at,
				res.SVG[max(0, at-60):min(len(res.SVG), at+120)], tc.SVG[max(0, at-60):min(len(tc.SVG), at+120)])
		}
	})
}

// TestGoldenScene checks that built-in renderers create the scene directly, and
// that it is equal to the scene decoded from the SVG.
func TestGoldenScene(t *testing.T) {
	eachGolden(t, func(t *testing.T, tc goldenCase) {
		opts := pele.Options{Now: &goldenNow, Location: goldenZone}
		parsed, err := pele.Parse(tc.Source)
		if err != nil {
			t.Fatal(err)
		}
		got, err := engine.RenderDrawing(parsed, opts)
		if err != nil {
			t.Fatal(err)
		}
		if got.Scene == nil {
			t.Fatal("the renderer did not create a scene")
		}
		res, err := pele.RenderParsed(parsed, opts)
		if err != nil {
			t.Fatal(err)
		}
		want, err := res.Scene()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Scene, want) {
			t.Error("the scene differs from the decoded SVG")
		}
	})
}

// TestGoldenParseTolerant checks that valid diagrams have no diagnostics.
func TestGoldenParseTolerant(t *testing.T) {
	eachGolden(t, func(t *testing.T, tc goldenCase) {
		if parsed, ds := pele.ParseTolerant(tc.Source); parsed == nil || len(ds) != 0 {
			t.Errorf("diagnostics: %+v", ds)
		}
	})
}

func firstDiff(a, b string) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}
