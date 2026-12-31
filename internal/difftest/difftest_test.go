// Package difftest compares this port with upstream Pele itself, on far more
// input than the golden files hold. It needs Node 22.15 or later and a
// checkout of upstream at pele.UpstreamVersion, and is skipped without one:
//
//	git clone --branch 1.13.0 --depth 1 https://github.com/obsidianmd/pele ../pele
//	PELE_UPSTREAM=../pele go test ./internal/difftest
//
// PELE_UPSTREAM is absolute or relative to the root of this repository.
// PELE_SEED picks other mutations and PELE_CASES sets how many there are.
package difftest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

type options struct {
	MaxWidth float64  `json:"maxWidth,omitempty"`
	FontSize float64  `json:"fontSize,omitempty"`
	Padding  *float64 `json:"padding,omitempty"`
	IDPrefix string   `json:"idPrefix,omitempty"`
}

type testCase struct {
	Source  string  `json:"source"`
	Options options `json:"options"`
	kind    string
}

type result struct {
	SVG           string
	Width, Height int
	Links         []pele.LinkInfo
	Error, Code   string
	Crash         bool
}

const root = "../.."

func TestUpstream(t *testing.T) {
	upstream := os.Getenv("PELE_UPSTREAM")
	if upstream == "" {
		t.Skip("PELE_UPSTREAM is not set")
	}
	if !filepath.IsAbs(upstream) {
		upstream = filepath.Join(root, upstream)
	}
	manifest, err := os.ReadFile(filepath.Join(upstream, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(manifest, &pkg); err != nil {
		t.Fatal(err)
	}
	if pkg.Version != pele.UpstreamVersion {
		t.Fatalf("the checkout is Pele %s, want %s", pkg.Version, pele.UpstreamVersion)
	}
	cases := collect(t, upstream, envInt("PELE_SEED", 1), envInt("PELE_CASES", 8000))

	var mu sync.Mutex
	var wg sync.WaitGroup
	failures, known, drawn := map[string]int{}, 0, 0
	shards := min(runtime.NumCPU(), 12)
	for shard := range shards {
		wg.Go(func() {
			var own []testCase
			for i := shard; i < len(cases); i += shards {
				own = append(own, cases[i])
			}
			want, err := reference(upstream, own)
			if err != nil {
				t.Error(err)
				return
			}
			for i, tc := range own {
				got := port(tc)
				mu.Lock()
				if want[i].Error == "" {
					drawn++
				}
				if diff := compare(got, want[i]); diff == "" {
				} else if want[i].Crash || engineSpecific(got, want[i]) {
					known++
				} else {
					kind := tc.kind + " " + string(pele.DetectType(tc.Source))
					if failures[kind]++; failures[kind] <= 3 {
						t.Errorf("%s, options %+v\n%s\nsource: %q", kind, tc.Options, diff, tc.Source)
					}
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	total := 0
	for _, n := range failures {
		total += n
	}
	t.Logf("%d cases, %d drawn by upstream: %d differ %v, %d more only by JavaScript engine", len(cases), drawn, total, failures, known)
}

// engineSpecific reports the differences that are left on purpose: text and
// leniency that belong to the JavaScript engine and vary between browsers.
func engineSpecific(got, want result) bool {
	const badJSON, badDate = "Invalid JSON: ", "Invalid date:"
	if strings.HasPrefix(got.Error, badJSON) && strings.HasPrefix(want.Error, badJSON) {
		// The wording is the engine's. The position has to agree.
		return got.Error[strings.LastIndexByte(got.Error, '('):] == want.Error[strings.LastIndexByte(want.Error, '('):]
	}
	// new Date() reads almost anything, by rules of its own.
	return strings.HasPrefix(got.Error, badDate)
}

func compare(got, want result) string {
	switch {
	case got.Error != want.Error:
		return fmt.Sprintf("got  error %q\nwant error %q", got.Error, want.Error)
	case got.Code != want.Code:
		return fmt.Sprintf("got code %q, want %q", got.Code, want.Code)
	case got.SVG != want.SVG:
		at := 0
		for at < len(got.SVG) && at < len(want.SVG) && got.SVG[at] == want.SVG[at] {
			at++
		}
		near := func(s string) string { return s[max(0, at-80):min(len(s), at+120)] }
		return fmt.Sprintf("SVG differs at byte %d\ngot  %q\nwant %q", at, near(got.SVG), near(want.SVG))
	case got.Width != want.Width || got.Height != want.Height || !slices.Equal(got.Links, want.Links):
		return fmt.Sprintf("got  %dx%d %v\nwant %dx%d %v", got.Width, got.Height, got.Links, want.Width, want.Height, want.Links)
	}
	return ""
}

func port(tc testCase) (r result) {
	defer func() {
		if p := recover(); p != nil {
			r = result{Error: fmt.Sprintf("panic: %v", p)}
		}
	}()
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	out, err := pele.Render(tc.Source, pele.Options{
		Now: &now, Location: time.UTC,
		MaxWidth: tc.Options.MaxWidth, FontSize: tc.Options.FontSize, Padding: tc.Options.Padding, IDPrefix: tc.Options.IDPrefix,
	})
	if err != nil {
		r.Error = err.Error()
		if pe, ok := err.(*pele.Error); ok {
			r.Code = string(pe.Code)
		}
		return r
	}
	return result{SVG: out.SVG, Width: out.Width, Height: out.Height, Links: out.Links}
}

func reference(upstream string, cases []testCase) ([]result, error) {
	var in, out, stderr bytes.Buffer
	enc := json.NewEncoder(&in)
	for _, tc := range cases {
		if err := enc.Encode(tc); err != nil {
			return nil, err
		}
	}
	cmd := exec.Command("node", "--no-warnings", "upstream.mjs", upstream)
	cmd.Env = append(os.Environ(), "TZ=UTC")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = &in, &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("node: %w\n%s", err, stderr.Bytes())
	}
	results := make([]result, len(cases))
	dec := json.NewDecoder(&out)
	for i := range results {
		if err := dec.Decode(&results[i]); err != nil {
			return nil, err
		}
	}
	return results, nil
}

// inserts are what mutations add: syntax, text of several widths, every kind
// of whitespace, and characters whose UTF-8 holds the byte of a no-break space.
var inserts = strings.Split(`"|'|;|:|::|-->|---|==>|%%|%%{init: {"theme":"dark"}}%%|%% note|&amp;|#35;|#quot;|<br/>|<b>|{|}|[|]|(|)|,|.|-0.5|1e3|0|1.2.3|1234567|0.0000001|99999|**b**|*i*|`+
	"`|$$x$$|\t|\n|\n\n|\r\n|\v|\f|\u0085|\u00a0|\u1680|\u2003|\u2028|\u202f|\u3000|\ufeff|é|à|Рр|中文標籤|全形：|😀|👩‍💻|ß|ı", "|")

func collect(t *testing.T, upstream string, seed, mutations int) []testCase {
	var golden []string
	files, err := filepath.Glob(filepath.Join(root, "testdata", "golden", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatal("no golden files", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var cases []struct{ Source string }
		if err := json.Unmarshal(raw, &cases); err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			golden = append(golden, c.Source)
		}
	}

	var out []testCase
	seen := map[string]bool{}
	add := func(source, kind string, o options) {
		key := fmt.Sprint(source, "\x00", o.MaxWidth, o.FontSize)
		if !seen[key] && len(source) < 20000 && utf8.ValidString(source) && pele.DetectType(source) != "" {
			seen[key] = true
			out = append(out, testCase{source, o, kind})
		}
	}
	padding := 20.0
	for _, s := range golden {
		add(s, "narrow", options{MaxWidth: 320})
		add(s, "options", options{MaxWidth: 700, FontSize: 13, Padding: &padding, IDPrefix: "x"})
	}
	for _, s := range specs(t, filepath.Join(upstream, "tests")) {
		add(s, "spec", options{})
	}
	rnd := rand.New(rand.NewSource(int64(seed)))
	for i := range mutations {
		s := golden[i%len(golden)]
		for range 1 + rnd.Intn(3) {
			s = mutate(rnd, s)
		}
		add(s, "mutation", options{})
	}
	return out
}

func mutate(rnd *rand.Rand, s string) string {
	at := rnd.Intn(len(s) + 1)
	for at > 0 && at < len(s) && !utf8.RuneStart(s[at]) {
		at--
	}
	lines := strings.Split(s, "\n")
	from, to := rnd.Intn(len(lines)), rnd.Intn(len(lines))
	switch rnd.Intn(5) {
	case 0, 1:
		return s[:at] + inserts[rnd.Intn(len(inserts))] + s[at:]
	case 2:
		end := min(len(s), at+1+rnd.Intn(6))
		for end < len(s) && !utf8.RuneStart(s[end]) {
			end++
		}
		return s[:at] + s[end:]
	case 3:
		return strings.Join(slices.Delete(lines, from, from+1), "\n")
	}
	return strings.Join(slices.Insert(lines, to, lines[from]), "\n")
}

var (
	reLiteral = regexp.MustCompile("(?s)`(?:[^`\\\\]|\\\\.)*`|'(?:[^'\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\n]|\\\\.)*\"")
	reEscape  = regexp.MustCompile(`(?s)\\(?:u([0-9a-fA-F]{4})|(.))`)
)

// specs returns the string literals of upstream's own tests. Those that are
// not diagrams are sorted out later.
func specs(t *testing.T, dir string) []string {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".js") {
			return err
		}
		raw, err := os.ReadFile(path)
		for _, lit := range reLiteral.FindAllString(string(raw), -1) {
			if strings.Contains(lit, "${") {
				continue
			}
			out = append(out, reEscape.ReplaceAllStringFunc(lit[1:len(lit)-1], func(esc string) string {
				m := reEscape.FindStringSubmatch(esc)
				if m[1] != "" {
					r, _ := strconv.ParseUint(m[1], 16, 32)
					return string(rune(r))
				}
				if i := strings.Index("ntrvf", m[2]); i >= 0 {
					return "\n\t\r\v\f"[i : i+1]
				}
				return m[2]
			}))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func envInt(name string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return fallback
}
