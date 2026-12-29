// Package markdown parses CommonMark and GitHub Flavored Markdown documents
// into a layout-independent tree of blocks and styled inline runs.
//
// [Parse] parses a complete or streaming document. [Document.Update] incrementally
// reparses a modified version from the first changed top-level boundary and preserves
// unchanged [Block] pointers. In streaming mode, both functions speculatively close
// incomplete constructs at the end of the input.
package markdown

import (
	"slices"
	"strings"
)

// Kind identifies the type of a [Block] and determines which of its fields are populated.
type Kind uint8

// Block kinds.
const (
	Paragraph Kind = iota // Uses Text.
	Heading               // Uses Level and Text.
	CodeBlock             // Uses Code, and Info/Language for fenced code blocks.
	Quote                 // Uses Children.
	List                  // Uses Children (all of kind [Item]), Ordered, Start, Delimiter, and Loose.
	Item                  // Uses Children and Task.
	Rule                  // Thematic break; no additional fields.
	Table                 // Uses Align, Header, and Rows (all with equal column counts).
	HTMLBlock             // Uses Code for verbatim HTML lines.
)

// Task represents the checkbox state of a list [Item].
type Task uint8

// Task checkbox states.
const (
	NoTask Task = iota // No checkbox.
	Todo               // Unchecked checkbox.
	Done               // Checked checkbox.
)

// Align specifies the horizontal alignment of a [Table] column.
type Align uint8

// Table column alignments.
const (
	AlignNone   Align = iota // Unspecified alignment.
	AlignLeft                // Left-aligned.
	AlignCenter              // Centered.
	AlignRight               // Right-aligned.
)

// Block is a block-level node in a [Document]. Blocks are immutable once published in a [Document].
type Block struct {
	Kind      Kind
	Level     int         // Heading level from 1 to 6.
	Text      Content     // Inline content of a paragraph or heading (may be empty for a heading).
	Code      string      // Raw text of a code or HTML block, without a trailing newline.
	Info      string      // Info string following a code block's opening fence.
	Language  string      // First whitespace-delimited token of Info.
	Ordered   bool        // True for an ordered list.
	Start     int         // Starting number of an ordered list.
	Delimiter byte        // List marker delimiter: '.', ')', '-', '*', or '+'.
	Loose     bool        // True if items or blocks within items are separated by blank lines.
	Task      Task        // Task checkbox state of a list item.
	Align     []Align     // Per-column alignment for a table.
	Header    []Content   // Header cells of a table.
	Rows      [][]Content // Body rows of a table.
	Children  []*Block    // Child blocks of a quote, list, or item (an item may be empty).
}

// InlineKind identifies the type of an [Inline] run.
type InlineKind uint8

// Inline kinds.
const (
	Text      InlineKind = iota // Styled or plain text.
	CodeSpan                    // Inline code span.
	Image                       // Inline image; Text holds its alt description (may be empty).
	HTMLTag                     // Verbatim inline HTML tag or comment.
	SoftBreak                   // Source line break rendered as a space (Text is " ").
	HardBreak                   // Explicit line break (Text is "\n").
)

// Link describes the target of a Markdown hyperlink.
type Link struct {
	URL   string // Destination as written (pass to [Resolve]); empty if unsafe or still streaming.
	Title string // Optional title text for the link.
}

// Inline is a single inline run with uniform styling.
type Inline struct {
	Kind          InlineKind
	Text          string // Display text for all kinds.
	Emphasis      bool   // Italic style.
	Strong        bool   // Bold style.
	Strikethrough bool   // Strikethrough style.
	Link          *Link  // Enclosing link, or nil; all runs in the same link share one pointer.
	Source        string // Image destination as written (pass to [Resolve]); empty while still streaming.
	Title         string // Optional title text for an image.
}

// Content is an ordered sequence of flat [Inline] runs with nested styles already combined into each run.
type Content []Inline

// Plain returns the concatenated plain text of c without styling.
func (c Content) Plain() string {
	if len(c) == 1 {
		return c[0].Text
	}
	var sb strings.Builder
	for _, in := range c {
		sb.WriteString(in.Text)
	}
	return sb.String()
}

func (c Content) equal(other Content) bool {
	return slices.EqualFunc(c, other, func(a, b Inline) bool {
		if a.Link != nil && b.Link != nil {
			if *a.Link != *b.Link {
				return false
			}
			a.Link = b.Link
		}
		return a == b
	})
}

// reuse returns old if it is identical to b; otherwise it replaces unchanged children of b with those from old.
func (b *Block) reuse(old *Block) *Block {
	if old == nil || old.Kind != b.Kind {
		return b
	}
	for i := range min(len(b.Children), len(old.Children)) {
		b.Children[i] = b.Children[i].reuse(old.Children[i])
	}
	same := b.Level == old.Level && b.Code == old.Code && b.Info == old.Info && b.Ordered == old.Ordered &&
		b.Start == old.Start && b.Delimiter == old.Delimiter && b.Loose == old.Loose && b.Task == old.Task &&
		b.Text.equal(old.Text) && slices.Equal(b.Align, old.Align) && slices.Equal(b.Children, old.Children) &&
		slices.EqualFunc(b.Header, old.Header, Content.equal) &&
		slices.EqualFunc(b.Rows, old.Rows, func(x, y []Content) bool { return slices.EqualFunc(x, y, Content.equal) })
	if same {
		return old
	}
	return b
}
