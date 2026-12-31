package git

import (
	"strconv"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const (
	tCherryPick = iota
	tGitGraphColon
	tHighlight
	tGitGraph
	tCheckout
	tReverse
	tParent
	tCommit
	tNormal
	tBranch
	tOrder
	tSwitch
	tType
	tMerge
	tMsg
	tTag
	tID
	tLR
	tTB
	tBT
	tColon
	tAccDescr
	tAccTitle
	tTitle
	tInt
	tString
	tNewline
	tWhitespace
	tYAML
	tDirective
	tComment
	tReference
)

var tokReference = &common.TokenType{
	Name:    "REFERENCE",
	Pattern: jsstr.Regexp(`^\w(?:[-\./\w]*[-\w])?`),
}

var nameLonger = []*common.TokenType{tokReference}

func wordTok(name string) *common.TokenType {
	return &common.TokenType{
		Name:    name,
		Literal: name,
		Longer:  nameLonger,
	}
}

func matchInt(src string, at, _ int) int {
	if at >= len(src) {
		return -1
	}
	c := src[at]
	if c == '0' {
		return at + 1
	}
	if c < '1' || c > '9' {
		return -1
	}
	end := at + 1
	for end < len(src) && src[end] >= '0' && src[end] <= '9' {
		end++
	}
	if end < len(src) && src[end] == '.' {
		if end-1 > at {
			return end - 1
		}
		return -1
	}
	return end
}

func gitGraphKeyword() *common.TokenType {
	kw := common.Keyword("gitGraph")
	kw.Longer = nameLonger
	return kw
}

var gitTokens = []*common.TokenType{
	wordTok("cherry-pick"),
	{Name: "gitGraph:", Literal: "gitGraph:"},
	wordTok("HIGHLIGHT"),
	gitGraphKeyword(),
	wordTok("checkout"),
	wordTok("REVERSE"),
	{Name: "parent:", Literal: "parent:"},
	wordTok("commit"),
	wordTok("NORMAL"),
	wordTok("branch"),
	{Name: "order:", Literal: "order:"},
	wordTok("switch"),
	{Name: "type:", Literal: "type:"},
	wordTok("merge"),
	{Name: "msg:", Literal: "msg:"},
	{Name: "tag:", Literal: "tag:"},
	{Name: "id:", Literal: "id:"},
	wordTok("LR"),
	wordTok("TB"),
	wordTok("BT"),
	{Name: ":", Literal: ":"},
	common.NewAccDescrToken("ACC_DESCR"),
	common.TokAccTitle,
	common.TitleBefore(`[-./\w]*[-\w]`),
	{Name: "INT", First: "0123456789", Match: matchInt},
	common.TokString,
	common.TokNewline,
	common.TokWhitespace,
	common.TokYAML,
	common.TokDirective,
	common.TokSingleLineComment,
	tokReference,
}

type gitStmt interface {
	isGitStmt()
}

type commitAst struct {
	id      string
	message string
	tags    []string
	typ     string
	hasType bool
}

func (*commitAst) isGitStmt() {}

type branchAst struct {
	name  string
	order int
}

func (*branchAst) isGitStmt() {}

type mergeAst struct {
	branch  string
	id      string
	tags    []string
	typ     string
	hasType bool
}

func (*mergeAst) isGitStmt() {}

type checkoutAst struct {
	branch string
}

func (*checkoutAst) isGitStmt() {}

type cherryPickingAst struct {
	id     string
	tags   []string
	parent string
}

func (*cherryPickingAst) isGitStmt() {}

type gitGraphAst struct {
	dir        GitDirection
	title      string
	accTitle   string
	accDescr   string
	statements []gitStmt
}

func parseGit(src string, origin *srcpos.Origin) (ast *gitGraphAst, err error) {
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(*core.Error); ok {
				err = pe
				return
			}
			panic(r)
		}
	}()

	toks, tokErr := common.Tokenize(src, gitTokens, "gitGraph", origin)
	if tokErr != nil {
		return nil, tokErr
	}
	r := common.NewReader(toks, gitTokens, "gitGraph", origin)
	ast = &gitGraphAst{}

	endOfLine := func() {
		if r.Kind() == -1 {
			return
		}
		if r.Kind() != tNewline {
			r.Fail("a line break or the end of input")
		}
		for r.Kind() == tNewline {
			r.I++
		}
	}
	name := func() string {
		if r.Kind() == tReference {
			return r.Take()
		}
		if r.Kind() == tString {
			return common.StringValue(r.Take())
		}
		r.Fail("a branch name")
		return ""
	}
	str := func() string {
		return common.StringValue(r.Expect(tString))
	}
	commitTypeName := func() string {
		k := r.Kind()
		if k != tNormal && k != tReverse && k != tHighlight {
			r.Fail("NORMAL, REVERSE, or HIGHLIGHT")
		}
		return r.Take()
	}

	for r.Kind() == tNewline {
		r.I++
	}
	if !r.Accept(tGitGraphColon) {
		r.Expect(tGitGraph)
		next := r.Kinds[r.I+1]
		if (r.Kind() == tLR || r.Kind() == tTB || r.Kind() == tBT) && next == tColon {
			ast.dir = GitDirection(r.Take())
			r.I++
		} else {
			r.Accept(tColon)
		}
	}

	for r.Kind() != -1 {
		switch r.Kind() {
		case tNewline:
			r.I++
		case tAccDescr:
			ast.accDescr = common.AccDescrValue(r.Take())
			endOfLine()
		case tAccTitle:
			ast.accTitle = common.AccTitleValue(r.Take())
			endOfLine()
		case tTitle:
			ast.title = common.TitleValue(r.Take())
			endOfLine()
		case tCommit:
			r.I++
			node := &commitAst{}
			for {
				if r.Accept(tID) {
					node.id = str()
				} else if r.Accept(tTag) {
					node.tags = append(node.tags, str())
				} else if r.Accept(tType) {
					node.typ = commitTypeName()
					node.hasType = true
				} else if r.Accept(tMsg) || r.Kinds[r.I] == tString {
					node.message = str()
				} else {
					break
				}
			}
			endOfLine()
			ast.statements = append(ast.statements, node)
		case tBranch:
			r.I++
			node := &branchAst{name: name()}
			if r.Accept(tOrder) {
				v, _ := strconv.Atoi(r.Expect(tInt))
				node.order = v
			}
			endOfLine()
			ast.statements = append(ast.statements, node)
		case tMerge:
			r.I++
			node := &mergeAst{branch: name()}
			for {
				if r.Accept(tID) {
					node.id = str()
				} else if r.Accept(tTag) {
					node.tags = append(node.tags, str())
				} else if r.Accept(tType) {
					node.typ = commitTypeName()
					node.hasType = true
				} else {
					break
				}
			}
			endOfLine()
			ast.statements = append(ast.statements, node)
		case tCheckout, tSwitch:
			r.I++
			node := &checkoutAst{branch: name()}
			endOfLine()
			ast.statements = append(ast.statements, node)
		case tCherryPick:
			r.I++
			node := &cherryPickingAst{}
			for {
				if r.Accept(tID) {
					node.id = str()
				} else if r.Accept(tTag) {
					node.tags = append(node.tags, str())
				} else if r.Accept(tParent) {
					node.parent = str()
				} else {
					break
				}
			}
			endOfLine()
			ast.statements = append(ast.statements, node)
		default:
			r.Fail("a statement, a title, or a line break")
		}
	}
	return ast, nil
}
