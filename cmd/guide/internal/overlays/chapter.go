// Package overlays provides the Overlays chapter of the guide, covering
// dialogs, drawers, confirmations, popovers, toasts, tooltips, and the command palette.
package overlays

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter defines the Overlays chapter of the guide.
var Chapter = guide.Chapter{
	Title:   "Overlays",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "dialog", Title: "Dialog",
			Prose: []string{
				"`component.Dialog` renders a floating panel above the page with a `Title`, scrollable content when " +
					"space runs out, and `Actions` at the bottom. It can live anywhere in the component tree and " +
					"appears while `Open` is true; bind `Open` so a button can open or close it.",
				"Opening a dialog moves focus inside, traps Tab within the dialog, and returns focus to the " +
					"previous element on close. In the first example, focus moves to the input field and then back " +
					"to the button; watch `focused` under Behavior to follow it.",
				"Escape, the close button, and clicking outside all close the dialog. `NoClose` hides only the " +
					"close button, and `NoBackdrop` stops the dialog from dimming the page.",
			},
			Examples: []guide.Example{
				{Title: "Basic dialog", File: "dialog.go", Symbols: []string{"Rename"}, Preview: Rename()},
				{Title: "Minimal dialog", File: "dialog.go", Symbols: []string{"Plain"}, Preview: Plain()},
			},
		},
		{
			ID: "drawer", Title: "Drawers",
			Prose: []string{
				"A `Dialog` with `Side` set becomes a drawer. It slides in from that edge of the terminal, stays " +
					"docked while open, and slides back out when closed. Focus management, dismissal, and dialog " +
					"sections work the same way.",
				"Left and right drawers span the full terminal height; top and bottom drawers span the full width. " +
					"Combining two adjacent sides anchors the drawer in a corner, sized to its content. `Width` and " +
					"`Height` control its dimensions, and `renders` under Behavior counts the animation frames.",
				"The second example is a navigation menu for narrow screens. Choose a room with Enter or a click " +
					"to close the drawer.",
			},
			Examples: []guide.Example{
				{Title: "Sides", File: "drawer.go", Symbols: []string{"Sides"}, Preview: Sides()},
				{Title: "Navigation", File: "drawer.go", Symbols: []string{"Rooms"}, Preview: Rooms()},
			},
		},
		{
			ID: "confirm", Title: "Confirm",
			Prose: []string{
				"`component.Confirm` asks a yes/no question and calls `OnSubmit` with the chosen answer. Press " +
					"`y` or `n` to answer immediately, or use Left and Right to switch between choices and Enter to " +
					"submit the highlighted choice.",
				"`Value` sets the highlighted choice. It defaults to `false` (no) so pressing Enter alone is safe; " +
					"pass `state.Default(true)` to start on yes, as in the second example. Setting `Tone` to " +
					"`style.Danger` styles the question and highlights the affirmative answer in danger colors while " +
					"leaving the other choice unchanged.",
				"`Confirm` renders inline in the page. To block interaction elsewhere, place it inside a `Dialog` " +
					"as in the second example; Escape closes the dialog without submitting an answer.",
				"Setting `FlexDirection` to `style.Row` lays out the prompt on a single row.",
			},
			Examples: []guide.Example{
				{Title: "Inline", File: "confirm.go", Symbols: []string{"Delete"}, Preview: Delete()},
				{Title: "In a dialog", File: "confirm.go", Symbols: []string{"Leave"}, Preview: Leave()},
				{Title: "Single row", File: "confirm.go", Symbols: []string{"Overwrite"}, Preview: Overwrite()},
			},
		},
		{
			ID: "popover", Title: "Popover",
			Prose: []string{
				"`component.Popover` displays a floating panel next to its trigger. The trigger can be any " +
					"element, and clicking it toggles the panel automatically without a handler. Escape and clicking " +
					"outside close it.",
				"`Side` picks the preferred placement, flipping to the opposite side if there is not enough room. " +
					"Try Left in an 80-column terminal where the guide hides its page list: the popover opens on the " +
					"right.",
				"Passing a list as `Content` turns a popover into a menu; bind `Open` to close it after an item " +
					"is chosen.",
				"Like a dialog, a popover takes focus on open and restores it on close. Set `NonModal` to leave " +
					"focus unchanged: in the last example, you can keep typing while the panel stays open.",
			},
			Examples: []guide.Example{
				{Title: "Beside a button", File: "popover.go", Symbols: []string{"Beside"}, Preview: Beside()},
				{Title: "Menu", File: "popover.go", Symbols: []string{"Order"}, Preview: Order()},
				{Title: "While you type", File: "popover.go", Symbols: []string{"Password"}, Preview: Password()},
			},
		},
		{
			ID: "toasts", Title: "Toasts",
			Prose: []string{
				"A toast is a corner notification that dismisses automatically. `state.Use(c, component.Toasts)` " +
					"returns the handle for the enclosing `ToastProvider`, and `Push` displays a toast. Applications " +
					"typically mount the provider at the root, as this guide does.",
				"`Tone` sets the icon and duration: 4 seconds by default, 6 seconds for a warning, and 8 seconds " +
					"for danger. Hovering over a toast pauses its timer, and pushing the same message again " +
					"increments its count.",
				"A toast with an `ID` replaces the previous toast with that ID. The second example includes an " +
					"`Action` button to undo the change and a `Detail` message. Clicking a toast opens the toast " +
					"history drawer, where `Detail` is displayed.",
				"The provider records past toasts. `ToastTrigger` renders a button showing the unread count and " +
					"opens the history list, and `History` returns that list to your code.",
			},
			Examples: []guide.Example{
				{Title: "Tones", File: "toasts.go", Symbols: []string{"Tones"}, Preview: Tones()},
				{Title: "Undo", File: "toasts.go", Symbols: []string{"Bin"}, Preview: Bin()},
				{Title: "Toast history", File: "toasts.go", Symbols: []string{"Bell"}, Preview: Bell()},
			},
		},
		{
			ID: "tooltips", Title: "Tooltips",
			Prose: []string{
				"Every component accepts a `Tooltip`, a hint displayed beside it. Hover over the button, the text " +
					"field, or the last row.",
				"Tooltips also appear on keyboard focus: tab to the button and the text field. Because the row " +
					"cannot receive focus, its tooltip only appears on hover, so avoid putting essential information " +
					"there.",
				"Tooltips dismiss when the pointer leaves or when a key or mouse button is pressed.",
			},
			Examples: []guide.Example{{Title: "Hints", File: "tooltips.go", Preview: Hints()}},
		},
		{
			ID: "palette", Title: "Palette and help bar",
			Prose: []string{
				"Both components display commands. `component.CommandPalette` opens a dialog for searching and " +
					"running commands: open it, type `si`, and press Enter. Set `Grouped` to list commands under " +
					"their `Group` headings. The palette closes before the command runs.",
				"`component.HelpBar` displays as many commands and shortcuts as fit on one row, and clicking an " +
					"entry runs it. Disabled commands are omitted: turn the volume all the way up to see Louder " +
					"disappear.",
				"By default, omitting `Commands` shows commands registered by all mounted components. These " +
					"examples pass explicit `Commands` slices to exclude the guide's own commands. Passing a command " +
					"does not bind its keyboard shortcuts—`component.UseCommands` does, which also registers them in " +
					"the guide's palette (open it from the search box at the top of the page).",
				"With `Expandable`, a help bar can expand into a full list of commands. Setting `Expanded` renders " +
					"that list directly—the guide uses this inside a dialog to show its shortcuts when you press `?` " +
					"outside a text field.",
			},
			Examples: []guide.Example{
				{Title: "Palette", File: "palette.go", Symbols: []string{"Robot"}, Preview: Robot()},
				{Title: "Help bar", File: "palette.go", Symbols: []string{"Volume"}, Preview: Volume()},
			},
		},
	},
}
