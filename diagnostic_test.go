package pele_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	pele "github.com/elvis972602/pele-go"
)

func TestTolerantPreview(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		count     int
		keep      []string
	}{
		{"unfinished target", "flowchart TD\n  A --> B\n  B -->", 1, []string{"A", "B"}},
		{"two errors", "flowchart TD\n A --> B\n X ] Y\n C --> D\n D -->", 2, []string{"A", "B", "C", "D"}},
		{"semicolon", "flowchart TD; A-->B; B-->; C-->D", 1, []string{"A", "B", "C", "D"}},
		{"multiline label", "flowchart TD\n A[中文\n C --> D", 1, []string{"A", "C", "D"}},
		{"second label", "flowchart TD\n A[ok] --> B[待補", 1, []string{"A", "B"}},
		{"quote", "flowchart TD\n A --> B[\"未完成", 1, []string{"A", "B"}},
		{"subgraph", "flowchart TD\n subgraph grp\n A --> B", 1, []string{"A", "B"}},
		{"class", "classDiagram\n class A {\n +go()", 1, nil},
		{"sequence", "sequenceDiagram\nA->>B: Hi\nB->>\nC->>D: ok", 1, nil},
		{"pie", "pie\n \"hello\": 2\n \"x\":", 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := pele.Parse(tc.src); err == nil {
				t.Fatal("strict parser should reject incomplete source")
			}
			sc, ds := pele.RenderPreview(tc.src)
			if sc == nil || len(ds) != tc.count {
				t.Fatalf("preview=%v diagnostics=%+v", sc != nil, ds)
			}
			for _, d := range ds {
				if d.Range == nil || d.Code != pele.ErrSyntax || d.Snippet == "" || d.Suggestion == "" {
					t.Errorf("incomplete diagnostic %+v", d)
				}
			}
			for _, id := range tc.keep {
				if sc.Lookup(id) == nil {
					t.Errorf("missing node %s", id)
				}
			}
			if tc.name == "sequence" && !strings.Contains(sc.SVG(), "ok") {
				t.Fatal("lost following statement")
			}
			if tc.count == 1 && ds[0].Fix != nil {
				edit := ds[0].Fix
				fixed := tc.src[:edit.Range.Start.Offset] + edit.NewText + tc.src[edit.Range.End.Offset:]
				if _, err := pele.Parse(fixed); err != nil {
					t.Fatalf("fix failed: %v", err)
				}
			}
		})
	}
}

func TestOriginalDiagnosticOffsets(t *testing.T) {
	src := "---\r\ntitle: Test\r\n---\r\n%% comment\r\nflowchart TD\r\n X ] Y\r\n A[中文👋] -->"
	_, ds := pele.ParseTolerant(src)
	if len(ds) != 2 || ds[0].Range == nil || ds[1].Range == nil {
		t.Fatalf("diagnostics %+v", ds)
	}
	a, b := ds[0], ds[1]
	if a.Range.Start.Line != 6 || a.Range.Start.Column != 4 || src[a.Range.Start.Offset:a.Range.End.Offset] != "]" {
		t.Fatalf("unexpected range %+v", a.Range)
	}
	if b.Range.Start.Line != 7 || b.Range.Start.Column != 10 || b.Range.End.Offset != len(src) || b.Snippet != " A[中文👋] -->" || b.Fix == nil || src[b.Fix.Range.Start.Offset:] != "-->" {
		t.Fatalf("unexpected range %+v, %+v", b.Range, b)
	}
}

func TestPreviewLimitsAndUnsupported(t *testing.T) {
	for _, tc := range []struct {
		src  string
		opts pele.Options
		code pele.ErrorCode
	}{
		{"flowchart TD\nA-->B-->", pele.Options{Limit: 5}, pele.ErrLimit},
		{"flowchart TD\nA-->B-->C", pele.Options{MaxEdges: 1}, pele.ErrLimit},
		{"flowchart TD\nA-->B", pele.Options{OutputLimit: 50}, pele.ErrLimit},
		{"unknown", pele.Options{}, pele.ErrUnsupportedDiagram},
		{"pie\n \"bad\": -2", pele.Options{}, pele.ErrSemantic},
	} {
		sc, ds := pele.RenderPreview(tc.src, tc.opts)
		if sc != nil || len(ds) != 1 || ds[0].Code != tc.code || ds[0].Fix != nil {
			t.Fatalf("unexpected preview for %q: %+v", tc.src, ds)
		}
	}
	if pm, ds := pele.ParseTolerant("flowchart TD\n" + strings.Repeat("x ] y\n", 100)); pm != nil || len(ds) > 9 {
		t.Fatal("retry budget")
	}
}

