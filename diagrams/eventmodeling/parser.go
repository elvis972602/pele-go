package eventmodeling

import (
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var (
	tokEmID = &common.TokenType{
		Name:    "EM_ID",
		Pattern: jsstr.Regexp(`^[_a-zA-Z][\w_]*`),
	}
	tokKeyword = func() *common.TokenType {
		kw := common.Keyword("eventmodeling")
		kw.Longer = []*common.TokenType{tokEmID}
		return kw
	}()
	words = []string{
		"resetframe", "readmodel", "processor", "timeframe", "command", "entity", "event", "jsobj", "figma", "given", "json", "salt", "html",
		"text", "data", "note", "when", "then", "rmo", "cmd", "evt", "pcr", "uri",
	}
)

func wordTok(s string) *common.TokenType {
	return &common.TokenType{
		Name:    s,
		Literal: s,
		Longer:  []*common.TokenType{tokEmID},
	}
}

func signTok(s string) *common.TokenType {
	return &common.TokenType{
		Name:    s,
		Literal: s,
	}
}

var eventModelingTokens []*common.TokenType
var tokIndex map[string]int

func init() {
	eventModelingTokens = append(eventModelingTokens, tokKeyword)
	for _, w := range words {
		eventModelingTokens = append(eventModelingTokens, wordTok(w))
	}
	eventModelingTokens = append(eventModelingTokens,
		signTok("->>"),
		wordTok("gwt"),
		wordTok("ui"),
		wordTok("md"),
		wordTok("tf"),
		signTok("[["),
		signTok("]]"),
		wordTok("rf"),
		signTok("`"),
		signTok("."),
		tokEmID,
		&common.TokenType{Name: "EM_FID", Pattern: jsstr.Regexp(`^\d{1,3}`)},
		&common.TokenType{Name: "EM_DATA_INLINE", Pattern: jsstr.Regexp(`^(?:\{(.*)\}|"(.*)"|'(.*)')`)},
		&common.TokenType{Name: "EM_DATA_BLOCK", Pattern: jsstr.Regexp(`^\{[\t ]*\r?\n(?:[\S\s]*?\r?\n)?\}(?:\r?\n|\z|\s)`)},
		common.NewAccDescrToken("EM_ACC_DESCR"),
		&common.TokenType{Name: "EM_ACC_TITLE", First: common.TokAccTitle.First, Match: common.TokAccTitle.Match},
		func() *common.TokenType {
			t := common.TitleBefore(`\w`)
			t.Name = "EM_TITLE"
			return t
		}(),
		&common.TokenType{Name: "EM_WS", Pattern: jsstr.Regexp(`^\s+`), Hidden: true},
		&common.TokenType{Name: "EM_YAML", Hidden: true, First: common.TokYAML.First, Opener: common.TokYAML.Opener, Match: common.TokYAML.Match},
		&common.TokenType{Name: "EM_DIRECTIVE", Hidden: true, First: common.TokDirective.First, Match: common.TokDirective.Match},
		&common.TokenType{Name: "EM_SINGLE_LINE_COMMENT", Pattern: common.TokSingleLineComment.Pattern, First: common.TokSingleLineComment.First, Hidden: true},
		&common.TokenType{Name: "EM_ML_COMMENT", Pattern: jsstr.Regexp(`^/\*[\s\S]*?\*/`), Hidden: true},
		&common.TokenType{Name: "EM_SL_COMMENT", Pattern: jsstr.Regexp(`^//[^\n\r]*`), Hidden: true},
	)
	tokIndex = make(map[string]int, len(eventModelingTokens))
	for i, t := range eventModelingTokens {
		tokIndex[t.Name] = i
	}
}

func kindSet(names ...string) map[int]bool {
	m := make(map[int]bool, len(names))
	for _, n := range names {
		m[tokIndex[n]] = true
	}
	return m
}

// ref represents a cross-reference by name.
type ref struct {
	RefText string
}

// emFrame represents a time frame or reset frame AST node.
type emFrame struct {
	Type             string // "EmTimeFrame" or "EmResetFrame"
	Name             string
	ModelEntityType  string
	EntityIdentifier string
	SourceFrames     []ref
	DataReference    *ref
	DataType         string
	HasDataType      bool
	DataInlineValue  string
	HasDataInline    bool
	Offset           int
}

// emDataEntity represents a data block definition.
type emDataEntity struct {
	Name           string
	DataType       string
	HasDataType    bool
	DataBlockValue string
}

// emNoteEntity represents a note attached to a frame.
type emNoteEntity struct {
	SourceFrame    ref
	DataType       string
	HasDataType    bool
	DataBlockValue string
}

// emGwtStatement represents a single given/when/then statement.
type emGwtStatement struct {
	EntityIdentifier ref
}

// emGwt represents a GWT specification block.
type emGwt struct {
	SourceFrame     ref
	GivenStatements []emGwtStatement
	WhenStatements  []emGwtStatement
	ThenStatements  []emGwtStatement
}

// eventModelAst is the parsed AST for an eventmodeling diagram.
type eventModelAst struct {
	Title         string
	HasTitle      bool
	AccTitle      string
	HasAccTitle   bool
	AccDescr      string
	HasAccDescr   bool
	ModelEntities []string
	Frames        []emFrame
	DataEntities  []emDataEntity
	NoteEntities  []emNoteEntity
	GwtEntities   []emGwt
	Source        string
	Origin        *srcpos.Origin
}

func parseEventModel(src string, origin *srcpos.Origin) (*eventModelAst, error) {
	// Fix EM_DATA_BLOCK match: upstream uses (?:\r?\n|(?!\S)) which means trailing newline OR end/whitespace.
	toks, err := common.Tokenize(src, eventModelingTokens, "eventmodeling", origin)
	if err != nil {
		return nil, err
	}
	r := common.NewReader(toks, eventModelingTokens, "eventmodeling", origin)

	tKeyword := 0
	tArrow := tokIndex["->>"]
	tOpen := tokIndex["[["]
	tClose := tokIndex["]]"]
	tTick := tokIndex["`"]
	tDot := tokIndex["."]
	tID := tokIndex["EM_ID"]
	tFrameID := tokIndex["EM_FID"]
	tInline := tokIndex["EM_DATA_INLINE"]
	tBlock := tokIndex["EM_DATA_BLOCK"]
	tAccDescr := tokIndex["EM_ACC_DESCR"]
	tAccTitle := tokIndex["EM_ACC_TITLE"]
	tTitle := tokIndex["EM_TITLE"]
	tEntity := tokIndex["entity"]
	tData := tokIndex["data"]
	tNote := tokIndex["note"]
	tGwt := tokIndex["gwt"]
	tGiven := tokIndex["given"]
	tWhen := tokIndex["when"]
	tThen := tokIndex["then"]

	timeFrame := kindSet("tf", "timeframe")
	resetFrame := kindSet("rf", "resetframe")
	entityType := kindSet("rmo", "readmodel", "ui", "cmd", "command", "evt", "event", "pcr", "processor")
	dataTypeSet := kindSet("json", "jsobj", "figma", "salt", "uri", "md", "html", "text")

	ast := &eventModelAst{
		Source: src,
		Origin: origin,
	}

	at := func(kind int) bool { return r.Kind() == kind }
	one := func(set map[int]bool, expected string) string {
		if set[r.Kind()] {
			return r.Take()
		}
		r.Fail(expected)
		return ""
	}
	qualifiedName := func() string {
		name := r.Expect(tID)
		for r.Accept(tDot) {
			name += "." + r.Expect(tID)
		}
		return name
	}
	readDataType := func() (string, bool) {
		if !r.Accept(tTick) {
			return "", false
		}
		typ := one(dataTypeSet, "a data type")
		r.Expect(tTick)
		return typ, true
	}
	readStatements := func() []emGwtStatement {
		var out []emGwtStatement
		for {
			one(entityType, "an entity type")
			out = append(out, emGwtStatement{EntityIdentifier: ref{RefText: r.Expect(tID)}})
			if !entityType[r.Kind()] {
				break
			}
		}
		return out
	}

	r.Expect(tKeyword)
	for !at(-1) {
		kind := r.Kind()
		if kind == tAccDescr {
			ast.AccDescr = r.Take()
			ast.HasAccDescr = true
		} else if kind == tAccTitle {
			ast.AccTitle = r.Take()
			ast.HasAccTitle = true
		} else if kind == tTitle {
			ast.Title = r.Take()
			ast.HasTitle = true
		} else if kind == tEntity {
			r.I++
			ast.ModelEntities = append(ast.ModelEntities, qualifiedName())
		} else if timeFrame[kind] || resetFrame[kind] {
			typ := "EmResetFrame"
			if timeFrame[kind] {
				typ = "EmTimeFrame"
			}
			frame := emFrame{
				Type:   typ,
				Offset: r.Tokens.Starts[r.I],
			}
			r.I++
			frame.Name = r.Expect(tFrameID)
			frame.ModelEntityType = one(entityType, "an entity type")
			frame.EntityIdentifier = qualifiedName()
			for r.Accept(tArrow) {
				frame.SourceFrames = append(frame.SourceFrames, ref{RefText: r.Expect(tFrameID)})
			}
			if r.Accept(tOpen) {
				frame.DataReference = &ref{RefText: r.Expect(tID)}
				r.Expect(tClose)
			}
			if at(tTick) || at(tInline) {
				if dt, ok := readDataType(); ok {
					frame.DataType = dt
					frame.HasDataType = true
				}
				frame.DataInlineValue = r.Expect(tInline)
				frame.HasDataInline = true
			}
			ast.Frames = append(ast.Frames, frame)
		} else if kind == tData {
			r.I++
			entity := emDataEntity{Name: r.Expect(tID)}
			if dt, ok := readDataType(); ok {
				entity.DataType = dt
				entity.HasDataType = true
			}
			entity.DataBlockValue = r.Expect(tBlock)
			ast.DataEntities = append(ast.DataEntities, entity)
		} else if kind == tNote {
			r.I++
			note := emNoteEntity{SourceFrame: ref{RefText: r.Expect(tFrameID)}}
			if dt, ok := readDataType(); ok {
				note.DataType = dt
				note.HasDataType = true
			}
			note.DataBlockValue = r.Expect(tBlock)
			ast.NoteEntities = append(ast.NoteEntities, note)
		} else if kind == tGwt {
			r.I++
			gwt := emGwt{SourceFrame: ref{RefText: r.Expect(tFrameID)}}
			r.Expect(tGiven)
			gwt.GivenStatements = readStatements()
			if r.Accept(tWhen) {
				gwt.WhenStatements = readStatements()
			}
			r.Expect(tThen)
			gwt.ThenStatements = readStatements()
			ast.GwtEntities = append(ast.GwtEntities, gwt)
		} else {
			r.Fail("a frame, an entity, a data block, a note, or a specification")
		}
	}
	return ast, nil
}
