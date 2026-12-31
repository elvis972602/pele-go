package gantt

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

var monthNames = [12]string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

var weekdayFullNames = [7]string{
	"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday",
}

const (
	msDay  = 86400000
	msWeek = 7 * msDay
)

func padNum(value, length int) string {
	s := strconv.Itoa(value)
	if len(s) >= length {
		return s
	}
	return strings.Repeat("0", length-len(s)) + s
}

func ordinal(n int) string {
	s := [4]string{"th", "st", "nd", "rd"}
	v := n % 100
	idx := (v - 20) % 100
	suffix := s[0]
	if idx >= 0 && idx%10 < 4 && (v-20) >= 0 {
		suffix = s[idx%10]
	} else if v >= 0 && v < 4 {
		suffix = s[v]
	}
	return strconv.Itoa(n) + suffix
}

func tzOffsetMinutes(t time.Time) int {
	_, sec := t.Zone()
	// JS getTimezoneOffset() returns UTC - local in minutes (inverted sign).
	jsOff := -sec / 60
	off := -int(math.Round(float64(jsOff)/15.0)) * 15
	if off == 0 {
		return 0
	}
	return off
}

func formatZone(t time.Time) string {
	off := tzOffsetMinutes(t)
	mins := off
	sign := "+"
	if mins < 0 {
		sign = "-"
		mins = -mins
	}
	return sign + padNum(mins/60, 2) + ":" + padNum(mins%60, 2)
}

func isoWeekday(t time.Time) int {
	d := int(t.Weekday())
	if d == 0 {
		return 7
	}
	return d
}

