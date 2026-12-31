package requirement

import (
	"slices"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
)

const (
	reqRequirement            = "Requirement"
	reqFunctionalRequirement  = "Functional Requirement"
	reqInterfaceRequirement   = "Interface Requirement"
	reqPerformanceRequirement = "Performance Requirement"
	reqPhysicalRequirement    = "Physical Requirement"
	reqDesignConstraint       = "Design Constraint"

	riskLow = "Low"
	riskMed = "Medium"
	riskHi  = "High"

	verifyAnalysis      = "Analysis"
	verifyDemonstration = "Demonstration"
	verifyInspection    = "Inspection"
	verifyTest          = "Test"

	relContains  = "contains"
	relCopies    = "copies"
	relDerives   = "derives"
	relSatisfies = "satisfies"
	relVerifies  = "verifies"
	relRefines   = "refines"
	relTraces    = "traces"

	maxStyleCopies = 1_000_000
)

var (
	reLeadingWS  = jsstr.Regexp(`^\s+`)
	reNLIndentWS = jsstr.Regexp(`\n\s+`)
)

// Model is a parsed requirement diagram.
//
// It corresponds to RequirementModel and RequirementDb in upstream Pele.
type Model struct {
	Direction    string
	Requirements *core.Map[string, *Requirement]
	Elements     *core.Map[string, *RequirementElement]
	Relations    []Relation
	Classes      *core.Map[string, *RequirementClass]
	Title        string
	HasTitle     bool
	AccTitle     string
	AccDescr     string

	newID           string
	newText         string
	newRisk         string
	newVerifyMethod string
	newElementType  string
	newDocRef       string
	styleCopies     int
}

// newModel returns an empty Model.
func newModel() *Model {
	return &Model{
		Direction:    "TB",
		Requirements: core.NewMap[string, *Requirement](),
		Elements:     core.NewMap[string, *RequirementElement](),
		Classes:      core.NewMap[string, *RequirementClass](),
	}
}

func (db *Model) copyStyles(target *[]string, styles []string) {
	db.styleCopies += len(styles)
	if db.styleCopies > maxStyleCopies {
		perr.Throw(perr.Of("requirement", perr.New("Requirement diagram applies too many style declarations.", core.ErrLimit)))
	}
	*target = append(*target, styles...)
}

func (db *Model) setDirection(dir string) {
	db.Direction = dir
}

func (db *Model) addRequirement(name, typ string) *Requirement {
	req, ok := db.Requirements.Get(name)
	if !ok {
		req = &Requirement{
			Name:          name,
			Type:          typ,
			RequirementID: db.newID,
			Text:          db.newText,
			Risk:          db.newRisk,
			VerifyMethod:  db.newVerifyMethod,
			Classes:       []string{"default"},
		}
		db.Requirements.Set(name, req)
	}
	db.newID = ""
	db.newText = ""
	db.newRisk = ""
	db.newVerifyMethod = ""
	return req
}

func (db *Model) setNewReqID(id string)          { db.newID = id }
func (db *Model) setNewReqText(text string)      { db.newText = text }
func (db *Model) setNewReqRisk(risk string)      { db.newRisk = risk }
func (db *Model) setNewReqVerifyMethod(m string) { db.newVerifyMethod = m }
func (db *Model) setNewElementType(typ string)   { db.newElementType = typ }
func (db *Model) setNewElementDocRef(ref string) { db.newDocRef = ref }

func (db *Model) addElement(name string) *RequirementElement {
	el, ok := db.Elements.Get(name)
	if !ok {
		el = &RequirementElement{
			Name:    name,
			Type:    db.newElementType,
			DocRef:  db.newDocRef,
			Classes: []string{"default"},
		}
		db.Elements.Set(name, el)
	}
	db.newElementType = ""
	db.newDocRef = ""
	return el
}

func (db *Model) addRelationship(typ, src, dst string) {
	db.Relations = append(db.Relations, Relation{Type: typ, Src: src, Dst: dst})
}

func (db *Model) setNodeCSS(id string, fn func(styles *[]string, classes *[]string)) bool {
	if req, ok := db.Requirements.Get(id); ok {
		fn(&req.CSSStyles, &req.Classes)
		return true
	}
	if el, ok := db.Elements.Get(id); ok {
		fn(&el.CSSStyles, &el.Classes)
		return true
	}
	return false
}

func (db *Model) setCSSStyle(ids, styles []string) {
	for _, id := range ids {
		if len(styles) == 0 {
			return
		}
		ok := db.setNodeCSS(id, func(cssStyles *[]string, _ *[]string) {
			for _, s := range styles {
				if strings.ContainsRune(s, ',') {
					db.copyStyles(cssStyles, strings.Split(s, ","))
				} else {
					db.copyStyles(cssStyles, []string{s})
				}
			}
		})
		if !ok {
			return
		}
	}
}

func (db *Model) setClass(ids, classNames []string) {
	for _, id := range ids {
		db.setNodeCSS(id, func(cssStyles *[]string, classes *[]string) {
			for _, name := range classNames {
				*classes = append(*classes, name)
				if sc, ok := db.Classes.Get(name); ok && len(sc.Styles) > 0 {
					db.copyStyles(cssStyles, sc.Styles)
				}
			}
		})
	}
}

func (db *Model) defineClass(ids, style []string) {
	for _, id := range ids {
		sc, ok := db.Classes.Get(id)
		if !ok {
			sc = &RequirementClass{ID: id}
			db.Classes.Set(id, sc)
		}
		for _, s := range style {
			if strings.Contains(s, "color") {
				sc.TextStyles = append(sc.TextStyles, strings.Replace(s, "fill", "bgFill", 1))
			}
			sc.Styles = append(sc.Styles, s)
		}
		var split []string
		for _, s := range style {
			split = append(split, strings.Split(s, ",")...)
		}
		for _, e := range db.Requirements.Entries() {
			req := e.Value
			if slices.Contains(req.Classes, id) {
				db.copyStyles(&req.CSSStyles, split)
			}
		}
		for _, e := range db.Elements.Entries() {
			el := e.Value
			if slices.Contains(el.Classes, id) {
				db.copyStyles(&el.CSSStyles, split)
			}
		}
	}
}

func (db *Model) setAccTitle(text string) {
	db.AccTitle = reLeadingWS.ReplaceAllString(text, "")
}

func (db *Model) setAccDescription(text string) {
	db.AccDescr = reNLIndentWS.ReplaceAllString(text, "\n")
}
