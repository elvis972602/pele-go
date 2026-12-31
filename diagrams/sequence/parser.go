package sequence

import (
	"strconv"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var signalMap [tStickArrowBottomReverseDotted + 1]int

func init() {
	for i := range signalMap {
		signalMap[i] = -1
	}
	signalMap[tSolidOpenArrow] = lineSolidOpen
	signalMap[tDottedOpenArrow] = lineDottedOpen
	signalMap[tSolidArrow] = lineSolid
	signalMap[tDottedArrow] = lineDotted
	signalMap[tBidirectionalSolidArrow] = lineBidirectionalSolid
	signalMap[tBidirectionalDottedArrow] = lineBidirectionalDotted
	signalMap[tSolidCross] = lineSolidCross
	signalMap[tDottedCross] = lineDottedCross
	signalMap[tSolidPoint] = lineSolidPoint
	signalMap[tDottedPoint] = lineDottedPoint
	signalMap[tSolidArrowTop] = lineSolidTop
	signalMap[tSolidArrowBottom] = lineSolidBottom
	signalMap[tStickArrowTop] = lineStickTop
	signalMap[tStickArrowBottom] = lineStickBottom
	signalMap[tSolidArrowTopDotted] = lineSolidTopDotted
	signalMap[tSolidArrowBottomDotted] = lineSolidBottomDotted
	signalMap[tStickArrowTopDotted] = lineStickTopDotted
	signalMap[tStickArrowBottomDotted] = lineStickBottomDotted
	signalMap[tSolidArrowTopReverse] = lineSolidArrowTopReverse
	signalMap[tSolidArrowBottomReverse] = lineSolidArrowBottomReverse
	signalMap[tStickArrowTopReverse] = lineStickArrowTopReverse
	signalMap[tStickArrowBottomReverse] = lineStickArrowBottomReverse
	signalMap[tSolidArrowTopReverseDotted] = lineSolidArrowTopReverseDotted
	signalMap[tSolidArrowBottomReverseDotted] = lineSolidArrowBottomRevDotted
	signalMap[tStickArrowTopReverseDotted] = lineStickArrowTopReverseDotted
	signalMap[tStickArrowBottomReverseDotted] = lineStickArrowBottomRevDotted
}

const (
	fkTop = iota
	fkBox
	fkLoop
	fkRect
	fkOpt
	fkBreak
	fkAlt
	fkPar
	fkCritical
)

type parseSection struct {
	list []seqItem
	text string
}

type parseFrame struct {
	kind      int
	text      string
	startType int
	list      []seqItem
	sections  []parseSection
}

var blockMap [tStickArrowBottomReverseDotted + 1]int

func init() {
	for i := range blockMap {
		blockMap[i] = -1
	}
	blockMap[tLoop] = fkLoop
	blockMap[tRect] = fkRect
	blockMap[tOpt] = fkOpt
	blockMap[tBreak] = fkBreak
	blockMap[tAlt] = fkAlt
	blockMap[tPar] = fkPar
	blockMap[tParOver] = fkPar
	blockMap[tCritical] = fkCritical
	blockMap[tBox] = fkBox
}

const signalTokens = "'SOLID_OPEN_ARROW', 'DOTTED_OPEN_ARROW', 'SOLID_ARROW', 'DOTTED_ARROW', 'SOLID_CROSS', 'DOTTED_CROSS', 'SOLID_POINT', 'DOTTED_POINT'"

func parseSequence(src string, db *Model, origin *srcpos.Origin) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(*core.Error); ok {
				err = pe
				return
			}
			panic(r)
		}
	}()

	toks := tokenize(src)
	types := toks.types
	texts := toks.texts
	starts := toks.starts
	i := 0

	fail := func(expected string) {
		t := types[i]
		if t == tError {
			perr.Throw(perr.SyntaxError(origin, "sequence", src, starts[i], "", true))
		}
		perr.Throw(perr.Unexpected(origin, "sequence", src, starts[i], expected, tokenNames[t]))
	}
	expect := func(typ int) string {
		if types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		s := texts[i]
		i++
		return s
	}
	actor := func() *seqStatement {
		t := types[i]
		if t != tActor && t != tLink {
			fail("'ACTOR'")
		}
		s := texts[i]
		i++
		return &seqStatement{typ: "addParticipant", actor: s}
	}
	text2 := func() *seqText {
		raw := jsstr.Trim(expect(tTxt))
		if len(raw) > 0 {
			raw = raw[1:]
		}
		return db.parseMessage(raw)
	}
	participant := func() *seqStatement {
		t := types[i]
		i++
		if t == tDestroy {
			node := actor()
			expect(tNewline)
			node.typ = "destroyParticipant"
			return node
		}
		node := actor()
		if types[i] == tConfigStart && types[i-1] == tActor {
			i++
			content := expect(tConfigContent)
			expect(tConfigEnd)
			node.config = jsstr.Trim(content)
			node.hasConfig = true
		}
		if t == tParticipant {
			node.draw = "participant"
		} else {
			node.draw = "actor"
		}
		if types[i] == tAs {
			i++
			alias := expect(tRestOfLine)
			expect(tNewline)
			node.description = db.parseMessage(alias)
		} else if types[i] == tNewline {
			i++
		} else {
			fail("'AS', 'NEWLINE'")
		}
		return node
	}
	signal := func(from *seqStatement) seqItem {
		centralFrom := false
		if types[i] == tCentral {
			centralFrom = true
			i++
		}
		sigType := -1
		if types[i] < len(signalMap) {
			sigType = signalMap[types[i]]
		}
		if sigType < 0 {
			fail(signalTokens)
		}
		i++
		mark := types[i]
		if mark == tCentral || (!centralFrom && (mark == tPlus || mark == tMinus)) {
			i++
		}
		to := actor()
		msg := text2()
		message := &seqStatement{
			typ:        "addMessage",
			from:       from.actor,
			to:         to.actor,
			signalType: sigType,
			msg:        msg,
		}
		out := []seqItem{{stmt: from}, {stmt: to}, {stmt: message}}
		if centralFrom {
			dual := mark == tCentral
			message.activate = dual
			if dual {
				message.centralConnection = lineCentralConnectionDual
				out = append(out, seqItem{stmt: &seqStatement{typ: "centralConnection", signalType: lineCentralConnection, actor: to.actor}})
			} else {
				message.centralConnection = lineCentralConnectionReverse
			}
			out = append(out, seqItem{stmt: &seqStatement{typ: "centralConnectionReverse", signalType: lineCentralConnectionReverse, actor: from.actor}})
		} else if mark == tPlus {
			message.activate = true
			out = append(out, seqItem{stmt: &seqStatement{typ: "activeStart", signalType: lineActiveStart, actor: to.actor}})
		} else if mark == tMinus {
			out = append(out, seqItem{stmt: &seqStatement{typ: "activeEnd", signalType: lineActiveEnd, actor: from.actor}})
		} else if mark == tCentral {
			message.activate = true
			message.centralConnection = lineCentralConnection
			out = append(out, seqItem{stmt: &seqStatement{typ: "centralConnection", signalType: lineCentralConnection, actor: to.actor}})
		}
		return seqItem{list: out}
	}
	menu := func(typ string) seqItem {
		i++
		who := actor()
		return seqItem{list: []seqItem{{stmt: who}, {stmt: &seqStatement{typ: typ, actor: who.actor, text: text2()}}}}
	}
	note := func() seqItem {
		i++
		t := types[i]
		if t == tOver {
			i++
			first := actor()
			who := seqItem{stmt: first}
			ids := []string{first.actor, first.actor}
			if types[i] == tComma {
				i++
				second := actor()
				who = seqItem{list: []seqItem{{stmt: first}, {stmt: second}}}
				ids = []string{first.actor, second.actor}
			}
			return seqItem{list: []seqItem{who, {stmt: &seqStatement{typ: "addNote", placement: placeOver, actors: ids, text: text2()}}}}
		}
		if t != tLeftOf && t != tRightOf {
			fail("'over', 'left_of', 'right_of'")
		}
		i++
		who := actor()
		placement := placeRightOf
		if t == tLeftOf {
			placement = placeLeftOf
		}
		return seqItem{list: []seqItem{{stmt: who}, {stmt: &seqStatement{typ: "addNote", placement: placement, actors: []string{who.actor}, text: text2()}}}}
	}
	autonumber := func() *seqStatement {
		i++
		node := &seqStatement{typ: "sequenceIndex", sequenceVisible: true, signalType: lineAutonumber}
		if types[i] == tNum {
			v, _ := strconv.ParseFloat(texts[i], 64)
			i++
			node.sequenceIndex = v
			node.hasSeqIndex = true
			if types[i] == tNum {
				step, _ := strconv.ParseFloat(texts[i], 64)
				i++
				node.sequenceIndexStep = step
			} else {
				node.sequenceIndexStep = 1
			}
			node.hasSeqStep = true
		} else if types[i] == tOff {
			i++
			node.sequenceVisible = false
		}
		if types[i] != tNewline {
			fail("'NEWLINE', 'NUM', 'off'")
		}
		i++
		return node
	}
	fold := func(frame *parseFrame, divider string, signalType int) []seqItem {
		list := frame.list
		for k := len(frame.sections) - 1; k >= 0; k-- {
			sec := frame.sections[k]
			head := &seqStatement{typ: divider, signalType: signalType}
			parsed := db.parseMessage(sec.text)
			switch divider {
			case "else":
				head.altText = parsed
			case "and":
				head.parText = parsed
			default:
				head.optionText = parsed
			}
			next := make([]seqItem, 0, len(sec.list)+2)
			next = append(next, sec.list...)
			next = append(next, seqItem{stmt: head}, seqItem{list: list})
			list = next
		}
		return list
	}
	closeFrame := func(frame *parseFrame) []seqItem {
		text := frame.text
		list := frame.list
		switch frame.kind {
		case fkBox:
			list[0] = seqItem{stmt: &seqStatement{typ: "boxStart", boxData: db.parseBoxData(text)}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "boxEnd", boxText: text}})
		case fkLoop:
			list[0] = seqItem{stmt: &seqStatement{typ: "loopStart", loopText: db.parseMessage(text), signalType: lineLoopStart}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "loopEnd", loopText: db.parseMessage(text), signalType: lineLoopEnd}})
		case fkRect:
			list[0] = seqItem{stmt: &seqStatement{typ: "rectStart", color: db.parseMessage(text), signalType: lineRectStart}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "rectEnd", color: db.parseMessage(text), signalType: lineRectEnd}})
		case fkOpt:
			list[0] = seqItem{stmt: &seqStatement{typ: "optStart", optText: db.parseMessage(text), signalType: lineOptStart}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "optEnd", optText: db.parseMessage(text), signalType: lineOptEnd}})
		case fkBreak:
			list[0] = seqItem{stmt: &seqStatement{typ: "breakStart", breakText: db.parseMessage(text), signalType: lineBreakStart}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "breakEnd", optText: db.parseMessage(text), signalType: lineBreakEnd}})
		case fkAlt:
			list = fold(frame, "else", lineAltElse)
			list[0] = seqItem{stmt: &seqStatement{typ: "altStart", altText: db.parseMessage(text), signalType: lineAltStart}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "altEnd", signalType: lineAltEnd}})
		case fkPar:
			list = fold(frame, "and", lineParAnd)
			list[0] = seqItem{stmt: &seqStatement{typ: "parStart", parText: db.parseMessage(text), signalType: frame.startType}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "parEnd", signalType: lineParEnd}})
		default:
			list = fold(frame, "option", lineCriticalOption)
			list[0] = seqItem{stmt: &seqStatement{typ: "criticalStart", criticalText: db.parseMessage(text), signalType: lineCriticalStart}}
			list = append(list, seqItem{stmt: &seqStatement{typ: "criticalEnd", signalType: lineCriticalEnd}})
		}
		return list
	}

	for types[i] == tNewline {
		i++
	}
	expect(tSD)

	var stack []*parseFrame
	frame := &parseFrame{kind: fkTop}

	for {
		t := types[i]
		if frame.kind == fkBox {
			if t == tParticipant || t == tParticipantActor || t == tDestroy {
				frame.list = append(frame.list, seqItem{stmt: participant()})
			} else if t == tNewline {
				frame.list = append(frame.list, seqItem{})
				i++
			} else if t == tEndKw {
				i++
				done := closeFrame(frame)
				frame = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				frame.list = append(frame.list, seqItem{list: done})
			} else {
				fail("'end', 'NEWLINE', 'participant', 'participant_actor', 'destroy'")
			}
			continue
		}
		switch t {
		case tNewline, tInvalid:
			frame.list = append(frame.list, seqItem{})
			i++
		case tParticipant, tParticipantActor, tDestroy:
			frame.list = append(frame.list, seqItem{stmt: participant()})
		case tCreate:
			i++
			next := types[i]
			if next != tParticipant && next != tParticipantActor && next != tDestroy {
				fail("'participant', 'participant_actor', 'destroy'")
			}
			node := participant()
			node.typ = "createParticipant"
			frame.list = append(frame.list, seqItem{stmt: node})
		case tActor:
			frame.list = append(frame.list, signal(actor()))
			expect(tNewline)
		case tLink:
			next := types[i+1]
			if next == tActor || next == tLink {
				frame.list = append(frame.list, menu("addALink"))
			} else {
				frame.list = append(frame.list, signal(actor()))
			}
			expect(tNewline)
		case tLinks:
			frame.list = append(frame.list, menu("addLinks"))
			expect(tNewline)
		case tProperties:
			frame.list = append(frame.list, menu("addProperties"))
			expect(tNewline)
		case tDetails:
			frame.list = append(frame.list, menu("addDetails"))
			expect(tNewline)
		case tNote:
			frame.list = append(frame.list, note())
			expect(tNewline)
		case tAutonumber:
			frame.list = append(frame.list, seqItem{stmt: autonumber()})
		case tActivate, tDeactivate:
			i++
			who := actor()
			expect(tNewline)
			if t == tActivate {
				frame.list = append(frame.list, seqItem{stmt: &seqStatement{typ: "activeStart", signalType: lineActiveStart, actor: who.actor}})
			} else {
				frame.list = append(frame.list, seqItem{stmt: &seqStatement{typ: "activeEnd", signalType: lineActiveEnd, actor: who.actor}})
			}
		case tTitle, tLegacyTitle:
			raw := texts[i]
			i++
			cut := 6
			if t == tLegacyTitle {
				cut = 7
			}
			title := ""
			if len(raw) > cut {
				title = jsstr.From(raw, cut)
			}
			db.setDiagramTitle(title)
		case tAccTitle:
			i++
			value := jsstr.Trim(expect(tAccTitleValue))
			db.setAccTitle(value)
		case tAccDescr:
			i++
			value := jsstr.Trim(expect(tAccDescrValue))
			db.setAccDescription(value)
		case tAccDescrMultilineValue:
			value := jsstr.Trim(texts[i])
			i++
			db.setAccDescription(value)
		case tLoop, tRect, tOpt, tBreak, tAlt, tPar, tParOver, tCritical, tBox:
			i++
			text := expect(tRestOfLine)
			stack = append(stack, frame)
			startType := lineParStart
			if t == tParOver {
				startType = lineParOverStart
			}
			frame = &parseFrame{
				kind:      blockMap[t],
				text:      text,
				startType: startType,
				list:      []seqItem{{}},
			}
		case tElse, tAnd, tOption:
			wantKind := fkCritical
			if t == tElse {
				wantKind = fkAlt
			} else if t == tAnd {
				wantKind = fkPar
			}
			if frame.kind != wantKind {
				fail("'end'")
			}
			i++
			text := expect(tRestOfLine)
			frame.sections = append(frame.sections, parseSection{list: frame.list, text: text})
			frame.list = nil
		case tEndKw:
			if frame.kind == fkTop {
				fail("'NEWLINE', 'EOF'")
			}
			i++
			done := closeFrame(frame)
			frame = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			frame.list = append(frame.list, seqItem{list: done})
		case tEnd:
			if frame.kind != fkTop {
				fail("'end'")
			}
			db.apply(seqItem{list: frame.list})
			return nil
		default:
			fail("'NEWLINE', 'ACTOR', 'participant', 'note', 'end'")
		}
	}
}
