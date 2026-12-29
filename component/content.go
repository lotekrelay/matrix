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

// Lines configures per-line annotations for line-oriented text components.
type Lines struct {
	LineNumbers bool                                        // Displays 1-based line numbers.
	Gutter      func(line int) element.Node                 // Renders custom content before each 0-based line.
	Highlights  func(line int, content string) []text.Range // Returns ranges to highlight within a line.
}

// CodeBlockProps configures a [CodeBlock].
type CodeBlockProps struct {
	Props
	Lines
	Code     string       // Source code to display.
	Language string       // Language name or filename used for syntax highlighting.
	Header   element.Node // Optional header above the code; nil displays the language name.
}

// CodeBlock renders syntax-highlighted source code. Long lines are clipped unless TextWrap enables wrapping.
func CodeBlock(props CodeBlockProps) *element.Element {
	return content.CodeBlock(content.CodeBlockProps{
		Props: widget.Props(props.Props), Lines: widget.Lines(props.Lines), Code: props.Code, Language: props.Language,
		Header: props.Header,
	})
}

// MarkdownProps configures a [Markdown] view.
type MarkdownProps struct {
	Props
	Content     string                                                     // CommonMark or GitHub Flavored Markdown source.
	BaseURL     string                                                     // Base URL used to resolve relative links and images.
	Streaming   bool                                                       // Optimizes rendering for incremental content by handling incomplete trailing syntax.
	LineNumbers bool                                                       // Displays line numbers in fenced code blocks.
	WrapCode    bool                                                       // Wraps long lines inside code blocks.
	OnLinkClick func(url string)                                           // Overrides default link-opening behavior when a link is clicked.
	LoadImage   func(ctx context.Context, src string) (image.Image, error) // Loads image URLs; nil displays the image alt text instead.
}

// Markdown renders a formatted Markdown document.
func Markdown(props MarkdownProps) *element.Element {
	return content.Markdown(content.MarkdownProps{
		Props: widget.Props(props.Props), Content: props.Content, BaseURL: props.BaseURL, Streaming: props.Streaming,
		LineNumbers: props.LineNumbers, WrapCode: props.WrapCode, OnLinkClick: props.OnLinkClick,
		LoadImage: props.LoadImage,
	})
}

// DiffViewProps configures a [DiffView].
type DiffViewProps struct {
	Props
	Patch         string // Unified diff to display; takes precedence over Old and New.
	Old           string // Original text when Patch is empty.
	New           string // Modified text when Patch is empty.
	FileName      string // File name used for the header and syntax highlighting.
	Split         bool   // Displays old and new text side by side when width permits.
	SplitMinWidth int    // Minimum column width required for side-by-side Split mode.
	WordDiff      bool   // Highlights intra-line changes.
	Collapsible   bool   // Allows collapsing individual diff hunks.
	ContextLines  int    // Number of unchanged context lines shown around changes between Old and New.
	NoGutter      bool   // Hides line numbers.
}

// DiffView renders differences between two texts or a unified diff patch.
func DiffView(props DiffViewProps) *element.Element {
	return content.DiffView(content.DiffViewProps{
		Props: widget.Props(props.Props), Patch: props.Patch, Old: props.Old, New: props.New, FileName: props.FileName,
		Split: props.Split, SplitMinWidth: props.SplitMinWidth, WordDiff: props.WordDiff, Collapsible: props.Collapsible,
		ContextLines: props.ContextLines, NoGutter: props.NoGutter,
	})
}

// LineRange represents a half-open 0-based range of lines [Start, End).
type LineRange struct {
	Start int // Inclusive start line index.
	End   int // Exclusive end line index.
}

// StreamProps configures a [Stream].
type StreamProps struct {
	Props
	Lines
	Content  []string              // Log lines; append to the end and trim from the front to preserve cached line state.
	ANSI     bool                  // Parses ANSI escape sequences for colors and hyperlinks.
	Search   Filter                // Search bar that jumps between matches without filtering out non-matching lines.
	Selected state.Prop[LineRange] // Selected line range; pressing y copies the selected lines.
}

// Stream renders a scrollable log view that follows newly appended lines until the user scrolls up.
func Stream(props StreamProps) *element.Element {
	return content.Stream(content.StreamProps[LineRange]{
		Props: widget.Props(props.Props), Lines: widget.Lines(props.Lines), Content: props.Content, ANSI: props.ANSI,
		Search: widget.Filter(props.Search), Selected: props.Selected,
	})
}

// SelectableProps configures a [Selectable] container.
type SelectableProps struct {
	Props
	CopyOnRelease bool              // Copies selected text automatically when the mouse button is released.
	OnSelect      func(text string) // Called whenever the selected text changes.
}

// Selectable enables mouse text selection across children, and keyboard selection when Focusable is true. Use OnCopy
// to customize the copied text.
func Selectable(props SelectableProps, children ...element.Node) *element.Element {
	return content.Selectable(content.SelectableProps{
		Props: widget.Props(props.Props), CopyOnRelease: props.CopyOnRelease, OnSelect: props.OnSelect,
	}, children...)
}

// InspectorProps configures an [Inspector].
type InspectorProps struct {
	Props
	Value    any // Go value to inspect.
	MaxDepth int // Maximum nesting depth to traverse.
	MaxItems int // Maximum number of items to display.
}

// Inspector displays any Go value as an expandable [Tree] of its fields and elements.
func Inspector(props InspectorProps) *element.Element {
	return list.Inspector(list.InspectorProps{
		Props: widget.Props(props.Props), Value: props.Value, MaxDepth: props.MaxDepth, MaxItems: props.MaxItems,
	})
}
