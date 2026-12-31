package class

import (
	"slices"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/util"
)

const (
	lineTypeSolid  = 0
	lineTypeDotted = 1

	relNone        = -1
	relAggregation = 0
	relExtension   = 1
	relComposition = 2
	relDependency  = 3
	relLollipop    = 4

	domIDPrefix = "classId-"
)

var (
	reLeadingWS  = jsstr.Regexp(`^\s+`)
	reNLIndentWS = jsstr.Regexp(`\n\s+`)
)

func splitName(id string) (className, typ string) {
	at := strings.IndexByte(id, '~')
	if at <= 0 {
		return id, ""
	}
	end := strings.IndexByte(id[at+1:], '~')
	if end == -1 {
		return id[:at], id[at+1:]
	}
	return id[:at], id[at+1 : at+1+end]
}

func lookupID(id string) string {
	if len(id) > 0 && id[0] >= '0' && id[0] <= '9' {
		id = domIDPrefix + id
	}
	className, _ := splitName(id)
	return className
}

// Model is a parsed class diagram.
//
// It corresponds to ClassModel and ClassDb in upstream Pele.
type Model struct {
	Direction    string
	Classes      *core.Map[string, *ClassNode]
	Relations    []ClassRelation
	Notes        *core.Map[string, *ClassNote]
	Namespaces   *core.Map[string, *NamespaceNode]
	Interfaces   []ClassInterface
	StyleClasses *core.Map[string, *StyleClass]
	Title        string
	HasTitle     bool
	AccTitle     string
	AccDescr     string

	namespaceStack []string
	withCSSClass   map[string]map[*ClassNode]bool
}

// newModel creates an empty Model.
func newModel() *Model {
	return &Model{
		Direction:    "TB",
		Classes:      core.NewMap[string, *ClassNode](),
		Notes:        core.NewMap[string, *ClassNote](),
		Namespaces:   core.NewMap[string, *NamespaceNode](),
		StyleClasses: core.NewMap[string, *StyleClass](),
		withCSSClass: make(map[string]map[*ClassNode]bool),
	}
}

func (db *Model) addClass(id string) {
	className, typ := splitName(id)
	if db.Classes.Has(className) {
		return
	}
	node := &ClassNode{
		ID:         className,
		Type:       typ,
		Label:      className,
		CSSClasses: "default",
	}
	db.Classes.Set(className, node)
	db.tag(node, "default")
}

func (db *Model) tag(node *ClassNode, cssClass string) {
	m := db.withCSSClass[cssClass]
	if m == nil {
		m = make(map[*ClassNode]bool)
		db.withCSSClass[cssClass] = m
	}
	m[node] = true
}

func (db *Model) ensure(id string) *ClassNode {
	db.addClass(id)
	className, _ := splitName(id)
	n, _ := db.Classes.Get(className)
	return n
}

func (db *Model) setClassLabel(id, label string) {
	db.ensure(id).Label = label
}

func (db *Model) addRelation(rel ClassRelation) {
	t1, t2 := rel.Relation.Type1, rel.Relation.Type2
	if t1 == relLollipop && t2 == relNone {
		db.addClass(rel.ID2)
		rel.ID1 = db.addInterface(rel.ID1, rel.ID2)
	} else if t2 == relLollipop && t1 == relNone {
		db.addClass(rel.ID1)
		rel.ID2 = db.addInterface(rel.ID2, rel.ID1)
	} else {
		db.addClass(rel.ID1)
		db.addClass(rel.ID2)
	}
	rel.ID1, _ = splitName(rel.ID1)
	rel.ID2, _ = splitName(rel.ID2)
	rel.RelationTitle1 = jsstr.Trim(rel.RelationTitle1)
	rel.RelationTitle2 = jsstr.Trim(rel.RelationTitle2)
	db.Relations = append(db.Relations, rel)
}

func (db *Model) addInterface(label, classID string) string {
	id := "interface" + strconv.Itoa(len(db.Interfaces))
	db.Interfaces = append(db.Interfaces, ClassInterface{ID: id, Label: label, ClassID: classID})
	return id
}

func (db *Model) addAnnotation(className, annotation string) {
	db.ensure(className).Annotations = append(db.ensure(className).Annotations, annotation)
}

func (db *Model) addMember(className, member string) {
	node := db.ensure(className)
	t := jsstr.Trim(member)
	if strings.HasPrefix(t, "<<") && strings.HasSuffix(t, ">>") && len(t) >= 4 {
		node.Annotations = append(node.Annotations, t[2:len(t)-2])
	} else if strings.IndexByte(t, ')') > 0 {
		parsed := newClassMember(t, "method")
		if parsed.MemberType == "method" {
			node.Methods = append(node.Methods, parsed)
		} else {
			node.Members = append(node.Members, parsed)
		}
	} else if t != "" {
		node.Members = append(node.Members, newClassMember(t, "attribute"))
	}
}

func (db *Model) addMembers(className string, members []string) {
	slices.Reverse(members)
	for _, m := range members {
		db.addMember(className, m)
	}
}

func (db *Model) addNote(txt, className string) string {
	index := db.Notes.Len()
	id := "note" + strconv.Itoa(index)
	db.Notes.Set(id, &ClassNote{ID: id, Class: className, Text: txt, Index: index})
	return id
}

func (db *Model) cleanupLabel(label string) string {
	return jsstr.Trim(strings.TrimPrefix(label, ":"))
}

