// Package collections provides the Collections chapter of the guide, covering
// lists, tables, trees, tabs, accordions, and the Go value inspector.
package collections

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter defines the Collections chapter of the guide.
var Chapter = guide.Chapter{
	Title:   "Collections",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "list", Title: "List",
			Prose: []string{
				"`component.List` displays a scrollable vertical list of items of any type. `ItemKey` returns each " +
					"item's unique key and `ItemText` returns its display text. `Selected` holds the key of the " +
					"selected item; binding it lets your code change the selection as well.",
				"`OnSelect` runs when the user moves to another item with the arrow keys or mouse. `OnActivate` " +
					"runs on Enter or click. Both receive an `Entry` containing the item, its key, and its index. " +
					"In the first example, the Home button updates the `Selected` binding directly, which calls " +
					"neither handler.",
				"`Render` lets you draw custom rows. The entry's `State` indicates whether the row is selected or " +
					"hovered, and `Matches` holds search match positions for `text.Mark`. Rows size to their content " +
					"and can change height dynamically. Type `/` in the second example to search the subjects.",
				"Only visible rows are rendered, so the last example stays as fast as the first. Press End to " +
					"jump to its 100,000th item.",
			},
			Examples: []guide.Example{
				{Title: "Basic list", File: "list.go", Symbols: []string{"Planets"}, Preview: Planets()},
				{Title: "Custom rows", File: "list.go", Symbols: []string{"Mails"}, Preview: Mails()},
				{Title: "100,000 items", File: "list.go", Symbols: []string{"Squares"}, Preview: Squares()},
			},
		},
		{
			ID: "list-filter", Title: "Filtering and groups",
			Prose: []string{
				"`Filter` adds a search field to a collection. Set `Show` to display it; typing filters the list " +
					"to items whose text contains those characters in order. Up and Down move the selection while " +
					"filtering, Enter moves focus to the rows, and Escape clears the query and returns to the rows. " +
					"`Empty` renders when nothing matches: try typing `xyz`.",
				"`Group` returns the heading under which each item is listed. As you scroll, the current group " +
					"heading stays pinned at the top.",
				"Set `Manual` to display items as provided and handle searching in your own code by binding " +
					"`Query`. The second example filters by prefix after typing pauses and sets `Loading` while " +
					"waiting.",
				"`FollowEnd` keeps a list scrolled to the bottom as items are added. Scroll up in the last example " +
					"to pause auto-scrolling, then scroll back to the bottom to resume following new items.",
			},
			Examples: []guide.Example{
				{Title: "Filter and groups", File: "list_filter.go", Symbols: []string{"Menu"}, Preview: Menu()},
				{Title: "Custom search", File: "list_filter.go", Symbols: []string{"Rivers"}, Preview: Rivers()},
				{Title: "Follow end", File: "list_filter.go", Symbols: []string{"Arrivals"}, Preview: Arrivals()},
			},
		},
		{
			ID: "table", Title: "Table",
			Prose: []string{
				"`component.Table` is a list with columns. Each `Column` defines a `Title`, a `Width` in cells or " +
					"fractional shares such as `style.Fr(2)`, an `Align`, and a `Cell` function to render each item. " +
					"Keys, selection, filtering, and handlers work the same way as in `component.List`.",
				"Columns with a `Compare` function are sortable, and `CompareOrdered` builds one from a function " +
					"returning a number or string. Clicking a column header sorts ascending, clicking again sorts " +
					"descending, and a third click restores the original order. Bind `Sort` to read or control the " +
					"sort order.",
				"Setting `Border` draws grid lines between cells in addition to the outer border.",
			},
			Examples: []guide.Example{
				{Title: "Columns", File: "table.go", Symbols: []string{"Peaks"}, Preview: Peaks()},
				{Title: "Sorting", File: "table.go", Symbols: []string{"Songs"}, Preview: Songs()},
				{Title: "Borders", File: "table.go", Symbols: []string{"Shifts"}, Preview: Shifts()},
			},
		},
		{
			ID: "tree", Title: "Tree",
			Prose: []string{
				"`component.Tree` displays nested items. `Items` provides the root nodes, `Children` returns a " +
					"node's child items, and `Expanded` holds the keys of open nodes. Right expands an item or moves " +
					"into it, Left collapses it or moves back out, and Enter or a click toggles it. The pages sidebar " +
					"of this guide is a tree.",
				"`Branches` sets the frame style used to draw connecting lines; omit it for no lines. `OpenIcon` " +
					"and `ClosedIcon` replace the default chevrons, and `Render` draws custom rows with `Depth` " +
					"starting at 0.",
				"`Children` is called only when an item is expanded. Without `Leaf`, however, the tree must call " +
					"`Children` on every visible item to check whether it can be opened. With `Leaf`, as in the last " +
					"example, a calendar month generates its days only when opened.",
			},
			Examples: []guide.Example{
				{Title: "Basic tree", File: "tree.go", Symbols: []string{"Animals"}, Preview: Animals()},
				{Title: "Custom icons and rows", File: "tree.go", Symbols: []string{"Bicycle"}, Preview: Bicycle()},
				{Title: "Children on demand", File: "tree.go", Symbols: []string{"Calendar"}, Preview: Calendar()},
			},
		},
		{
			ID: "tabs", Title: "Tabs",
			Prose: []string{
				"`component.Tabs` displays one panel at a time. A `Panel` extends `Item` with `Content`, so it " +
					"supports `Icon`, `Badge`, and `Disabled`. Press Left and Right to move across tabs while the " +
					"tab bar has focus.",
				"`Selected` is the active tab's ID, defaulting to its label when `ID` is empty. The button in the " +
					"Sent tab updates this binding.",
				"Hidden panels are unmounted by default, discarding their state. Set `KeepMounted` to hide " +
					"inactive panels instead so they keep their state. In the second example, type in a field, " +
					"switch to the other tab and back, then repeat with the switch turned on.",
			},
			Examples: []guide.Example{
				{Title: "Panels", File: "tabs.go", Symbols: []string{"Mailbox"}, Preview: Mailbox()},
				{Title: "Keeping state", File: "tabs.go", Symbols: []string{"Drafts"}, Preview: Drafts()},
			},
		},
		{
			ID: "accordion", Title: "Accordion",
			Prose: []string{
				"`component.Accordion` lists panel headings that expand and collapse their content, using the " +
					"same `Panel` type as tabs. Press Enter, Space, or click a heading to toggle a section, and use " +
					"Up and Down to move between headings.",
				"By default, only one section is open at a time, so opening another closes the current one. Set " +
					"`Multiple` to allow any number of open sections.",
				"`Expanded` holds the IDs of open sections. The buttons in the second example update this binding.",
			},
			Examples: []guide.Example{
				{Title: "Single section", File: "accordion.go", Symbols: []string{"Questions"}, Preview: Questions()},
				{Title: "Multiple sections", File: "accordion.go", Symbols: []string{"Settings"}, Preview: Settings()},
			},
		},
		{
			ID: "inspector", Title: "Inspector",
			Prose: []string{
				"`component.Inspector` displays any Go value as a tree of its fields and elements along with their " +
					"types. It requires nothing from the inspected type and is built for examining live program state " +
					"during development.",
				"Values are unpacked lazily as you expand nodes, including unexported fields. The two ships in " +
					"the first example point to each other: open `Sister` and the back-reference is marked as a cycle " +
					"instead of followed. `MaxDepth` and `MaxItems` cap traversal of large values.",
				"Expanded nodes stay open when the value changes. Move the slider in the second example and watch " +
					"the number update.",
			},
			Examples: []guide.Example{
				{Title: "Inspecting a value", File: "inspector.go", Symbols: []string{"Ships"}, Preview: Ships()},
				{Title: "Live state", File: "inspector.go", Symbols: []string{"Lamps"}, Preview: Lamps()},
			},
		},
		{
			ID: "list-handle", Title: "List handles",
			Prose: []string{
				"Passing a `Ref` to a list, table, or tree populates a `ListHandle` while the component is " +
					"mounted. Calling `ScrollToItem` brings the item with a given key into view at the specified " +
					"`Align` position, or moves only as far as needed with `style.AlignAuto`, without changing the " +
					"selection.",
				"`OnRange` reports the visible items as `[start, end)` indices (first visible index and one past " +
					"the last). The second example appends more items whenever the end is visible: press End and " +
					"wait. Setting `Loading` on `Filter` shows the loading indicator even without a search field.",
			},
			Examples: []guide.Example{
				{Title: "Scrolling to an item", File: "list_handle.go", Symbols: []string{"Pages"}, Preview: Pages()},
				{Title: "Load on scroll", File: "list_handle.go", Symbols: []string{"Feed"}, Preview: Feed()},
			},
		},
	},
}