func addDays(t time.Time, days int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+days, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func daysInMonth(t time.Time) int {
	last := time.Date(t.Year(), t.Month()+1, 0, 23, 59, 59, 999000000, t.Location())
	return last.Day()
}

func setCalendar(t time.Time, apply func(y int, m time.Month) (int, time.Month)) time.Time {
	ny, nm := apply(t.Year(), t.Month())
	tmp := time.Date(ny, nm, 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	dim := daysInMonth(tmp)
	d := t.Day()
	if d > dim {
		d = dim
	}
	return time.Date(tmp.Year(), tmp.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

const (
	// maxDate is the last time a JavaScript Date can hold, in milliseconds.
	maxDate = 8.64e15
	// maxDays is the number of days between the first and the last such time.
	maxDays = 2e8
)

// addDuration returns t plus amount, which is not negative. It reports false if
// a JavaScript Date cannot hold the result.
func addDuration(t time.Time, amount float64, unit string) (time.Time, bool) {
	switch unit {
	case "M", "y", "d", "w":
		if !(amount <= maxDays) {
			return t, false
		}
	}
	var ms float64
	switch unit {
	case "M":
		t = setCalendar(t, func(y int, m time.Month) (int, time.Month) {
			return y, m + time.Month(int(amount))
		})
	case "y":
		t = setCalendar(t, func(y int, m time.Month) (int, time.Month) {
			return y + int(amount), m
		})
	case "d":
		t = addDays(t, int(math.Floor(amount+0.5)))
	case "w":
		t = addDays(t, int(math.Floor(7*amount+0.5)))
	case "h":
		ms = amount * 3600000
	case "m":
		ms = amount * 60000
	case "s":
		ms = amount * 1000
	default:
		ms = amount
	}
	end := float64(t.UnixMilli()) + ms
	if !(end <= maxDate) {
		return t, false
	}
	return time.UnixMilli(int64(end)).In(t.Location()), true
}

func weekThursday(t time.Time) time.Time {
	return addDays(t, 4-isoWeekday(t))
}

func isoWeek(t time.Time) int {
	th := weekThursday(t)
	jan1 := time.Date(th.Year(), time.January, 1, 0, 0, 0, 0, t.Location())
	wd := isoWeekday(jan1)
	shift := 4 - wd
	if wd > 4 {
		shift += 7
	}
	first := addDays(jan1, shift)
	zoneDelta := int64(tzOffsetMinutes(first)-tzOffsetMinutes(th)) * 60000
	weeks := float64(th.UnixMilli()-first.UnixMilli()-zoneDelta) / float64(msWeek)
	if weeks < 0 {
		return int(math.Ceil(weeks)) + 1
	}
	return int(math.Floor(weeks)) + 1
}

func isoDate(t time.Time) string {
	y := t.Year()
	m := int(t.Month())
	d := t.Day()
	ys := strconv.Itoa(y)
	if y < 1000 || y > 9999 {
		ys = padNum(y, 4)
	}
	ms := "-0"
	if m >= 10 {
		ms = "-"
	}
	ds := "-0"
	if d >= 10 {
		ds = "-"
	}
	return ys + ms + strconv.Itoa(m) + ds + strconv.Itoa(d)
}

var (
	reAdvToken = jsstr.Regexp(`\[([^\]]+)\]|Q|wo|ww|w|WW|W|zzz|z|gggg|GGGG|Do|X|x|k{1,2}|S`)
	reFmtToken = jsstr.Regexp(`\[([^\]]+)\]|YYYY|YY|M{1,4}|D{1,2}|d{1,4}|H{1,2}|h{1,2}|a|A|m{1,2}|s{1,2}|Z{1,2}|SSS`)
)

const defaultFormat = "YYYY-MM-DDTHH:mm:ssZ"

func formatDate(t time.Time, template string) (string, bool) {
	if t.IsZero() {
		return "Invalid Date", false
	}
	str := template
	if str == "" {
		str = defaultFormat
	}
	if str == "YYYY-MM-DD" {
		return isoDate(t), true
	}
	unsupported := false
	advanced := reAdvToken.ReplaceAllStringFunc(str, func(match string) string {
		switch match {
		case "Q":
			return strconv.Itoa(int(math.Ceil(float64(t.Month()) / 3.0)))
		case "Do":
			return "[" + ordinal(t.Day()) + "]"
		case "GGGG":
			return strconv.Itoa(weekThursday(t).Year())
		case "W":
			return strconv.Itoa(isoWeek(t))
		case "WW":
			return padNum(isoWeek(t), 2)
		case "k":
			h := t.Hour()
			if h == 0 {
				h = 24
			}
			return strconv.Itoa(h)
		case "kk":
			h := t.Hour()
			if h == 0 {
				h = 24
			}
			return padNum(h, 2)
		case "X":
			return strconv.FormatInt(int64(math.Floor(float64(t.UnixMilli())/1000.0)), 10)
		case "x":
			return strconv.FormatInt(t.UnixMilli(), 10)
		case "gggg", "wo", "w", "ww", "z", "zzz":
			unsupported = true
			return match
		default:
			return match
		}
	})
	if unsupported {
		return "", false
	}
	hours := t.Hour()
	res := reFmtToken.ReplaceAllStringFunc(advanced, func(match string) string {
		if strings.HasPrefix(match, "[") && strings.HasSuffix(match, "]") {
			return match[1 : len(match)-1]
		}
		switch match {
		case "YY":
			ys := padNum(t.Year(), 4)
			return ys[len(ys)-2:]
		case "YYYY":
			return padNum(t.Year(), 4)
		case "M":
			return strconv.Itoa(int(t.Month()))
		case "MM":
			return padNum(int(t.Month()), 2)
		case "MMM":
			return monthNames[t.Month()-1][:3]
		case "MMMM":
			return monthNames[t.Month()-1]
		case "D":
			return strconv.Itoa(t.Day())
		case "DD":
			return padNum(t.Day(), 2)
		case "d":
			return strconv.Itoa(int(t.Weekday()))
		case "dd":
			return weekdayFullNames[t.Weekday()][:2]
		case "ddd":
			return weekdayFullNames[t.Weekday()][:3]
		case "dddd":
			return weekdayFullNames[t.Weekday()]
		case "H":
			return strconv.Itoa(hours)
		case "HH":
			return padNum(hours, 2)
		case "h":
			h := hours % 12
			if h == 0 {
				h = 12
			}
			return strconv.Itoa(h)
		case "hh":
			h := hours % 12
			if h == 0 {
				h = 12
			}
			return padNum(h, 2)
		case "a":
			if hours < 12 {
				return "am"
			}
			return "pm"
		case "A":
			if hours < 12 {
				return "AM"
			}
			return "PM"
		case "m":
			return strconv.Itoa(t.Minute())
		case "mm":
			return padNum(t.Minute(), 2)
		case "s":
			return strconv.Itoa(t.Second())
		case "ss":
			return padNum(t.Second(), 2)
		case "SSS":
			return padNum(t.Nanosecond()/1e6, 3)
		case "Z":
			return formatZone(t)
		default:
			return strings.Replace(formatZone(t), ":", "", 1)
		}
	})
	return res, true
}

type dateFields struct {
	year         int
	hasYear      bool
	month        int
	hasMonth     bool
	day          int
	hasDay       bool
	dayGiven     bool
	hours        int
	minutes      int
	seconds      int
	milliseconds int
	week         int
	offset       int
	hasOffset    bool
	afternoon    bool
	hasAfternoon bool
}

type fmtStep struct {
	literal string
	re      *regexp.Regexp
	read    func(*dateFields, string) bool
}

var (
	reParseTokens = jsstr.Regexp(`(\[[^[]*\])|([-_:/.,()\s]+)|(A|a|Q|YYYY|YY?|ww?|MM?M?M?|Do|DD?|hh?|HH?|mm?|ss?|S{1,3}|z|ZZ?)`)
	reLiteralGrp  = jsstr.Regexp(`\[[^\]]+]`)
	reLocaleTok   = jsstr.Regexp(`[Ll]`)
	reMatch1      = jsstr.Regexp(`\d`)
	reMatch2      = jsstr.Regexp(`\d\d`)
	reMatch3      = jsstr.Regexp(`\d{3}`)
	reMatch4      = jsstr.Regexp(`\d{4}`)
	reMatch1to2   = jsstr.Regexp(`\d\d?`)
	reMatchSigned = jsstr.Regexp(`[+-]?\d+`)
	reMatchOffset = jsstr.Regexp(`[+-]\d\d:?(\d\d)?|Z`)
	reMatchWord   = jsstr.Regexp(`\d*[^-_:/,()\s\d]+`)
	reOffsetParts = jsstr.Regexp(`([+-]|\d\d)`)
	reDigitsAny   = jsstr.Regexp(`\d+`)
)

func readOffset(f *dateFields, input string) bool {
	if input == "Z" {
		f.offset = 0
		f.hasOffset = true
		return true
	}
	parts := reOffsetParts.FindAllString(input, -1)
	if len(parts) < 2 {
		return false
	}
	h, _ := strconv.Atoi(parts[1])
	m := 0
	if len(parts) >= 3 {
		m, _ = strconv.Atoi(parts[2])
	}
	mins := h*60 + m
	if mins == 0 {
		f.offset = 0
	} else if parts[0] == "+" {
		f.offset = -mins
	} else {
		f.offset = mins
	}
	f.hasOffset = true
	return true
}

func makeMonthReader(names []string) func(*dateFields, string) bool {
	return func(f *dateFields, input string) bool {
		idx := -1
		for i, nm := range names {
			if nm == input {
				idx = i + 1
				break
			}
		}
		if idx < 1 {
			return false
		}
		m := idx % 12
		if m == 0 {
			m = idx
		}
		f.month = m
		f.hasMonth = true
		return true
	}
}

var (
	monthAbbrs = func() []string {
		out := make([]string, 12)
		for i, m := range monthNames {
			out[i] = m[:3]
		}
		return out
	}()
	fieldReaders = map[string]fmtStep{
		"A": {re: reMatchWord, read: func(f *dateFields, s string) bool { f.afternoon = s == "PM"; f.hasAfternoon = true; return true }},
		"a": {re: reMatchWord, read: func(f *dateFields, s string) bool { f.afternoon = s == "pm"; f.hasAfternoon = true; return true }},
		"Q": {re: reMatch1, read: func(f *dateFields, s string) bool {
			v, _ := strconv.Atoi(s)
			f.month = (v-1)*3 + 1
			f.hasMonth = true
			return true
		}},
		"S":   {re: reMatch1, read: func(f *dateFields, s string) bool { v, _ := strconv.Atoi(s); f.milliseconds = v * 100; return true }},
		"SS":  {re: reMatch2, read: func(f *dateFields, s string) bool { v, _ := strconv.Atoi(s); f.milliseconds = v * 10; return true }},
		"SSS": {re: reMatch3, read: func(f *dateFields, s string) bool { v, _ := strconv.Atoi(s); f.milliseconds = v; return true }},
		"s":   {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.seconds, _ = strconv.Atoi(s); return true }},
		"ss":  {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.seconds, _ = strconv.Atoi(s); return true }},
		"m":   {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.minutes, _ = strconv.Atoi(s); return true }},
		"mm":  {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.minutes, _ = strconv.Atoi(s); return true }},
		"H":   {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.hours, _ = strconv.Atoi(s); return true }},
		"h":   {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.hours, _ = strconv.Atoi(s); return true }},
		"HH":  {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.hours, _ = strconv.Atoi(s); return true }},
		"hh":  {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.hours, _ = strconv.Atoi(s); return true }},
		"D":   {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.day, _ = strconv.Atoi(s); f.hasDay = true; return true }},
		"DD":  {re: reMatch2, read: func(f *dateFields, s string) bool { f.day, _ = strconv.Atoi(s); f.hasDay = true; return true }},
		"Do": {
			re: reMatchWord,
			read: func(f *dateFields, s string) bool {
				m := reDigitsAny.FindString(s)
				if m == "" {
					return false
				}
				f.day, _ = strconv.Atoi(m)
				f.dayGiven = true
				f.hasDay = true
				for i := 1; i <= 31; i++ {
					if ordinal(i) == s {
						f.day = i
					}
				}
				return true
			},
		},
		"w":    {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.week, _ = strconv.Atoi(s); return true }},
		"ww":   {re: reMatch2, read: func(f *dateFields, s string) bool { f.week, _ = strconv.Atoi(s); return true }},
		"M":    {re: reMatch1to2, read: func(f *dateFields, s string) bool { f.month, _ = strconv.Atoi(s); f.hasMonth = true; return true }},
		"MM":   {re: reMatch2, read: func(f *dateFields, s string) bool { f.month, _ = strconv.Atoi(s); f.hasMonth = true; return true }},
		"MMM":  {re: reMatchWord, read: makeMonthReader(monthAbbrs)},
		"MMMM": {re: reMatchWord, read: makeMonthReader(monthNames[:])},
		"Y":    {re: reMatchSigned, read: func(f *dateFields, s string) bool { f.year, _ = strconv.Atoi(s); f.hasYear = true; return true }},
		"YY": {
			re: reMatch2,
			read: func(f *dateFields, s string) bool {
				v, _ := strconv.Atoi(s)
				if v > 68 {
					f.year = v + 1900
				} else {
					f.year = v + 2000
				}
				f.hasYear = true
				return true
			},
		},
		"YYYY": {re: reMatch4, read: func(f *dateFields, s string) bool { f.year, _ = strconv.Atoi(s); f.hasYear = true; return true }},
		"Z":    {re: reMatchOffset, read: readOffset},
		"ZZ":   {re: reMatchOffset, read: readOffset},
	}
)

