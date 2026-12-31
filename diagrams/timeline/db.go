package timeline

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
)

// Period is one time period and its events.
type Period struct {
	Text   string
	Events []string
	// The section this period belongs to, or "" if it precedes every section.
	Section string
	// Index into Sections of that section, -1 before the first one.
	SectionIndex int
}

// Model is a parsed timeline.
//
// It corresponds to TimelineModel and TimelineDb in upstream Pele.
type Model struct {
	Title          string
	AccTitle       string
	AccDescr       string
	Direction      string // "LR" or "TD"
	Sections       []string
	Periods        []*Period
	currentSection string
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

// newModel constructs an empty timeline Model.
func newModel() *Model {
	return &Model{Direction: "LR"}
}

func (db *Model) setDiagramTitle(text string) {
	db.Title = text
}

func (db *Model) setAccTitle(text string) {
	db.AccTitle = reLeadWS.ReplaceAllString(text, "")
}

func (db *Model) setAccDescription(text string) {
	db.AccDescr = reLineLead.ReplaceAllString(text, "\n")
}

func (db *Model) setDirection(direction string) {
	db.Direction = direction
}

func (db *Model) addSection(text string) {
	db.currentSection = text
	db.Sections = append(db.Sections, text)
}

func (db *Model) addTask(period string, event string) {
	var events []string
	if event != "" {
		events = []string{event}
	}
	db.Periods = append(db.Periods, &Period{
		Text:         period,
		Events:       events,
		Section:      db.currentSection,
		SectionIndex: len(db.Sections) - 1,
	})
}

func (db *Model) addEvent(event string) {
	if len(db.Periods) == 0 {
		perr.Throw(perr.Of("timeline", perr.New("An event needs a time period before it.", core.ErrSemantic)))
	}
	period := db.Periods[len(db.Periods)-1]
	period.Events = append(period.Events, event)
}
