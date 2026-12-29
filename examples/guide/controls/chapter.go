// Package controls is the chapter "Controls" of the guide: everything that the user presses, types into or picks from.
package controls

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Controls",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "button", Title: "Button",
			Prose: []string{
				"A button calls `OnClick` for a click, and for Enter and Space while it has the focus. Its " +
					"`Material` says how much it stands out: `style.Solid` for the main action, `style.Tint`, " +
					"which it has if you say nothing, for others, and `style.Plain` for one that looks like text. " +
					"The `Tone` gives it a meaning, such as `style.Danger`. A `Height` of 1 makes it a single row.",
				"Work that takes time goes into `Action`. The button is busy until the action has returned, and " +
					"presses in the meantime do nothing. What the action sets shows when it has ended.",
				"With a `Command` the button has the label, the icon and the `Run` of something that has keys as " +
					"well. `UseCommands` makes the keys work: press Ctrl+R in the last example, wherever the focus is.",
			},
			Examples: []guide.Example{
				{Title: "Materials", File: "button.go", Preview: Draft()},
				{Title: "An action", File: "button_action.go", Preview: Upload()},
				{Title: "A command", File: "button_command.go", Preview: Dice()},
			},
		},
		{
			ID: "button-group", Title: "ButtonGroup",
			Prose: []string{
				"`ButtonGroup` joins buttons that belong together into one bar. The group has the surface, so give " +
					"`Material` and `Tone` to it and not to the buttons. Each button is still a stop of the Tab key, " +
					"and one that is disabled at a limit keeps the focus: press minus until it stops.",
				"A `Toggle` in a group stays pressed while it is on. For a choice of one, bind each toggle to " +
					"whether the choice is its own, as in the second example. Pressing the one that is on asks to " +
					"turn it off, and the handler there makes the same choice again, so it stays on.",
			},
			Examples: []guide.Example{
				{Title: "Buttons", File: "group.go", Preview: Zoom()},
				{Title: "One of several", File: "group_choice.go", Preview: Alignment()},
			},
		},
		{
			ID: "input", Title: "Input",
			Prose: []string{
				"`Input` edits a line of text. Its `Value` is a `state.Prop[string]`: bind it, or leave it out and " +
					"the input keeps the text. The three inputs of the first example share a binding, so typing in " +
					"one changes them all. A `Height` of 1 makes an input a single row, and `style.Plain` takes the " +
					"box away. The first one has a `MaxLength` of 12.",
				"The keys are those of a shell and of an editor. Ctrl+Left and Ctrl+Right go by words, Home and End " +
					"to the ends, and Shift selects on the way. Ctrl+W deletes a word, Ctrl+U and Ctrl+K delete to " +
					"the start and to the end, Ctrl+Z undoes, and Alt+A selects everything.",
				"`Suggestions` show the rest of a value that starts with what is typed. Tab or Right takes it, and " +
					"Ctrl+N and Ctrl+P go through the others. A `Mask` hides the text and keeps it from being copied. " +
					"`OnSubmit` gets the value on Enter.",
			},
			Examples: []guide.Example{
				{Title: "Looks", File: "input.go", Preview: Site()},
				{Title: "Suggestions and a mask", File: "input_mask.go", Preview: Login()},
				{Title: "Submitting", File: "input_submit.go", Preview: Shopping()},
			},
		},
		{
			ID: "text-area", Title: "TextArea",
			Prose: []string{
				"`TextArea` edits text of any number of lines. It shows as many as `Rows` says, and with `MaxRows` " +
					"it grows up to that many before it scrolls. Everything that `Input` knows about the caret, the " +
					"selection and undoing works here too.",
				"`LineNumbers` numbers the lines and highlights the one with the caret; `ActiveLine` only " +
					"highlights. Long lines wrap unless `TextWrap` is `style.WrapNone`. Turn the switch in the second " +
					"example, then go to the end of the second line.",
				"Enter breaks the line, and Ctrl+Enter or Alt+Enter calls `OnSubmit`. With `SubmitOnEnter` it is the " +
					"other way round: Enter submits, and Shift+Enter or Ctrl+J breaks the line.",
			},
			Examples: []guide.Example{
				{Title: "Growing", File: "textarea.go", Preview: Note()},
				{Title: "Lines", File: "textarea_lines.go", Preview: Settings()},
				{Title: "Enter submits", File: "textarea_submit.go", Preview: Message()},
			},
		},
		{
			ID: "text-handle", Title: "Editing by hand",
			Prose: []string{
				"The `Ref` of an `Input` or a `TextArea` gets a `TextHandle`, which edits the field from outside. " +
					"`Caret` tells where the caret is and what is selected, `Select` selects, `Insert` puts text in " +
					"place of the selection, and `Replace` in place of any part. Offsets count bytes, as Go strings do.",
				"An edit by hand is like one by the user: it goes through the binding, and Ctrl+Z takes it back. " +
					"A press on a button moves the focus there but leaves the selection, so the handlers here end " +
					"with `Focus`. Select a word with Shift and the arrow keys, then press Bold.",
				"`OnCaretMove` is called when the caret or the selection has changed. The second example " +
					"writes down where it is, and its button selects.",
			},
			Examples: []guide.Example{
				{Title: "Inserting", File: "handle.go", Preview: Comment()},
				{Title: "Selecting", File: "handle_caret.go", Preview: Finder()},
			},
		},
		{
			ID: "number-input", Title: "NumberInput",
			Prose: []string{
				"`NumberInput` edits a number as text, and takes only what can become one: try to type a letter. Up " +
					"and Down move it by a `Step`, and the page keys by ten.",
				"`Min` and `Max` are its limits. A number outside of them can be typed, as it may be on the way to " +
					"another, but it is not the value yet: type 50 in the first example and the total does not " +
					"follow. Enter, or leaving the field, takes the closest number that is allowed.",
				"The value is a `float64`. For an `int` there is `Map` of a binding, which the first example uses.",
			},
			Examples: []guide.Example{
				{Title: "Limits", File: "number.go", Preview: Seats()},
				{Title: "Steps", File: "number_step.go", Preview: Target()},
			},
		},
		{
			ID: "slider", Title: "Slider",
			Prose: []string{
				"`Slider` picks a number along a track. Drag the thumb or click on the track; the arrow keys move " +
					"by a `Step`, the page keys by four, and Home and End go to the limits. Without limits it goes " +
					"from 0 to 100.",
				"`ShowValue` writes the number after the track, and `Ticks` divides the track into that many parts. " +
					"The marks are only to look at: what the thumb stops at is the `Step`.",
				"A `FlexDirection` of `style.Column` stands it upright, with the lowest value at the bottom.",
			},
			Examples: []guide.Example{
				{Title: "Across", File: "slider.go", Preview: Tip()},
				{Title: "Upright", File: "slider_vertical.go", Preview: Equalizer()},
			},
		},
		{
			ID: "toggles", Title: "Checkbox and toggles",
			Prose: []string{
				"Three controls edit a `bool`, and they have the same props. A `Checkbox` suits an answer in a " +
					"form, a `Switch` a setting that takes effect at once, and a `Toggle` is a button for a toolbar. " +
					"A click, Enter or Space turns them over.",
				"A `State` of `style.Mixed` shows one as neither on nor off. It is only a look: the value stays " +
					"what it is. In the second example the value of the first checkbox is whether all of the others " +
					"are on, so a press on it while it is mixed turns all of them on.",
			},
			Examples: []guide.Example{
				{Title: "On and off", File: "toggles.go", Preview: Sound()},
				{Title: "Mixed", File: "toggles_mixed.go", Preview: Backup()},
			},
		},
		{
			ID: "radio-group", Title: "RadioGroup",
			Prose: []string{
				"`RadioGroup` shows all of its options, one of which is chosen. An option is a `Choice`: an `Item` " +
					"with a label, and the `Value` that it stands for, of any type that can be compared.",
				"The group is one stop of the Tab key. The arrow keys inside it choose as they move, and skip an " +
					"option that is `Disabled`. A `FlexDirection` of `style.Row` puts the options side by side.",
				"Options with a `Group` are listed below its name. In the last example nothing is chosen at first, " +
					"because no option has the zero value.",
			},
			Examples: []guide.Example{
				{Title: "A column", File: "radio.go", Preview: Shipping()},
				{Title: "A row", File: "radio_row.go", Preview: Size()},
				{Title: "Groups", File: "radio_groups.go", Preview: Drink()},
			},
		},
		{
			ID: "select", Title: "Select",
			Prose: []string{
				"`Select` shows the option that is chosen, and opens a list to choose another. Enter, Space, Up or " +
					"Down open it, the arrow keys and Enter choose, and Escape closes it. Typing goes to the option " +
					"that starts with it. The `Placeholder` shows while no option has the value.",
				"For a long list set `Show` in the `Filter`. The list then has a search field, and the letters that " +
					"are typed narrow it down, also when they are not next to each other: try `hk`.",
				"In a form, `Required` asks for an option. Press Book in the last example before choosing one.",
			},
			Examples: []guide.Example{
				{Title: "A list", File: "select.go", Preview: Reminder()},
				{Title: "With a filter", File: "select_filter.go", Preview: Language()},
				{Title: "In a form", File: "select_form.go", Preview: Ticket()},
			},
		},
		{
			ID: "multi-select", Title: "MultiSelect",
			Prose: []string{
				"`MultiSelect` shows a list of options, any number of which are chosen. The arrow keys move, Space " +
					"or a click chooses, and Alt+A chooses all, or none if all are. The value is a slice, in the " +
					"order in which the options were chosen.",
				"With `Max` options chosen, the others cannot be until one is given up. With fewer than `Min` the " +
					"control is invalid. The line at the bottom keeps count.",
				"With a `Filter`, typing goes to the search field. Up and Down move through the options from " +
					"there too, and Enter or Escape goes back to the list.",
			},
			Examples: []guide.Example{
				{Title: "Limits", File: "multiselect.go", Preview: Pizza()},
				{Title: "With a filter", File: "multiselect_filter.go", Preview: Months()},
			},
		},
		{
			ID: "file-picker", Title: "FilePicker",
			Prose: []string{
				"`FilePicker` browses directories, and its value is the path that is chosen. It starts in the " +
					"working directory unless `Dir` says otherwise. Right opens a directory, Left goes up, a slash " +
					"searches, and a dot shows hidden files or hides them. The path at the top can be edited.",
				"`Extensions` says which files can be chosen; the others are dimmed. Enter chooses the file, or " +
					"opens the directory.",
				"`Pick` lets directories be chosen in place of files, or both. Enter then chooses a directory, and " +
					"a double click opens it, as Right does.",
			},
			Examples: []guide.Example{
				{Title: "A file", File: "filepicker.go", Preview: Source()},
				{Title: "A directory", File: "filepicker_dir.go", Preview: Folder()},
			},
		},
		{
			ID: "validation", Title: "Validation",
			Prose: []string{
				"Every control embeds `Field`, so all of them have a `Label`, a `Hint` and the same ways to be " +
					"wrong. `Required` needs an answer, and `Validate` returns what is wrong with a value. Either " +
					"shows once the user has left the control, in place of the hint: go through the first example " +
					"with Tab.",
				"`Err` is for what something else has found wrong, and shows at once. A control that is `ReadOnly` " +
					"can have the focus and be copied from, but not changed. One that is `Disabled` takes no input.",
				"A `Form` does not submit while something is wrong. It shows every error, and the first control " +
					"with one gets the focus. `FormStatus` tells a component inside whether the form is invalid or " +
					"pending, and the error of its last `Action`: try to book for eight.",
			},
			Examples: []guide.Example{
				{Title: "Errors", File: "validation.go", Preview: Account()},
				{Title: "States", File: "validation_states.go", Preview: Profile()},
				{Title: "A form", File: "validation_form.go", Preview: Table()},
			},
		},
	},
}
