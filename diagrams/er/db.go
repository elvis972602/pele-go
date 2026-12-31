package er

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

func labelType(t string) string {
	if t == "markdown" || t == "string" || t == "text" {
		return t
	}
	return "markdown"
}

// Model is a parsed entity relationship diagram.
//
// It corresponds to ErModel and ErDb in upstream Pele.
type Model struct {
	Direction     string
	Entities      *core.Map[string, *ErEntity]
	Relationships []ErRelationship
	Classes       *core.Map[string, *ErClassDef]
	Subgraphs     []*ErSubgraph
	Title         string
	HasTitle      bool
	AccTitle      string
	AccDescr      string

	subgraphLookup *core.Map[string, *ErSubgraph]
	claimed        map[string]bool
}

// newModel creates an empty Model.
func newModel() *Model {
	return &Model{
		Direction:      "TB",
		Entities:       core.NewMap[string, *ErEntity](),
		Classes:        core.NewMap[string, *ErClassDef](),
		subgraphLookup: core.NewMap[string, *ErSubgraph](),
		claimed:        make(map[string]bool),
	}
}

func (db *Model) addEntity(name, alias string) *ErEntity {
	entity, ok := db.Entities.Get(name)
	if !ok {
		entity = &ErEntity{
			ID:         fmt.Sprintf("entity-%s-%d", name, db.Entities.Len()),
			Label:      name,
			Alias:      alias,
			CSSClasses: "default",
		}
		db.Entities.Set(name, entity)
	} else if entity.Alias == "" && alias != "" {
		entity.Alias = alias
	}
	return entity
}

// addAttributes appends attributes built back-to-front by the grammar.
func (db *Model) addAttributes(name string, attributes []parsedAttribute) {
	entity := db.addEntity(name, "")
	for i := len(attributes) - 1; i >= 0; i-- {
		a := attributes[i]
		keys := a.Keys
		if keys == nil {
			keys = []string{}
		}
		entity.Attributes = append(entity.Attributes, ErAttribute{
			Type:    a.Type,
			Name:    a.Name,
			Keys:    keys,
			Comment: a.Comment,
		})
	}
}

func (db *Model) addRelationship(entA, roleA, entB string, spec RelSpec) {
	entityA := entA
	if !db.subgraphLookup.Has(entA) {
		entityA = db.addEntity(entA, "").ID
	}
	entityB := entB
	if !db.subgraphLookup.Has(entB) {
		entityB = db.addEntity(entB, "").ID
	}
	db.Relationships = append(db.Relationships, ErRelationship{
		EntityA: entityA,
		RoleA:   roleA,
		EntityB: entityB,
		RelSpec: spec,
	})
}

func (db *Model) setDirection(dir string) {
	db.Direction = dir
}

func (db *Model) addCSSStyles(ids []string, styles []string) {
	if len(styles) == 0 {
		return
	}
	for _, id := range ids {
		if entity, ok := db.Entities.Get(id); ok {
			entity.CSSStyles = append(entity.CSSStyles, styles...)
		}
		if sub, ok := db.subgraphLookup.Get(id); ok {
			sub.CSSStyles = append(sub.CSSStyles, styles...)
		}
	}
}

func (db *Model) addClass(ids []string, styles []string) {
	for _, id := range ids {
		def, ok := db.Classes.Get(id)
		if !ok {
			def = &ErClassDef{ID: id}
			db.Classes.Set(id, def)
		}
		if len(styles) == 0 {
			continue
		}
		for _, s := range styles {
			if strings.Contains(s, "color") {
				def.TextStyles = append(def.TextStyles, strings.Replace(s, "fill", "bgFill", 1))
			}
			def.Styles = append(def.Styles, s)
		}
	}
}

func (db *Model) setClass(ids []string, classNames []string) {
	for _, id := range ids {
		if entity, ok := db.Entities.Get(id); ok {
			for _, name := range classNames {
				entity.CSSClasses += " " + name
			}
		}
		if sub, ok := db.subgraphLookup.Get(id); ok {
			sub.Classes = append(sub.Classes, classNames...)
		}
	}
}

func (db *Model) addSubGraph(idText string, list []docItem, titleText, titleType string) string {
	id := jsstr.Trim(idText)
	seen := make(map[string]bool)
	var nodes []string
	dir := ""
	for _, item := range list {
		if item.IsDir {
			dir = item.Dir
			continue
		}
		trimmed := jsstr.Trim(item.Text)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		if !db.claimed[item.Text] {
			nodes = append(nodes, item.Text)
		}
	}
	for _, node := range nodes {
		db.claimed[node] = true
	}
	sub := &ErSubgraph{
		ID:        id,
		Nodes:     nodes,
		Title:     jsstr.Trim(titleText),
		Dir:       dir,
		LabelType: labelType(titleType),
	}
	db.Subgraphs = append(db.Subgraphs, sub)
	db.subgraphLookup.Set(id, sub)
	return id
}

var reAccDescrNL = jsstr.Regexp(`\n[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)

func (db *Model) setAccTitle(text string) {
	db.AccTitle = jsstr.TrimStart(text)
}

func (db *Model) setAccDescription(text string) {
	db.AccDescr = reAccDescrNL.ReplaceAllString(text, "\n")
}
