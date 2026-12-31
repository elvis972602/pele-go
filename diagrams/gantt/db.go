package gantt

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/util"
)

const (
	workLimit  = int64(4e8)
	dayStep    = 400
	datedStep  = 200
	formatStep = 400
)

var (
	reNumericFormat = jsstr.Regexp(`^[YMDHhmsSZXx\-/.:, T]*$`)
	reTag           = jsstr.Regexp(`^\s*(active|done|crit|milestone|vert)\s*$`)
	reAfter         = jsstr.Regexp(`^after\s+([\d\w- ]+)`)
	reUntil         = jsstr.Regexp(`^until\s+([\d\w- ]+)`)
	reDuration      = jsstr.Regexp(`^(\d+(?:\.\d+)?)([Mdhmswy]|ms)$`)
	reTokenSplit    = jsstr.Regexp(`[\s,]+`)
	reDigitsOnly    = jsstr.Regexp(`^\d+$`)
	reLeadingWS     = jsstr.Regexp(`^\s+`)
	reNewlineWS     = jsstr.Regexp(`\n\s+`)
)

var dayNamesSet = func() map[string]struct{} {
	m := make(map[string]struct{}, 7)
	for _, d := range weekdayFullNames {
		m[strings.ToLower(d)] = struct{}{}
	}
	return m
}()

func parseDuration(str string) (float64, string, bool) {
	m := reDuration.FindStringSubmatch(jsstr.Trim(str))
	if m == nil {
		return math.NaN(), "ms", false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return math.NaN(), "ms", false
	}
	return v, m[2], true
}

func mergeTokens(existing []string, txt string) []string {
	seen := make(map[string]struct{}, len(existing))
	out := append([]string(nil), existing...)
	for _, t := range existing {
		seen[t] = struct{}{}
	}
	for _, token := range reTokenSplit.Split(strings.ToLower(txt), -1) {
		if token == "" {
			continue
		}
		if _, ok := seen[token]; !ok {
			seen[token] = struct{}{}
			out = append(out, token)
		}
	}
	return out
}

func (db *Model) setIncludes(txt string) { db.Includes = mergeTokens(db.Includes, txt) }
func (db *Model) setExcludes(txt string) { db.Excludes = mergeTokens(db.Excludes, txt) }
func (db *Model) setAccTitle(txt string) { db.AccTitle = reLeadingWS.ReplaceAllString(txt, "") }
func (db *Model) setAccDescription(txt string) {
	db.AccDescr = reNewlineWS.ReplaceAllString(txt, "\n")
}

func (db *Model) addSection(txt string) {
	db.currentSection = txt
	db.Sections = append(db.Sections, txt)
}

func (db *Model) addTask(descr, dataStr string) error {
	raw := dataStr
	if strings.HasPrefix(raw, ":") {
		raw = raw[1:]
	}
	data := strings.Split(raw, ",")
	task := &Task{
		Task:       descr,
		Section:    db.currentSection,
		Order:      -1,
		PrevTaskID: db.lastTaskID,
		HasPrev:    db.hasLastTaskID,
		RawData:    dataStr,
	}
	for len(data) > 0 {
		m := reTag.FindStringSubmatch(data[0])
		if m == nil {
			break
		}
		switch m[1] {
		case "active":
			task.Active = true
		case "done":
			task.Done = true
		case "crit":
			task.Crit = true
		case "milestone":
			task.Milestone = true
		case "vert":
			task.Vert = true
		}
		data = data[1:]
	}
	if len(data) == 0 {
		return perr.Of("gantt", perr.New(`Task "`+jsstr.Trim(descr)+`" needs a duration or an end date.`, core.ErrSemantic))
	}
	if len(data) > 3 {
		return perr.Of("gantt", perr.New(`Task "`+jsstr.Trim(descr)+`" has too many fields. A task takes an id, a start, and an end or duration.`, core.ErrSemantic))
	}
	for i := range data {
		data[i] = jsstr.Trim(data[i])
	}
	if len(data) == 3 {
		task.ID = data[0]
	} else {
		db.taskCount++
		task.ID = "task" + strconv.Itoa(db.taskCount)
	}
	if len(data) > 1 {
		task.RawStart = data[len(data)-2]
		task.HasRawStart = true
	}
	task.RawEnd = data[len(data)-1]
	if !task.Vert {
		task.Order = db.lastOrder
		db.lastOrder++
	}
	db.Tasks = append(db.Tasks, task)
	db.lastTaskID = task.ID
	db.hasLastTaskID = true
	db.byID[task.ID] = task
	return nil
}

