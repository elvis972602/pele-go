package timeline

import (
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

const (
	tEnd = iota
	tEOF
	tInvalid
	tNewline
	tTimeline
	tTimelineLR
	tTimelineTD
	tTitle
	tAccTitle
	tAccTitleValue
	tAccDescr
	tAccDescrValue
	tAccDescrMultilineValue
	tSection
	tPeriod
	tEvent
)

var tokenNames = []string{
	"$end",
	"EOF",
	"INVALID",
	"NEWLINE",
	"timeline",
	"timeline_lr",
	"timeline_td",
	"title",
	"acc_title",
	"acc_title_value",
	"acc_descr",
	"acc_descr_value",
	"acc_descr_multiline_value",
	"section",
	"period",
	"event",
}

func runeAt(src string, i int) (rune, int) {
	if i >= len(src) {
		return -1, 0
	}
	if src[i] < utf8.RuneSelf {
		return rune(src[i]), 1
	}
	return utf8.DecodeRuneInString(src[i:])
}

func tokenize(src string) common.ScanTokens {
	n := len(src)
	var out common.ScanTokens
	p := 0

	emit := func(typ, e int) {
		out.Types = append(out.Types, typ)
		out.Texts = append(out.Texts, src[p:e])
		out.Starts = append(out.Starts, p)
		p = e
	}

	for {
		p = common.SkipTrivia(src, p)
		if p >= n {
			break
		}
		c := src[p]
		e := p + 1
		if c == '\n' {
			for e < n && src[e] == '\n' {
				e++
			}
			emit(tNewline, e)
			continue
		}
		if common.KeywordAt(src, p, "timeline") {
			e = p + 8
			for e < n && (src[e] == ' ' || src[e] == '\t') {
				e++
			}
			lr := common.KeywordAt(src, e, "lr")
			if e > p+8 && (lr || common.KeywordAt(src, e, "td")) {
				nextR, _ := runeAt(src, e+2)
				if !jsstr.IsWord(nextR) {
					if lr {
						emit(tTimelineLR, e+2)
					} else {
						emit(tTimelineTD, e+2)
					}
					continue
				}
			}
			nextR, _ := runeAt(src, p+8)
			if !jsstr.IsWord(nextR) {
				emit(tTimeline, p+8)
				continue
			}
		}
		if common.KeywordAt(src, p, "title") {
			// Unlike Mermaid, ignore bare titles.
			e = p + 5
			for e < n && src[e] != '\n' {
				r, sz := runeAt(src, e)
				if !jsstr.IsSpace(r) {
					break
				}
				e += sz
			}
			if e == n || src[e] == '\n' {
				p = e
				continue
			}
			sep, sz := runeAt(src, p+5)
			if sep != '\r' && jsstr.IsSpace(sep) {
				emit(tTitle, common.LineEnd(src, p+5+sz))
				continue
			}
		}
		e = common.ScanAccessibility(src, p, &out, tAccTitle)
		if e != p {
			p = e
			continue
		}
		// Like Mermaid, a bare section uses the next line as its name.
		if common.KeywordAt(src, p, "section") {
			sep, sz := runeAt(src, p+7)
			if jsstr.IsSpace(sep) {
				start := p + 7 + sz
				e = start
				for e < n && src[e] != ':' && src[e] != '\n' {
					e++
				}
				if e > start {
					emit(tSection, e)
					continue
				}
			}
		}
		if c != ':' {
			e = p + 1
			for e < n && src[e] != '#' && src[e] != ':' && src[e] != '\n' {
				e++
			}
			emit(tPeriod, e)
			continue
		}
		// An event runs to the end of the line or to a colon that is followed by whitespace.
		if sep, sz := runeAt(src, p+1); jsstr.IsSpace(sep) {
			start := p + 1 + sz
			e = start
			for ; e < n; e++ {
				k := src[e]
				if k == '\n' {
					break
				}
				if k == ':' {
					nextR, _ := runeAt(src, e+1)
					if jsstr.IsSpace(nextR) {
						break
					}
				}
			}
			if e > start {
				emit(tEvent, e)
				continue
			}
		}
		emit(tInvalid, p+1)
	}

	// Jison marks its lexer done when a rule runs on empty input, so an accessibility value that
	// matches nothing at the very end of the text is followed by no EOF token.
	if len(out.Starts) == 0 || out.Starts[len(out.Starts)-1] < n {
		emit(tEOF, n)
	}
	emit(tEnd, n)
	return out
}
