package treeview

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var (
	reAllBoxChars    = jsstr.Regexp(`[─━│┃└┗├┣]`)
	reBranchChar     = jsstr.Regexp(`[└┗├┣]`)
	reDecorationOnly = jsstr.Regexp(`^[\s│┃]+$`)
	reBoxOnly        = jsstr.Regexp(`^[\s─━│┃└┗├┣]+$`)
	reMetadataLine   = jsstr.Regexp(`^\s*(?:title[\t ]|accTitle[\t ]*:|accDescr[\t ]*[:{])`)
	reCommentLine    = jsstr.Regexp(`^\s*%%`)
	reLeadingSpace   = jsstr.Regexp(`^\s+`)
	reErrorLine      = jsstr.Regexp(`(?i)\bline\s+(\d+)\b`)
)

const indentUnit = "    "

type preprocessResult struct {
	text    string
	lineMap map[int]int
	columns map[int]func(int) int
}

func isBoxDrawingFormat(lines []string) bool {
	for _, line := range lines {
		if reAllBoxChars.MatchString(line) {
			return true
		}
	}
	return false
}

func inferSegmentWidth(contentLines []string) int {
	for _, line := range contentLines {
		loc := reBranchChar.FindStringIndex(line)
		if loc != nil && loc[0] > 0 {
			return jsstr.UTF16Len(line[:loc[0]])
		}
	}
	return 4
}

func remapErrorLines(message string, lineMap map[int]int) string {
	return reErrorLine.ReplaceAllStringFunc(message, func(match string) string {
		sub := reErrorLine.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		n, err := strconv.Atoi(sub[1])
		if err != nil {
			return match
		}
		if orig, ok := lineMap[n]; ok && orig > 0 {
			return fmt.Sprintf("line %d", orig)
		}
		return match
	})
}

func lineStart(src string, line int) int {
	at := 0
	for n := 1; n < line; n++ {
		idx := strings.IndexByte(src[at:], '\n')
		if idx == -1 {
			return len(src)
		}
		at += idx + 1
	}
	return at
}

func failBox(origin *srcpos.Origin, input string, index int, message string) {
	loc := srcpos.Locate(origin, input, lineStart(input, index+1))
	err := perr.Of("treeView", perr.New(fmt.Sprintf("Line %d: %s", loc.Line, message), core.ErrSyntax))
	err.Line = loc.Line
	perr.Throw(err)
}

func beforeTabs(line string, at int) int {
	i := 0
	n := 0
	for i < len(line) && n < at {
		r, sz := utf8.DecodeRuneInString(line[i:])
		if r == '\t' {
			n += 4
		} else if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += sz
	}
	return i
}

func preprocessBoxDrawing(input string, origin *srcpos.Origin) preprocessResult {
	lineMap := make(map[int]int)
	columns := make(map[int]func(int) int)
	if !reAllBoxChars.MatchString(input) {
		return preprocessResult{text: input, lineMap: lineMap, columns: columns}
	}
	lines := strings.Split(input, "\n")

	keywordIdx := -1
	for i, line := range lines {
		if jsstr.Trim(line) == "treeView-beta" {
			keywordIdx = i
			break
		}
	}
	if keywordIdx == -1 {
		return preprocessResult{text: input, lineMap: lineMap, columns: columns}
	}

	passes := func(line string) bool {
		return jsstr.Trim(line) == "" || reCommentLine.MatchString(line) || reMetadataLine.MatchString(line)
	}

	var contentLines []string
	for i := keywordIdx + 1; i < len(lines); i++ {
		line := lines[i]
		if passes(line) || reDecorationOnly.MatchString(line) {
			continue
		}
		contentLines = append(contentLines, strings.ReplaceAll(line, "\t", "    "))
	}
	if !isBoxDrawingFormat(contentLines) {
		return preprocessResult{text: input, lineMap: lineMap, columns: columns}
	}

	segmentWidth := inferSegmentWidth(contentLines)
	var out []string
	keep := func(txt string, index int, colFn func(int) int) {
		out = append(out, txt)
		lineMap[len(out)] = index + 1
		if colFn != nil {
			columns[len(out)] = colFn
		}
	}

	for i := 0; i <= keywordIdx; i++ {
		keep(lines[i], i, nil)
	}
	for i := keywordIdx + 1; i < len(lines); i++ {
		line := lines[i]
		if passes(line) {
			keep(line, i, nil)
			continue
		}
		if reDecorationOnly.MatchString(line) {
			continue
		}
		normalized := strings.ReplaceAll(line, "\t", "    ")
		branch := reBranchChar.FindStringIndex(normalized)
		if branch != nil {
			branchU16 := jsstr.UTF16Len(normalized[:branch[0]])
			depth := int(jsmath.Round(float64(branchU16)/float64(segmentWidth))) + 1
			pos := branch[1]
			for pos < len(normalized) {
				r, sz := utf8.DecodeRuneInString(normalized[pos:])
				if r != '─' && r != '━' {
					break
				}
				pos += sz
			}
			for pos < len(normalized) && normalized[pos] == ' ' {
				pos++
			}
			content := jsstr.TrimEnd(normalized[pos:])
			if content == "" {
				failBox(origin, input, i, "Empty node — expected a filename or directory name after the box-drawing prefix")
			}
			indent := strings.Repeat(indentUnit, depth)
			posU16 := jsstr.UTF16Len(normalized[:pos])
			origLine := line
			indentLen := len(indent)
			keep(indent+content, i, func(at int) int {
				off := at - indentLen
				if off < 0 {
					off = 0
				}
				return beforeTabs(origLine, posU16+off)
			})
		} else if reBoxOnly.MatchString(normalized) {
			continue
		} else if reAllBoxChars.MatchString(normalized) {
			keep(line, i, nil)
		} else if reLeadingSpace.MatchString(normalized) {
			failBox(origin, input, i, "Unexpected indentation without box-drawing characters. In box-drawing format, use ├── or └── prefixes for indented nodes.")
		} else {
			keep(line, i, nil)
		}
	}
	return preprocessResult{text: strings.Join(out, "\n"), lineMap: lineMap, columns: columns}
}
