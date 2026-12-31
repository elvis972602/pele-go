package perr

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Unexpected keeps the grammar's token information separate from the
// formatted upstream message. Token lists use the parser's quoted names.
func Unexpected(origin *srcpos.Origin, typ core.DiagramType, src string, offset int, expected, found string) *core.Error {
	e := SyntaxError(origin, typ, src, offset, "Expecting "+expected+", got '"+found+"'", false)
	e.Found = found
	for _, name := range strings.Split(expected, ", ") {
		e.Expected = append(e.Expected, strings.Trim(name, "'"))
	}
	return e
}

// New creates a new error.
func New(message string, code core.ErrorCode) *core.Error {
	if code == "" {
		code = core.ErrSyntax
	}
	return &core.Error{Message: message, Code: code}
}

// Of sets the diagram type of err if it is not set.
func Of(typ core.DiagramType, err *core.Error) *core.Error {
	if err.Type == "" {
		err.Type = typ
	}
	return err
}

// SyntaxError creates a formatted syntax or lexical Error matching upstream Pele.
func SyntaxError(origin *srcpos.Origin, typ core.DiagramType, src string, offset int, detail string, lexical bool) *core.Error {
	loc := srcpos.Locate(origin, src, offset)
	var head, msg string
	if lexical {
		head = fmt.Sprintf("Lexical error on line %d. Unrecognized text.", loc.Line)
		msg = head + "\n" + loc.Snippet
	} else {
		head = fmt.Sprintf("Parse error on line %d:", loc.Line)
		msg = head + "\n" + loc.Snippet + "\n" + detail
	}
	return &core.Error{
		Message: msg,
		Code:    core.ErrSyntax,
		Type:    typ,
		Line:    loc.Line,
		Column:  loc.Column,
		Snippet: loc.Snippet,
	}
}

type panicBox struct {
	err *core.Error
}

// Throw panics with a typed *core.Error to be caught by Recover.
func Throw(err *core.Error) {
	panic(panicBox{err: err})
}

// ThrowRange throws a depth/limit error matching JS RangeError handling.
func ThrowRange() {
	Throw(New("Diagram is nested too deeply.", core.ErrLimit))
}

// Recover catches panics from Throw inside fn.
func Recover(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if box, ok := r.(panicBox); ok {
				err = box.err
				return
			}
			panic(r)
		}
	}()
	return fn()
}