func (db *Model) setLink(ids, link string) {
	href := util.SafeURL(link)
	for _, id := range strings.Split(ids, ",") {
		if _, ok := db.byID[id]; ok {
			db.Links[id] = href
		}
	}
	db.setClass(ids, "clickable")
}

func (db *Model) setClass(ids, className string) {
	for _, id := range strings.Split(ids, ",") {
		if t, ok := db.byID[id]; ok {
			t.Classes = append(t.Classes, className)
		}
	}
}

func (db *Model) spend(units int64) error {
	db.work += units
	if db.work > workLimit {
		return perr.Of("gantt", perr.New("The gantt chart takes too much work to schedule.", core.ErrLimit))
	}
	return nil
}

func (db *Model) parseDateStr(str, template string) (time.Time, bool, error) {
	if err := db.spend(int64((len(template) + 1) * (len(str) + 1))); err != nil {
		return time.Time{}, false, err
	}
	d, ok := parseStrict(str, template, db.now, db.loc)
	return d, ok, nil
}

func (db *Model) today() time.Time {
	return startOfDay(db.now.In(db.loc))
}

func (db *Model) isInvalidDate(date time.Time) (bool, error) {
	weekday := db.excludedDays[date.Weekday()]
	if !db.datedTokens {
		return weekday, nil
	}
	template := jsstr.Trim(db.DateFormat)
	dateOnly := isoDate(date)
	formatted := dateOnly
	hasFmt := true
	if err := db.spend(datedStep); err != nil {
		return false, err
	}
	if template != "YYYY-MM-DD" {
		if err := db.spend(int64(formatStep + len(template)*8)); err != nil {
			return false, err
		}
		formatted, hasFmt = formatDate(date, template)
	}
	listed := func(set map[string]struct{}) bool {
		if _, ok := set[dateOnly]; ok {
			return true
		}
		if hasFmt {
			if _, ok := set[formatted]; ok {
				return true
			}
		}
		return false
	}
	if listed(db.includeSet) {
		return false, nil
	}
	return weekday || listed(db.excludeSet), nil
}

func (db *Model) getTasks(now time.Time, loc *time.Location) ([]*Task, error) {
	db.loc = loc
	db.now = now.In(loc)
	db.work = 0
	db.includeSet = make(map[string]struct{}, len(db.Includes))
	for _, s := range db.Includes {
		db.includeSet[s] = struct{}{}
	}
	db.excludeSet = make(map[string]struct{}, len(db.Excludes))
	for _, s := range db.Excludes {
		db.excludeSet[s] = struct{}{}
	}
	weekendStart := -1
	if db.Weekend == "friday" {
		weekendStart = 5
	} else if db.Weekend == "saturday" {
		weekendStart = 6
	}
	_, weekends := db.excludeSet["weekends"]
	for day, name := range weekdayFullNames {
		iso := day
		if iso == 0 {
			iso = 7
		}
		_, excl := db.excludeSet[strings.ToLower(name)]
		db.excludedDays[day] = (weekends && (iso == weekendStart || iso == weekendStart+1)) || excl
	}
	db.datedTokens = len(db.Includes) > 0 || !reNumericFormat.MatchString(jsstr.Trim(db.DateFormat))
	for _, token := range db.Excludes {
		if token != "weekends" {
			if _, ok := dayNamesSet[token]; !ok {
				db.datedTokens = true
			}
		}
	}
	for _, task := range db.Tasks {
		task.HasStart = false
		task.HasEnd = false
		task.HasRenderEnd = false
		task.Processed = false
		task.ManualEndTime = false
	}
	allProcessed, err := db.compileTasks()
	if err != nil {
		return nil, err
	}
	for i := 0; !allProcessed && i < 10; i++ {
		allProcessed, err = db.compileTasks()
		if err != nil {
			return nil, err
		}
	}
	return db.Tasks, nil
}

func (db *Model) compileTasks() (bool, error) {
	allProcessed := true
	for _, task := range db.Tasks {
		if err := db.compileTask(task); err != nil {
			return false, err
		}
		allProcessed = allProcessed && task.Processed
	}
	return allProcessed, nil
}

