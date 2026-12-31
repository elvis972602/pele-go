package journey

import (
	"sort"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

// Task is a user journey task.
type Task struct {
	Task    string
	Score   float64
	People  []string
	Section string
}

// Model is a parsed user journey.
//
// It corresponds to JourneyModel and JourneyDb in upstream Pele.
type Model struct {
	Title          string
	AccTitle       string
	AccDescr       string
	Sections       []string
	Tasks          []Task
	currentSection string
}

// newModel creates an empty journey model.
func newModel() *Model {
	return &Model{}
}

var (
	reLeadingWS = jsstr.Regexp(`^\s+`)
	reNewlineWS = jsstr.Regexp(`\n\s+`)
)

func (db *Model) setDiagramTitle(text string) { db.Title = text }
func (db *Model) setAccTitle(text string)     { db.AccTitle = reLeadingWS.ReplaceAllString(text, "") }
func (db *Model) setAccDescription(text string) {
	db.AccDescr = reNewlineWS.ReplaceAllString(text, "\n")
}

func (db *Model) addSection(text string) {
	db.currentSection = text
	db.Sections = append(db.Sections, text)
}

func (db *Model) addTask(task, data string) {
	pieces := strings.Split(data[1:], ":")
	var people []string
	if len(pieces) > 1 {
		raw := strings.Split(pieces[1], ",")
		people = make([]string, len(raw))
		for i, name := range raw {
			people[i] = jsstr.Trim(name)
		}
	}
	db.Tasks = append(db.Tasks, Task{
		Task:    task,
		Score:   jsstr.ToNumber(pieces[0]),
		People:  people,
		Section: db.currentSection,
	})
}

func journeyActors(tasks []Task) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, task := range tasks {
		for _, name := range task.People {
			if _, ok := seen[name]; !ok {
				seen[name] = struct{}{}
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}
