package usecase

import (
	"fmt"
	"slices"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

type draftLabel struct {
	text string
	typ  string
	span Span
}

type draftProperty struct {
	key       string
	value     any // string | bool
	span      Span
	keySpan   Span
	valueSpan Span
}

type named struct {
	id        string
	label     draftLabel
	span      Span
	generated bool
}

type draftElement struct {
	named
	kind       string // "actor" | "usecase"
	parent     *draftBoundary
	shape      string // "" | "ellipse" | "rect"
	metadata   []draftProperty
	stereotype string
	classes    []string
}

type draftBoundary struct {
	named
	classes []string
}

type draftJSON struct {
	id            string
	value         map[string]any
	propertyOrder map[string][]string
	span          Span
	classes       []string
}

type draftEndpoint struct {
	named
	declares bool
	classed  bool
}

type draftRelationship struct {
	source    draftEndpoint
	target    draftEndpoint
	span      Span
	id        string
	idSpan    Span
	hasIDSpan bool
	typ       string
	arrowType int
	label     *draftLabel
	minlen    int
}

type draftNote struct {
	target string
	span   Span
	label  draftLabel
}

type draftMetadata struct {
	target     string
	span       Span
	properties []draftProperty
	statement  *GraphStatement
}

type draftClassTarget struct {
	id   string
	span Span
}

type draftClassAssign struct {
	targets []draftClassTarget
	classes []string
}

type draftStyle struct {
	target string
	span   Span
	styles []string
}

type draftClassDef struct {
	ids    []string
	styles []string
}

type drafts struct {
	elements       []draftElement
	boundaries     []draftBoundary
	jsons          []*draftJSON
	relationships  []draftRelationship
	notes          []draftNote
	metadata       []draftMetadata
	classes        []draftClassAssign
	styles         []draftStyle
	classDefs      []draftClassDef
	direction      string
	accTitle       string
	accDescription string
}

type symbolOrigin struct {
	kind      string
	span      Span
	generated bool
	label     string
}

type elementState struct {
	named
	kind           string
	parent         *draftBoundary
	shape          string
	stereotype     string
	stereotypeSpan Span
	hasStereoSpan  bool
	classes        []string
	actorType      string
	icon           string
	business       bool
	hasBusiness    bool
}

type boundaryState struct {
	draftBoundary
	typ     string
	members []string
}

var reNLIndent = jsstr.Regexp(`\n\s+`)

func pushUnique(target *[]string, values []string) {
	if len(values) == 0 {
		return
	}
	seen := make(map[string]bool, len(*target))
	for _, v := range *target {
		seen[v] = true
	}
	for _, v := range values {
		if seen[v] {
			continue
		}
		seen[v] = true
		*target = append(*target, v)
	}
}

func inferKind(properties []draftProperty) string {
	possible := map[string]bool{"actor": true, "usecase": true, "boundary": true, "edge": true}
	for _, prop := range properties {
		switch prop.key {
		case "icon":
			clear(possible)
			possible["actor"] = true
		case "animate", "animation":
			clear(possible)
			possible["edge"] = true
		case "type":
			clear(possible)
			if s, ok := prop.value.(string); ok {
				if s == "rect" || s == "package" {
					possible["boundary"] = true
				} else if s == "normal" || s == "hollow" || s == "awesome" {
					possible["actor"] = true
				}
			}
		case "business":
			delete(possible, "boundary")
			delete(possible, "edge")
		default:
			return ""
		}
	}
	if len(possible) == 1 {
		for k := range possible {
			return k
		}
	}
	return ""
}

func resolveUsecase(src string, d *drafts, headerSpan Span, statements []GraphStatement, title string, hasTitle bool, origin *srcpos.Origin) *Model {
	model := emptyModel()
	actors := model.Actors
	useCases := model.UseCases
	systemBoundaries := model.SystemBoundaries
	symbols := make(map[string]symbolOrigin)
	elements := core.NewMap[string, *elementState]()
	boundaries := core.NewMap[string, *boundaryState]()
	edges := make(map[string]*Relationship)
	first := make(map[string]int)

	at := func(sp Span) string {
		return locationText(origin, src, sp[0], sp[1])
	}
	makeErr := func(msg string, sp Span) *core.Error {
		line, col := lineColumn(origin, src, sp[0])
		err := perr.New(msg, core.ErrSemantic)
		err.Type = "usecase"
		err.Line = line
		err.Column = col
		return err
	}
	fail := func(msg string, sp Span) {
		perr.Throw(makeErr(msg+" at "+at(sp), sp))
	}
	conflict := func(msg string, cur, prev Span, curLabel, prevLabel string, hasCur, hasPrev bool) {
		suffix := func(lbl string, has bool) string {
			if !has {
				return ""
			}
			return fmt.Sprintf(` (label "%s")`, lbl)
		}
		perr.Throw(makeErr(
			msg+" at "+at(cur)+suffix(curLabel, hasCur)+"; previous declaration at "+at(prev)+suffix(prevLabel, hasPrev),
			cur,
		))
	}
	invalid := func(id, kind string, prop draftProperty) {
		fail(fmt.Sprintf("Metadata property '%s' is invalid for %s '%s'", prop.key, kind, id), prop.keySpan)
	}
	mention := func(id string, offset int) {
		if prev, ok := first[id]; !ok || offset < prev {
			first[id] = offset
		}
	}
	register := func(n named, kind string) {
		symbols[n.id] = symbolOrigin{kind: kind, span: n.span, generated: n.generated, label: n.label.text}
	}
	claim := func(n named, kind string) {
		orig, ok := symbols[n.id]
		if !ok {
			return
		}
		if orig.kind != kind {
			conflict(fmt.Sprintf("ID '%s' is declared as both %s and %s", n.id, orig.kind, kind),
				n.span, orig.span, n.label.text, orig.label, n.generated, orig.generated)
		}
		if orig.generated || n.generated {
			conflict(fmt.Sprintf("Generated ID '%s' collides with another declaration", n.id),
				n.span, orig.span, n.label.text, orig.label, n.generated, orig.generated)
		}
	}
	unique := func(id, kind string, sp Span) {
		if prev, ok := symbols[id]; ok {
			conflict(fmt.Sprintf("ID '%s' is declared more than once (%s and %s)", id, prev.kind, kind),
				sp, prev.span, "", prev.label, false, prev.generated)
		}
		symbols[id] = symbolOrigin{kind: kind, span: sp}
	}

	actorProperty := func(st *elementState, prop draftProperty, replace bool) {
		switch prop.key {
		case "type":
			s, ok := prop.value.(string)
			if !ok || (s != "normal" && s != "hollow" && s != "awesome") {
				invalid(st.id, "actor", prop)
			}
			if !replace && st.actorType != "" && st.actorType != s {
				conflict(fmt.Sprintf("Actor '%s' has conflicting %s metadata", st.id, prop.key), prop.keySpan, st.span, "", "", false, false)
			}
			st.actorType = s
		case "icon":
			s, ok := prop.value.(string)
			if !ok {
				invalid(st.id, "actor", prop)
			}
			if !replace && st.icon != "" && st.icon != s {
				conflict(fmt.Sprintf("Actor '%s' has conflicting %s metadata", st.id, prop.key), prop.keySpan, st.span, "", "", false, false)
			}
			st.icon = s
		case "business":
			b, ok := prop.value.(bool)
			if !ok {
				invalid(st.id, "actor", prop)
			}
			if !replace && st.hasBusiness && st.business != b {
				conflict(fmt.Sprintf("Actor '%s' has conflicting %s metadata", st.id, prop.key), prop.keySpan, st.span, "", "", false, false)
			}
			st.business = b
			st.hasBusiness = true
		default:
			invalid(st.id, "actor", prop)
		}
	}

	elementMetadata := func(st *elementState, props []draftProperty, replace bool) {
		for _, prop := range props {
			if st.kind == "actor" {
				actorProperty(st, prop, replace)
			} else if prop.key == "business" {
				b, ok := prop.value.(bool)
				if !ok {
					invalid(st.id, "usecase", prop)
				}
				if !replace && st.hasBusiness && st.business != b {
					conflict(fmt.Sprintf("Use case '%s' has conflicting business metadata", st.id), prop.keySpan, st.span, "", "", false, false)
				}
				st.business = b
				st.hasBusiness = true
			} else {
				invalid(st.id, "usecase", prop)
			}
		}
	}

	publish := func(st *elementState) {
		if st.kind == "actor" {
			useCases.Delete(st.id)
			var styles []string
			if prev, ok := actors.Get(st.id); ok {
				styles = prev.Styles
			}
			typ := st.actorType
			if st.icon != "" {
				typ = "icon"
			} else if typ == "" {
				typ = "normal"
			}
			parentID := ""
			if st.parent != nil && st.parent.id != "" {
				parentID = st.parent.id
			}
			actors.Set(st.id, &Actor{
				ID:         st.id,
				Label:      st.label.text,
				LabelType:  st.label.typ,
				Business:   st.business,
				Classes:    slices.Clone(st.classes),
				Type:       typ,
				Icon:       st.icon,
				Stereotype: st.stereotype,
				ParentID:   parentID,
				Styles:     styles,
			})
		} else {
			actors.Delete(st.id)
			var styles []string
			if prev, ok := useCases.Get(st.id); ok {
				styles = prev.Styles
			}
			shape := st.shape
			if shape == "" {
				shape = "ellipse"
			}
			parentID := ""
			if st.parent != nil && st.parent.id != "" {
				parentID = st.parent.id
			}
			useCases.Set(st.id, &UseCase{
				ID:         st.id,
				Label:      st.label.text,
				LabelType:  st.label.typ,
				Business:   st.business,
				Classes:    slices.Clone(st.classes),
				Shape:      shape,
				Stereotype: st.stereotype,
				ParentID:   parentID,
				Styles:     styles,
			})
		}
	}

	declareElement := func(dr draftElement) {
		claim(dr.named, dr.kind)
		var par *draftBoundary
		if dr.parent != nil && dr.parent.id != "" {
			par = dr.parent
		}
		existing, ok := elements.Get(dr.id)
		if !ok {
			st := &elementState{
				named:          dr.named,
				kind:           dr.kind,
				classes:        slices.Clone(dr.classes),
				parent:         par,
				shape:          dr.shape,
				stereotype:     dr.stereotype,
				stereotypeSpan: dr.span,
				hasStereoSpan:  dr.stereotype != "",
			}
			elementMetadata(st, dr.metadata, false)
			elements.Set(dr.id, st)
			register(dr.named, dr.kind)
			return
		}
		if existing.label.text != dr.label.text || existing.label.typ != dr.label.typ {
			conflict(fmt.Sprintf("ID '%s' has conflicting labels", dr.id), dr.span, existing.span, "", "", false, false)
		}
		if dr.shape != "" && existing.shape != "" && dr.shape != existing.shape {
			conflict(fmt.Sprintf("Use case '%s' has conflicting shapes", dr.id), dr.span, existing.span, "", "", false, false)
		}
		if par != nil && existing.parent != nil && existing.parent.id != "" && par.id != existing.parent.id {
			conflict(fmt.Sprintf("Element '%s' belongs to more than one system boundary", dr.id), par.span, existing.parent.span, "", "", false, false)
		}
		if dr.stereotype != "" && existing.stereotype != "" && dr.stereotype != existing.stereotype {
			prevSpan := existing.span
			if existing.hasStereoSpan {
				prevSpan = existing.stereotypeSpan
			}
			conflict(fmt.Sprintf("Element '%s' has conflicting stereotypes", dr.id), dr.span, prevSpan, "", "", false, false)
		}
		if existing.shape == "" {
			existing.shape = dr.shape
		}
		if existing.parent == nil {
			existing.parent = dr.parent
		}
		if existing.stereotype == "" {
			existing.stereotype = dr.stereotype
		}
		if !existing.hasStereoSpan && dr.stereotype != "" {
			existing.stereotypeSpan = dr.span
			existing.hasStereoSpan = true
		}
		pushUnique(&existing.classes, dr.classes)
		elementMetadata(existing, dr.metadata, false)
	}

	declareBoundary := func(dr draftBoundary) {
		claim(dr.named, "boundary")
		if existing, ok := boundaries.Get(dr.id); ok {
			if existing.label.text != dr.label.text || existing.label.typ != dr.label.typ {
				conflict(fmt.Sprintf("Boundary '%s' has conflicting titles", dr.id), dr.span, existing.span, "", "", false, false)
			}
			pushUnique(&existing.classes, dr.classes)
			return
		}
		cp := dr
		cp.classes = slices.Clone(dr.classes)
		boundaries.Set(dr.id, &boundaryState{draftBoundary: cp})
		register(dr.named, "boundary")
	}

	resolveEndpoint := func(end draftEndpoint) string {
		if end.classed && !end.declares {
			fail(fmt.Sprintf("Relationship endpoint '%s' uses ::: without declaring the node", end.id), end.span)
		}
		if orig, ok := symbols[end.id]; ok {
			return orig.kind
		}
		elements.Set(end.id, &elementState{named: end.named, kind: "usecase", shape: "ellipse"})
		register(end.named, "usecase")
		mention(end.id, end.span[0])
		return "usecase"
	}

	stylable := func(id string, sp Span) (*[]string, *[]string) {
		orig, ok := symbols[id]
		if ok {
			switch orig.kind {
			case "actor":
				if a, ok := actors.Get(id); ok {
					return &a.Classes, &a.Styles
				}
			case "usecase":
				if u, ok := useCases.Get(id); ok {
					return &u.Classes, &u.Styles
				}
			case "boundary":
				if b, ok := systemBoundaries.Get(id); ok {
					return &b.Classes, &b.Styles
				}
			case "json":
				if j, ok := model.JsonNodes.Get(id); ok {
					return &j.Classes, &j.Styles
				}
			default:
				if e, ok := edges[id]; ok {
					return &e.Classes, &e.Styles
				}
			}
		}
		fail(fmt.Sprintf("Class/style target '%s' is unresolved or anonymous", id), sp)
		return nil, nil
	}

	type decl struct {
		offset int
		run    func()
	}
	var decls []decl
	for _, r := range d.relationships {
		mention(r.source.id, r.source.span[0])
		mention(r.target.id, r.target.span[0])
	}
	for i := range d.elements {
		el := d.elements[i]
		mention(el.id, el.span[0])
		decls = append(decls, decl{offset: el.span[0], run: func() { declareElement(el) }})
	}
	for i := range d.boundaries {
		b := d.boundaries[i]
		mention(b.id, b.span[0])
		decls = append(decls, decl{offset: b.span[0], run: func() { declareBoundary(b) }})
	}
	for _, j := range d.jsons {
		jj := j
		mention(jj.id, jj.span[0])
		decls = append(decls, decl{offset: jj.span[0], run: func() { unique(jj.id, "json", jj.span) }})
	}
	for _, r := range d.relationships {
		if r.id != "" && r.hasIDSpan {
			id, sp := r.id, r.idSpan
			decls = append(decls, decl{offset: sp[0], run: func() { unique(id, "edge", sp) }})
		}
	}
	slices.SortStableFunc(decls, func(a, b decl) int {
		if a.offset < b.offset {
			return -1
		}
		if a.offset > b.offset {
			return 1
		}
		return 0
	})
	for _, dc := range decls {
		dc.run()
	}

	sortByFirst := func(ids []string) {
		slices.SortStableFunc(ids, func(a, b string) int {
			fa, fb := first[a], first[b]
			if fa < fb {
				return -1
			}
			if fa > fb {
				return 1
			}
			return 0
		})
	}

	elemEntries := elements.Entries()
	elemIDs := make([]string, len(elemEntries))
	for i, e := range elemEntries {
		elemIDs[i] = e.Key
	}
	sortByFirst(elemIDs)
	for _, id := range elemIDs {
		st, _ := elements.Get(id)
		publish(st)
	}

	bEntries := boundaries.Entries()
	bIDs := make([]string, len(bEntries))
	for i, e := range bEntries {
		bIDs[i] = e.Key
	}
	sortByFirst(bIDs)
	for _, id := range bIDs {
		st, _ := boundaries.Get(id)
		systemBoundaries.Set(st.id, &SystemBoundary{
			ID:        st.id,
			Label:     st.label.text,
			LabelType: st.label.typ,
			Type:      "rect",
		})
	}

	jsonOrder := slices.Clone(d.jsons)
	slices.SortStableFunc(jsonOrder, func(a, b *draftJSON) int {
		fa, fb := first[a.id], first[b.id]
		if fa < fb {
			return -1
		}
		if fa > fb {
			return 1
		}
		return 0
	})
	for _, j := range jsonOrder {
		model.JsonNodes.Set(j.id, &UsecaseJsonNode{
			ID:            j.id,
			Value:         j.value,
			PropertyOrder: j.propertyOrder,
			Classes:       slices.Clone(j.classes),
		})
	}

	anonymous := 0
	for _, dr := range d.relationships {
		srcKind := resolveEndpoint(dr.source)
		dstKind := resolveEndpoint(dr.target)
		related := func(k string) bool { return k == "actor" || k == "usecase" || k == "json" }
		if !related(srcKind) {
			conflict(fmt.Sprintf("Relationship source '%s' cannot be %s", dr.source.id, srcKind),
				dr.source.span, symbols[dr.source.id].span, "", "", false, false)
		}
		if !related(dstKind) {
			conflict(fmt.Sprintf("Relationship target '%s' cannot be %s", dr.target.id, dstKind),
				dr.target.span, symbols[dr.target.id].span, "", "", false, false)
		}
		if (dr.typ == "include" || dr.typ == "extend") && (srcKind != "usecase" || dstKind != "usecase") {
			fail(dr.typ+" relationship requires use-case endpoints", dr.span)
		}
		if dr.typ == "generalization" && (srcKind == "json" || srcKind != dstKind) {
			fail("Generalization requires actor-to-actor or use-case-to-use-case endpoints", dr.span)
		}
		if dr.typ == "association" && (srcKind == "json" || dstKind == "json") && dr.arrowType > 2 {
			fail(fmt.Sprintf("JSON relationship '%s' to '%s' permits only point, reversed-point, or markerless solid association",
				dr.source.id, dr.target.id), dr.span)
		}
		id := dr.id
		if id == "" {
			id = fmt.Sprintf("edge-%d", anonymous)
			anonymous++
		}
		rel := &Relationship{
			ID:         id,
			ExplicitID: dr.id != "",
			Source:     dr.source.id,
			Target:     dr.target.id,
			Type:       dr.typ,
			ArrowType:  dr.arrowType,
			Minlen:     dr.minlen,
		}
		if dr.label != nil {
			rel.Label = dr.label.text
			rel.HasLabel = true
			rel.LabelType = dr.label.typ
		}
		model.Relationships = append(model.Relationships, rel)
		edges[id] = rel
	}

	declaredActors := make(map[string]*Actor, actors.Len())
	for _, e := range actors.Entries() {
		declaredActors[e.Key] = e.Value
	}
	declaredUseCases := make(map[string]*UseCase, useCases.Len())
	for _, e := range useCases.Entries() {
		declaredUseCases[e.Key] = e.Value
	}
	actors.Clear()
	useCases.Clear()
	elemEntries = elements.Entries()
	elemIDs = make([]string, len(elemEntries))
	for i, e := range elemEntries {
		elemIDs[i] = e.Key
	}
	sortByFirst(elemIDs)
	for _, id := range elemIDs {
		if a, ok := declaredActors[id]; ok {
			actors.Set(id, a)
		} else if u, ok := declaredUseCases[id]; ok {
			useCases.Set(id, u)
		} else {
			st, _ := elements.Get(id)
			publish(st)
		}
	}

	for _, md := range d.metadata {
		orig, ok := symbols[md.target]
		if !ok {
			inferred := inferKind(md.properties)
			msg := fmt.Sprintf("Metadata target '%s' is unresolved", md.target)
			if inferred != "" {
				msg += " (metadata implies " + inferred + ")"
			}
			fail(msg, md.span)
		}
		kind := orig.kind
		if kind == "actor" || kind == "usecase" {
			st, _ := elements.Get(md.target)
			elementMetadata(st, md.properties, true)
			continue
		}
		if kind == "edge" && md.statement != nil {
			md.statement.Kind = "edgeMetadata"
			md.statement.Edges = []EdgeOccurrence{{
				ID:        md.target,
				Span:      md.statement.Span,
				IDSpan:    md.span,
				HasIDSpan: true,
				Metadata:  md.statement.Metadata,
			}}
			md.statement.Nodes = nil
		}
		b, _ := boundaries.Get(md.target)
		e := edges[md.target]
		for _, prop := range md.properties {
			switch {
			case kind == "boundary" && b != nil && prop.key == "type":
				s, ok := prop.value.(string)
				if !ok || (s != "rect" && s != "package") {
					invalid(md.target, kind, prop)
				}
				b.typ = s
			case kind == "edge" && e != nil && prop.key == "animate":
				bv, ok := prop.value.(bool)
				if !ok {
					invalid(md.target, kind, prop)
				}
				e.Animate = bv
			case kind == "edge" && e != nil && prop.key == "animation":
				s, ok := prop.value.(string)
				if !ok || (s != "fast" && s != "slow") {
					invalid(md.target, kind, prop)
				}
				e.Animation = s
				e.Animate = true
			default:
				invalid(md.target, kind, prop)
			}
		}
	}
	for _, rel := range model.Relationships {
		if rel.Animation != "" {
			rel.Animate = true
		}
	}

	for _, e := range elements.Entries() {
		st := e.Value
		if st.kind == "actor" {
			if st.icon != "" && st.actorType != "" && st.actorType != "normal" {
				fail(fmt.Sprintf("Actor '%s' cannot combine icon with type '%s'", st.id, st.actorType), st.span)
			}
			if st.business && (st.icon != "" || st.actorType == "awesome") {
				fail(fmt.Sprintf("Business actor '%s' must use normal or hollow geometry", st.id), st.span)
			}
		} else if st.shape == "rect" && st.business {
			fail(fmt.Sprintf("Rectangular use case '%s' cannot be a business use case", st.id), st.span)
		}
		publish(st)
	}

	sortedElems := slices.Clone(d.elements)
	slices.SortStableFunc(sortedElems, func(a, b draftElement) int {
		if a.span[0] < b.span[0] {
			return -1
		}
		if a.span[0] > b.span[0] {
			return 1
		}
		return 0
	})
	for _, el := range sortedElems {
		if el.parent == nil || el.parent.id == "" {
			continue
		}
		st, _ := boundaries.Get(el.parent.id)
		if !slices.Contains(st.members, el.id) {
			st.members = append(st.members, el.id)
		}
	}
	for _, e := range boundaries.Entries() {
		st := e.Value
		b, _ := systemBoundaries.Get(st.id)
		if st.typ != "" {
			b.Type = st.typ
		} else {
			b.Type = "rect"
		}
		b.Members = st.members
		b.Classes = slices.Clone(st.classes)
	}

	for i, n := range d.notes {
		orig, ok := symbols[n.target]
		if !ok {
			fail(fmt.Sprintf("Note target '%s' is unresolved", n.target), n.span)
		}
		if orig.kind != "actor" && orig.kind != "usecase" {
			conflict(fmt.Sprintf("Note target '%s' must be an actor or use case, not %s", n.target, orig.kind),
				n.span, orig.span, "", "", false, false)
		}
		id := fmt.Sprintf("note-%d", i)
		model.Notes.Set(id, &UsecaseNote{
			ID:        id,
			Target:    n.target,
			Label:     n.label.text,
			LabelType: n.label.typ,
		})
	}

	for _, def := range d.classDefs {
		for _, id := range def.ids {
			model.ClassDefs.Set(id, &ClassDef{ID: id, Styles: slices.Clone(def.styles)})
		}
	}
	for _, assign := range d.classes {
		for _, t := range assign.targets {
			cls, _ := stylable(t.id, t.span)
			pushUnique(cls, assign.classes)
		}
	}
	for _, assign := range d.styles {
		_, styles := stylable(assign.target, assign.span)
		*styles = append(*styles, assign.styles...)
	}

	if d.direction != "" {
		model.Direction = d.direction
	}
	model.Title = title
	model.HasTitle = hasTitle
	model.AccTitle = d.accTitle
	model.AccDescription = d.accDescription
	model.AccDescr = reNLIndent.ReplaceAllString(d.accDescription, "\n")
	model.Source = src
	model.HeaderSpan = headerSpan
	model.Statements = statements
	return model
}
