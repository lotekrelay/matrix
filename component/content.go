package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// DiffMode selects unified or side-by-side display in [DiffView].
type DiffMode uint8

// Diff layout modes.
const (
	DiffUnified DiffMode = iota // Single-column unified diff.
	DiffSplit                   // Side-by-side diff collapsing to unified when narrow.
)

// String returns "unified" or "split".
func (m DiffMode) String() string {
	panic("not implemented")
}

// DiffViewProps configures a [DiffView].
type DiffViewProps struct {
	Unified       string      // Unified diff patch text; takes precedence over Old and New.
	Old           string      // Original text diffed against New when Unified is empty.
	New           string      // Updated text diffed against Old when Unified is empty.
	FileName      string      // Header filename and syntax-highlighting hint.
	Mode          DiffMode    // Unified or side-by-side layout.
	SplitMinWidth int         // Minimum column width required for DiffSplit.
	WordDiff      bool        // Highlight intraline token-level changes.
	ShowGutter    *bool       // Show line-number gutters; nil defaults to true.
	Collapsible   bool        // Allow collapsing individual diff hunks.
	ContextLines  int         // Context lines around edits when diffing Old and New.
	ID            string      // Container identifier.
	Style         style.Style // Outer container style overrides.
}

// DiffView renders a syntax-highlighted unified or side-by-side diff.
func DiffView(props DiffViewProps) *element.Element {
	panic("not implemented")
}

// FilePickerProps configures a filesystem [FilePicker].
type FilePickerProps struct {
	Dir               string       // Semi-controlled directory path.
	DefaultDir        string       // Initial directory when Dir is empty.
	AllowedExtensions []string     // Case-insensitive extension allowlist for selectable files.
	ShowHidden        bool         // Include hidden dotfiles and OS-hidden entries.
	ShowSize          bool         // Show formatted file sizes on file rows.
	ShowPermissions   bool         // Show file mode strings on each row.
	FileAllowed       bool         // Allow selecting files.
	DirAllowed        bool         // Allow selecting directories directly.
	Height            int          // Container height in rows when Style.Height is auto.
	ID                string       // Focus and element identifier.
	AutoFocus         bool         // Claim focus automatically on mount.
	Style             style.Style  // Outer surface style overrides.
	OnSelect          func(string) // Called with the chosen path on activation.
	OnHighlight       func(string) // Called with the highlighted entry path on cursor movement.
}

// FilePicker renders an interactive filesystem browser with filtering and hidden-file toggle.
func FilePicker(props FilePickerProps) *element.Element {
	panic("not implemented")
}

// InspectorProps configures a reflection-based [Inspector] tree viewer.
type InspectorProps struct {
	Value     any            // Go value inspected via reflection.
	Label     string         // Root tree node label.
	MaxDepth  int            // Maximum recursion depth before truncating.
	MaxItems  int            // Maximum total reflected nodes generated.
	ID        string         // Focus and element identifier.
	AutoFocus bool           // Claim focus automatically on mount.
	Style     style.Style    // Tree container style overrides.
	OnSelect  func(TreeNode) // Called when tree selection changes.
}

// Inspector reflects Value into a navigable [Tree].
func Inspector(props InspectorProps) *element.Element {
	panic("not implemented")
}

// MarkdownProps configures a [Markdown] document viewer.
type MarkdownProps struct {
	Content         string                                 // CommonMark/GFM source text.
	BaseURL         string                                 // Base URL used to resolve relative links.
	MaxWidth        int                                    // Maximum line width in cells.
	ShowLineNumbers bool                                   // Show line-number gutters in code blocks.
	SoftWrapCode    bool                                   // Soft-wrap long lines inside code blocks.
	Streaming       bool                                   // Render incomplete trailing blocks smoothly while streaming.
	OnLinkClick     func(url string)                       // Called when a rendered link is clicked.
	ImageLoader     func(src string) *graphics.Framebuffer // Optional loader resolving image sources to framebuffers.
	Style           style.Style                            // Root column style overrides.
	ID              string                                 // Root element identifier.
}

// Markdown incrementally parses and renders CommonMark and GFM content.
func Markdown(props MarkdownProps) *element.Element {
	panic("not implemented")
}

// CodeBlockProps configures a standalone [CodeBlock].
type CodeBlockProps struct {
	Code            string       // Source code text to highlight.
	Lang            string       // Language name or filename hint.
	ShowLineNumbers bool         // Show a 1-based line-number gutter.
	SoftWrap        bool         // Wrap long lines instead of clipping.
	Header          element.Node // Custom header node replacing the default language label.
	Style           style.Style  // Container style overrides.
	ID              string       // Container identifier.
}

// CodeBlock renders syntax-highlighted source code with optional line numbers and wrapping.
func CodeBlock(props CodeBlockProps) *element.Element {
	panic("not implemented")
}

// SelectableProps configures a [Selectable] text-selection wrapper.
type SelectableProps struct {
	ID            string                       // Focus and element identifier.
	Focusable     bool                         // Enable keyboard caret navigation and selection.
	AutoFocus     bool                         // Claim focus automatically when Focusable is true.
	CopyOnRelease bool                         // Copy selected text automatically on mouse release.
	OnSelect      func(string)                 // Called whenever the selected text changes.
	OnCopy        func(text string, err error) // Called after copying selected text to the clipboard.
	Style         style.Style                  // Wrapper layout overrides.
}

// Selectable enables drag and keyboard text selection over read-only child elements.
func Selectable(props SelectableProps, children ...element.Node) *element.Element {
	panic("not implemented")
}
