package journey

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const statementDesc = "'EOF', 'SPACE', 'NEWLINE', 'title', 'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'section', 'taskName'"

func parseJourney(src string, db *Model, origin *srcpos.Origin) error {
	tok := tokenize(src)
	types := tok.Types
	texts := tok.Texts
	starts := tok.Starts

	fail := func(i int, expected string) *core.Error {
		got := tokenNames[types[i]]
		if types[i] == tEND {
			got = "1"
		}
		return perr.SyntaxError(origin, "journey", src, starts[i], "Expecting "+expected+", got '"+got+"'", false)
	}

	if types[0] != tJourney {
		return fail(0, "'journey'")
	}

	for i := 1; ; i++ {
		t := texts[i]
		switch types[i] {
		case tNEWLINE:
		case tTitle:
			db.setDiagramTitle(jsstr.From(t, 6))
		case tAccTitle:
			i++
			db.setAccTitle(jsstr.Trim(texts[i]))
		case tAccDescr:
			i++
			db.setAccDescription(jsstr.Trim(texts[i]))
		case tAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(t))
		case tSection:
			db.addSection(jsstr.From(t, 8))
		case tTaskName:
			i++
			if types[i] != tTaskData {
				return fail(i, "'taskData'")
			}
			db.addTask(t, texts[i])
		case tEOF:
			return nil
		default:
			return fail(i, statementDesc)
		}
	}
}
