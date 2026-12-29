// Package layout is the chapter "Layout" of the guide: boxes, and how they share the space there is.
package layout

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Layout",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "box", Title: "Box",
			Prose: []string{
				"`component.Box` is what everything else is made of. It lays out its children below each other, " +
					"and its style says what is around them: `Padding` is space inside of the `Border`, and " +
					"`Margin` is space outside of it.",
				"A `Material` makes a surface of it. `Tone` is the meaning of its color, and the text on it is " +
					"given a color that can be read there.",
				"Content that does not fit shows outside of the box, unless `Overflow` says otherwise: " +
					"`style.OverflowHidden` cuts it off, and `style.OverflowScroll` lets it scroll as well. In the " +
					"last example, turn the wheel over the text. `Scroll` is bound to state, so the component " +
					"renders with every step, and the button can set it back.",
			},
			Examples: []guide.Example{
				{Title: "Border and padding", File: "box.go", Preview: Ticket()},
				{Title: "Materials", File: "box_materials.go", Preview: Materials()},
				{Title: "Overflow", File: "box_scroll.go", Preview: Offset()},
			},
		},
		{
			ID: "row-col", Title: "Row and Col",
			Prose: []string{
				"`component.Row` is a box with its children side by side, and `component.Col` one with its " +
					"children below each other. `Gap` is the space between them. `JustifyContent` places them " +
					"along that direction, and `AlignItems` across it. Press the button to see the places.",
				"A child takes the space that its content needs. `FlexGrow` gives it a share of what is left " +
					"over. To divide all of the space and not only the rest, set `FlexBasis` to `style.Zero` as " +
					"well. Where there is too little, children give way unless their `FlexShrink` is `style.Off`.",
				"With `FlexWrap` a row goes on in another line. Resize the terminal, or drag the gap beside " +
					"the preview, to give the examples more room or less. Alt+E hides Behavior, which leaves " +
					"its room to the preview.",
			},
			Examples: []guide.Example{
				{Title: "Alignment", File: "row_col.go", Preview: Alignment()},
				{Title: "Shares", File: "row_grow.go", Preview: Shares()},
				{Title: "Wrapping", File: "row_wrap.go", Preview: Herbs()},
			},
		},
		{
			ID: "grid", Title: "Grid",
			Prose: []string{
				"`component.Grid` puts its children into rows and columns at once. `GridTemplateColumns` has a " +
					"length for each column: a number of cells, or with `style.Fr` a share of what is left. " +
					"Children fill the grid row by row.",
				"`style.AutoFit` repeats a column as often as it fits. With `style.MinMax` the columns have a " +
					"least width and share the rest, so a list of tiles suits every width without a condition.",
				"A child can cover several columns or rows with `ColumnSpan` and `RowSpan`, and `GridColumn` " +
					"and `GridRow` put it in a place of its own. The others go around it, as in the dashboard.",
			},
			Examples: []guide.Example{
				{Title: "Columns", File: "grid.go", Preview: Tracks()},
				{Title: "As many as fit", File: "grid_fit.go", Preview: Year()},
				{Title: "A dashboard", File: "grid_dashboard.go", Preview: Dashboard()},
			},
		},
		{
			ID: "spacer-divider", Title: "Spacer and Divider",
			Prose: []string{
				"`component.Spacer` takes up the space that is left over in a row or a column, which pushes " +
					"what is around it apart. Several of them share that space.",
				"`component.Divider` is a line. It goes across, with its `Label` in the middle if it has one, or " +
					"from the top down if its `FlexDirection` is `style.Column`. It is one side of a border, " +
					"so a `Border` gives it another frame or color.",
			},
			Examples: []guide.Example{
				{Title: "Spacer", File: "spacer.go", Preview: Bars()},
				{Title: "Divider", File: "divider.go", Preview: Menu()},
			},
		},
		{
			ID: "scroll-view", Title: "ScrollView",
			Prose: []string{
				"`component.ScrollView` shows a part of content that is larger than itself. It scrolls by the " +
					"wheel, by the scrollbar, and by keys once it has the focus: the arrows, Page Up and Page " +
					"Down, Home and End. The arrows to the side scroll to what is too wide.",
				"With `FollowEnd` it stays at the end while content is added, as a log does. Scroll up in the " +
					"second example and it stays where you are. Press End and it follows again.",
				"To know how far it is scrolled, bind `Scroll`. To bring something into view there is no need " +
					"to compute an offset: take hold of the element with a ref, and call its `ScrollIntoView`.",
			},
			Examples: []guide.Example{
				{Title: "Scrolling", File: "scroll_view.go", Preview: Stations()},
				{Title: "Following the end", File: "scroll_follow.go", Preview: Arrivals()},
				{Title: "Into view", File: "scroll_into_view.go", Preview: Floors()},
			},
		},
		{
			ID: "split-pane", Title: "SplitPane",
			Prose: []string{
				"`component.SplitPane` shows two panes with a line between them, which the user drags. The line " +
					"can have the focus, and then the arrow keys move it. `MinFirst` and `MinSecond` are the " +
					"fewest cells that the panes keep.",
				"`Ratio` is the share of the first pane, from 0 to 1. Bound to state, as in the second example, " +
					"it can be shown and set. Otherwise the pane keeps it, from a half or a `state.Default`.",
				"A `FlexDirection` of `style.Column` puts one pane above the other. A pane can hold another " +
					"split pane.",
				"Panes that are set apart by what is in them need no line. With a `Material` of `style.Plain` " +
					"there is a gap between them, and the line shows while the mouse or the focus is on it. A " +
					"pane that is nil leaves the room to the other one, which keeps its state: type into the " +
					"draft of the last example, and take the notes away. This guide has one of each: drag the " +
					"line beside its pages, or the gap beside the preview.",
			},
			Examples: []guide.Example{
				{Title: "Two panes", File: "split_pane.go", Preview: Letters()},
				{Title: "The ratio", File: "split_ratio.go", Preview: Ratio()},
				{Title: "Nested", File: "split_nested.go", Preview: Nested()},
				{Title: "Panels", File: "split_plain.go", Preview: Panels()},
			},
		},
		{
			ID: "dock", Title: "Dock",
			Prose: []string{
				"`component.Dock` keeps the ratios of all the split panes inside of it in one map, to save a " +
					"layout and bring it back. It does not place anything: the split panes do that. Each that is " +
					"to be kept needs an `ID`, which is its key in the map.",
				"Drag the lines and watch the numbers. The button puts the map back that the editor has " +
					"started with. A program could write the map to a file in the same way, and read it at the " +
					"next start.",
			},
			Examples: []guide.Example{
				{Title: "An editor", File: "dock.go", Preview: Editor()},
			},
		},
		{
			ID: "responsive", Title: "Responsive",
			Prose: []string{
				"There are two ways to suit the space there is. `component.Responsive` calls a function with " +
					"its size and shows what that returns, for when there is something else to show.",
				"If only the style differs, a `style.When` with `style.MinWidth` or `style.MaxWidth` is enough. " +
					"It goes by the width that the parent offers, and nothing is rendered for it.",
				"Resize the terminal, or drag the gap beside the preview, and watch the " +
					"number of renders under Behavior. It goes up in the first example, and stays in the second. Where " +
					"Behavior is beside the preview, Alt+E hides it, which makes the preview wider.",
			},
			Examples: []guide.Example{
				{Title: "By rendering", File: "responsive.go", Preview: Weather()},
				{Title: "By style", File: "responsive_when.go", Preview: Contact()},
			},
		},
		{
			ID: "card", Title: "Card",
			Prose: []string{
				"`component.Card` is a panel with places for what panels usually have: a `Title` and a " +
					"`Subtitle` above the content, and below it a `Footer` at the start and `Actions` at the end. " +
					"A `Header` takes the place of the two titles.",
				"It is raised unless its `Elevation` is `style.Flat`, which leaves only a line around it. " +
					"`Material` and `Tone` work as on a box, and the title takes the tone.",
				"With `OnClose` it has a close button. The card does not go away by itself: the function " +
					"changes the state that shows it.",
			},
			Examples: []guide.Example{
				{Title: "The parts", File: "card.go", Preview: Invitation()},
				{Title: "Surfaces", File: "card_looks.go", Preview: Looks()},
				{Title: "Closing", File: "card_close.go", Preview: Tip()},
			},
		},
	},
}
