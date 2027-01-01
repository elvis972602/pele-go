package core

import (
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Registry is a set of diagram types. Options.Registry selects the registry that
// is used to detect and parse a diagram.
//
// The zero value is an empty registry. A Registry is safe for concurrent use and
// must not be copied after first use.
type Registry struct {
	mu       sync.RWMutex
	diagrams map[DiagramType]*Diagram
	// extensions contains the registered diagrams that have a Detect function,
	// in order of registration. The slice is replaced and never modified.
	extensions []*Diagram
}

var defaultRegistry Registry

// DefaultRegistry returns the registry that is used if Options.Registry is not
// set.
func DefaultRegistry() *Registry { return &defaultRegistry }

// NewRegistry returns a registry that contains the given diagram types. It
// panics in the same cases as Registry.Register.
func NewRegistry(list ...*Diagram) *Registry {
	r := new(Registry)
	r.Register(list...)
	return r
}

// Register adds diagram types to r. It replaces types that are already
// registered. Later changes to a Diagram do not affect the registered type.
//
// Register panics if Type, Parse or Render is not set, or if Detect is not set
// for a type that is not built in.
func (r *Registry) Register(list ...*Diagram) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range list {
		if d == nil {
			panic("pele: Register of a nil diagram")
		}
		if d.Type == "" || d.Parse == nil || d.Render == nil {
			panic(fmt.Sprintf("pele: diagram %q needs a Type, Parse and Render", d.Type))
		}
		if d.Detect == nil && !builtIn(d.Type) {
			panic(fmt.Sprintf("pele: diagram %q is not a built-in type and needs a Detect function", d.Type))
		}
		own := *d
		if r.diagrams == nil {
			r.diagrams = make(map[DiagramType]*Diagram)
		}
		r.diagrams[d.Type] = &own
		same := func(e *Diagram) bool { return e.Type == own.Type }
		next := slices.Clone(r.extensions)
		if i := slices.IndexFunc(next, same); own.Detect == nil {
			next = slices.DeleteFunc(next, same)
		} else if i >= 0 {
			next[i] = &own
		} else {
			next = append(next, &own)
		}
		r.extensions = next
	}
}

// Registered reports whether a diagram type is registered.
func (r *Registry) Registered(t DiagramType) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.diagrams[t] != nil
}

// Types returns the registered diagram types in alphabetical order.
func (r *Registry) Types() []DiagramType {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Sorted(maps.Keys(r.diagrams))
}

func (r *Registry) lookup(t DiagramType) (*Diagram, []*Diagram) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.diagrams[t], r.extensions
}

// builtIn reports whether t has built-in keywords.
func builtIn(t DiagramType) bool {
	switch t {
	case TypeFlowchart, TypeSequence, TypeClass, TypeState, TypeER, TypePie,
		TypeGantt, TypeGitGraph, TypeMindmap, TypeTimeline, TypeJourney,
		TypeXYChart, TypeQuadrantChart, TypeRequirement, TypeC4, TypeSankey,
		TypeBlock, TypePacket, TypeKanban, TypeArchitecture, TypeRadar,
		TypeTreemap, TypeInfo, TypeAgentflow, TypeUsecase, TypeRailroad,
		TypeTreeView, TypeVenn, TypeCynefin, TypeWardley, TypeSwimlane,
		TypeIshikawa, TypeEventmodeling:
		return true
	}
	return false
}
