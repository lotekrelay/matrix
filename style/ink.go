package style

// Ink is how characters are printed. It is all the style that a run of text or a single cell has room for, and every
// [Style] includes it.
type Ink struct {
	FG             Color     // Color of the characters.
	BG             Color     // Color behind them.
	Attrs          Attr      // Bold, italic and the like, combined with |.
	Underline      Underline // Line below them.
	UnderlineColor Color     // Color of that line; not set, it is FG.
	Link           string    // URL they open.
}

// Attr is a set of character attributes. Laid over each other, they add up.
type Attr uint8

// Character attributes.
const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Blink
	Reverse
	Strikethrough
	Regular // Takes away the attributes below, so Regular|Dim is dim and nothing else.
)

// Has reports whether a includes every attribute in o.
func (a Attr) Has(o Attr) bool {
	return a&o == o
}

// Underline is the kind of line below characters.
type Underline uint8

// Kinds of underline.
const (
	UnderlineAuto Underline = iota // Not set.
	UnderlineNone
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// Caret is the look of the text caret inside an element that is being edited.
type Caret struct {
	Shape CaretShape // Shape of the caret.
	Blink Switch     // Whether it blinks.
	Color Color      // Color of the caret; not set, it is the terminal's own.
}

// CaretShape is the shape of the text caret.
type CaretShape uint8

// Caret shapes.
const (
	CaretAuto      CaretShape = iota // The component's own.
	CaretBlock                       // The whole cell.
	CaretBar                         // A line before the cell.
	CaretUnderline                   // A line below the cell.
)
