package core

// ErrorCode classifies an Error.
type ErrorCode string

// Error codes.
const (
	// ErrUnsupportedDiagram means that the diagram type is unknown or not registered.
	ErrUnsupportedDiagram ErrorCode = "unsupported-diagram"
	// ErrSyntax means that the source does not match the grammar of the diagram type.
	ErrSyntax ErrorCode = "syntax"
	// ErrSemantic means that the source is syntactically valid but inconsistent.
	ErrSemantic ErrorCode = "semantic"
	// ErrLimit means that the diagram exceeds a limit in Options.
	ErrLimit ErrorCode = "limit"
)

// Error describes a problem with the source of a diagram. The message can span
// several lines and can contain text from the source.
type Error struct {
	Message string
	Code    ErrorCode
	// Type and MermaidType are empty if the diagram type was not recognized.
	Type        DiagramType
	MermaidType MermaidType
	// Line and Column are the 1-based position in the source, or zero if the
	// position is unknown. Column is in UTF-16 code units.
	Line   int
	Column int
	// Snippet is the source line, followed by a line with a caret at Column.
	Snippet string
	// Expected and Found are token names. They are set for some syntax errors.
	Expected []string
	Found    string
	// LabelLine and LabelColumn are the position of the opening bracket of an
	// unterminated flowchart label, or zero.
	LabelLine   int
	LabelColumn int
}

// Error returns Message.
func (e *Error) Error() string { return e.Message }
