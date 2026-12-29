// Package layout provides the Layout chapter of the guide, covering boxes, flex, grid, scrolling, split panes, and responsive layouts.
package layout

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter defines the Layout chapter's pages and embedded examples.
var Chapter = guide.Chapter{
	Title:   "Layout",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "box", Title: "Box",
			Prose: []string{
				"`component.Box` is the base layout container. By default it stacks children vertically. " +
					"`Padding` adds space inside the `Border`, and `Margin` adds space outside it.",
				"Setting `Material` gives the box a surface background. `Tone` selects its semantic color " +
					"and automatically chooses a readable foreground color for text inside.",
				"By default, content that exceeds the box's bounds overflows visually. Set `Overflow` to " +
					"`style.OverflowHidden` to clip it, or `style.OverflowScroll` to make it scrollable. In " +
					"the last example, scroll with the mouse wheel over the text: `Scroll` is bound to state, " +
					"so the component re-renders on each scroll step and the button can reset the offset.",
			},
			Examples: []guide.Example{
				{Title: "Border and padding", File: "box.go", Symbols: []string{"Ticket"}, Preview: Ticket()},
				{Title: "Materials", File: "box.go", Symbols: []string{"Materials"}, Preview: Materials()},
				{Title: "Overflow", File: "box.go", Symbols: []string{"Offset"}, Preview: Offset()},
			},
		},
		{
			ID: "row-col", Title: "Row and Col",
			Prose: []string{
				"`component.Row` arranges children horizontally, and `component.Col` stacks them vertically. " +
					"`Gap` sets the spacing between children. `JustifyContent` aligns children along the main " +
					"axis, and `AlignItems` aligns them along the cross axis. Press the button to cycle through " +
					"alignment modes.",
				"By default, each child sizes to its content. `FlexGrow` distributes remaining free space " +
					"proportionally; set `FlexBasis` to `style.Zero` as well to divide the entire container " +
					"rather than just the leftover space. When space is tight, children shrink unless " +
					"`FlexShrink` is set to `style.Off`.",
				"With `FlexWrap` enabled, items wrap onto additional lines when a row fills up. Resize the " +
					"terminal, or drag the gap beside the preview, to give the examples more or less width. " +
					"Press Alt+E to hide Behavior and give its space to the preview.",
			},
			Examples: []guide.Example{
				{Title: "Alignment", File: "row_col.go", Symbols: []string{"Alignment"}, Preview: Alignment()},
				{Title: "Flex sizing", File: "row_col.go", Symbols: []string{"Shares"}, Preview: Shares()},
				{Title: "Wrapping", File: "row_col.go", Symbols: []string{"Herbs"}, Preview: Herbs()},
			},
		},
		{
			ID: "grid", Title: "Grid",
			Prose: []string{
				"`component.Grid` arranges children in two-dimensional rows and columns. " +
					"`GridTemplateColumns` defines each column's width as a fixed cell count or a `style.Fr` " +
					"fraction of the remaining space. Children populate the grid row by row.",
				"`style.AutoFit` creates as many columns as fit in the available width. Combined with " +
					"`style.MinMax`, columns maintain a minimum width while sharing extra space, adapting a " +
					"tile grid to any width without manual breakpoints.",
				"Children can span multiple tracks with `ColumnSpan` and `RowSpan`, or specify explicit " +
					"coordinates with `GridColumn` and `GridRow`. Remaining items flow around placed cells, " +
					"as shown in the dashboard example.",
			},
			Examples: []guide.Example{
				{Title: "Columns", File: "grid.go", Symbols: []string{"Tracks"}, Preview: Tracks()},
				{Title: "Auto-fit columns", File: "grid.go", Symbols: []string{"Year"}, Preview: Year()},
				{Title: "Dashboard", File: "grid.go", Symbols: []string{"Dashboard"}, Preview: Dashboard()},
			},
		},
		{
			ID: "spacer-divider", Title: "Spacer and Divider",
			Prose: []string{
				"`component.Spacer` expands to fill remaining space in a row or column, pushing neighboring " +
					"elements apart. Multiple spacers divide the available space equally.",
				"`component.Divider` draws a horizontal separator line with an optional centered `Label`, or " +
					"a vertical line when `FlexDirection` is `style.Column`. Because it renders as one side of " +
					"a border, setting `Border` customizes its line style or color.",
			},
			Examples: []guide.Example{
				{Title: "Spacer", File: "spacer_divider.go", Symbols: []string{"Bars"}, Preview: Bars()},
				{Title: "Divider", File: "spacer_divider.go", Symbols: []string{"Menu"}, Preview: Menu()},
			},
		},
		{
			ID: "scroll-view", Title: "ScrollView",
			Prose: []string{
				"`component.ScrollView` provides a scrollable viewport for oversized content. Users can " +
					"scroll with the mouse wheel, the scrollbar, or the keyboard once focused: arrow keys, " +
					"Page Up, Page Down, Home, and End. Left and right arrows scroll horizontally when " +
					"content exceeds the viewport width.",
				"With `FollowEnd` enabled, the viewport stays pinned to the bottom as new content arrives, " +
					"like a log viewer. Scroll up in the second example to pause auto-scrolling, then press " +
					"End to resume following the bottom.",
				"Bind `Scroll` to read or control the scroll offset. To bring a specific child into view " +
					"without calculating offsets manually, attach a ref to it and call `ScrollIntoView`.",
			},
			Examples: []guide.Example{
				{Title: "Scrolling", File: "scroll_view.go", Symbols: []string{"Stations"}, Preview: Stations()},
				{Title: "Follow end", File: "scroll_view.go", Symbols: []string{"Arrivals"}, Preview: Arrivals()},
				{Title: "Scroll into view", File: "scroll_view.go", Symbols: []string{"Floors"}, Preview: Floors()},
			},
		},
		{
			ID: "split-pane", Title: "SplitPane",
			Prose: []string{
				"`component.SplitPane` displays two panes separated by a draggable divider. The divider is " +
					"focusable and can also be moved with the arrow keys. `MinFirst` and `MinSecond` set the " +
					"minimum size of each pane in cells.",
				"`Ratio` controls the first pane's fraction of the total size, from `0` to `1`. Bind it to " +
					"state to read or update the split programmatically, as in the second example; otherwise " +
					"the component manages its own ratio starting at `0.5` or a `state.Default`.",
				"Set `FlexDirection` to `style.Column` to stack panes vertically. Split panes can be nested " +
					"inside each other.",
				"When panes are already visually distinct, set `Material` to `style.Plain` to render a gap " +
					"instead of a persistent divider; the handle appears only on hover or focus. Passing `nil` " +
					"for a pane expands the other pane to fill the space while preserving its state: type into " +
					"the draft in the last example, then toggle the notes pane off. This guide uses both " +
					"styles: drag the divider beside the page list, or the gap beside the preview.",
			},
			Examples: []guide.Example{
				{Title: "Two panes", File: "split_pane.go", Symbols: []string{"Letters"}, Preview: Letters()},
				{Title: "Controlled ratio", File: "split_pane.go", Symbols: []string{"Ratio"}, Preview: Ratio()},
				{Title: "Nested", File: "split_pane.go", Symbols: []string{"Nested"}, Preview: Nested()},
				{Title: "Panels", File: "split_pane.go", Symbols: []string{"Panels"}, Preview: Panels()},
			},
		},
		{
			ID: "dock", Title: "Dock",
			Prose: []string{
				"`component.Dock` collects the ratios of all nested split panes into a single map so you can " +
					"persist and restore layouts. It does not handle positioning itself; the inner split panes " +
					"do that. Assign each tracked split pane an `ID` to use as its key in the map.",
				"Drag the dividers and watch the ratios update. Pressing Reset restores the initial layout " +
					"map; an application can serialize this same map to disk and reload it on startup.",
			},
			Examples: []guide.Example{
				{Title: "Editor layout", File: "dock.go", Preview: Editor()},
			},
		},
		{
			ID: "responsive", Title: "Responsive",
			Prose: []string{
				"Matrix offers two ways to adapt to available space. `component.Responsive` invokes a render " +
					"function with the container's current size, which is useful when the structure or content " +
					"itself needs to change.",
				"When only styling changes, use `style.When` with `style.MinWidth` or `style.MaxWidth`. It " +
					"evaluates against the width offered by the parent during layout without triggering a " +
					"component re-render.",
				"Resize the terminal, or drag the gap beside the preview, and watch the render count under " +
					"Behavior: it increases in the first example and stays unchanged in the second. When " +
					"Behavior is beside the preview, press Alt+E to hide it and widen the preview.",
			},
			Examples: []guide.Example{
				{Title: "Render callback", File: "responsive.go", Symbols: []string{"Weather"}, Preview: Weather()},
				{Title: "Style breakpoints", File: "responsive.go", Symbols: []string{"Contact"}, Preview: Contact()},
			},
		},
		{
			ID: "card", Title: "Card",
			Prose: []string{
				"`component.Card` provides a structured panel with standard slots: `Title` and `Subtitle` " +
					"above the body, and `Footer` at the start and `Actions` at the end below it. Providing a " +
					"custom `Header` replaces `Title` and `Subtitle`.",
				"Cards are elevated by default; setting `Elevation` to `style.Flat` renders a flat bordered " +
					"card instead. `Material` and `Tone` behave the same as on `component.Box`, with the title " +
					"inheriting the tone.",
				"Setting `OnClose` adds a close button to the card. The card does not dismiss itself; the " +
					"callback updates the state controlling whether it is rendered.",
			},
			Examples: []guide.Example{
				{Title: "Slots", File: "card.go", Symbols: []string{"Invitation"}, Preview: Invitation()},
				{Title: "Surfaces", File: "card.go", Symbols: []string{"Looks"}, Preview: Looks()},
				{Title: "Dismissible", File: "card.go", Symbols: []string{"Tip"}, Preview: Tip()},
			},
		},
	},
}
