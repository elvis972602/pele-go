package sequence

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/util"
)

// modelOptions configures sequence parsing behavior.
type modelOptions struct {
	Wrap         *bool
	SequenceWrap bool
}

var (
	reWrap           = jsstr.Regexp(`^:?wrap:`)
	reNowrap         = jsstr.Regexp(`^:?nowrap:`)
	reWrapPrefix     = jsstr.Regexp(`^:?(?:no)?wrap:`)
	reBoxFunction    = jsstr.Regexp(`^(?:rgba?|hsla?)\s*\(`)
	reLineTerminator = jsstr.Regexp("[\r\u2028\u2029]")
	reWord           = jsstr.Regexp(`^\w*`)
	reLeadWS         = jsstr.Regexp(`^\s+`)
	reNLWS           = jsstr.Regexp(`\n\s+`)
)

func seqFail(message string) {
	perr.Throw(perr.Of("sequence", perr.New(message, core.ErrSemantic)))
}

func extractWrap(raw string) *seqText {
	text := jsstr.Trim(raw)
	var wrap *bool
	if reWrap.MatchString(text) {
		t := true
		wrap = &t
	} else if reNowrap.MatchString(text) {
		f := false
		wrap = &f
	}
	if wrap != nil {
		text = jsstr.Trim(reWrapPrefix.ReplaceAllString(text, ""))
	}
	return &seqText{Text: text, Wrap: wrap}
}

func splitBox(str string) (string, string, bool) {
	if loc := reBoxFunction.FindStringIndex(str); loc != nil {
		closeIdx := strings.LastIndexByte(str, ')')
		if closeIdx >= loc[1] {
			if reLineTerminator.MatchString(str[loc[1]:]) {
				return "", "", false
			}
			return str[:closeIdx+1], str[closeIdx+1:], true
		}
	}
	if reLineTerminator.MatchString(str) {
		return "", "", false
	}
	word := reWord.FindString(str)
	return word, str[len(word):], true
}

func yamlValueToString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return jsstr.FormatNumber(x)
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func jsonEntries(v any) [][2]any {
	switch x := v.(type) {
	case string:
		runes := []rune(x)
		out := make([][2]any, len(runes))
		for i, ch := range runes {
			out[i] = [2]any{strconv.Itoa(i), string(ch)}
		}
		return out
	case map[string]any:
		out := make([][2]any, 0, len(x))
		for k, val := range x {
			out = append(out, [2]any{k, val})
		}
		return out
	case []any:
		out := make([][2]any, len(x))
		for i, val := range x {
			out[i] = [2]any{strconv.Itoa(i), val}
		}
		return out
	default:
		return nil
	}
}

// Model is a parsed sequence diagram.
//
// It corresponds to SequenceModel and SeqDb in upstream Pele.
type Model struct {
	Actors          *core.Map[string, *SeqActor]
	CreatedActors   *core.Map[string, int]
	DestroyedActors *core.Map[string, int]
	Boxes           []*SeqBox
	Messages        []*SeqMessage
	Notes           []*SeqNote
	Title           string
	HasTitle        bool
	AccTitle        string
	HasAccTitle     bool
	AccDescr        string
	HasAccDescr     bool

	prevActor     string
	currentBox    *SeqBox
	lastCreated   string
	lastDestroyed string
	wrapEnabled   *bool
	sequenceWrap  bool
	active        map[string]int
}

// newModel creates an empty Model.
func newModel(opts modelOptions) *Model {
	return &Model{
		Actors:          core.NewMap[string, *SeqActor](),
		CreatedActors:   core.NewMap[string, int](),
		DestroyedActors: core.NewMap[string, int](),
		wrapEnabled:     opts.Wrap,
		sequenceWrap:    opts.SequenceWrap,
		active:          make(map[string]int),
	}
}

func (db *Model) autoWrap() bool {
	if db.wrapEnabled != nil {
		return *db.wrapEnabled
	}
	return db.sequenceWrap
}

