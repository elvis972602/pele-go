package gantt

import (
	"github.com/elvis972602/pele-go/internal/jsstr"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	secMS   = 1000
	minMS   = 60 * secMS
	hourMS  = 60 * minMS
	dayMS   = 24 * hourMS
	weekMS  = 7 * dayMS
	monthMS = 30 * dayMS
	yearMS  = 365 * dayMS
)

type calendar struct {
	floor  func(time.Time) time.Time
	offset func(time.Time, int) time.Time
	field  func(time.Time) int
	cycle  float64
	ms     float64
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func weekCalendar(weekStart int) calendar {
	return calendar{
		floor: func(t time.Time) time.Time {
			diff := (int(t.Weekday()) + 7 - weekStart) % 7
			return startOfDay(time.Date(t.Year(), t.Month(), t.Day()-diff, 0, 0, 0, 0, t.Location()))
		},
		offset: func(t time.Time, step int) time.Time {
			return time.Date(t.Year(), t.Month(), t.Day()+step*7, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
		},
		cycle: math.Inf(1),
		ms:    weekMS,
	}
}

func baseCalendar(unit string, weekStart int) calendar {
	switch unit {
	case "millisecond":
		return calendar{
			floor:  func(t time.Time) time.Time { return t },
			offset: func(t time.Time, step int) time.Time { return t.Add(time.Duration(step) * time.Millisecond) },
			cycle:  math.Inf(1),
			ms:     1,
		}
	case "second":
		return calendar{
			floor: func(t time.Time) time.Time {
				return time.UnixMilli(t.UnixMilli() - int64(t.Nanosecond()/1e6)).In(t.Location())
			},
			offset: func(t time.Time, step int) time.Time { return t.Add(time.Duration(step) * time.Second) },
			field:  func(t time.Time) int { return t.UTC().Second() },
			cycle:  60,
			ms:     secMS,
		}
	case "minute":
		return calendar{
			floor: func(t time.Time) time.Time {
				return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location())
			},
			offset: func(t time.Time, step int) time.Time { return t.Add(time.Duration(step) * time.Minute) },
			field:  func(t time.Time) int { return t.Minute() },
			cycle:  60,
			ms:     minMS,
		}
	case "hour":
		return calendar{
			floor: func(t time.Time) time.Time {
				return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location())
			},
			offset: func(t time.Time, step int) time.Time { return t.Add(time.Duration(step) * time.Hour) },
			field:  func(t time.Time) int { return t.Hour() },
			cycle:  24,
			ms:     hourMS,
		}
	case "day":
		return calendar{
			floor: startOfDay,
			offset: func(t time.Time, step int) time.Time {
				return time.Date(t.Year(), t.Month(), t.Day()+step, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
			},
			field: func(t time.Time) int { return t.Day() - 1 },
			cycle: 31,
			ms:    dayMS,
		}
	case "week":
		return weekCalendar(weekStart)
	case "month":
		return calendar{
			floor: func(t time.Time) time.Time {
				return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
			},
			offset: func(t time.Time, step int) time.Time {
				return time.Date(t.Year(), t.Month()+time.Month(step), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
			},
			field: func(t time.Time) int { return int(t.Month()) - 1 },
			cycle: 12,
			ms:    monthMS,
		}
	default: // year
		return calendar{
			floor: func(t time.Time) time.Time {
				return time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, t.Location())
			},
			offset: func(t time.Time, step int) time.Time {
				return time.Date(t.Year()+step, t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
			},
			cycle: math.Inf(1),
			ms:    yearMS,
		}
	}
}

func jsTZOffMin(t time.Time) int64 {
	_, sec := t.Zone()
	return int64(-sec / 60)
}

func calSpan(start, end time.Time, unitMS int64) int64 {
	diff := end.UnixMilli() - start.UnixMilli() - (jsTZOffMin(end)-jsTZOffMin(start))*minMS
	return int64(math.Floor(float64(diff) / float64(unitMS)))
}

func posMod(a, b int64) int64 {
	return ((a % b) + b) % b
}

func everyCal(unit string, step, weekStart int, loc *time.Location) calendar {
	base := baseCalendar(unit, weekStart)
	if step <= 1 {
		return base
	}
	if unit == "millisecond" {
		s := float64(step)
		return calendar{
			floor: func(t time.Time) time.Time {
				return time.UnixMilli(int64(math.Floor(float64(t.UnixMilli())/s) * s)).In(t.Location())
			},
			offset: func(t time.Time, n int) time.Time { return t.Add(time.Duration(n*step) * time.Millisecond) },
			cycle:  base.cycle,
			ms:     base.ms,
		}
	}
	if unit == "year" {
		return calendar{
			floor: func(t time.Time) time.Time {
				y := int(math.Floor(float64(t.Year())/float64(step))) * step
				return base.floor(time.Date(y, t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location()))
			},
			offset: func(t time.Time, n int) time.Time {
				return time.Date(t.Year()+n*step, t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
			},
			cycle: base.cycle,
			ms:    base.ms,
		}
	}
	if unit == "week" {
		epoch := base.floor(time.UnixMilli(0).In(loc))
		return calendar{
			floor: func(t time.Time) time.Time {
				d := base.floor(t)
				return base.offset(d, -int(posMod(calSpan(epoch, d, weekMS), int64(step))))
			},
			offset: func(t time.Time, n int) time.Time { return base.offset(t, n*step) },
			cycle:  base.cycle,
			ms:     base.ms,
		}
	}
	field := base.field
	test := func(t time.Time) bool { return field(t)%step == 0 }
	return calendar{
		floor: func(t time.Time) time.Time {
			d := base.floor(t)
			for !test(d) {
				d = base.floor(d.Add(-time.Millisecond))
			}
			return d
		},
		offset: func(t time.Time, n int) time.Time {
			d := t
			for i := 0; i < n; i++ {
				for {
					d = base.offset(d, 1)
					if test(d) {
						break
					}
				}
			}
			return d
		},
		cycle: base.cycle,
		ms:    base.ms,
	}
}

func calRange(cal calendar, startMS, stopMS int64, limit int, loc *time.Location) []int64 {
	d := time.UnixMilli(startMS - 1).In(loc)
	d = cal.floor(d)
	d = cal.offset(d, 1)
	d = cal.floor(d)
	out := []int64{} // nil would mean too many
	prev := int64(math.MinInt64)
	for d.UnixMilli() <= stopMS && d.UnixMilli() > prev {
		if len(out) >= limit {
			return nil
		}
		prev = d.UnixMilli()
		out = append(out, prev)
		d = cal.offset(d, 1)
		d = cal.floor(d)
	}
	return out
}

func tickStep(start, stop float64, count int) float64 {
	step := (stop - start) / math.Max(0, float64(count))
	power := math.Floor(math.Log10(step))
	err := step / math.Pow(10, power)
	factor := 1.0
	if err >= math.Sqrt(50) {
		factor = 10
	} else if err >= math.Sqrt(10) {
		factor = 5
	} else if err >= math.Sqrt2 {
		factor = 2
	}
	return math.Pow(10, power) * factor
}

type autoSpec struct {
	unit string
	step int
	ms   float64
}

var autoSpecs = []autoSpec{
	{"second", 1, secMS},
	{"second", 5, 5 * secMS},
	{"second", 15, 15 * secMS},
	{"second", 30, 30 * secMS},
	{"minute", 1, minMS},
	{"minute", 5, 5 * minMS},
	{"minute", 15, 15 * minMS},
	{"minute", 30, 30 * minMS},
	{"hour", 1, hourMS},
	{"hour", 3, 3 * hourMS},
	{"hour", 6, 6 * hourMS},
	{"hour", 12, 12 * hourMS},
	{"day", 1, dayMS},
	{"day", 2, 2 * dayMS},
	{"week", 1, weekMS},
	{"month", 1, monthMS},
	{"month", 3, 3 * monthMS},
	{"year", 1, yearMS},
}

func autoTicks(startMS, stopMS int64, count int, loc *time.Location) []int64 {
	target := float64(stopMS-startMS) / float64(count)
	i := 0
	for i < len(autoSpecs) && autoSpecs[i].ms <= target {
		i++
	}
	var cal calendar
	if i == len(autoSpecs) {
		st := int(math.Max(1, tickStep(float64(startMS)/yearMS, float64(stopMS)/yearMS, count)))
		cal = everyCal("year", st, 0, loc)
	} else if i == 0 {
		st := int(math.Max(tickStep(float64(startMS), float64(stopMS), count), 1))
		cal = everyCal("millisecond", st, 0, loc)
	} else {
		pick := i
		if target/autoSpecs[i-1].ms < autoSpecs[i].ms/target {
			pick = i - 1
		}
		cal = everyCal(autoSpecs[pick].unit, autoSpecs[pick].step, 0, loc)
	}
	res := calRange(cal, startMS, stopMS, 4*count+8, loc)
	if res == nil {
		return []int64{}
	}
	return res
}

var (
	reInterval = jsstr.Regexp(`^([1-9]\d*)(millisecond|second|minute|hour|day|week|month)$`)
	weekStarts = [7]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
)

func intervalTicks(interval, weekday string, startMS, stopMS int64, limit int, loc *time.Location) []int64 {
	m := reInterval.FindStringSubmatch(interval)
	if m == nil {
		return nil
	}
	step, _ := strconv.Atoi(m[1])
	unit := m[2]
	ws := 0
	for idx, nm := range weekStarts {
		if nm == weekday {
			ws = idx
			break
		}
	}
	cal := everyCal(unit, step, ws, loc)
	if float64(stopMS-startMS)/(math.Min(float64(step), cal.cycle)*cal.ms) > float64(limit) {
		return nil
	}
	return calRange(cal, startMS, stopMS, limit, loc)
}

func padFill(value int, fill string, width int) string {
	sign := ""
	v := value
	if v < 0 {
		sign = "-"
		v = -v
	}
	digits := strconv.Itoa(v)
	if len(digits) < width {
		return sign + strings.Repeat(fill, width-len(digits)) + digits
	}
	return sign + digits
}

func weekOfYear(t time.Time, weekStart int) int64 {
	wk := weekCalendar(weekStart)
	yrStart := baseCalendar("year", 0).floor(t)
	return calSpan(wk.floor(yrStart.Add(-time.Millisecond)), wk.floor(t), weekMS)
}

func isoThursday(t time.Time) time.Time {
	th := weekCalendar(4)
	day := t.Weekday()
	if day >= time.Thursday || day == time.Sunday {
		return th.floor(t)
	}
	d := th.floor(t.Add(-time.Millisecond))
	d = th.offset(d, 1)
	return th.floor(d)
}

func timeFormat(specifier string, d time.Time) string {
	var out strings.Builder
	from := 0
	n := len(specifier)
	for i := 0; i < n; i++ {
		if specifier[i] != '%' {
			continue
		}
		out.WriteString(specifier[from:i])
		i++
		if i >= n {
			from = i
			break
		}
		c, size := utf8.DecodeRuneInString(specifier[i:])
		fill := "0"
		hasPad := false
		switch c {
		case '-':
			fill = ""
			hasPad = true
		case '_':
			fill = " "
			hasPad = true
		case '0':
			fill = "0"
			hasPad = true
		}
		if hasPad {
			i++
			if i >= n {
				from = i
				break
			}
			c, size = utf8.DecodeRuneInString(specifier[i:])
		} else if c == 'e' {
			fill = " "
		}
		out.WriteString(directive(c, d, fill))
		i += size - 1
		from = i + 1
	}
	out.WriteString(specifier[from:])
	return out.String()
}

func directive(c rune, d time.Time, p string) string {
	switch c {
	case 'a':
		return weekdayFullNames[d.Weekday()][:3]
	case 'A':
		return weekdayFullNames[d.Weekday()]
	case 'b':
		return monthNames[d.Month()-1][:3]
	case 'B':
		return monthNames[d.Month()-1]
	case 'c':
		return timeFormat("%x, %X", d)
	case 'd', 'e':
		return padFill(d.Day(), p, 2)
	case 'f':
		return padFill(d.Nanosecond()/1e6, p, 3) + "000"
	case 'g':
		return padFill(isoThursday(d).Year()%100, p, 2)
	case 'G':
		return padFill(isoThursday(d).Year()%10000, p, 4)
	case 'H':
		return padFill(d.Hour(), p, 2)
	case 'I':
		h := d.Hour() % 12
		if h == 0 {
			h = 12
		}
		return padFill(h, p, 2)
	case 'j':
		yr := baseCalendar("year", 0).floor(d)
		return padFill(int(1+calSpan(yr, startOfDay(d), dayMS)), p, 3)
	case 'L':
		return padFill(d.Nanosecond()/1e6, p, 3)
	case 'm':
		return padFill(int(d.Month()), p, 2)
	case 'M':
		return padFill(d.Minute(), p, 2)
	case 'p':
		if d.Hour() >= 12 {
			return "PM"
		}
		return "AM"
	case 'q':
		return strconv.Itoa(1 + (int(d.Month())-1)/3)
	case 'Q':
		return strconv.FormatInt(d.UnixMilli(), 10)
	case 's':
		return strconv.FormatInt(int64(math.Floor(float64(d.UnixMilli())/1000.0)), 10)
	case 'S':
		return padFill(d.Second(), p, 2)
	case 'u':
		return strconv.Itoa(isoWeekday(d))
	case 'U':
		return padFill(int(weekOfYear(d, 0)), p, 2)
	case 'V':
		th := isoThursday(d)
		yrStart := baseCalendar("year", 0).floor(th)
		first := weekCalendar(4).floor(yrStart)
		add := int64(0)
		if yrStart.Weekday() == time.Thursday {
			add = 1
		}
		return padFill(int(calSpan(first, th, weekMS)+add), p, 2)
	case 'w':
		return strconv.Itoa(int(d.Weekday()))
	case 'W':
		return padFill(int(weekOfYear(d, 1)), p, 2)
	case 'x':
		return timeFormat("%-m/%-d/%Y", d)
	case 'X':
		return timeFormat("%-I:%M:%S %p", d)
	case 'y':
		return padFill(d.Year()%100, p, 2)
	case 'Y':
		return padFill(d.Year()%10000, p, 4)
	case 'Z':
		z := int(jsTZOffMin(d))
		sign := "+"
		if z > 0 {
			sign = "-"
		} else {
			z = -z
		}
		return sign + padFill(z/60, "0", 2) + padFill(z%60, "0", 2)
	case '%':
		return "%"
	default:
		return string(c)
	}
}
