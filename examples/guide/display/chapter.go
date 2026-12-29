// Package display is the chapter "Display" of the guide: text, and small things that say how something is.
package display

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Display",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "text", Title: "Text",
			Prose: []string{
				"`component.Text` shows a string in any number of styles. They are laid over each other: what a " +
					"later one sets wins, and attributes add up. So a program can keep a few styles and combine " +
					"them.",
				"A text wraps between words unless `TextWrap` says otherwise. `style.WrapTruncate` keeps it to " +
					"one line that ends in an ellipsis. `TextAlign` places the lines inside of the element.",
				"`Attrs`, `Underline` and `Link` are how the characters are printed. How much of it shows is up " +
					"to the terminal. `Gradient` runs through its colors across the width of the element.",
			},
			Examples: []guide.Example{
				{Title: "Styles", File: "text.go", Preview: Notices()},
				{Title: "Lines", File: "text_wrap.go", Preview: Fitting()},
				{Title: "Characters", File: "text_ink.go", Preview: Inks()},
			},
		},
		{
			ID: "rich-text", Title: "RichText and spans",
			Prose: []string{
				"`component.RichText` shows several inks in one paragraph. It takes a `text.Span` for each: a piece " +
					"of text with a color, attributes or a link. Package `text` makes them as well: `text.Mark` " +
					"lays inks over parts of a string, `text.Parse` reads the escape sequences in the output of " +
					"another program, and `text.Highlight` colors code.",
				"`text.Match` compares what a user types with a name, and returns the parts that match for " +
					"`text.Mark`. Try letters that a river has in the same order.",
				"A character can take up two cells. `text.Width`, `text.Wrap` and `text.Truncate` count cells. " +
					"With a `TextDirection` of `style.DirAuto`, Hebrew starts at the right.",
			},
			Examples: []guide.Example{
				{Title: "Spans", File: "spans.go", Preview: Spans()},
				{Title: "Search", File: "search.go", Preview: Rivers()},
				{Title: "Cells", File: "cells.go", Preview: Cells()},
			},
		},
		{
			ID: "badge", Title: "Badge",
			Prose: []string{
				"`component.Badge` is a short label for something beside it. Its `Tone` says what it means, and " +
					"an `Icon` goes before the label. It is tinted unless it has another `Material`: " +
					"`style.Solid` stands out more.",
				"Without a label it shows its `Count`. `Max` is the highest number to show. Press the button " +
					"twice to get past it.",
			},
			Examples: []guide.Example{
				{Title: "Labels", File: "badge.go", Preview: Labels()},
				{Title: "Counts", File: "badge_count.go", Preview: Unread()},
			},
		},
		{
			ID: "progress", Title: "Progress",
			Prose: []string{
				"`component.Progress` is a bar that fills up from 0 to `Max`, which is 1 if it is not set. " +
					"`Buffer` is a second value ahead of the first, such as what is loaded already, and " +
					"`ShowPercent` adds the number. While nobody knows how much there is to do, `Indeterminate` " +
					"shows only that something is done.",
				"The value is a plain number and not a binding, as the user does not change it. In the second " +
					"example it comes from `state.UseTimer`, which renders the component ten times a second " +
					"until its limit. Watch the renders stop under Behavior when the tea is ready.",
			},
			Examples: []guide.Example{
				{Title: "Bars", File: "progress.go", Preview: Bars()},
				{Title: "On a timer", File: "progress_timer.go", Preview: Tea()},
			},
		},
		{
			ID: "spinner", Title: "Spinner and loading",
			Prose: []string{
				"`component.Spinner` says in a line that something is happening, with its `Label` beside it. " +
					"`Frames` is the animation: one of those that the library has, or characters of your own and " +
					"the time to show each.",
				"`component.LoadingMatrix` does so in a larger space, such as a pane that is still empty. " +
					"`Size` is the number of tiles on each side.",
				"Some users prefer that nothing moves. Under a theme with `style.MotionReduced` these " +
					"components stand still, and nothing in the program has to ask for it. Turn on the switch in " +
					"the last example, and the renders under Behavior stop as well.",
			},
			Examples: []guide.Example{
				{Title: "Spinners", File: "spinner.go", Preview: Spinners()},
				{Title: "LoadingMatrix", File: "loading_matrix.go", Preview: Waves()},
				{Title: "Reduced motion", File: "reduced_motion.go", Preview: Still()},
			},
		},
		{
			ID: "icons", Title: "Icons",
			Prose: []string{
				"A `component.Icon` is a picture of one or two cells. The built-in ones are constants such as " +
					"`component.IconSearch`, and `Glyph` returns the characters that one is drawn with.",
				"Buttons, badges, tabs and options have an `Icon` among their props. Any characters will do for " +
					"it: `Icon: \"★\"` needs no constant.",
			},
			Examples: []guide.Example{
				{Title: "Built-in icons", File: "icons.go", Preview: Icons()},
				{Title: "Your own", File: "own_icon.go", Preview: Favorites()},
			},
		},
	},
}
