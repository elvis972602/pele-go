package sequence

import (
	"github.com/elvis972602/pele-go/core"
)

// Message line types, numbered identically to Mermaid.
const (
	lineSolid                      = 0
	lineDotted                     = 1
	lineNote                       = 2
	lineSolidCross                 = 3
	lineDottedCross                = 4
	lineSolidOpen                  = 5
	lineDottedOpen                 = 6
	lineLoopStart                  = 10
	lineLoopEnd                    = 11
	lineAltStart                   = 12
	lineAltElse                    = 13
	lineAltEnd                     = 14
	lineOptStart                   = 15
	lineOptEnd                     = 16
	lineActiveStart                = 17
	lineActiveEnd                  = 18
	lineParStart                   = 19
	lineParAnd                     = 20
	lineParEnd                     = 21
	lineRectStart                  = 22
	lineRectEnd                    = 23
	lineSolidPoint                 = 24
	lineDottedPoint                = 25
	lineAutonumber                 = 26
	lineCriticalStart              = 27
	lineCriticalOption             = 28
	lineCriticalEnd                = 29
	lineBreakStart                 = 30
	lineBreakEnd                   = 31
	lineParOverStart               = 32
	lineBidirectionalSolid         = 33
	lineBidirectionalDotted        = 34
	lineSolidTop                   = 41
	lineSolidBottom                = 42
	lineStickTop                   = 43
	lineStickBottom                = 44
	lineSolidArrowTopReverse       = 45
	lineSolidArrowBottomReverse    = 46
	lineStickArrowTopReverse       = 47
	lineStickArrowBottomReverse    = 48
	lineSolidTopDotted             = 51
	lineSolidBottomDotted          = 52
	lineStickTopDotted             = 53
	lineStickBottomDotted          = 54
	lineSolidArrowTopReverseDotted = 55
	lineSolidArrowBottomRevDotted  = 56
	lineStickArrowTopReverseDotted = 57
	lineStickArrowBottomRevDotted  = 58
	lineCentralConnection          = 59
	lineCentralConnectionReverse   = 60
	lineCentralConnectionDual      = 61
)

const (
	placeLeftOf  = 0
	placeRightOf = 1
	placeOver    = 2
)

// seqText holds message text and optional explicit wrap override.
type seqText struct {
	Text string
	Wrap *bool
}

// seqBoxData holds parsed box header attributes.
type seqBoxData struct {
	Text    string
	HasText bool
	Color   string
	Wrap    *bool
}

// SeqBox represents a participant grouping box.
type SeqBox struct {
	Name      string
	HasName   bool
	Wrap      bool
	Fill      string
	ActorKeys []string
}

// SeqActor represents a sequence diagram participant or actor.
type SeqActor struct {
	Box         *SeqBox
	Name        string
	Description string
	Wrap        bool
	PrevActor   string
	NextActor   string
	Links       *core.Map[string, any]
	Properties  *core.Map[string, any]
	Details     string
	Type        string
}

// SeqNumbering holds autonumber directive settings.
type SeqNumbering struct {
	Start    float64
	HasStart bool
	Step     float64
	HasStep  bool
	Visible  bool
}

// SeqMessage represents a message, block boundary, note, activation, or autonumber entry.
type SeqMessage struct {
	ID                string
	From              string
	HasFrom           bool
	To                string
	HasTo             bool
	Message           string
	Numbering         *SeqNumbering
	Wrap              bool
	Type              int
	HasType           bool
	Activate          bool
	Placement         int
	CentralConnection int
}

// SeqNote represents a note attached to one or two actors.
type SeqNote struct {
	Actor     []string
	Placement int
	Message   string
	Wrap      bool
}

// seqStatement represents one entry of the statement list built by the parser.
type seqStatement struct {
	typ               string
	actor             string
	actors            []string
	draw              string
	description       *seqText
	config            string
	hasConfig         bool
	signalType        int
	from              string
	to                string
	msg               *seqText
	activate          bool
	centralConnection int
	placement         int
	text              *seqText
	boxData           *seqBoxData
	boxText           string
	loopText          *seqText
	optText           *seqText
	altText           *seqText
	parText           *seqText
	criticalText      *seqText
	optionText        *seqText
	breakText         *seqText
	color             *seqText
	sequenceIndex     float64
	hasSeqIndex       bool
	sequenceIndexStep float64
	hasSeqStep        bool
	sequenceVisible   bool
}

// seqItem is either a *seqStatement or a nested []seqItem.
type seqItem struct {
	stmt *seqStatement
	list []seqItem
}
