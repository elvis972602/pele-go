package gantt

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var weekdayNames = [7]string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

const lineDesc = "'EOF', 'SPACE', 'NL', 'weekday_monday', 'weekday_tuesday', 'weekday_wednesday', 'weekday_thursday', " +
	"'weekday_friday', 'weekday_saturday', 'weekday_sunday', 'weekend_friday', 'weekend_saturday', 'dateFormat', " +
	"'inclusiveEndDates', 'topAxis', 'axisFormat', 'tickInterval', 'excludes', 'includes', 'todayMarker', 'title', " +
	"'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'section', 'taskTxt', 'click'"

var startsLine [tEOF + 1]bool

func init() {
	for t := tWeekdayMonday; t <= tWeekendSaturday; t++ {
		startsLine[t] = true
	}
	for _, t := range []int{
		tEOF, tNL, tDateFormat, tInclusiveEndDates, tTopAxis, tAxisFormat,
		tTickInterval, tExcludes, tIncludes, tTodayMarker, tTitle,
		tAccTitle, tAccDescr, tAccDescrMultilineValue, tSection, tTaskTxt, tClick,
	} {
		startsLine[t] = true
	}
}

func parseGantt(src string, db *Model, origin *srcpos.Origin) error {
	tok := tokenize(src)
	types := tok.types
	texts := tok.texts
	starts := tok.starts
	i := 0

	fail := func(expected string) *core.Error {
		t := types[i]
		got := tokenNames[t]
		if t == tEND {
			got = "1"
		}
		return perr.SyntaxError(origin, "gantt", src, starts[i], "Expecting "+expected+", got '"+got+"'", false)
	}

	checkEnd := func(also string) error {
		if types[i] > tEOF || !startsLine[types[i]] {
			return fail(lineDesc + also)
		}
		return nil
	}

	if types[i] != tGantt {
		return fail("'gantt'")
	}
	i++

	for {
		t := types[i]
		txt := texts[i]
		if t > tEOF || !startsLine[t] {
			return fail(lineDesc)
		}
		i++
		switch t {
		case tEOF:
			if types[i] == tEND {
				return nil
			}
			if err := checkEnd(""); err != nil {
				return err
			}
		case tNL:
		case tDateFormat:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.DateFormat = jsstr.From(txt, 11)
		case tInclusiveEndDates:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.InclusiveEndDates = true
		case tTopAxis:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.TopAxis = true
		case tAxisFormat:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.AxisFormat = jsstr.From(txt, 11)
		case tTickInterval:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.TickInterval = jsstr.From(txt, 13)
		case tExcludes:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.setExcludes(jsstr.From(txt, 9))
		case tIncludes:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.setIncludes(jsstr.From(txt, 9))
		case tTodayMarker:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.TodayMarker = jsstr.From(txt, 12)
		case tWeekendFriday:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.Weekend = "friday"
		case tWeekendSaturday:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.Weekend = "saturday"
		case tTitle:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.Title = jsstr.From(txt, 6)
		case tAccTitle:
			if types[i] != tAccTitleValue {
				return fail("'acc_title_value'")
			}
			val := texts[i]
			i++
			if err := checkEnd(""); err != nil {
				return err
			}
			db.setAccTitle(jsstr.Trim(val))
		case tAccDescr:
			if types[i] != tAccDescrValue {
				return fail("'acc_descr_value'")
			}
			val := texts[i]
			i++
			if err := checkEnd(""); err != nil {
				return err
			}
			db.setAccDescription(jsstr.Trim(val))
		case tAccDescrMultilineValue:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.setAccDescription(jsstr.Trim(txt))
		case tSection:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.addSection(jsstr.From(txt, 8))
		case tTaskTxt:
			if types[i] != tTaskData {
				return fail("'taskData'")
			}
			data := texts[i]
			i++
			if err := checkEnd(""); err != nil {
				return err
			}
			if err := db.addTask(txt, data); err != nil {
				return err
			}
		case tClick:
			var name string
			hasName := false
			var href string
			hasHref := false
			hasArgs := false
			if types[i] == tCallbackName {
				name = texts[i]
				hasName = true
				i++
				if types[i] == tCallbackArgs {
					hasArgs = true
					i++
				}
				if types[i] == tHref {
					href = texts[i]
					hasHref = true
					i++
					if err := checkEnd(""); err != nil {
						return err
					}
				} else {
					also := ", 'href'"
					if !hasArgs {
						also = ", 'callbackargs', 'href'"
					}
					if err := checkEnd(also); err != nil {
						return err
					}
				}
			} else if types[i] == tHref {
				href = texts[i]
				hasHref = true
				i++
				if types[i] == tCallbackName {
					name = texts[i]
					hasName = true
					i++
					if types[i] == tCallbackArgs {
						i++
						if err := checkEnd(""); err != nil {
							return err
						}
					} else {
						if err := checkEnd(", 'callbackargs'"); err != nil {
							return err
						}
					}
				} else {
					if err := checkEnd(", 'callbackname'"); err != nil {
						return err
					}
				}
			} else {
				return fail("'callbackname', 'href'")
			}
			_ = name
			if hasName {
				db.setClass(txt, "clickable")
			}
			if hasHref {
				db.setLink(txt, href)
			}
		default:
			if err := checkEnd(""); err != nil {
				return err
			}
			db.Weekday = weekdayNames[t-tWeekdayMonday]
		}
	}
}