func compileFormat(template string) []fmtStep {
	if reLocaleTok.MatchString(reLiteralGrp.ReplaceAllString(template, "")) {
		return nil
	}
	toks := reParseTokens.FindAllString(template, -1)
	if len(toks) == 0 {
		return nil
	}
	steps := make([]fmtStep, len(toks))
	for i, tok := range toks {
		if r, ok := fieldReaders[tok]; ok {
			steps[i] = r
		} else {
			lit := tok
			if strings.HasPrefix(lit, "[") && strings.HasSuffix(lit, "]") {
				lit = lit[1 : len(lit)-1]
			}
			steps[i] = fmtStep{literal: lit}
		}
	}
	return steps
}

func parseLoose(input, template string, now time.Time, loc *time.Location) (time.Time, bool) {
	if template == "x" || template == "X" {
		v := jsstr.ToNumber(input)
		if template == "X" {
			v *= 1000
		}
		if !(math.Abs(v) <= maxDate) {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(v)).In(loc), true
	}
	steps := compileFormat(template)
	if steps == nil {
		return time.Time{}, false
	}
	var f dateFields
	rest := input
	start := 0
	for _, step := range steps {
		if step.re == nil {
			start += len(step.literal)
			continue
		}
		if start > len(rest) {
			return time.Time{}, false
		}
		m := step.re.FindString(rest[start:])
		if m == "" || !step.read(&f, m) {
			return time.Time{}, false
		}
		rest = strings.Replace(rest, m, "", 1)
	}
	if f.hasAfternoon {
		if f.afternoon {
			if f.hours < 12 {
				f.hours += 12
			}
		} else if f.hours == 12 {
			f.hours = 0
		}
	}
	day := 1
	if f.dayGiven || (f.hasDay && f.day != 0) {
		day = f.day
	} else if (!f.hasYear || f.year == 0) && (!f.hasMonth || f.month == 0) {
		day = now.Day()
	}
	year := now.Year()
	if f.hasYear && f.year != 0 {
		year = f.year
	}
	month := time.January
	if !(f.hasYear && f.year != 0 && (!f.hasMonth || f.month == 0)) {
		if f.hasMonth && f.month > 0 {
			month = time.Month(f.month)
		} else {
			month = now.Month()
		}
	}
	if f.hasOffset {
		t := time.Date(year, month, day, f.hours, f.minutes+f.offset, f.seconds, f.milliseconds*1e6, time.UTC)
		return t.In(loc), true
	}
	if f.week != 0 {
		return time.Time{}, false
	}
	return time.Date(year, month, day, f.hours, f.minutes, f.seconds, f.milliseconds*1e6, loc), true
}

func parseStrict(input, template string, now time.Time, loc *time.Location) (time.Time, bool) {
	d, ok := parseLoose(input, template, now, loc)
	if !ok {
		return time.Time{}, false
	}
	formatted, ok := formatDate(d, template)
	if !ok || formatted != input {
		return time.Time{}, false
	}
	return d, true
}

func parseJSDateFallback(s string, loc *time.Location) (time.Time, bool) {
	// Per ECMAScript spec, ISO date-only strings (YYYY-MM-DD, YYYY-MM, YYYY) parse as UTC.
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if t.Year() >= -10000 && t.Year() <= 10000 {
			return t.In(loc), true
		}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		if t.Year() >= -10000 && t.Year() <= 10000 {
			return t.In(loc), true
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		if t.Year() >= -10000 && t.Year() <= 10000 {
			return t.In(loc), true
		}
	}
	layouts := []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04",
		"2006/01/02",
		"01/02/2006",
		"Jan 2, 2006",
		"January 2, 2006",
		"2 Jan 2006",
		"2 January 2006",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			if t.Year() >= -10000 && t.Year() <= 10000 {
				return t, true
			}
		}
	}
	return time.Time{}, false
}
