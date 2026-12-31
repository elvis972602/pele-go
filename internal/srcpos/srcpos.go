// Package srcpos maps offsets in preprocessed source to positions in the
// original source.
package srcpos

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

// Edit represents an input byte range [From, To) replaced by Length output bytes.
type Edit struct {
	From   int
	To     int
	Length int
	// Text is the output, if it is not ASCII. An offset within it counts
	// characters as upstream does, not bytes.
	Text string
}

// StepInput maps an offset backward through a single list of edits.
func StepInput(edits []Edit, at int) int {
	shift := 0
	for _, ed := range edits {
		start := ed.From - shift
		if at < start {
			break
		}
		if at < start+ed.Length {
			d := at - start
			if ed.Text != "" {
				d = jsstr.UTF16Len(ed.Text[:d])
			}
			span := ed.To - ed.From - 1
			if span < 0 {
				span = 0
			}
			if d > span {
				d = span
			}
			return ed.From + d
		}
		shift += ed.To - ed.From - ed.Length
	}
	return at + shift
}

// InputOffset maps an offset backward through all preprocessing edit steps.
func InputOffset(steps [][]Edit, at int) int {
	for s := len(steps) - 1; s >= 0; s-- {
		at = StepInput(steps[s], at)
	}
	return at
}

// Origin maps offsets in the preprocessed text back to the original source.
type Origin struct {
	Parsed string
	Find   func(offset int) (source string, origOffset int)
}

// Written maps src/offset to the original source if src matches Origin.Parsed.
func (o *Origin) Written(src string, offset int) (string, int) {
	if o != nil && src == o.Parsed && o.Find != nil {
		return o.Find(offset)
	}
	return src, offset
}

// Location holds a 1-based line/column and caret snippet.
type Location struct {
	Line    int
	Column  int
	Snippet string
}

// Locate computes line, column (UTF-16 units), and caret snippet for a byte offset in src.
func Locate(origin *Origin, src string, offset int) Location {
	trimmed := jsstr.TrimEnd(src)
	end := len(trimmed)
	if end > 0 && offset >= end {
		src, offset = origin.Written(src, end-1)
		offset++
	} else {
		src, offset = origin.Written(src, offset)
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(src) {
		offset = len(src)
	}
	line := 1
	lineStart := 0
	for {
		nl := strings.IndexByte(src[lineStart:], '\n')
		if nl == -1 || lineStart+nl >= offset {
			break
		}
		line++
		lineStart += nl + 1
	}
	lineEnd := strings.IndexByte(src[lineStart:], '\n')
	if lineEnd == -1 {
		lineEnd = len(src)
	} else {
		lineEnd += lineStart
	}
	col := jsstr.UTF16Len(src[lineStart:offset]) + 1
	text := src[lineStart:lineEnd]
	snippet := text + "\n" + strings.Repeat("-", col-1) + "^"
	return Location{Line: line, Column: col, Snippet: snippet}
}