func (db *Model) setCSSClass(ids, className string) {
	for _, id := range strings.Split(ids, ",") {
		node, ok := db.Classes.Get(lookupID(id))
		if !ok {
			continue
		}
		node.CSSClasses += " " + className
		for _, word := range strings.Split(className, " ") {
			db.tag(node, word)
		}
	}
}

func (db *Model) defineClass(ids, style []string) {
	for _, id := range ids {
		sc, ok := db.StyleClasses.Get(id)
		if !ok {
			sc = &StyleClass{ID: id}
			db.StyleClasses.Set(id, sc)
		}
		for _, s := range style {
			if strings.Contains(s, "color") {
				sc.TextStyles = append(sc.TextStyles, strings.Replace(s, "fill", "bgFill", 1))
			}
			sc.Styles = append(sc.Styles, s)
		}
		tagged := db.withCSSClass[id]
		if len(tagged) == 0 {
			continue
		}
		var parts []string
		for _, s := range style {
			parts = append(parts, strings.Split(s, ",")...)
		}
		for node := range tagged {
			node.Styles = append(node.Styles, parts...)
		}
	}
}

func (db *Model) setTooltip(ids, tooltip string) {
	for _, id := range strings.Split(ids, ",") {
		cn, _ := splitName(id)
		if node, ok := db.Classes.Get(cn); ok {
			node.Tooltip = tooltip
		}
	}
}

func (db *Model) setLink(ids, link, target string) {
	u := jsstr.Trim(entity.DecodeEntities(link))
	for _, id := range strings.Split(ids, ",") {
		if node, ok := db.Classes.Get(lookupID(id)); ok {
			if u != "" {
				node.Link = util.SanitizeURL(u)
			} else {
				node.Link = ""
			}
			if target != "" {
				node.LinkTarget = target
			} else {
				node.LinkTarget = "_blank"
			}
		}
	}
	db.setCSSClass(ids, "clickable")
}

func (db *Model) setClickEvent(ids string) {
	for _, id := range strings.Split(ids, ",") {
		cn, _ := splitName(id)
		if node, ok := db.Classes.Get(cn); ok {
			node.HaveCallback = true
		}
	}
	db.setCSSClass(ids, "clickable")
}

func (db *Model) setDirection(dir string) { db.Direction = dir }

func (db *Model) setAccTitle(txt string) {
	db.AccTitle = reLeadingWS.ReplaceAllString(txt, "")
}

func (db *Model) setAccDescription(txt string) {
	db.AccDescr = reNLIndentWS.ReplaceAllString(txt, "\n")
}

func (db *Model) addNamespace(id, label string) string {
	prefix := ""
	if len(db.namespaceStack) > 0 {
		prefix = db.namespaceStack[len(db.namespaceStack)-1]
	}
	qualified := id
	if prefix != "" {
		qualified = prefix + "." + id
	}
	db.namespaceStack = append(db.namespaceStack, qualified)
	if existing, ok := db.Namespaces.Get(qualified); ok {
		existing.Explicit = true
		if label != "" {
			existing.Label = label
		}
		return qualified
	}
	parentID := prefix
	from := 0
	if prefix != "" {
		from = len(prefix) + 1
	}
	for {
		dot := strings.IndexByte(qualified[from:], '.')
		leaf := dot == -1
		current := qualified
		if !leaf {
			current = qualified[:from+dot]
		}
		node, ok := db.Namespaces.Get(current)
		if !ok {
			part := qualified[from:]
			if !leaf {
				part = qualified[from : from+dot]
			}
			lbl := part
			if leaf && label != "" {
				lbl = label
			}
			node = &NamespaceNode{
				ID:       current,
				Label:    lbl,
				Classes:  core.NewMap[string, *ClassNode](),
				Notes:    core.NewMap[string, *ClassNote](),
				Children: core.NewMap[string, *NamespaceNode](),
				Parent:   parentID,
				Explicit: leaf,
			}
			db.Namespaces.Set(current, node)
		} else if leaf {
			node.Explicit = true
		}
		if parentID != "" {
			if par, ok := db.Namespaces.Get(parentID); ok {
				if !par.Children.Has(current) {
					par.Children.Set(current, node)
				}
				if node.Parent == "" {
					node.Parent = parentID
				}
			}
		}
		if leaf {
			return qualified
		}
		parentID = current
		from = from + dot + 1
	}
}

func (db *Model) popNamespace() {
	if len(db.namespaceStack) > 0 {
		db.namespaceStack = db.namespaceStack[:len(db.namespaceStack)-1]
	}
}

func (db *Model) addClassesToNamespace(id string, classNames, noteNames []string) {
	ns, ok := db.Namespaces.Get(id)
	if !ok {
		return
	}
	for _, name := range classNames {
		cn, _ := splitName(name)
		node, ok := db.Classes.Get(cn)
		if !ok {
			continue
		}
		node.Parent = id
		ns.Classes.Set(cn, node)
	}
	for _, name := range noteNames {
		note, ok := db.Notes.Get(name)
		if !ok {
			continue
		}
		note.Parent = id
		ns.Notes.Set(name, note)
	}
}

func (db *Model) setCSSStyle(id string, styles []string) {
	node, ok := db.Classes.Get(id)
	if !ok || len(styles) == 0 {
		return
	}
	for _, s := range styles {
		node.Styles = append(node.Styles, strings.Split(s, ",")...)
	}
}
