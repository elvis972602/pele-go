package gantt

import "time"

// Task represents a single Gantt chart task or vertical marker.
type Task struct {
	ID            string
	Task          string
	Section       string
	StartTime     time.Time
	HasStart      bool
	EndTime       time.Time
	HasEnd        bool
	RenderEndTime time.Time
	HasRenderEnd  bool
	ManualEndTime bool
	Processed     bool
	Active        bool
	Done          bool
	Crit          bool
	Milestone     bool
	Vert          bool
	Order         int
	Classes       []string
	PrevTaskID    string
	HasPrev       bool
	RawData       string
	RawStart      string
	HasRawStart   bool
	RawEnd        string
}

// Model is a parsed gantt chart.
//
// It corresponds to GanttModel and GanttDb in upstream Pele.
type Model struct {
	Title             string
	AccTitle          string
	AccDescr          string
	DateFormat        string
	AxisFormat        string
	TickInterval      string
	TodayMarker       string
	Includes          []string
	Excludes          []string
	InclusiveEndDates bool
	TopAxis           bool
	DisplayMode       string
	Weekday           string
	Weekend           string
	Sections          []string
	Links             map[string]string
	Tasks             []*Task

	byID           map[string]*Task
	currentSection string
	taskCount      int
	lastOrder      int
	lastTaskID     string
	hasLastTaskID  bool
	now            time.Time
	loc            *time.Location
	work           int64
	includeSet     map[string]struct{}
	excludeSet     map[string]struct{}
	excludedDays   [7]bool
	datedTokens    bool
}

// toSchedule returns a copy whose tasks get their dates, which go by the time
// of the render. The parsed model stays as it is, as it can be rendered
// several times at once.
func (db *Model) toSchedule() *Model {
	c := *db
	c.Tasks = make([]*Task, len(db.Tasks))
	c.byID = make(map[string]*Task, len(db.byID))
	for i, t := range db.Tasks {
		own := *t
		c.Tasks[i] = &own
		c.byID[own.ID] = &own
	}
	return &c
}

// newModel creates a new empty Gantt model.
func newModel() *Model {
	return &Model{
		Weekend: "saturday",
		Links:   make(map[string]string),
		byID:    make(map[string]*Task),
	}
}
