// Package display provides the Display chapter of the guide, covering text, badges, progress indicators, and icons.
package display

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter defines the Display chapter's pages and embedded examples.
var Chapter = guide.Chapter{
	Title:   "Display",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "text", Title: "Text",
			Prose: []string{
				"`component.Text` renders a string using one or more styles merged in order: later styles " +
					"override conflicting fields, while text attributes combine. This lets you define small " +
					"reusable styles and compose them.",
				"Text wraps at word boundaries by default; set `TextWrap` to change this behavior. " +
					"`style.WrapTruncate` clamps text to a single line with a trailing ellipsis, and `TextAlign` " +
					"aligns lines within the element.",
				"`Attrs`, `Underline`, and `Link` control character formatting, subject to terminal support. " +
					"`Gradient` interpolates across its color stops over the element's width.",
			},
			Examples: []guide.Example{
				{Title: "Styles", File: "text.go", Symbols: []string{"Notices"}, Preview: Notices()},
				{Title: "Wrapping and alignment", File: "text.go", Symbols: []string{"Fitting"}, Preview: Fitting()},
				{Title: "Formatting", File: "text.go", Symbols: []string{"Inks"}, Preview: Inks()},
			},
		},
		{
			ID: "rich-text", Title: "RichText and spans",
			Prose: []string{
				"`component.RichText` displays multiple text styles within a single paragraph. Pass one " +
					"`text.Span` per styled run (color, attributes, or link). Package `text` also builds spans " +
					"for common tasks: `text.Mark` styles ranges within a string, `text.Parse` converts ANSI " +
					"escape sequences from external output, and `text.Highlight` syntax-highlights code.",
				"`text.Match` performs subsequence matching against a candidate string and returns the " +
					"matched ranges for `text.Mark`. Try typing letters from a river's name in order.",
				"Wide characters such as CJK ideographs and emoji occupy two terminal cells. `text.Width`, " +
					"`text.Wrap`, and `text.Truncate` measure in display cells rather than runes. With " +
					"`TextDirection` set to `style.DirAuto`, right-to-left text such as Hebrew aligns to the right.",
			},
			Examples: []guide.Example{
				{Title: "Spans", File: "rich_text.go", Symbols: []string{"Spans"}, Preview: Spans()},
				{Title: "Search", File: "rich_text.go", Symbols: []string{"Rivers"}, Preview: Rivers()},
				{Title: "Cell widths", File: "rich_text.go", Symbols: []string{"Cells"}, Preview: Cells()},
			},
		},
		{
			ID: "badge", Title: "Badge",
			Prose: []string{
				"`component.Badge` displays a compact status label beside another element. `Tone` sets its " +
					"semantic color and `Icon` places a glyph before the label. Badges use a tinted background " +
					"by default; set `Material` to `style.Solid` for higher emphasis.",
				"When `Label` is empty, a badge displays its numeric `Count` instead. `Max` sets the upper " +
					"limit before the count is capped. Press the button twice to pass the limit.",
			},
			Examples: []guide.Example{
				{Title: "Labels", File: "badge.go", Symbols: []string{"Labels"}, Preview: Labels()},
				{Title: "Counts", File: "badge.go", Symbols: []string{"Unread"}, Preview: Unread()},
			},
		},
		{
			ID: "progress", Title: "Progress",
			Prose: []string{
				"`component.Progress` renders a progress bar from `0` to `Max` (defaulting to `1`). `Buffer` " +
					"shows a secondary value ahead of `Value`, such as buffered media, and `ShowPercent` " +
					"displays the percentage. When total work is unknown, set `Indeterminate` to show ongoing " +
					"activity.",
				"`Value` is a plain number rather than a binding because the user cannot edit it directly. In " +
					"the second example, `state.UseTimer` updates the component ten times per second until it " +
					"reaches its limit. Watch the render count stop under Behavior once the tea is ready.",
			},
			Examples: []guide.Example{
				{Title: "Bars", File: "progress.go", Symbols: []string{"Bars"}, Preview: Bars()},
				{Title: "Timed progress", File: "progress.go", Symbols: []string{"Tea"}, Preview: Tea()},
			},
		},
		{
			ID: "spinner", Title: "Spinner and loading",
			Prose: []string{
				"`component.Spinner` renders an inline activity indicator with an optional `Label`. Set " +
					"`Frames` to a built-in frame set or provide custom glyphs and a frame interval.",
				"`component.LoadingMatrix` fills a larger placeholder area, such as a pane waiting for data. " +
					"`Size` sets the width and height of the grid in tiles.",
				"Under a theme with `style.MotionReduced`, animated loading components automatically become " +
					"static without extra application logic. Toggle the switch in the last example and watch " +
					"the renders under Behavior stop as well.",
			},
			Examples: []guide.Example{
				{Title: "Spinners", File: "spinner.go", Symbols: []string{"Spinners"}, Preview: Spinners()},
				{Title: "LoadingMatrix", File: "spinner.go", Symbols: []string{"Waves"}, Preview: Waves()},
				{Title: "Reduced motion", File: "spinner.go", Symbols: []string{"Still"}, Preview: Still()},
			},
		},
		{
			ID: "icons", Title: "Icons",
			Prose: []string{
				"A `component.Icon` is a one- or two-cell glyph. Built-in icons are defined as constants " +
					"such as `component.IconSearch`, and `Glyph` returns the rendered string for an icon.",
				"Buttons, badges, tabs, and options accept an `Icon` prop. Any string works directly: " +
					"`Icon: \"★\"` does not require a built-in constant.",
			},
			Examples: []guide.Example{
				{Title: "Built-in icons", File: "icons.go", Symbols: []string{"Icons"}, Preview: Icons()},
				{Title: "Custom icons", File: "icons.go", Symbols: []string{"Favorites"}, Preview: Favorites()},
			},
		},
	},
}
