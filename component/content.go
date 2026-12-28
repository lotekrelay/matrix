package component

import (
	"context"
	"image"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/content"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/text"
)

// Lines is how a component that shows text line by line annotates the lines.
type Lines struct {
	LineNumbers bool                                        // Shows line numbers, from 1.
	Gutter      func(line int) element.Node                 // Draws what stands before a line, by its index.
	Highlights  func(line int, content string) []text.Range // Returns the parts of a line to highlight.
}

// CodeBlockProps are the props of a [CodeBlock].
type CodeBlockProps struct {
	Props
	Lines
	Code     string       // The code.
	Language string       // Name of its language, or of a file in it.
	Header   element.Node // Shown above the code; nil names the language.
}

// CodeBlock shows code with syntax highlighting. Lines that do not fit are cut off unless its TextWrap wraps them.
func CodeBlock(props CodeBlockProps) *element.Element {
	return content.CodeBlock(content.CodeBlockProps{
		Props: widget.Props(props.Props), Lines: widget.Lines(props.Lines), Code: props.Code, Language: props.Language,
		Header: props.Header,
	})
}

// MarkdownProps are the props of a [Markdown].
type MarkdownProps struct {
	Props
	Content     string                                                     // The document, in CommonMark or GitHub Flavored Markdown.
	BaseURL     string                                                     // URL that relative links and images start from.
	Streaming   bool                                                       // Content is still being written, so what is unfinished at its end is shown as it is going to be.
	LineNumbers bool                                                       // Shows line numbers in code blocks.
	WrapCode    bool                                                       // Wraps long lines in code blocks.
	OnLinkClick func(url string)                                           // Called on a click on a link, in place of opening it.
	LoadImage   func(ctx context.Context, src string) (image.Image, error) // Loads an image; nil shows its description instead.
}

// Markdown shows a formatted document.
func Markdown(props MarkdownProps) *element.Element {
	return content.Markdown(content.MarkdownProps{
		Props: widget.Props(props.Props), Content: props.Content, BaseURL: props.BaseURL, Streaming: props.Streaming,
		LineNumbers: props.LineNumbers, WrapCode: props.WrapCode, OnLinkClick: props.OnLinkClick,
		LoadImage: props.LoadImage,
	})
}

// DiffViewProps are the props of a [DiffView].
type DiffViewProps struct {
	Props
	Patch         string // The changes as a unified diff. It goes before Old and New.
	Old           string // Text before the changes.
	New           string // Text after the changes.
	FileName      string // Name of the file, for the heading and the syntax highlighting.
	Split         bool   // Shows the old text beside the new, not above it, where there is room.
	SplitMinWidth int    // Fewest columns that Split needs.
	WordDiff      bool   // Highlights what differs within a line.
	Collapsible   bool   // Lets the user hide single changes.
	ContextLines  int    // Unchanged lines to show around a change of Old to New.
	NoGutter      bool   // Leaves out the line numbers.
}

// DiffView shows the changes from one text to another.
func DiffView(props DiffViewProps) *element.Element {
	return content.DiffView(content.DiffViewProps{
		Props: widget.Props(props.Props), Patch: props.Patch, Old: props.Old, New: props.New, FileName: props.FileName,
		Split: props.Split, SplitMinWidth: props.SplitMinWidth, WordDiff: props.WordDiff, Collapsible: props.Collapsible,
		ContextLines: props.ContextLines, NoGutter: props.NoGutter,
	})
}

// LineRange is the lines of a text from Start up to End, counted from 0.
type LineRange struct {
	Start int // First line.
	End   int // Line after the last.
}

// StreamProps are the props of a [Stream].
type StreamProps struct {
	Props
	Lines
	Content  []string              // The lines. Add to the end and drop from the front to keep what is known of the others.
	ANSI     bool                  // Reads colors and links from the escape sequences in the lines.
	Search   Filter                // Search field for the lines. It moves from match to match and hides none.
	Selected state.Prop[LineRange] // Lines that are selected. The key y copies them.
}

// Stream shows a log. It stays at the end while lines are added, unless the user has scrolled up.
func Stream(props StreamProps) *element.Element {
	return content.Stream(content.StreamProps[LineRange]{
		Props: widget.Props(props.Props), Lines: widget.Lines(props.Lines), Content: props.Content, ANSI: props.ANSI,
		Search: widget.Filter(props.Search), Selected: props.Selected,
	})
}

// SelectableProps are the props of a [Selectable].
type SelectableProps struct {
	Props
	CopyOnRelease bool              // Copies the selection when the mouse button is released.
	OnSelect      func(text string) // Called when the selection has changed.
}

// Selectable lets the user select text in children with the mouse, and with the keys if it is Focusable. OnCopy can
// change what is copied.
func Selectable(props SelectableProps, children ...element.Node) *element.Element {
	return content.Selectable(content.SelectableProps{
		Props: widget.Props(props.Props), CopyOnRelease: props.CopyOnRelease, OnSelect: props.OnSelect,
	}, children...)
}

// InspectorProps are the props of an [Inspector].
type InspectorProps struct {
	Props
	Value    any // The value to show.
	MaxDepth int // Most levels to go into it.
	MaxItems int // Most values to show.
}

// Inspector shows any Go value as a [Tree] of its parts.
func Inspector(props InspectorProps) *element.Element {
	return list.Inspector(list.InspectorProps{
		Props: widget.Props(props.Props), Value: props.Value, MaxDepth: props.MaxDepth, MaxItems: props.MaxItems,
	})
}