func (db *Model) setAccTitle(text string) {
	db.AccTitle = reLeadWS.ReplaceAllString(text, "")
	db.HasAccTitle = true
}

func (db *Model) setAccDescription(text string) {
	db.AccDescr = reNLWS.ReplaceAllString(text, "\n")
	db.HasAccDescr = true
}

func (db *Model) setDiagramTitle(text string) {
	db.Title = text
	db.HasTitle = true
}

func (db *Model) parseMessage(str string) *seqText {
	return extractWrap(str)
}

func (db *Model) parseBoxData(str string) *seqBoxData {
	c, t, ok := splitBox(str)
	color := "transparent"
	title := ""
	hasTitle := false
	if ok && jsstr.Trim(c) != "" {
		color = jsstr.Trim(c)
	}
	if ok && jsstr.Trim(t) != "" {
		title = jsstr.Trim(t)
		hasTitle = true
	}
	if !isCSSColor(color) {
		color = "transparent"
		title = jsstr.Trim(str)
		hasTitle = true
	}
	if !hasTitle {
		return &seqBoxData{Color: color}
	}
	st := extractWrap(title)
	return &seqBoxData{
		Text:    st.Text,
		HasText: st.Text != "",
		Color:   color,
		Wrap:    st.Wrap,
	}
}

func (db *Model) addBox(data *seqBoxData) {
	wrap := db.autoWrap()
	if data.Wrap != nil {
		wrap = *data.Wrap
	}
	box := &SeqBox{
		Name:    data.Text,
		HasName: data.HasText,
		Wrap:    wrap,
		Fill:    data.Color,
	}
	db.currentBox = box
	db.Boxes = append(db.Boxes, box)
}

func (db *Model) addActor(id, name string, description *seqText, typ string, metadata string, hasMeta bool) {
	assignedBox := db.currentBox
	var doc core.Config
	if hasMeta {
		src := metadata
		if strings.ContainsRune(src, '\n') {
			src = src + "\n"
		} else {
			src = "{\n" + src + "\n}"
		}
		parsed, err := util.ParseYaml(src)
		if err != nil {
			perr.Throw(perr.Of("sequence", perr.New(fmt.Sprintf(`Config of participant "%s" is not valid YAML. %s`, id, err.Error()), core.ErrSyntax)))
		}
		if m, ok := parsed.(core.Config); ok {
			doc = m
		}
	}
	if doc != nil {
		if dt, ok := doc.Get("type"); ok && dt != nil {
			typ = yamlValueToString(dt)
		}
		if da, ok := doc.Get("alias"); ok && da != nil {
			alias := yamlValueToString(da)
			if alias != "" && (description == nil || description.Text == name) {
				var w *bool
				if description != nil {
					w = description.Wrap
				}
				description = &seqText{Text: alias, Wrap: w}
			}
		}
	}

	if old, ok := db.Actors.Get(id); ok {
		if db.currentBox != nil && old.Box != nil && db.currentBox != old.Box {
			seqFail(fmt.Sprintf("A same participant should only be defined in one Box: %s can't be in '%s' and in '%s' at the same time.", old.Name, old.Box.Name, db.currentBox.Name))
		}
		if old.Box != nil {
			assignedBox = old.Box
		} else {
			assignedBox = db.currentBox
		}
		old.Box = assignedBox
		if name == old.Name && description == nil {
			return
		}
	}
	if description == nil || typ == "" {
		description = &seqText{Text: name}
	}
	wrap := db.autoWrap()
	if description.Wrap != nil {
		wrap = *description.Wrap
	}
	finalType := typ
	if finalType == "" {
		finalType = "participant"
	}
	db.Actors.Set(id, &SeqActor{
		Box:         assignedBox,
		Name:        name,
		Description: description.Text,
		Wrap:        wrap,
		PrevActor:   db.prevActor,
		Links:       core.NewMap[string, any](),
		Properties:  core.NewMap[string, any](),
		Type:        finalType,
	})
	if db.prevActor != "" {
		if prev, ok := db.Actors.Get(db.prevActor); ok {
			prev.NextActor = id
		}
	}
	if db.currentBox != nil {
		db.currentBox.ActorKeys = append(db.currentBox.ActorKeys, id)
	}
	db.prevActor = id
}

