package class

import (
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

// ClassMember represents a parsed class attribute or method.
type ClassMember struct {
	ID         string
	MemberType string // "method" | "attribute"
	Visibility string // "#" | "+" | "~" | "-" | ""
	Classifier string // "$" | "*" | ""
	Parameters string
	ReturnType string
}

func isVisibility(ch byte) bool {
	return ch == '#' || ch == '+' || ch == '~' || ch == '-'
}

// newClassMember parses a raw member string matching upstream ClassMember.
func newClassMember(input, memberType string) *ClassMember {
	m := &ClassMember{MemberType: memberType}
	if memberType != "method" || !m.parseMethod(input) {
		m.parseAttribute(input)
	}
	if strings.HasPrefix(m.ID, " ") {
		m.ID = " " + jsstr.Trim(m.ID)
	} else {
		m.ID = jsstr.Trim(m.ID)
	}
	return m
}

func (m *ClassMember) parseMethod(input string) bool {
	n := len(input)
	for start := 0; start < n; {
		end := jsstr.LineEnd(input, start)
		closeIdx := end - 1
		for closeIdx > start && input[closeIdx] != ')' {
			closeIdx--
		}
		openIdx := closeIdx - 1
		for openIdx > start && input[openIdx] != '(' {
			openIdx--
		}
		if openIdx > start {
			first := input[start]
			visible := isVisibility(first) && openIdx > start+1
			if visible {
				m.Visibility = string(first)
			}
			idStart := start
			if visible {
				idStart = start + 1
			}
			m.ID = input[idStart:openIdx]
			m.Parameters = jsstr.Trim(input[openIdx+1 : closeIdx])
			rest := closeIdx + 1
			classifier := ""
			if rest < n {
				next := input[rest]
				if next == '$' || next == '*' {
					classifier = string(next)
					rest++
				} else {
					rest += jsstr.SpaceAt(input, rest)
				}
			}
			stop := jsstr.LineEnd(input, rest)
			m.ReturnType = jsstr.Trim(input[rest:stop])
			if classifier == "" && len(m.ReturnType) > 0 {
				last := m.ReturnType[len(m.ReturnType)-1]
				if last == '$' || last == '*' {
					classifier = string(last)
					m.ReturnType = m.ReturnType[:len(m.ReturnType)-1]
				}
			}
			m.Classifier = classifier
			return true
		}
		_, w := utf8.DecodeRuneInString(input[end:])
		start = end + max(1, w)
	}
	m.MemberType = "attribute"
	return false
}

func (m *ClassMember) parseAttribute(input string) {
	if len(input) > 0 && isVisibility(input[0]) {
		m.Visibility = string(input[0])
	}
	if len(input) > 0 {
		last := input[len(input)-1]
		if last == '$' || last == '*' {
			m.Classifier = string(last)
		}
	}
	start := 0
	if m.Visibility != "" {
		start = 1
	}
	end := len(input)
	if m.Classifier != "" {
		end--
	}
	if start > end {
		m.ID = ""
		return
	}
	m.ID = input[start:end]
}

// displayText returns the formatted display text of the member.
func (m *ClassMember) displayText() string {
	out := m.Visibility + common.ParseGenericTypes(m.ID)
	if m.MemberType == "method" {
		out += "(" + common.ParseGenericTypes(jsstr.Trim(m.Parameters)) + ")"
		if m.ReturnType != "" {
			out += " : " + common.ParseGenericTypes(m.ReturnType)
		}
	}
	return jsstr.Trim(out)
}
