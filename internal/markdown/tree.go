// Package markdown reads documents in CommonMark and GitHub Flavored Markdown into a tree of blocks with styled text.
// The tree knows nothing of colors or layout.
//
// [Parse] reads a document. [Document.Update] reads the next version of one, which is fast if only its end is
// different, and keeps the pointers of all blocks that did not change. Both can be told that the document is still
// being written, and then read what is unfinished at its end as what it is going to be.
package markdown

import (
	"slices"
	"strings"
)

// Kind is what a [Block] is. It decides which fields of the block are set.
type Kind uint8

// Kinds of blocks.
const (
	Paragraph Kind = iota // Text.
	Heading               // Text with a Level.
	CodeBlock             // Code, with its Info and Language if it is fenced.
	Quote                 // Children.
	List                  // Children, which are all of kind Item. Ordered, Start, Delimiter and Loose are how to show it.
	Item                  // Children, with a Task.
	Rule                  // A line between two parts of the document.
	Table                 // Align, Header and Rows, which all have the same number of columns.
	HTMLBlock             // Code, to show as it is written.
)

// Task is the state of the checkbox of an [Item].
type Task uint8

// States of a checkbox.
const (
	NoTask Task = iota // There is no checkbox.
	Todo               // Not checked.
	Done               // Checked.
)

// Align is where the text in a column of a [Table] stands.
type Align uint8

// Alignments of a column.
const (
	AlignNone   Align = iota // The table does not say.
	AlignLeft                // At the left.
	AlignCenter              // In the center.
	AlignRight               // At the right.
)

// Block is a part of a document. It is never modified once it is in a [Document].
type Block struct {
	Kind      Kind
	Level     int         // Level of a heading, from 1 to 6.
	Text      Content     // Text of a paragraph or heading. It is empty for a heading without any.
	Code      string      // Lines of a code or HTML block, without a line break at the end.
	Info      string      // All that follows the opening fence of a code block.
	Language  string      // First word of Info.
	Ordered   bool        // The items of a list have numbers.
	Start     int         // Number of the first item of an ordered list.
	Delimiter byte        // What marks the items of a list: '.' or ')' after a number, or the bullet '-', '*' or '+'.
	Loose     bool        // The items of a list have space between them, and so do the blocks in them.
	Task      Task        // Checkbox of an item.
	Align     []Align     // Alignment of each column of a table.
	Header    []Content   // Cells in the heading of a table.
	Rows      [][]Content // Cells in the other rows of a table.
	Children  []*Block    // Blocks in a quote, list or item. An item can be empty.
}

// InlineKind is what an [Inline] is.
type InlineKind uint8

// Kinds of inlines.
const (
	Text      InlineKind = iota // Plain text.
	CodeSpan                    // Code within text.
	Image                       // An image. Text is its description, which can be empty.
	HTMLTag                     // A tag or comment in HTML, to show as it is written.
	SoftBreak                   // The end of a line in the source. Text is a space.
	HardBreak                   // A line break to keep. Text is "\n".
)

// Link is where a link leads.
type Link struct {
	URL   string // The address as written, for [Resolve]. It is empty if it is unsafe, or still being written.
	Title string // Text to show about the link.
}

// Inline is a run of text in one style.
type Inline struct {
	Kind          InlineKind
	Text          string // What to show, for all kinds.
	Emphasis      bool   // In italics.
	Strong        bool   // In bold.
	Strikethrough bool   // Crossed out.
	Link          *Link  // The link that the text is part of, or nil. All runs of one link have the same pointer.
	Source        string // Address of an image as written, for [Resolve]. It is empty if it is still being written.
	Title         string // Title of an image.
}

// Content is text as a list of runs, in order. The styles that are around each other in the source are combined in
// each run, so there is nothing nested in it.
type Content []Inline

// Plain returns the text without its styles.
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

// reuse returns old if it equals b. If not, it returns b with those blocks of old in it that did not change.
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
