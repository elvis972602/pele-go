package timeline

import (
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const timelineStatement = "'EOF', 'SPACE', 'NEWLINE', 'title', 'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'section', 'period', 'event'"

func skipPrefixPlusSpace(s string, prefixLen int) string {
	if prefixLen >= len(s) {
		return ""
	}
	_, sz := utf8.DecodeRuneInString(s[prefixLen:])
	if prefixLen+sz >= len(s) {
		return ""
	}
	return s[prefixLen+sz:]
}

func parseTimeline(src string, db *Model, origin *srcpos.Origin) {
	toks := tokenize(src)
	types, texts, starts := toks.Types, toks.Texts, toks.Starts

	fail := func(i int, expected string) {
		got := tokenNames[types[i]]
		if types[i] == tEnd {
			got = "1"
		}
		perr.Throw(perr.SyntaxError(origin, "timeline", src, starts[i], "Expecting "+expected+", got '"+got+"'", false))
	}

	head := types[0]
	if head != tTimeline && head != tTimelineLR && head != tTimelineTD {
		fail(0, "'timeline', 'timeline_lr', 'timeline_td'")
	}
	if head != tTimeline {
		if head == tTimelineLR {
			db.setDirection("LR")
		} else {
			db.setDirection("TD")
		}
	}

	for i := 1; ; i++ {
		text := texts[i]
		switch types[i] {
		case tNewline:
		case tTitle:
			db.setDiagramTitle(skipPrefixPlusSpace(text, 5))
		case tAccTitle:
			i++
			db.setAccTitle(jsstr.Trim(texts[i]))
		case tAccDescr:
			i++
			db.setAccDescription(jsstr.Trim(texts[i]))
		case tAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(text))
		case tSection:
			db.addSection(skipPrefixPlusSpace(text, 7))
		case tPeriod:
			db.addTask(text, "")
		case tEvent:
			db.addEvent(skipPrefixPlusSpace(text, 1))
		case tEOF:
			return
		default:
			fail(i, timelineStatement)
		}
	}
}
