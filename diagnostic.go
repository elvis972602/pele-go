package pele

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/scene"
)

// Position is a position in the original source, including front matter. Offset
// is a 0-based byte offset. Line and Column are 1-based, and Column is in UTF-16
// code units.
type Position struct {
	Offset int
	Line   int
	Column int
}

// SourceRange is a half-open range. If Start and End are equal, it is an
// insertion point.
type SourceRange struct{ Start, End Position }

// TextEdit replaces Range in the original source with NewText. Apply several
// edits from the end of the source to the beginning.
type TextEdit struct {
	Range   SourceRange
	NewText string
}

// Diagnostic describes a parse or render error. Range is nil if the position is
// unknown. Expected, Found, Suggestion and Fix are optional.
type Diagnostic struct {
	Code        ErrorCode
	Type        DiagramType
	MermaidType MermaidType
	Message     string
	Range       *SourceRange
	Snippet     string
	Expected    []string
	Found       string
	Suggestion  string
	Fix         *TextEdit
}

const maxRepairs = 8

// ParseTolerant parses a diagram and tries to recover from syntax errors. If it
// returns both a diagram and diagnostics, the diagram is a partial preview. It
// returns nil and the diagnostics if recovery fails.
func ParseTolerant(src string, opts ...Options) (*Parsed, []Diagnostic) {
	work := src
	var diagnostics []Diagnostic
	var changes [][]srcpos.Edit
	for {
		parsed, err := Parse(work, opts...)
		if err == nil {
			return parsed, diagnostics
		}
		d, fix := diagnose(work, err, opts)
		if d.Range != nil {
			original := func(r SourceRange) SourceRange {
				return sourceRange(src, srcpos.InputOffset(changes, r.Start.Offset), srcpos.InputOffset(changes, r.End.Offset))
			}
			r := original(*d.Range)
			d.Range = &r
			d.Snippet = lineText(src, r.Start.Offset)
			if d.Fix != nil {
				d.Fix = &TextEdit{Range: original(d.Fix.Range), NewText: d.Fix.NewText}
			}
		}
		diagnostics = append(diagnostics, d)
		if fix == nil || len(changes) >= maxRepairs {
			return nil, diagnostics
		}
		a, b := fix.Range.Start.Offset, fix.Range.End.Offset
		changes = append(changes, []srcpos.Edit{{From: a, To: b, Length: len(fix.NewText)}})
		work = work[:a] + fix.NewText + work[b:]
	}
}

// RenderPreview is like RenderScene, but parses with ParseTolerant and returns
// all errors as diagnostics.
func RenderPreview(src string, opts ...Options) (*scene.Scene, []Diagnostic) {
	pm, ds := ParseTolerant(src, opts...)
	if pm == nil {
		return nil, ds
	}
	sc, err := RenderParsedScene(pm, opts...)
	if err != nil {
		return nil, append(ds, DiagnoseRender(src, err, opts...))
	}
	return sc, ds
}

// DiagnoseRender converts an error returned by RenderParsed or
// RenderParsedScene to a Diagnostic. src is the source of the parsed diagram, and
// opts are the options that it was parsed with.
func DiagnoseRender(src string, err error, opts ...Options) Diagnostic {
	d, _ := diagnose(src, err, opts)
	return d
}

func lineText(s string, at int) string {
	start := strings.LastIndexAny(s[:at], "\r\n") + 1
	if n := strings.IndexAny(s[at:], "\r\n"); n >= 0 {
		return s[start : at+n]
	}
	return s[start:]
}

func sourceRange(s string, a, b int) SourceRange {
	pos := func(at int) Position {
		line, start := 1, 0
		for i := 0; i < at; i++ {
			switch s[i] {
			case '\r':
				if i+1 < at && s[i+1] == '\n' {
					i++
				}
			case '\n':
			default:
				continue
			}
			start = i + 1
			line++
		}
		return Position{at, line, jsstr.UTF16Len(s[start:at]) + 1}
	}
	return SourceRange{pos(a), pos(b)}
}

func lineOffset(s string, line, col int) int {
	start := 0
	for i := 1; i < line; i++ {
		n := strings.IndexAny(s[start:], "\r\n")
		if n < 0 {
			return len(s)
		}
		start += n + 1
		if s[start-1] == '\r' && start < len(s) && s[start] == '\n' {
			start++
		}
	}
	return start + jsstr.UTF16ToByteOffset(lineText(s, start), col-1)
}

var unfinishedLink = regexp.MustCompile("([-=.]{2,}[>ox]?|~~~)([ \\t]*\\|[^|]*\\|)?[ \\t]*$")

