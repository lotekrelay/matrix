// Package overlays is the chapter "Overlays" of the guide: what shows above the page, from dialogs and menus to toasts,
// tooltips and the command palette.
package overlays

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Overlays",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "dialog", Title: "Dialog",
			Prose: []string{
				"`component.Dialog` is a panel above everything else, with a `Title`, content that scrolls if there is " +
					"no room, and `Actions` at the end. It can be anywhere in the tree and shows while `Open` is true. " +
					"Bind `Open`, and a button can set it.",
				"The dialog takes the focus when it opens, keeps the Tab key inside, and gives the focus back when it " +
					"closes. Here it goes to the field, and then back to the button. `focused` under Behavior follows " +
					"it.",
				"Escape, the close button and a click outside close it. `NoClose` leaves out the button, and only " +
					"that. `NoBackdrop` does not dim the page.",
			},
			Examples: []guide.Example{
				{Title: "A dialog", File: "dialog.go", Preview: Rename()},
				{Title: "Without the extras", File: "plain.go", Preview: Plain()},
			},
		},
		{
			ID: "drawer", Title: "Drawers",
			Prose: []string{
				"A dialog with a `Side` is a drawer. It slides in from that side of the terminal, stays there while it " +
					"is open, and slides out again. All else is as with a dialog: the focus, what closes it, and its " +
					"parts.",
				"A drawer is as high as the terminal, or as wide at the top and the bottom. Two sides that meet are a " +
					"corner, where it is only as high as its content. `Width` and `Height` set its size. `renders` under " +
					"Behavior counts the steps on its way.",
				"The second example is a menu for a narrow screen. Choose a room with Enter or a click and it closes.",
			},
			Examples: []guide.Example{
				{Title: "Sides", File: "drawer.go", Preview: Sides()},
				{Title: "Navigation", File: "navigation.go", Preview: Rooms()},
			},
		},
		{
			ID: "confirm", Title: "Confirm",
			Prose: []string{
				"`component.Confirm` asks a question with two answers and calls `OnSubmit` with the one that is given. " +
					"The keys `y` and `n` answer at once. Left and Right move between the answers, and Enter gives the " +
					"one that is highlighted.",
				"`Value` is the answer that is highlighted. It starts at no, so that Enter alone does no harm; " +
					"`state.Default(true)` starts it at yes, as in the second example. A `Tone` of `style.Danger` colors " +
					"the question and, once it is highlighted, the answer that does the deed. The other stays as it is.",
				"It is a panel in the page. To hold everything else up, put it into a `Dialog`, as in the second " +
					"example. Escape closes that without an answer.",
				"With a `FlexDirection` of `style.Row` the question takes a single row.",
			},
			Examples: []guide.Example{
				{Title: "In the page", File: "confirm.go", Preview: Delete()},
				{Title: "In a dialog", File: "ask.go", Preview: Leave()},
				{Title: "In a row", File: "row.go", Preview: Overwrite()},
			},
		},
		{
			ID: "popover", Title: "Popover",
			Prose: []string{
				"`component.Popover` shows a panel beside its trigger. The trigger can be any element, and a click on it " +
					"opens and closes the panel without a handler. Escape and a click outside close it.",
				"`Side` is where it opens if there is room, and otherwise it opens on the other side. Try Left in a " +
					"terminal of 80 columns, where the guide has no list of pages: it opens on the right.",
				"With a list as its `Content` it is a menu, and a binding for `Open` closes it once something is " +
					"chosen.",
				"A popover takes the focus and gives it back, as a dialog does. With `NonModal` it leaves the focus " +
					"where it is: in the last example you go on typing while the panel shows.",
			},
			Examples: []guide.Example{
				{Title: "Beside a button", File: "popover.go", Preview: Beside()},
				{Title: "A menu", File: "menu.go", Preview: Order()},
				{Title: "While you type", File: "nonmodal.go", Preview: Password()},
			},
		},
		{
			ID: "toasts", Title: "Toasts",
			Prose: []string{
				"A toast is a message that comes up in a corner and goes by itself. `state.Use(c, component.Toasts)` " +
					"returns the handle of the `ToastProvider` around a component, and its `Push` shows one. A program " +
					"has the provider at its root, as this guide does.",
				"The `Tone` sets the icon and the time: four seconds, six for a warning, and eight for danger. The time " +
					"stands still while the mouse is on a toast. The same message again counts up.",
				"A toast with an `ID` takes the place of the one before it. The second example has an `Action`, a " +
					"button that takes back what was done, and a `Detail`. A click on a toast opens the list of all, " +
					"where that shows.",
				"The provider remembers the toasts. `ToastTrigger` is a button with the number of those that nobody " +
					"has read, and opens the same list. `History` returns it to the program.",
			},
			Examples: []guide.Example{
				{Title: "Tones", File: "toasts.go", Preview: Tones()},
				{Title: "Undo", File: "undo.go", Preview: Bin()},
				{Title: "The list of all", File: "history.go", Preview: Bell()},
			},
		},
		{
			ID: "tooltips", Title: "Tooltips",
			Prose: []string{
				"Every component has a `Tooltip`, a hint that shows beside it. Rest the mouse on the button, the field " +
					"or the last row.",
				"It shows for the keyboard too: go to the button and the field with Tab. The row cannot have the focus, " +
					"so its tooltip is for the mouse alone. Do not put anything there that a reader cannot do without.",
				"The tooltip goes when the mouse leaves, and when a key or a button is pressed.",
			},
			Examples: []guide.Example{{Title: "Hints", File: "tooltips.go", Preview: Hints()}},
		},
		{
			ID: "palette", Title: "Palette and help bar",
			Prose: []string{
				"Both components show commands. `component.CommandPalette` is a dialog to search for one and run it: " +
					"open it, type `si`, and press Enter. `Grouped` lists the commands under the headings of their " +
					"`Group`. The palette closes before the command runs.",
				"`component.HelpBar` shows commands with their keys, as many as fit in a row, and a click runs one. " +
					"Those that are disabled are left out: make it as loud as it gets.",
				"Without `Commands` both show those of all mounted components, which is what a program mostly wants. " +
					"The examples pass their own to keep those of the guide out. To pass a command does not make its " +
					"keys work. `component.UseCommands` does, so the palette of the guide has them as well: open " +
					"it with the search at the top of the page.",
				"With `Expandable` a help bar opens into a list of everything. `Expanded` alone makes it that " +
					"list, which is how the guide shows its keys in a dialog: press `?` outside of a text field.",
			},
			Examples: []guide.Example{
				{Title: "Palette", File: "palette.go", Preview: Robot()},
				{Title: "Help bar", File: "helpbar.go", Preview: Volume()},
			},
		},
	},
}