// TestTruncatedPreviews previews prefixes of the golden diagrams, as they occur
// while a diagram is typed.
func TestTruncatedPreviews(t *testing.T) {
	partial := false
	for name, cases := range goldenCases(t) {
		for _, tc := range cases {
			src := []rune(strings.TrimSpace(tc.Source))
			for _, n := range []int{len(src) / 2, len(src) * 3 / 4, len(src) - 1} {
				input := string(src[:n])
				sc, ds := pele.RenderPreview(input)
				if sc == nil && len(ds) == 0 {
					t.Errorf("%s/%d: no scene and no diagnostics for %q", name, tc.Index, input)
				}
				partial = partial || sc != nil && len(ds) > 0
				for _, d := range ds {
					if r := d.Range; r != nil && (r.Start.Offset < 0 || r.Start.Offset > r.End.Offset || r.End.Offset > len(input)) {
						t.Errorf("%s/%d: invalid range %+v for %q", name, tc.Index, r, input)
					}
				}
			}
		}
	}
	if !partial {
		t.Error("no input has a partial preview")
	}
}

func TestErrorPosition(t *testing.T) {
	for _, tc := range []struct {
		name, src    string
		line, column int
	}{
		{"agentflow metadata", "---\ntitle: a\n---\nagentflow-beta\n a[\"中文%%{init: {}}%%\"]@{ shape: none }", 5, 23},
		{"usecase JSON", "usecase-beta\njson P@{\n \"中😀\": x\n}", 3, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pele.Parse(tc.src)
			var pe *pele.Error
			if !errors.As(err, &pe) || pe.Line != tc.line || pe.Column != tc.column {
				t.Errorf("the error is %+v", pe)
			}
		})
	}
}

// FuzzParseTolerant checks that recovery ends, and that the diagnostics agree with
// the strict parser and refer to valid positions in the source.
func FuzzParseTolerant(f *testing.F) {
	for _, cases := range goldenCases(f) {
		for _, tc := range cases[:min(3, len(cases))] {
			src := strings.TrimSpace(tc.Source)
			f.Add(src)
			f.Add(src[:len(src)/2])
			f.Add(src[:len(src)*3/4])
		}
	}
	for _, src := range []string{
		"flowchart TD\n A --> B\n X ] Y\n C --> D\n D -->",
		"flowchart TD; A-->B; B-->; C-->D",
		"flowchart TD\n A[中文\n C --> D",
		"flowchart TD\n A --> B[\"未完成",
		"flowchart TD\r\n subgraph grp\r\n A --> B",
		"---\ntitle: Test\n---\n%% comment\nflowchart TD\n A[#quot;👋] -->",
		"classDiagram\n class A {\n +go()",
		"sequenceDiagram\nA->>B: Hi\nB->>\nC->>D: ok",
	} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		parsed, ds := pele.ParseTolerant(src)
		_, err := pele.Parse(src)
		if (err == nil) != (parsed != nil && len(ds) == 0) {
			t.Fatalf("Parse returns %v, ParseTolerant returns a diagram: %v, diagnostics: %+v", err, parsed != nil, ds)
		}
		for _, d := range ds {
			if d.Code == "" || d.Message == "" {
				t.Errorf("incomplete diagnostic %+v", d)
			}
			if d.Range != nil {
				checkRange(t, src, *d.Range)
			}
			if d.Fix != nil {
				checkRange(t, src, d.Fix.Range)
			}
		}
		if parsed == nil {
			return
		}
		if _, err := pele.RenderParsedScene(parsed); err != nil {
			pele.DiagnoseRender(src, err)
		}
	})
}

func checkRange(t *testing.T, src string, r pele.SourceRange) {
	t.Helper()
	if r.Start.Offset < 0 || r.Start.Offset > r.End.Offset || r.End.Offset > len(src) {
		t.Fatalf("invalid range %+v", r)
	}
	for _, p := range []pele.Position{r.Start, r.End} {
		if p.Line < 1 || p.Column < 1 {
			t.Errorf("invalid position %+v", p)
		}
		if utf8.ValidString(src) && p.Offset < len(src) && !utf8.RuneStart(src[p.Offset]) {
			t.Errorf("the offset %d is inside a character", p.Offset)
		}
	}
}