func (db *Model) compileTask(task *Task) error {
	if !task.HasRawStart {
		if !task.HasPrev {
			task.StartTime = db.today()
			task.HasStart = true
		} else {
			prev := db.byID[task.PrevTaskID]
			task.StartTime, task.HasStart = prev.EndTime, prev.HasEnd
		}
	} else {
		st, ok, err := db.getStartDate(task.RawStart)
		if err != nil {
			return err
		}
		if ok {
			task.StartTime = st
			task.HasStart = true
		}
	}
	if !task.HasStart {
		return nil
	}
	et, ok, err := db.getEndDate(task.StartTime, task.RawEnd)
	if err != nil {
		return err
	}
	task.EndTime, task.HasEnd = et, ok
	if !ok {
		return nil
	}
	task.Processed = true
	_, manual, err := db.parseDateStr(task.RawEnd, "YYYY-MM-DD")
	if err != nil {
		return err
	}
	task.ManualEndTime = manual
	return db.checkTaskDates(task)
}

func (db *Model) references(list string) []*Task {
	var found []*Task
	for _, id := range strings.Split(list, " ") {
		if id == "" {
			continue
		}
		if task, ok := db.byID[id]; ok {
			found = append(found, task)
		}
	}
	return found
}

func (db *Model) getStartDate(raw string) (time.Time, bool, error) {
	str := jsstr.Trim(raw)
	template := jsstr.Trim(db.DateFormat)

	if (template == "x" || template == "X") && reDigitsOnly.MatchString(str) {
		v := jsstr.ToNumber(str)
		if v > maxDate {
			return time.Time{}, false, perr.Of("gantt", perr.New("Invalid date:"+str, core.ErrSemantic))
		}
		return time.UnixMilli(int64(v)).In(db.loc), true, nil
	}

	if after := reAfter.FindStringSubmatch(str); after != nil {
		tasks := db.references(after[1])
		var latest *Task
		for _, task := range tasks {
			// Nothing is later than a task whose end is not known yet.
			if latest == nil || latest.HasEnd && task.HasEnd && task.EndTime.After(latest.EndTime) {
				latest = task
			}
		}
		if latest != nil {
			return latest.EndTime, latest.HasEnd, nil
		}
		return db.today(), true, nil
	}

	parsed, ok, err := db.parseDateStr(str, template)
	if err != nil {
		return time.Time{}, false, err
	}
	if ok {
		return parsed, true, nil
	}

	if fb, ok := parseJSDateFallback(str, db.loc); ok {
		return fb, true, nil
	}
	return time.Time{}, false, perr.Of("gantt", perr.New("Invalid date:"+str, core.ErrSemantic))
}

func (db *Model) getEndDate(startTime time.Time, raw string) (time.Time, bool, error) {
	str := jsstr.Trim(raw)

	if until := reUntil.FindStringSubmatch(str); until != nil {
		tasks := db.references(until[1])
		var earliest *Task
		for _, task := range tasks {
			if earliest == nil || earliest.HasStart && task.HasStart && task.StartTime.Before(earliest.StartTime) {
				earliest = task
			}
		}
		if earliest != nil {
			return earliest.StartTime, earliest.HasStart, nil
		}
		return db.today(), true, nil
	}

	template := jsstr.Trim(db.DateFormat)
	parsed, ok, err := db.parseDateStr(str, template)
	if err != nil {
		return time.Time{}, false, err
	}
	if ok {
		if db.InclusiveEndDates {
			return addDays(parsed, 1), true, nil
		}
		return parsed, true, nil
	}

	val, unit, valid := parseDuration(str)
	if !valid {
		return startTime, true, nil
	}
	end := addDuration(startTime, val, unit)
	if end.UnixMilli() > maxDate {
		return startTime, true, nil
	}
	return end, true, nil
}

func (db *Model) checkTaskDates(task *Task) error {
	if len(db.Excludes) == 0 || task.ManualEndTime {
		return nil
	}
	cursor := addDays(task.StartTime, 1)
	endTime := task.EndTime
	maxEndTime := addDays(endTime, 10000).UnixMilli()
	invalid := false
	var renderEnd int64
	hasRenderEnd := false
	for cursor.UnixMilli() <= endTime.UnixMilli() {
		if err := db.spend(dayStep); err != nil {
			return err
		}
		if !invalid {
			renderEnd = endTime.UnixMilli()
			hasRenderEnd = true
		}
		var err error
		invalid, err = db.isInvalidDate(cursor)
		if err != nil {
			return err
		}
		if invalid {
			endTime = addDays(endTime, 1)
			if endTime.UnixMilli() > maxEndTime {
				return perr.Of("gantt", perr.New("Failed to find a valid date that was not excluded by `excludes` after 10,000 iterations.", core.ErrSemantic))
			}
		}
		cursor = addDays(cursor, 1)
	}
	task.EndTime = endTime
	task.HasRenderEnd = hasRenderEnd
	if hasRenderEnd {
		task.RenderEndTime = time.UnixMilli(renderEnd).In(db.loc)
	}
	return nil
}
