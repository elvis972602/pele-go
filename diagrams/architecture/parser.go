package architecture

import (
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const (
	tokHeader = iota
	tokJunction
	tokService
	tokColumn
	tokGroup
	tokAlign
	tokRow
	tokDashes
	tokIn
	tokColon
	tokDash
	tokDirection
	tokArrowGroup
	tokInto
	tokAccDescr
	tokAccTitle
	tokTitle
	tokString
	tokID
	tokNewline
	tokWhitespace
	tokYAML
	tokDirective
	tokComment
	tokIcon
	tokLabel
)

var (
	archID = &common.TokenType{
		Name:    "ID",
		Pattern: jsstr.Regexp(`^[\w]([-\w]*\w)?`),
	}
	archTokens []*common.TokenType
)

func archWord(text string) *common.TokenType {
	return &common.TokenType{
		Name:    text,
		Literal: text,
		Longer:  []*common.TokenType{archID},
	}
}

func init() {
	archTokens = []*common.TokenType{
		archWord("architecture-beta"),
		archWord("junction"),
		archWord("service"),
		archWord("column"),
		archWord("group"),
		archWord("align"),
		archWord("row"),
		{Name: "--", Literal: "--", Longer: []*common.TokenType{common.TokYAML}},
		archWord("in"),
		{Name: ":", Literal: ":"},
		{Name: "-", Literal: "-", Longer: []*common.TokenType{common.TokYAML}},
		{Name: "ARROW_DIRECTION", Pattern: jsstr.Regexp(`^(?:L|R|T|B)`), First: "LRTB"},
		{Name: "ARROW_GROUP", Literal: "{group}"},
		{Name: "ARROW_INTO", Pattern: jsstr.Regexp(`^(?:<|>)`), First: "<>"},
		common.TokAccDescr,
		common.TokAccTitle,
		common.TitleBefore(`[-\w]*\w`),
		common.TokString,
		archID,
		common.TokNewline,
		common.TokWhitespace,
		common.TokYAML,
		common.TokDirective,
		common.TokSingleLineComment,
		{Name: "ARCH_ICON", Pattern: jsstr.Regexp(`^\([\w-:]+\)`), First: "("},
		{Name: "ARCH_TITLE", Pattern: jsstr.Regexp(`^\[(?:"([^"\\]|\\.)*"|'([^'\\]|\\.)*'|[^\[\]\r\n]+)\]`), First: "["},
	}
}

type groupAst struct {
	ID    string
	Icon  string
	Title string
	In    string
	HasIn bool
}

type serviceAst struct {
	ID       string
	Icon     string
	IconText string
	Title    string
	In       string
	HasIn    bool
}

type junctionAst struct {
	ID    string
	In    string
	HasIn bool
}

type edgeAst struct {
	LhsID    string
	LhsGroup bool
	LhsDir   Side
	LhsInto  bool
	Title    string
	RhsInto  bool
	RhsDir   Side
	RhsID    string
	RhsGroup bool
}

type alignmentAst struct {
	Direction string
	Members   []string
}

type architectureAst struct {
	Title      string
	AccTitle   string
	AccDescr   string
	Groups     []groupAst
	Services   []serviceAst
	Junctions  []junctionAst
	Edges      []edgeAst
	Alignments []alignmentAst
}

var (
	reEscDQuote = jsstr.Regexp(`\\"`)
	reEscSQuote = jsstr.Regexp(`\\'`)
)

func labelValue(text string) string {
	result := jsstr.Trim(text[1 : len(text)-1])
	if result == `"` || result == `'` {
		return ""
	}
	if (strings.HasPrefix(result, `"`) && strings.HasSuffix(result, `"`)) ||
		(strings.HasPrefix(result, `'`) && strings.HasSuffix(result, `'`)) {
		result = result[1 : len(result)-1]
		result = reEscDQuote.ReplaceAllString(result, `"`)
		result = reEscSQuote.ReplaceAllString(result, `'`)
	}
	return jsstr.Trim(result)
}

// parseArchitecture parses an architecture-beta diagram source string.
func parseArchitecture(src string, origin *srcpos.Origin) *architectureAst {
	tokens, err := common.Tokenize(src, archTokens, "architecture", origin)
	if err != nil {
		if pe, ok := err.(*core.Error); ok {
			perr.Throw(pe)
		}
		perr.Throw(perr.Of("architecture", perr.New(err.Error(), core.ErrSyntax)))
	}
	r := common.NewReader(tokens, archTokens, "architecture", origin)
	ast := &architectureAst{}

	is := func(kind int) bool { return r.Kind() == kind }
	endOfLine := func() {
		if r.Kind() == -1 {
			return
		}
		if r.Kind() != tokNewline {
			r.Fail("a line break or the end of input")
		}
		for r.Kind() == tokNewline {
			r.I++
		}
	}

	for r.Kind() == tokNewline {
		r.I++
	}
	r.Expect(tokHeader)
	for r.Kind() != -1 {
		switch r.Kind() {
		case tokNewline:
			r.I++
			continue
		case tokAccDescr:
			ast.AccDescr = common.AccDescrValue(r.Take())
		case tokAccTitle:
			ast.AccTitle = common.AccTitleValue(r.Take())
		case tokTitle:
			ast.Title = common.TitleValue(r.Take())
		case tokGroup:
			r.I++
			group := groupAst{ID: r.Expect(tokID)}
			if is(tokIcon) {
				t := r.Take()
				group.Icon = t[1 : len(t)-1]
			}
			if is(tokLabel) {
				group.Title = labelValue(r.Take())
			}
			if r.Accept(tokIn) {
				group.In = r.Expect(tokID)
				group.HasIn = true
			}
			ast.Groups = append(ast.Groups, group)
		case tokService:
			r.I++
			service := serviceAst{ID: r.Expect(tokID)}
			if is(tokString) {
				service.IconText = common.StringValue(r.Take())
			} else if is(tokIcon) {
				t := r.Take()
				service.Icon = t[1 : len(t)-1]
			}
			if is(tokLabel) {
				service.Title = labelValue(r.Take())
			}
			if r.Accept(tokIn) {
				service.In = r.Expect(tokID)
				service.HasIn = true
			}
			ast.Services = append(ast.Services, service)
		case tokJunction:
			r.I++
			junction := junctionAst{ID: r.Expect(tokID)}
			if r.Accept(tokIn) {
				junction.In = r.Expect(tokID)
				junction.HasIn = true
			}
			ast.Junctions = append(ast.Junctions, junction)
		case tokID:
			lhsID := r.Take()
			lhsGroup := r.Accept(tokArrowGroup)
			r.Expect(tokColon)
			lhsDir := Side(r.Expect(tokDirection))
			lhsInto := r.Accept(tokInto)
			title := ""
			if !r.Accept(tokDashes) {
				if !is(tokDash) {
					r.Fail("'--' or '-'")
				}
				r.I++
				title = labelValue(r.Expect(tokLabel))
				r.Expect(tokDash)
			}
			rhsInto := r.Accept(tokInto)
			rhsDir := Side(r.Expect(tokDirection))
			r.Expect(tokColon)
			rhsID := r.Expect(tokID)
			rhsGroup := r.Accept(tokArrowGroup)
			ast.Edges = append(ast.Edges, edgeAst{
				LhsID:    lhsID,
				LhsGroup: lhsGroup,
				LhsDir:   lhsDir,
				LhsInto:  lhsInto,
				Title:    title,
				RhsInto:  rhsInto,
				RhsDir:   rhsDir,
				RhsID:    rhsID,
				RhsGroup: rhsGroup,
			})
		case tokAlign:
			r.I++
			if !is(tokRow) && !is(tokColumn) {
				r.Fail("'row' or 'column'")
			}
			direction := r.Take()
			members := []string{r.Expect(tokID), r.Expect(tokID)}
			for is(tokID) {
				members = append(members, r.Take())
			}
			ast.Alignments = append(ast.Alignments, alignmentAst{
				Direction: direction,
				Members:   members,
			})
		default:
			r.Fail("a group, a service, a junction, an edge, an alignment, a title, or a line break")
		}
		endOfLine()
	}
	return ast
}
