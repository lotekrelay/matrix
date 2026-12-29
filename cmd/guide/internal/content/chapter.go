// Package content defines the Content chapter of the guide: code blocks, Markdown, diffs, log streams, and selectable text.
package content

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter holds the Content chapter's pages and embedded example sources.
var Chapter = guide.Chapter{
	Title:   "Content",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "code-block", Title: "CodeBlock",
			Prose: []string{
				"`component.CodeBlock` renders `Code` with syntax highlighting for `Language`, which accepts either a " +
					"language name or a filename. By default the header shows the language name; set `Header` to override it.",
				"`LineNumbers` displays line numbers, `Gutter` renders a custom element before each line, and " +
					"`Highlights` marks inline ranges with custom styling. Click a dot in the second example to move " +
					"the breakpoint.",
				"Long lines are clipped by default. Set `TextWrap` to wrap them, or set `Overflow` to " +
					"`style.OverflowScroll` for horizontal mouse scrolling with fixed line numbers. Enable `Focusable` " +
					"to scroll with the arrow keys as well. Try all three modes in the last example.",
			},
			Examples: []guide.Example{
				{Title: "Code", File: "code_block.go", Symbols: []string{"Code"}, Preview: Code()},
				{Title: "Gutter and highlights", File: "code_block.go", Symbols: []string{"Breakpoint"}, Preview: Breakpoint()},
				{Title: "Long lines", File: "code_block.go", Symbols: []string{"LongLines"}, Preview: LongLines()},
			},
		},
		{
			ID: "markdown", Title: "Markdown",
			Prose: []string{
				"`component.Markdown` renders CommonMark and GitHub Flavored Markdown, including headings, lists, " +
					"blockquotes, tables, code, and links. Text wraps to the available width.",
				"Clicking a link opens it by default. Provide `OnLinkClick` to handle link clicks yourself instead: " +
					"click the link in the first example.",
				"Fenced code blocks render using `CodeBlock`. `LineNumbers` and `WrapCode` configure every code " +
					"block in the document.",
			},
			Examples: []guide.Example{
				{Title: "Document", File: "markdown.go", Symbols: []string{"Document"}, Preview: Document()},
				{Title: "Code blocks", File: "markdown.go", Symbols: []string{"DocumentCode"}, Preview: DocumentCode()},
			},
		},
		{
			ID: "markdown-stream", Title: "Streaming Markdown",
			Prose: []string{
				"Text streamed from a language model arrives in chunks, so the trailing syntax is often incomplete: " +
					"an unclosed `**`, or a list item with only its bullet. With `Streaming` enabled, `component.Markdown` " +
					"renders incomplete trailing syntax cleanly as it arrives.",
				"Press Start. To see the difference, pause inside the bold text and turn `Streaming` off: " +
					"the literal `**` markers appear.",
				"This example appends text on a `state.UseInterval` timer, which stops when given a zero interval. " +
					"Under Behavior, renders stop as soon as the text is complete.",
			},
			Examples: []guide.Example{{Title: "Streaming answer", File: "markdown_stream.go", Preview: Answer()}},
		},
		{
			ID: "diff-view", Title: "DiffView",
			Prose: []string{
				"`component.DiffView` renders text diffs. Pass unified diff output such as `git diff` via `Patch`, " +
					"or let it compute the diff directly from `Old` and `New`.",
				"With `Collapsible` enabled, each hunk header toggles that section open or closed. Click a header " +
					"in the first example, or focus it and press Enter or the left and right arrow keys.",
				"`Split` places the old and new versions side by side when at least `SplitMinWidth` columns are " +
					"available (default 80; the second example uses 36). In narrower layouts or with `Split` off, changes " +
					"render unified: toggle the checkbox or drag the divider beside the preview. `WordDiff` highlights " +
					"changes within a line, and `ContextLines` controls how many unchanged lines surround each change.",
			},
			Examples: []guide.Example{
				{Title: "Patch", File: "diff_view.go", Symbols: []string{"Patch"}, Preview: Patch()},
				{Title: "Comparing text", File: "diff_view.go", Symbols: []string{"Compare"}, Preview: Compare()},
			},
		},
		{
			ID: "stream", Title: "Stream",
			Prose: []string{
				"`component.Stream` displays a scrolling log and stays pinned to the bottom as new lines arrive. " +
					"Scroll up in the first example to hold your position; scroll back to the bottom to resume following.",
				"Append new lines to the end of `Content` and drop old ones from the front. `ANSI` parses ANSI " +
					"escape codes for colored output. Give the stream an explicit height, or it fills the remaining " +
					"space in its parent.",
				"`Search` jumps between matches without hiding other lines: type `ready` in the second example, " +
					"press Enter, and step through matches with `n` and `N`. Click to select a line, use Shift with " +
					"clicks or arrow keys to extend the selection, and press `y` to copy. `Selected` tracks the current " +
					"line selection.",
			},
			Examples: []guide.Example{
				{Title: "Live log", File: "stream.go", Symbols: []string{"Log"}, Preview: Log()},
				{Title: "Search and select", File: "stream.go", Symbols: []string{"LogSearch"}, Preview: LogSearch()},
			},
		},
		{
			ID: "selectable", Title: "Selectable",
			Prose: []string{
				"`component.Selectable` lets users select text with the mouse across all elements inside it. " +
					"Double-click selects a word, Ctrl+C copies the selection, and `CopyOnRelease` copies automatically " +
					"when the mouse button is released.",
				"When `Focusable` is set, keyboard selection works too: press Tab to focus, move with the arrow " +
					"keys, and hold Shift to select. `OnSelect` is called with the selected text.",
				"In the first example, the arrows set `Ornament` in their style, so the glyphs themselves are " +
					"excluded from the selected text while the space they occupy is preserved. In the second example, " +
					"`OnCopy` modifies what goes to the clipboard: select some text and press Ctrl+C.",
			},
			Examples: []guide.Example{
				{Title: "Selecting", File: "selectable.go", Symbols: []string{"Selecting"}, Preview: Selecting()},
				{Title: "Copying", File: "selectable.go", Symbols: []string{"Copying"}, Preview: Copying()},
			},
		},
	},
}
