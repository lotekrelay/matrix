// Package collections is the chapter "Collections" of the guide: components that show many things at once, from lists
// and tables to the parts of any Go value.
package collections

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Collections",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "list", Title: "List",
			Prose: []string{
				"`component.List` shows items of any type below each other and scrolls through them. `ItemKey` returns " +
					"the identity of an item and `ItemText` its text. `Selected` is the key of the current item, and a " +
					"binding for it lets the program move the selection as well.",
				"`OnSelect` is called when the user moves to another item, with the arrow keys or the mouse. " +
					"`OnActivate` is called for Enter and for a click. Both get an `Entry`: the item with its key and " +
					"its index. The Home button of the first example sets the binding, which calls neither.",
				"`Render` draws the rows by hand. The `State` of its entry says whether the row is selected or under " +
					"the mouse, and `Matches` has what the search field has found, for `text.Mark`. A row is as high as " +
					"what it shows, and may change its height. Type `/` in the second example to search the subjects.",
				"Only the rows in view are drawn, so the last example is as quick as the first. Press End to go to its " +
					"hundred thousandth item.",
			},
			Examples: []guide.Example{
				{Title: "A list", File: "list.go", Preview: Planets()},
				{Title: "Rows by hand", File: "rows.go", Preview: Mails()},
				{Title: "100,000 items", File: "many.go", Preview: Squares()},
			},
		},
		{
			ID: "list-filter", Title: "Filtering and groups",
			Prose: []string{
				"The `Filter` of a collection is its search field. With `Show` it is there, and typing in it leaves the " +
					"items whose text has the characters in that order. Up and Down move the selection meanwhile, Enter " +
					"goes on to the rows, and Escape does so without what was typed. `Empty` shows when nothing matches: type `xyz`.",
				"`Group` returns the heading to list an item under. Scroll, and the current heading stays at the top.",
				"With `Manual` the list shows its items as they are, and the search is up to the program, which binds " +
					"`Query`. The second example looks for the first letters once typing has stopped, and has `Loading` " +
					"set until then.",
				"`FollowEnd` keeps a list at its end while items are added. Scroll up in the last example and it stays " +
					"where you are. Scroll back down to the end and it follows again.",
			},
			Examples: []guide.Example{
				{Title: "Filter and groups", File: "filter.go", Preview: Menu()},
				{Title: "Own search", File: "manual.go", Preview: Rivers()},
				{Title: "Following the end", File: "follow.go", Preview: Arrivals()},
			},
		},
		{
			ID: "table", Title: "Table",
			Prose: []string{
				"`component.Table` is a list with columns. A `Column` has a `Title`, a `Width` in cells or as a share " +
					"such as `style.Fr(2)`, an `Align`, and a `Cell` that draws an item in it. Everything else is as " +
					"in a list: keys, selection, filter and handlers.",
				"The user can sort by a column that has a `Compare`, and `CompareOrdered` makes one from a function " +
					"that returns a number or a text. A click on the heading sorts from the lowest, the next one from " +
					"the highest, and a third one puts the items back in order. `Sort` binds that order.",
				"A table with a `Border` has lines between its cells as well.",
			},
			Examples: []guide.Example{
				{Title: "Columns", File: "table.go", Preview: Peaks()},
				{Title: "Sorting", File: "sort.go", Preview: Songs()},
				{Title: "Lines", File: "lines.go", Preview: Shifts()},
			},
		},
		{
			ID: "tree", Title: "Tree",
			Prose: []string{
				"`component.Tree` shows items with others below them. `Items` are the roots, and `Children` returns " +
					"what is below an item. `Expanded` has the keys of the items that are open. Right opens an item and " +
					"goes into it, Left closes it and goes back out, and Enter or a click does either. The pages of " +
					"this guide are a tree.",
				"`Branches` is a frame to draw lines with, and without one there are none. `OpenIcon` and `ClosedIcon` " +
					"take the place of the chevrons, and `Render` draws an item, whose `Depth` counts from 0.",
				"Children are asked for only when an item is open. To know whether an item can be opened, a tree " +
					"without `Leaf` asks for the children of every item that shows. With `Leaf`, as in the last example, " +
					"a month of the calendar makes its days when it is opened.",
			},
			Examples: []guide.Example{
				{Title: "A tree", File: "tree.go", Preview: Animals()},
				{Title: "Icons and rows", File: "branches.go", Preview: Bicycle()},
				{Title: "Children on demand", File: "lazy.go", Preview: Calendar()},
			},
		},
		{
			ID: "tabs", Title: "Tabs",
			Prose: []string{
				"`component.Tabs` shows one of several panels. A `Panel` is an `Item` with `Content`, so it can have an " +
					"`Icon` and a `Badge`, and with `Disabled` it cannot be chosen. Left and Right move along the bar " +
					"while a tab has the focus.",
				"`Selected` is the ID of the tab that shows, which is its label unless it has an `ID`. The button in " +
					"the tab Sent sets it.",
				"A panel that does not show is unmounted, and what it remembers is gone. With `KeepMounted` it is " +
					"hidden instead and keeps its state. In the second example type something, go to the other tab and " +
					"back, and do the same again with the switch on.",
			},
			Examples: []guide.Example{
				{Title: "Panels", File: "tabs.go", Preview: Mailbox()},
				{Title: "Keeping state", File: "keep.go", Preview: Drafts()},
			},
		},
		{
			ID: "accordion", Title: "Accordion",
			Prose: []string{
				"`component.Accordion` lists the headings of its panels, and each shows and hides its content. The " +
					"panels are those of tabs. Enter, Space and a click open one, and Up and Down go from heading to " +
					"heading.",
				"One section is open at a time, so opening another closes it. With `Multiple` any number can be.",
				"`Expanded` has the IDs of the open sections. The buttons of the second example set it.",
			},
			Examples: []guide.Example{
				{Title: "One at a time", File: "accordion.go", Preview: Questions()},
				{Title: "Several", File: "sections.go", Preview: Settings()},
			},
		},
		{
			ID: "inspector", Title: "Inspector",
			Prose: []string{
				"`component.Inspector` shows any Go value as a tree of its parts, with their types. It needs nothing " +
					"from the type, and is made for looking into a program while it is being written.",
				"It takes a value apart only where it is opened, and shows private fields too. The two ships of the " +
					"first example point to each other: open `Sister`, and the way back is marked instead of " +
					"followed. `MaxDepth` and `MaxItems` set limits for values that are large.",
				"What is open stays open when the value changes. Move the slider of the second example and watch the " +
					"number.",
			},
			Examples: []guide.Example{
				{Title: "A value", File: "inspector.go", Preview: Ships()},
				{Title: "State", File: "watch.go", Preview: Lamps()},
			},
		},
		{
			ID: "list-handle", Title: "Reaching into a list",
			Prose: []string{
				"The `Ref` of a list, a table or a tree gets a `ListHandle` while it is mounted. Its `ScrollToItem` " +
					"brings the item with a key into view, at the place that an `Align` names, and with " +
					"`style.AlignAuto` no further than it takes. The selection stays where it is.",
				"`OnRange` tells which items show, as the index of the first and the one after the last. The " +
					"second example adds to its items when the end is among them. Press End and wait. The `Loading` of " +
					"its `Filter` shows that there are more to come, without a search field.",
			},
			Examples: []guide.Example{
				{Title: "Scrolling to an item", File: "handle.go", Preview: Pages()},
				{Title: "Loading at the end", File: "feed.go", Preview: Feed()},
			},
		},
	},
}
