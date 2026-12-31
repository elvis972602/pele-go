package flowchart

const (
	tEnd = iota
	tError
	tAccTitle
	tAccTitleValue
	tAccDescr
	tAccDescrValue
	tAccDescrMultilineValue
	tShapeData
	tCallbackName
	tCallbackArgs
	tMdStr
	tStr
	tStyle
	tDefault
	tLinkStyle
	tInterpolate
	tClassDef
	tClass
	tHref
	tClick
	tGraph
	tSubgraph
	tSubEnd
	tLinkTarget
	tNoDir
	tDir
	tDirectionTB
	tDirectionBT
	tDirectionRL
	tDirectionLR
	tDirectionTD
	tLinkID
	tNum
	tBrkt
	tStyleSeparator
	tColon
	tAmp
	tSemi
	tComma
	tMult
	tLink
	tStartLink
	tEdgeText
	tEllipseEnd
	tText
	tEllipseStart
	tStadiumEnd
	tStadiumStart
	tSubroutineEnd
	tSubroutineStart
	tVertexWithPropsStart
	tTagEnd
	tCylinderEnd
	tCylinderStart
	tDoubleCircleEnd
	tDoubleCircleStart
	tTrapEnd
	tInvTrapEnd
	tTrapStart
	tInvTrapStart
	tTagStart
	tUp
	tSep
	tDown
	tNodeString
	tMinus
	tUnicodeText
	tPipe
	tPE
	tPS
	tSQE
	tSQS
	tDiamondStop
	tDiamondStart
	tNewline
	tSpace
	tEOF
)

var tokenNames = []string{
	"$end", "INVALID", "acc_title", "acc_title_value", "acc_descr", "acc_descr_value", "acc_descr_multiline_value",
	"SHAPE_DATA", "CALLBACKNAME", "CALLBACKARGS", "MD_STR", "STR", "STYLE", "DEFAULT", "LINKSTYLE", "INTERPOLATE",
	"CLASSDEF", "CLASS", "HREF", "CLICK", "GRAPH", "subgraph", "end", "LINK_TARGET", "NODIR", "DIR",
	"direction_tb", "direction_bt", "direction_rl", "direction_lr", "direction_td", "LINK_ID", "NUM", "BRKT",
	"STYLE_SEPARATOR", "COLON", "AMP", "SEMI", "COMMA", "MULT", "LINK", "START_LINK", "EDGE_TEXT", "-)", "TEXT",
	"(-", "STADIUMEND", "STADIUMSTART", "SUBROUTINEEND", "SUBROUTINESTART", "VERTEX_WITH_PROPS_START", "TAGEND",
	"CYLINDEREND", "CYLINDERSTART", "DOUBLECIRCLEEND", "DOUBLECIRCLESTART", "TRAPEND", "INVTRAPEND", "TRAPSTART",
	"INVTRAPSTART", "TAGSTART", "UP", "SEP", "DOWN", "NODE_STRING", "MINUS", "UNICODE_TEXT", "PIPE", "PE", "PS",
	"SQE", "SQS", "DIAMOND_STOP", "DIAMOND_START", "NEWLINE", "SPACE", "EOF",
}
