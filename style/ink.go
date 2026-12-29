package style

// Ink holds text styling attributes for a run of characters or a single cell. Every [Style] embeds Ink.
type Ink struct {
	FG             Color     // Foreground color.
	BG             Color     // Background color.
	Attrs          Attr      // Bitmask of text attributes (such as Bold | Italic).
	Underline      Underline // Underline style.
	UnderlineColor Color     // Underline color; defaults to FG when unset.
	Link           string    // Hyperlink URL.
}

// Attr is a bitmask of character styling attributes. Layered attributes accumulate unless cleared with [Regular].
type Attr uint8

// Character attributes.
const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Blink
	Reverse
	Strikethrough
	Regular // Clears inherited attributes before applying other flags (e.g., Regular|Dim sets only Dim).
)

// Has reports whether a contains all attributes in o.
func (a Attr) Has(o Attr) bool {
	return a&o == o
}

// Underline specifies the underline style for text.
type Underline uint8

// Underline styles.
const (
	UnderlineAuto Underline = iota // Unset.
	UnderlineNone
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// Caret configures the text cursor appearance inside an editable element.
type Caret struct {
	Shape CaretShape // Cursor shape.
	Blink Switch     // Whether the cursor blinks.
	Color Color      // Cursor color; defaults to the terminal cursor color when unset.
}

// CaretShape specifies the visual shape of a text cursor.
type CaretShape uint8

// Caret shapes.
const (
	CaretAuto      CaretShape = iota // Component default.
	CaretBlock                       // Full-cell block.
	CaretBar                         // Vertical bar before the cell.
	CaretUnderline                   // Horizontal line below the cell.
)