func diagnose(src string, err error, opts []Options) (Diagnostic, *TextEdit) {
	d := Diagnostic{Code: ErrSemantic, Message: err.Error()}
	var pe *Error
	if !errors.As(err, &pe) {
		return d, nil
	}
	d.Code, d.Type, d.MermaidType = pe.Code, pe.Type, pe.MermaidType
	d.Expected, d.Found = pe.Expected, pe.Found
	if pe.Line < 1 || pe.Column < 1 || pe.Code == ErrLimit {
		if pe.Code == ErrUnsupportedDiagram {
			d.Suggestion = "Check the diagram keyword and register its parser."
		}
		return d, nil
	}
	at := lineOffset(src, pe.Line, pe.Column)
	end := at
	if at < len(src) && src[at] != '\r' && src[at] != '\n' {
		_, size := utf8.DecodeRuneInString(src[at:])
		end += size
	}
	r := sourceRange(src, at, end)
	d.Range = &r
	d.Snippet = lineText(src, at)
	if pe.Code != ErrSyntax {
		return d, nil
	}
	want := ""
	if len(pe.Expected) > 0 {
		want = pe.Expected[0]
	}
	eof := pe.Found == "EOF" || pe.Found == "$end" || pe.Found == "EOF_IN_STRUCT"
	flow := d.Type == TypeFlowchart || d.Type == TypeSwimlane
	insert := func(offset int, text, hint string) (Diagnostic, *TextEdit) {
		r := sourceRange(src, offset, offset)
		d.Range = &r
		d.Fix = &TextEdit{r, text}
		d.Suggestion = hint
		return d, d.Fix
	}
	if eof && (want == "end" || want == "STRUCT_STOP") {
		close := "end"
		if want == "STRUCT_STOP" {
			close = "}"
		}
		nl := "\n"
		if strings.Contains(src, "\r\n") {
			nl = "\r\n"
		}
		return insert(at, nl+close, "Close the open block with "+close+".")
	}
	if flow && eof && pe.LabelLine > 0 {
		from := lineOffset(src, pe.LabelLine, pe.LabelColumn)
		if offset, close, ok := missingDelimiter(src, from, want); ok {
			return insert(offset, close, "Close the label with "+close+".")
		}
	}
	// Synchronize at the failing statement. Never silently delete a header,
	// directive, or a statement that merely precedes a missing block terminator.
	start := strings.LastIndexAny(src[:at], "\r\n") + 1
	stop := start + len(lineText(src, at))
	if flow {
		start += strings.LastIndexByte(src[start:at], ';') + 1
		if n := strings.IndexByte(src[at:stop], ';'); n >= 0 {
			stop = at + n
		}
	}
	if flow && want == "NODE_STRING" && (eof || pe.Found == "NEWLINE" || pe.Found == "SEMI") {
		if link := unfinishedLink.FindStringIndex(src[start:at]); link != nil && link[0] > 0 {
			span := sourceRange(src, start+link[0], at)
			d.Range = &span
			d.Suggestion = "Add a destination node or remove the unfinished link."
			d.Fix = &TextEdit{Range: span}
			return d, d.Fix
		}
	}
	stmt := strings.TrimSpace(src[start:stop])
	if stmt == "" || strings.TrimSpace(src[:start]) == "" || strings.HasPrefix(stmt, "%%") || strings.HasPrefix(stmt, "---") || DetectType(src[:start], opts...) == "" {
		return d, nil
	}
	d.Suggestion = "Check this statement against the diagram syntax."
	if want == "ACTOR" {
		d.Suggestion = "Complete the message with a participant and a colon followed by the message."
	}
	// Skipping a line is safe for a preview, but is not an editor quick fix.
	return d, &TextEdit{Range: sourceRange(src, start, stop)}
}

// A multiline lexer can consume the rest of the file before reporting EOF.
// Find the opening line so later, complete statements remain visible.
func missingDelimiter(s string, start int, want string) (int, string, bool) {
	open, close := "", ""
	switch want {
	case "SQE":
		open, close = "[", "]"
	case "PE":
		open, close = "(", ")"
	case "DIAMOND_STOP":
		open, close = "{", "}"
	case "STADIUMEND":
		open, close = "([", "])"
	case "CYLINDEREND":
		open, close = "[(", ")]"
	case "SUBROUTINEEND":
		open, close = "[[", "]]"
	case "DOUBLECIRCLEEND":
		open, close = "(((", ")))"
	default:
		return 0, "", false
	}
	line := s[start:]
	if n := strings.IndexAny(line, "\r\n"); n >= 0 {
		line = line[:n]
	}
	if !strings.HasPrefix(line, open) {
		return 0, "", false
	}
	if (open == "(" || open == "{") && start > 0 && s[start-1] == open[0] {
		close += close
	}
	if strings.Count(line, "\"")%2 == 1 {
		close = "\"" + close
	}
	return start + len(line), close, true
}
