// Package types defines internal types and helpers shared by the built-in
// diagram types.
package types

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/draw"
	"github.com/elvis972602/pele-go/internal/link"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Detected pairs a DiagramType with its MermaidType.
type Detected struct {
	Type        core.DiagramType
	MermaidType core.MermaidType
}

// ConfigGet returns the value for key in cfg (safe on nil cfg).
func ConfigGet(cfg core.Config, key string) (any, bool) {
	if cfg == nil {
		return nil, false
	}
	return cfg.Get(key)
}

// ConfigRecord returns a nested Config map if cfg[key] is one.
func ConfigRecord(cfg core.Config, key string) core.Config {
	if cfg == nil {
		return nil
	}
	v, ok := cfg.Get(key)
	if !ok {
		return nil
	}
	m, _ := v.(core.Config)
	return m
}

// ConfigString returns a string value if cfg[key] is a string.
func ConfigString(cfg core.Config, key string) (string, bool) {
	v, ok := ConfigGet(cfg, key)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// Truthy reports whether JavaScript takes v, a parsed YAML or JSON value, for true.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case int:
		return x != 0
	case string:
		return x != ""
	}
	return true
}

// ConfigNumber returns a float64 value if cfg[key] is a number.
func ConfigNumber(cfg core.Config, key string) (float64, bool) {
	v, ok := ConfigGet(cfg, key)
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

// ConfigBool returns a bool value if cfg[key] is a bool.
func ConfigBool(cfg core.Config, key string) (bool, bool) {
	v, ok := ConfigGet(cfg, key)
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// WithOrigin returns a copy of in that maps positions with origin.
func WithOrigin(in core.ParseInput, origin *srcpos.Origin) core.ParseInput {
	*link.Origin(&in) = origin
	return in
}

// OriginOf returns the origin set by WithOrigin, or nil.
func OriginOf(in core.ParseInput) *srcpos.Origin { return *link.Origin(&in) }

// WithDiagram sets the Diagram that renders parsed, and returns parsed.
func WithDiagram(parsed *core.Parsed, d *core.Diagram) *core.Parsed {
	*link.Diagram(parsed).(**core.Diagram) = d
	return parsed
}

// DiagramOf returns the Diagram set by WithDiagram, or nil.
func DiagramOf(parsed *core.Parsed) *core.Diagram {
	return *link.Diagram(parsed).(**core.Diagram)
}

// Lookup returns the Diagram that is registered for t, or nil, and the
// registered diagrams that have a Detect function.
func Lookup(r *core.Registry, t core.DiagramType) (*core.Diagram, []*core.Diagram) {
	diagram, extensions := link.Lookup(r, string(t))
	return diagram.(*core.Diagram), extensions.([]*core.Diagram)
}

// WithState returns a copy of in that uses state. The resolvers in Options are
// wrapped to cache their results in state. A resolver that replaces one of them
// is not cached there.
func WithState(in core.RenderInput, state *draw.State) core.RenderInput {
	*link.State(&in) = state
	if icons := in.Options.Icons; icons != nil {
		in.Options.Icons = func(name string) string {
			return state.Icons.Get(name, func() string { return icons(name) })
		}
	}
	if math := in.Options.Math; math != nil {
		in.Options.Math = func(tex string, size float64) *core.MathMarkup {
			return state.Math.Get(draw.Formula{TeX: tex, Size: size}, func() any { return math(tex, size) }).(*core.MathMarkup)
		}
	}
	return in
}

// StateOf returns the state set by WithState, or nil.
func StateOf(in core.RenderInput) *draw.State { return *link.State(&in) }

// RenderContext is the state of a single call of a built-in Render function.
type RenderContext struct {
	WantScene bool
	// Options.Icons is the same as Icons, which accepts encoded names.
	Options    core.Options
	Responsive bool
	Palette    core.Palette
	Icons      core.IconResolver
	Math       core.MathResolver
	mathMuted  bool
}

// IconMarkup resolves an icon for the active render.
func (rc *RenderContext) IconMarkup(name string) string {
	if rc == nil || rc.Icons == nil {
		return ""
	}
	return rc.Icons(name)
}

// MathActive reports whether math typesetting is active in this render context.
func (rc *RenderContext) MathActive() bool {
	return rc != nil && rc.Math != nil && !rc.mathMuted
}

// TypesetMath resolves a TeX formula in this render context.
func (rc *RenderContext) TypesetMath(tex string, size float64) *core.MathMarkup {
	if !rc.MathActive() {
		return nil
	}
	return rc.Math(tex, size)
}

// WithoutMath runs fn with math disabled (used for diagram titles).
func (rc *RenderContext) WithoutMath(fn func()) {
	if rc == nil || rc.Math == nil || rc.mathMuted {
		fn()
		return
	}
	rc.mathMuted = true
	defer func() { rc.mathMuted = false }()
	fn()
}