func (db *Model) addSignal(from string, hasFrom bool, to string, hasTo bool, msg *seqText, typ int, hasType bool, activate bool, centralConnection int) {
	if hasType && typ == lineActiveEnd {
		count := 0
		if hasFrom {
			count = db.active[from]
		}
		if count < 1 {
			seqFail(fmt.Sprintf("Trying to inactivate an inactive participant (%s)", from))
		}
		db.active[from] = count - 1
	} else if hasType && typ == lineActiveStart && hasFrom && from != "" {
		db.active[from]++
	}
	text := ""
	wrap := db.autoWrap()
	if msg != nil {
		text = msg.Text
		if msg.Wrap != nil {
			wrap = *msg.Wrap
		}
	}
	db.Messages = append(db.Messages, &SeqMessage{
		ID:                strconv.Itoa(len(db.Messages)),
		From:              from,
		HasFrom:           hasFrom,
		To:                to,
		HasTo:             hasTo,
		Message:           text,
		Wrap:              wrap,
		Type:              typ,
		HasType:           hasType,
		Activate:          activate,
		CentralConnection: centralConnection,
	})
}

func (db *Model) addNote(actors []string, placement int, msg *seqText) {
	wrap := db.autoWrap()
	if msg.Wrap != nil {
		wrap = *msg.Wrap
	}
	db.Notes = append(db.Notes, &SeqNote{
		Actor:     actors,
		Placement: placement,
		Message:   msg.Text,
		Wrap:      wrap,
	})
	from, to := "", ""
	if len(actors) == 1 {
		from, to = actors[0], actors[0]
	} else if len(actors) >= 2 {
		from, to = actors[0], actors[1]
	}
	db.Messages = append(db.Messages, &SeqMessage{
		ID:        strconv.Itoa(len(db.Messages)),
		From:      from,
		HasFrom:   true,
		To:        to,
		HasTo:     true,
		Message:   msg.Text,
		Wrap:      wrap,
		Type:      lineNote,
		HasType:   true,
		Placement: placement,
	})
}

func (db *Model) addLinks(actorID string, text *seqText) {
	actor, ok := db.Actors.Get(actorID)
	if !ok {
		return
	}
	var parsed any
	if err := json.Unmarshal([]byte(text.Text), &parsed); err != nil {
		return
	}
	for _, e := range jsonEntries(parsed) {
		actor.Links.Set(fmt.Sprint(e[0]), e[1])
	}
}

func (db *Model) addALink(actorID string, text *seqText) {
	actor, ok := db.Actors.Get(actorID)
	if !ok {
		return
	}
	sep := strings.IndexByte(text.Text, '@')
	if sep < 0 {
		return
	}
	keyEnd := sep - 1
	if keyEnd < 0 {
		keyEnd = 0
	}
	key := jsstr.Trim(text.Text[:keyEnd])
	val := jsstr.Trim(text.Text[sep+1:])
	actor.Links.Set(key, val)
}

func (db *Model) addProperties(actorID string, text *seqText) {
	actor, ok := db.Actors.Get(actorID)
	if !ok {
		return
	}
	var parsed any
	if err := json.Unmarshal([]byte(text.Text), &parsed); err != nil {
		return
	}
	for _, e := range jsonEntries(parsed) {
		actor.Properties.Set(fmt.Sprint(e[0]), e[1])
	}
}

func (db *Model) addDetails(actorID string, text *seqText) {
	if actor, ok := db.Actors.Get(actorID); ok {
		actor.Details = text.Text
	}
}

