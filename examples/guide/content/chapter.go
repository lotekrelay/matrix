// Package content is the chapter "Content" of the guide: code, documents, changes and logs, and text to select.
package content

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Content",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "code-block", Title: "CodeBlock",
			Prose: []string{
				"`component.CodeBlock` shows `Code` in the colors of its `Language`, which is the name of a language " +
					"or of a file in it. The header names the language, unless `Header` puts something else there.",
				"`LineNumbers` counts the lines. `Gutter` returns an element to stand before a line, and " +
					"`Highlights` the parts of a line to lay another ink over. Click on a dot in the second example " +
					"to move the breakpoint.",
				"A line that is too long is cut off. `TextWrap` wraps it, and an `Overflow` of " +
					"`style.OverflowScroll` lets the reader scroll sideways with the mouse, while the numbers stay " +
					"in place. If the block is `Focusable`, the arrow keys scroll it too. Try all three in the last example.",
			},
			Examples: []guide.Example{
				{Title: "Code", File: "code.go", Preview: Code()},
				{Title: "Gutter and highlights", File: "gutter.go", Preview: Breakpoint()},
				{Title: "Long lines", File: "longlines.go", Preview: LongLines()},
			},
		},
		{
			ID: "markdown", Title: "Markdown",
			Prose: []string{
				"`component.Markdown` shows a document in CommonMark or GitHub Flavored Markdown: headings, lists, " +
					"quotes, tables, code and links. It wraps to the space there is.",
				"A click on a link opens it. With `OnLinkClick` it calls the function in place of that: click on " +
					"the link in the first example.",
				"Code in a document is shown as by a `CodeBlock`. `LineNumbers` and `WrapCode` are for all the " +
					"code in it.",
			},
			Examples: []guide.Example{
				{Title: "A document", File: "document.go", Preview: Document()},
				{Title: "Code in it", File: "documentcode.go", Preview: DocumentCode()},
			},
		},
		{
			ID: "markdown-stream", Title: "Streaming Markdown",
			Prose: []string{
				"A text from a language model arrives in pieces, and between two of them its end is unfinished: a " +
					"`**` is open, or a list has only its bullet. With `Streaming`, `component.Markdown` shows such " +
					"an end as it is going to be.",
				"Press Start. To see the difference, pause within the bold words and turn `Streaming` off: the two " +
					"stars appear.",
				"The text grows on a timer of `state.UseInterval`, which stops at an interval of zero. Under " +
					"Behavior the renders stop when the text is complete.",
			},
			Examples: []guide.Example{{Title: "An answer", File: "streaming.go", Preview: Answer()}},
		},
		{
			ID: "diff-view", Title: "DiffView",
			Prose: []string{
				"`component.DiffView` shows changes. It takes them as a `Patch`, which is what `git diff` prints, or " +
					"works them out from `Old` and `New`.",
				"With `Collapsible` the heading of each change is a button that hides it. Click on one in the first " +
					"example, or press Enter or the left and right arrow keys on it.",
				"`Split` puts the old text beside the new where there are `SplitMinWidth` columns, 80 if it is not " +
					"set. The second example asks for 36. With less, or with `Split` off, they go below " +
					"each other: use the checkbox, or drag the gap beside the preview. `WordDiff` marks what " +
					"differs within a line, and " +
					"`ContextLines` is how many unchanged lines show around a change.",
			},
			Examples: []guide.Example{
				{Title: "A patch", File: "patch.go", Preview: Patch()},
				{Title: "Two texts", File: "compare.go", Preview: Compare()},
			},
		},
		{
			ID: "stream", Title: "Stream",
			Prose: []string{
				"`component.Stream` shows a log. It stays at the end while lines are added. Scroll up in the first " +
					"example and it stays where you are; scroll back down to the end, and it follows again.",
				"Add lines at the end of `Content` and drop them from the front. `ANSI` reads the colors that a " +
					"program has printed. Give the log a height, or it takes the space that its parent has left.",
				"`Search` moves from match to match and hides nothing: type `ready` in the second example, press " +
					"Enter, and then `n` and `N`. A click selects a line, and Shift with a click or an arrow key " +
					"selects more. `y` copies them. `Selected` tells which they are.",
			},
			Examples: []guide.Example{
				{Title: "A growing log", File: "log.go", Preview: Log()},
				{Title: "Search and select", File: "logselect.go", Preview: LogSearch()},
			},
		},
		{
			ID: "selectable", Title: "Selectable",
			Prose: []string{
				"Text inside of a `component.Selectable` can be selected with the mouse, across all the elements in " +
					"it. A double click selects a word. Ctrl+C copies, and `CopyOnRelease` copies as soon as the mouse " +
					"button is up.",
				"If it is `Focusable`, the keys work as well: Tab to it, move with the arrow keys, and hold Shift " +
					"to select. `OnSelect` is called with the text.",
				"The arrows in the first example have `Ornament` in their style, so they are never part of the " +
					"text; the space that they take up is. In the second, `OnCopy` changes what goes to the clipboard: " +
					"select something and press Ctrl+C.",
			},
			Examples: []guide.Example{
				{Title: "Selecting", File: "selecting.go", Preview: Selecting()},
				{Title: "Copying", File: "copying.go", Preview: Copying()},
			},
		},
	},
}
