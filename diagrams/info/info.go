// Package info implements info diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package info

import (
	"math"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const peleVersion = "1.13.0"

const (
	tShowInfo = iota
	tInfo
	tAccDescr
	tAccTitle
	tTitle
	tNewline
)

var infoTokens = []*common.TokenType{
	common.Keyword("showInfo"),
	common.Keyword("info"),
	common.TokAccDescr,
	common.TokAccTitle,
	common.TokTitle,
	common.TokNewline,
	common.TokWhitespace,
	common.TokYAML,
	common.TokDirective,
	common.TokSingleLineComment,
}

type infoAst struct {
	title    string
	accTitle string
	accDescr string
}

// Model is a parsed info diagram.
//
// It corresponds to InfoModel in upstream Pele.
type Model struct {
	Title    string
	AccTitle string
	AccDescr string
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func parseInfo(src string, origin *srcpos.Origin) (infoAst, error) {
	toks, err := common.Tokenize(src, infoTokens, "info", origin)
	if err != nil {
		return infoAst{}, err
	}
	r := common.NewReader(toks, infoTokens, "info", origin)
	var ast infoAst
	for r.Kind() == tNewline {
		r.I++
	}
	r.Expect(tInfo)
	for r.Kind() == tNewline {
		r.I++
	}
	if r.Accept(tShowInfo) {
		for r.Kind() == tNewline {
			r.I++
		}
	}
	for r.Kind() != -1 {
		switch r.Kind() {
		case tAccDescr:
			ast.accDescr = common.AccDescrValue(r.Take())
		case tAccTitle:
			ast.accTitle = common.AccTitleValue(r.Take())
		case tTitle:
			ast.title = common.TitleValue(r.Take())
		default:
			r.Fail("a title or the end of input")
		}
		if r.Kind() == -1 {
			break
		}
		if r.Kind() != tNewline {
			r.Fail("a line break or the end of input")
		}
		for r.Kind() == tNewline {
			r.I++
		}
	}
	return ast, nil
}

func buildInfo(ast infoAst, title string) *Model {
	t := ast.title
	if t == "" {
		t = title
	}
	accT := ""
	if ast.accTitle != "" {
		accT = reLeadWS.ReplaceAllString(ast.accTitle, "")
	}
	accD := ""
	if ast.accDescr != "" {
		accD = reLineLead.ReplaceAllString(ast.accDescr, "\n")
	}
	return &Model{Title: t, AccTitle: accT, AccDescr: accD}
}

func renderInfo(model *Model, _ core.Config, rc *types.RenderContext) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 8
	}
	verText := text.LayoutLabel("Pele v"+peleVersion, true, false, measurer, size, 4000, 0, rc)

	width := int(math.Ceil(math.Max(title.Width, verText.Width) + 2*pad))
	height := int(math.Ceil(titleHeight + verText.Height + 2*pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Label(verText, float64(width)/2, pad+titleHeight+verText.Height/2, ` class="pele-version" fill="var(--_m)"`, nil)

	return content.Document("info", width, height, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
}

// Diagram is the info diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeInfo,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseInfo(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildInfo(ast, in.Title), nil
	},
	Render: renderInfo,
}
