// Package controls defines the Controls chapter of the guide, covering interactive input controls.
package controls

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter defines the Controls chapter pages and examples.
var Chapter = guide.Chapter{
	Title:   "Controls",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "button", Title: "Button",
			Prose: []string{
				"A button calls `OnClick` when clicked, or when Enter or Space is pressed while focused. " +
					"`Material` controls visual prominence: `style.Solid` for primary actions, `style.Tint` " +
					"(the default) for secondary actions, and `style.Plain` for a text-style button. " +
					"`Tone` conveys semantic meaning such as `style.Danger`, and a `Height` of 1 renders a single-row button.",
				"Use `Action` for asynchronous work. The button stays busy until the action returns, " +
					"ignoring additional presses in the meantime. Any state updated by the action appears once it finishes.",
				"Pass a `Command` to share a label, icon, `Run` handler, and keyboard shortcuts with the button. " +
					"`UseCommands` binds those shortcuts globally: press Ctrl+R in the last example regardless of which control has focus.",
			},
			Examples: []guide.Example{
				{Title: "Materials", File: "button.go", Symbols: []string{"Draft"}, Preview: Draft()},
				{Title: "Async action", File: "button.go", Symbols: []string{"Upload"}, Preview: Upload()},
				{Title: "Command", File: "button.go", Symbols: []string{"Dice"}, Preview: Dice()},
			},
		},
		{
			ID: "button-group", Title: "ButtonGroup",
			Prose: []string{
				"`ButtonGroup` combines related buttons into a single bar. Because the group renders the shared surface, " +
					"set `Material` and `Tone` on the group rather than on individual buttons. Each button remains a " +
					"separate Tab stop, and a button that becomes disabled at a limit keeps focus: press the minus button until it hits the minimum.",
				"A `Toggle` inside a group stays pressed while active. For a single-choice control, bind each toggle to " +
					"whether its option is currently selected, as in the second example. Clicking the active toggle " +
					"attempts to turn it off, and the handler re-selects the same option so it stays active.",
			},
			Examples: []guide.Example{
				{Title: "Buttons", File: "button_group.go", Symbols: []string{"Zoom"}, Preview: Zoom()},
				{Title: "Single choice", File: "button_group.go", Symbols: []string{"Alignment"}, Preview: Alignment()},
			},
		},
		{
			ID: "input", Title: "Input",
			Prose: []string{
				"`Input` edits a single line of text. Its `Value` is a `state.Prop[string]`: bind it to external state, " +
					"or omit it to let the input manage its own text. The three inputs in the first example share a binding, " +
					"so typing in one updates all three. A `Height` of 1 renders a single-row input, `style.Plain` removes " +
					"the border box, and the first field sets a `MaxLength` of 12.",
				"Editing shortcuts follow standard shell and editor conventions. Ctrl+Left and Ctrl+Right move by word, " +
					"Home and End jump to the line boundaries, and holding Shift extends the selection. Ctrl+W deletes a " +
					"word, Ctrl+U and Ctrl+K delete to the start and end of the line, Ctrl+Z undoes, and Alt+A selects all text.",
				"`Suggestions` show inline completions for values matching the typed prefix. Press Tab or Right to accept " +
					"the suggestion, and Ctrl+N or Ctrl+P to cycle through other matches. `Mask` obscures the text and " +
					"prevents copying, and `OnSubmit` receives the value on Enter.",
			},
			Examples: []guide.Example{
				{Title: "Styles", File: "input.go", Symbols: []string{"Site"}, Preview: Site()},
				{Title: "Suggestions and masking", File: "input.go", Symbols: []string{"Login"}, Preview: Login()},
				{Title: "Submitting", File: "input.go", Symbols: []string{"Shopping"}, Preview: Shopping()},
			},
		},
		{
			ID: "text-area", Title: "TextArea",
			Prose: []string{
				"`TextArea` edits multi-line text. It displays `Rows` lines by default and grows up to `MaxRows` " +
					"before scrolling. All caret movement, selection, and undo shortcuts from `Input` work here as well.",
				"`LineNumbers` shows line numbers and highlights the line with the caret; `ActiveLine` highlights the " +
					"line without numbers. Long lines wrap unless `TextWrap` is `style.WrapNone`. Toggle the switch in " +
					"the second example, then move to the end of the second line.",
				"By default, Enter inserts a newline and Ctrl+Enter or Alt+Enter calls `OnSubmit`. Setting " +
					"`SubmitOnEnter` reverses this behavior: Enter submits, and Shift+Enter or Ctrl+J inserts a newline.",
			},
			Examples: []guide.Example{
				{Title: "Auto-growing", File: "text_area.go", Symbols: []string{"Note"}, Preview: Note()},
				{Title: "Line numbers and wrapping", File: "text_area.go", Symbols: []string{"Settings"}, Preview: Settings()},
				{Title: "Submit on Enter", File: "text_area.go", Symbols: []string{"Message"}, Preview: Message()},
			},
		},
		{
			ID: "text-handle", Title: "TextHandle",
			Prose: []string{
				"Passing a `Ref` to `Input` or `TextArea` populates a `TextHandle` for programmatic editing. " +
					"`Caret` reports the current cursor position and selection, `Select` sets the selection, `Insert` " +
					"replaces the active selection, and `Replace` edits any range. Offsets are byte indices, matching Go strings.",
				"Programmatic edits behave like user input: they go through the binding and can be undone with Ctrl+Z. " +
					"Clicking a button moves focus away from the field while preserving its selection, so these handlers " +
					"end with `Focus`. Select a word using Shift and the arrow keys, then press Bold.",
				"`OnCaretMove` runs whenever the caret position or selection changes. The second example displays the " +
					"live caret position and uses its button to select matches.",
			},
			Examples: []guide.Example{
				{Title: "Inserting and replacing", File: "text_handle.go", Symbols: []string{"Comment"}, Preview: Comment()},
				{Title: "Caret and selection", File: "text_handle.go", Symbols: []string{"Finder"}, Preview: Finder()},
			},
		},
		{
			ID: "number-input", Title: "NumberInput",
			Prose: []string{
				"`NumberInput` edits a number as text and rejects invalid characters: try typing a letter. Up and Down " +
					"adjust the value by one `Step`, and Page Up and Page Down adjust it by ten.",
				"`Min` and `Max` set the allowed range. Out-of-range numbers can still be typed while editing without " +
					"updating the bound value yet: type 50 in the first example and notice the total stays unchanged. " +
					"Pressing Enter or leaving the field clamps to the nearest allowed value.",
				"The control uses `float64` values. To bind an `int`, convert the binding with `Map`, as shown in the first example.",
			},
			Examples: []guide.Example{
				{Title: "Limits", File: "number_input.go", Symbols: []string{"Seats"}, Preview: Seats()},
				{Title: "Steps", File: "number_input.go", Symbols: []string{"Target"}, Preview: Target()},
			},
		},
		{
			ID: "slider", Title: "Slider",
			Prose: []string{
				"`Slider` selects a number along a track. Drag the thumb or click the track; arrow keys move by one " +
					"`Step`, Page Up and Page Down move by four, and Home and End jump to the bounds. By default, the " +
					"range is 0 to 100.",
				"`ShowValue` displays the number after the track, and `Ticks` divides the track into equal intervals. " +
					"Tick marks are visual only; thumb positions are determined by `Step`.",
				"Setting `FlexDirection` to `style.Column` makes the slider vertical, with the minimum value at the bottom.",
			},
			Examples: []guide.Example{
				{Title: "Horizontal", File: "slider.go", Symbols: []string{"Tip"}, Preview: Tip()},
				{Title: "Vertical", File: "slider.go", Symbols: []string{"Equalizer"}, Preview: Equalizer()},
			},
		},
		{
			ID: "toggles", Title: "Checkboxes and toggles",
			Prose: []string{
				"Three controls edit a `bool` using the same props: `Checkbox` for form options, `Switch` for settings " +
					"that take effect immediately, and `Toggle` for toolbar buttons. Clicking or pressing Enter or Space flips their value.",
				"Setting `State` to `style.Mixed` displays a mixed appearance without changing the underlying boolean " +
					"value. In the second example, the top checkbox binds to whether all child checkboxes are checked, so " +
					"activating it while mixed checks every item.",
			},
			Examples: []guide.Example{
				{Title: "Shared binding", File: "toggles.go", Symbols: []string{"Sound"}, Preview: Sound()},
				{Title: "Mixed state", File: "toggles.go", Symbols: []string{"Backup"}, Preview: Backup()},
			},
		},
		{
			ID: "radio-group", Title: "RadioGroup",
			Prose: []string{
				"`RadioGroup` displays a list of mutually exclusive options. Each option is a `Choice` pairing a label " +
					"`Item` with a `Value` of any comparable type.",
				"The group is a single Tab stop. Arrow keys move selection between options and skip any `Disabled` " +
					"choice. Setting `FlexDirection` to `style.Row` places the options side by side.",
				"Options with a `Group` appear under shared group headings. In the last example, nothing is selected " +
					"initially because no option matches the zero value.",
			},
			Examples: []guide.Example{
				{Title: "Column", File: "radio_group.go", Symbols: []string{"Shipping"}, Preview: Shipping()},
				{Title: "Row", File: "radio_group.go", Symbols: []string{"Size"}, Preview: Size()},
				{Title: "Groups", File: "radio_group.go", Symbols: []string{"Drink"}, Preview: Drink()},
			},
		},
		{
			ID: "select", Title: "Select",
			Prose: []string{
				"`Select` displays the current choice and opens a dropdown list to pick another. Press Enter, Space, " +
					"Up, or Down to open it, arrow keys and Enter to select an option, and Escape to close it. Typing " +
					"jumps to the first option starting with that prefix, and `Placeholder` shows when no option matches the value.",
				"For long lists, enable `Show` in `Filter` to add a search field. Typed characters filter the list even " +
					"when they are not adjacent: try `hk`.",
				"Inside a form, `Required` enforces choosing an option before submission. Press Book in the last " +
					"example before selecting a class.",
			},
			Examples: []guide.Example{
				{Title: "Basic", File: "select.go", Symbols: []string{"Reminder"}, Preview: Reminder()},
				{Title: "Filterable", File: "select.go", Symbols: []string{"Language"}, Preview: Language()},
				{Title: "In a form", File: "select.go", Symbols: []string{"Ticket"}, Preview: Ticket()},
			},
		},
		{
			ID: "multi-select", Title: "MultiSelect",
			Prose: []string{
				"`MultiSelect` displays a list where any number of options can be selected. Arrow keys navigate, Space " +
					"or a click toggles an option, and Alt+A selects all options, or clears them when all are selected. " +
					"The bound value is a slice in the order options were selected.",
				"Once `Max` options are selected, the remaining options stay disabled until one is deselected. " +
					"Selecting fewer than `Min` options marks the control invalid, and the bottom line displays the count.",
				"When `Filter` is enabled, typing goes directly to the search field. Up and Down still navigate the " +
					"option list from there, and Enter or Escape returns focus to the list.",
			},
			Examples: []guide.Example{
				{Title: "Limits", File: "multi_select.go", Symbols: []string{"Pizza"}, Preview: Pizza()},
				{Title: "Filterable", File: "multi_select.go", Symbols: []string{"Months"}, Preview: Months()},
			},
		},
		{
			ID: "file-picker", Title: "FilePicker",
			Prose: []string{
				"`FilePicker` browses directories and binds to the selected path. It starts in the current working " +
					"directory unless `Dir` specifies another path. Press Right to open a directory, Left to go up a " +
					"level, `/` to search, and `.` to toggle hidden files. The path bar at the top can also be edited.",
				"`Extensions` restricts which files can be selected and dims all other entries. Enter selects a matching " +
					"file or opens a directory.",
				"`Pick` configures the picker to select directories instead of files, or both. In directory mode, Enter " +
					"selects a directory, while Right or double-clicking opens it.",
			},
			Examples: []guide.Example{
				{Title: "File selection", File: "file_picker.go", Symbols: []string{"Source"}, Preview: Source()},
				{Title: "Directory selection", File: "file_picker.go", Symbols: []string{"Folder"}, Preview: Folder()},
			},
		},
		{
			ID: "validation", Title: "Validation",
			Prose: []string{
				"Every control embeds `Field`, giving all controls a `Label`, `Hint`, and shared validation behavior. " +
					"`Required` rejects empty values, and `Validate` checks custom rules. Validation errors replace the " +
					"hint once the control loses focus: step through the first example with Tab.",
				"`Err` displays an external error immediately. A `ReadOnly` control can receive focus and have its text " +
					"copied without allowing edits, while a `Disabled` control accepts no input.",
				"A `Form` blocks submission while any field is invalid, reveals all errors, and focuses the first " +
					"invalid control. Child components can read `FormStatus` to check whether the form is invalid or " +
					"pending and inspect any error returned by its last `Action`: try booking for eight.",
			},
			Examples: []guide.Example{
				{Title: "Errors", File: "validation.go", Symbols: []string{"Account"}, Preview: Account()},
				{Title: "States", File: "validation.go", Symbols: []string{"Profile"}, Preview: Profile()},
				{Title: "Form", File: "validation.go", Symbols: []string{"Table"}, Preview: Table()},
			},
		},
	},
}