func (db *Model) apply(root seqItem) {
	var lists [][]seqItem
	var at []int
	item := &root
	for {
		if item != nil {
			if item.list != nil {
				lists = append(lists, item.list)
				at = append(at, 0)
			} else if item.stmt != nil {
				db.applyOne(item.stmt)
			}
		}
		depth := len(lists) - 1
		if depth < 0 {
			return
		}
		list := lists[depth]
		if at[depth] < len(list) {
			next := list[at[depth]]
			at[depth]++
			item = &next
		} else {
			lists = lists[:depth]
			at = at[:depth]
			item = nil
		}
	}
}

func (db *Model) applyOne(p *seqStatement) {
	actor := p.actor
	switch p.typ {
	case "sequenceIndex":
		db.Messages = append(db.Messages, &SeqMessage{
			ID: strconv.Itoa(len(db.Messages)),
			Numbering: &SeqNumbering{
				Start:    p.sequenceIndex,
				HasStart: p.hasSeqIndex,
				Step:     p.sequenceIndexStep,
				HasStep:  p.hasSeqStep,
				Visible:  p.sequenceVisible,
			},
			Type:    p.signalType,
			HasType: true,
		})
	case "addParticipant":
		db.addActor(actor, actor, p.description, p.draw, p.config, p.hasConfig)
	case "createParticipant":
		if db.Actors.Has(actor) {
			seqFail("It is not possible to have actors with the same id, even if one is destroyed before the next is created. Use 'AS' aliases to simulate the behavior")
		}
		db.lastCreated = actor
		db.addActor(actor, actor, p.description, p.draw, p.config, p.hasConfig)
		db.CreatedActors.Set(actor, len(db.Messages))
	case "destroyParticipant":
		db.lastDestroyed = actor
		db.DestroyedActors.Set(actor, len(db.Messages))
	case "activeStart", "activeEnd", "centralConnection", "centralConnectionReverse":
		db.addSignal(actor, true, "", false, nil, p.signalType, true, false, 0)
	case "addNote":
		db.addNote(p.actors, p.placement, p.text)
	case "addLinks":
		db.addLinks(actor, p.text)
	case "addALink":
		db.addALink(actor, p.text)
	case "addProperties":
		db.addProperties(actor, p.text)
	case "addDetails":
		db.addDetails(actor, p.text)
	case "addMessage":
		if db.lastCreated != "" {
			if p.to != db.lastCreated {
				seqFail(fmt.Sprintf("The created participant %s does not have an associated creating message after its declaration. Please check the sequence diagram.", db.lastCreated))
			}
			db.lastCreated = ""
		} else if db.lastDestroyed != "" {
			if p.to != db.lastDestroyed && p.from != db.lastDestroyed {
				seqFail(fmt.Sprintf("The destroyed participant %s does not have an associated destroying message after its declaration. Please check the sequence diagram.", db.lastDestroyed))
			}
			db.lastDestroyed = ""
		}
		db.addSignal(p.from, true, p.to, true, p.msg, p.signalType, true, p.activate, p.centralConnection)
	case "boxStart":
		db.addBox(p.boxData)
	case "boxEnd":
		db.currentBox = nil
	case "loopStart":
		db.addSignal("", false, "", false, p.loopText, p.signalType, true, false, 0)
	case "rectStart":
		db.addSignal("", false, "", false, p.color, p.signalType, true, false, 0)
	case "optStart":
		db.addSignal("", false, "", false, p.optText, p.signalType, true, false, 0)
	case "altStart", "else":
		db.addSignal("", false, "", false, p.altText, p.signalType, true, false, 0)
	case "parStart", "and":
		db.addSignal("", false, "", false, p.parText, p.signalType, true, false, 0)
	case "criticalStart":
		db.addSignal("", false, "", false, p.criticalText, p.signalType, true, false, 0)
	case "option":
		db.addSignal("", false, "", false, p.optionText, p.signalType, true, false, 0)
	case "breakStart":
		db.addSignal("", false, "", false, p.breakText, p.signalType, true, false, 0)
	case "loopEnd", "rectEnd", "optEnd", "altEnd", "parEnd", "criticalEnd", "breakEnd":
		db.addSignal("", false, "", false, nil, p.signalType, true, false, 0)
	}
}
