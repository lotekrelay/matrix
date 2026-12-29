package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/choice"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// TextField is what [Input] and [TextArea] have in common: a [Field] of text.
type TextField struct {
	Field[string]
	Ref         state.Ref[TextHandle] // Gets hold of the field while it is mounted.
	Placeholder string                // Text to show while the value is empty.
	MaxLength   int                   // Most characters to take. Zero takes any number.
	OnSubmit    func(value string)    // Called when the user submits. Without it, that submits the [Form] around it.
	OnCaretMove func(TextCaret)       // Called when the caret or the selection has changed.
}

// TextHandle is a mounted [Input] or [TextArea], to edit by hand. The zero handle does nothing.
type TextHandle struct {
	*element.Host
}

// Caret returns where the caret is, and what is selected.
func (h TextHandle) Caret() TextCaret {
	return TextCaret(input.CaretOf(h.Host))
}

// Select selects the text between the bytes at anchor and at offset, where the caret goes. If they are the same, it only
// moves the caret.
func (h TextHandle) Select(anchor, offset int) {
	input.Select(h.Host, anchor, offset)
}

// Insert puts text in place of what is selected, or at the caret.
func (h TextHandle) Insert(text string) {
	input.Insert(h.Host, text)
}

// Replace puts text in place of the bytes from start up to end, and the caret after it.
func (h TextHandle) Replace(start, end int, text string) {
	input.Replace(h.Host, start, end, text)
}

// TextCaret is where the caret of a [TextField] is.
type TextCaret struct {
	Line   int        // Line that it is in, from 0.
	Column int        // Characters before it in the line.
	Offset int        // Bytes before it in the value.
	Anchor int        // Offset of the other end of the selection. It is Offset if nothing is selected.
	Screen style.Rect // Cell that it is in on the screen, for the Anchor of a [Popover]. It is empty while the caret is out of view.
}

// InputProps are the props of an [Input].
type InputProps struct {
	TextField
	Prefix      string   // Fixed text before the value.
	Suffix      string   // Fixed text after the value.
	Mask        rune     // Shown in place of each character, such as '•' for a password, which then cannot be copied either.
	Suggestions []string // Values to complete what is typed to.
}

// NoEcho is the Mask that shows nothing, so that not even the length of the value can be seen.
const NoEcho rune = -1

// Input edits a line of text, and submits it on Enter. It is a box as high as a [Button], a single row if its Height is
// 1, and has no box around it if its Material is [style.Plain].
func Input(props InputProps) *element.Element {
	return input.Input(input.InputProps{
		TextProps: input.TextProps{
			Field: widget.Field[string]{
				Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
				Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
			},
			Handle: widget.HandleRef(props.Ref), Placeholder: props.Placeholder, MaxLength: props.MaxLength,
			OnSubmit: props.OnSubmit, OnCaretMove: input.CaretFunc(props.OnCaretMove),
		},
		Prefix: props.Prefix, Suffix: props.Suffix, Mask: props.Mask, Suggestions: props.Suggestions,
	})
}

// TextAreaProps are the props of a [TextArea].
type TextAreaProps struct {
	TextField
	Lines
	Rows           int         // Lines of text to show. Zero is 3.
	MaxRows        int         // Lines of text to grow to. Zero does not grow.
	MaxLines       int         // Most lines to take. Zero takes any number.
	ActiveLine     bool        // Highlights the line of the caret. LineNumbers does so as well.
	SubmitOnEnter  bool        // Submits on Enter, and breaks the line on Shift+Enter. Otherwise Enter breaks it, and Ctrl+Enter submits.
	ExternalEditor bool        // Opens the value in the user's $EDITOR on Ctrl+G.
	OnEditorError  func(error) // Called when that has failed. The value stays as it was.
}

// TextArea edits text of any number of lines.
func TextArea(props TextAreaProps) *element.Element {
	return input.TextArea(input.TextAreaProps{
		TextProps: input.TextProps{
			Field: widget.Field[string]{
				Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
				Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
			},
			Handle: widget.HandleRef(props.Ref), Placeholder: props.Placeholder, MaxLength: props.MaxLength,
			OnSubmit: props.OnSubmit, OnCaretMove: input.CaretFunc(props.OnCaretMove),
		},
		Lines: widget.Lines(props.Lines), Rows: props.Rows, MaxRows: props.MaxRows, MaxLines: props.MaxLines,
		ActiveLine: props.ActiveLine, SubmitOnEnter: props.SubmitOnEnter, ExternalEditor: props.ExternalEditor,
		OnEditorError: props.OnEditorError,
	})
}

// Number is what [NumberInput] and [Slider] have in common: a [Field] of a number. For an int there is
// [state.Binding.Map].
type Number struct {
	Field[float64]
	Min  float64 // Lowest value.
	Max  float64 // Highest value. If Min and Max are both zero, a slider goes from 0 to 100 and an input takes any number.
	Step float64 // Distance between values. Zero is a twentieth of the range for a slider, and 1 for an input.
}

// NumberInputProps are the props of a [NumberInput].
type NumberInputProps struct {
	Number
	Prefix string // Fixed text before the value.
	Suffix string // Fixed text after the value, such as a unit.
}

// NumberInput edits a number as text. The arrow keys move it by a step.
func NumberInput(props NumberInputProps) *element.Element {
	return input.NumberInput(input.NumberInputProps{
		NumberProps: input.NumberProps{
			Field: widget.Field[float64]{
				Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
				Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
			},
			Min: props.Min, Max: props.Max, Step: props.Step,
		},
		Prefix: props.Prefix, Suffix: props.Suffix,
	})
}

// SliderProps are the props of a [Slider].
type SliderProps struct {
	Number
	Ticks     int  // Parts for marks to divide the track into.
	ShowValue bool // Shows the value after the track.
}

// Slider picks a number along a track, in its FlexDirection.
func Slider(props SliderProps) *element.Element {
	return input.Slider(input.SliderProps{
		NumberProps: input.NumberProps{
			Field: widget.Field[float64]{
				Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
				Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
			},
			Min: props.Min, Max: props.Max, Step: props.Step,
		},
		Ticks: props.Ticks, ShowValue: props.ShowValue,
	})
}

// ToggleProps are the props of a [Checkbox], a [Switch] and a [Toggle]. Their value is whether they are on. A State of
// [style.Mixed] shows them as neither on nor off.
type ToggleProps struct {
	Field[bool]
	Icon Icon // Icon before the label.
}

// Checkbox is a box that is checked or not.
func Checkbox(props ToggleProps) *element.Element {
	return input.Checkbox(input.ToggleProps{
		Field: widget.Field[bool]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Icon: widget.Icon(props.Icon),
	})
}

// Switch is a switch that is on or off.
func Switch(props ToggleProps) *element.Element {
	return input.Switch(input.ToggleProps{
		Field: widget.Field[bool]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Icon: widget.Icon(props.Icon),
	})
}

// Toggle is a button that stays pressed while it is on.
func Toggle(props ToggleProps) *element.Element {
	return input.Toggle(input.ToggleProps{
		Field: widget.Field[bool]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Icon: widget.Icon(props.Icon),
	})
}

// Choices is what [RadioGroup], [Select] and [MultiSelect] have in common: options to choose from.
type Choices[T comparable] struct {
	Options  []Choice[T]                                // The options.
	Render   func(option Entry[Choice[T]]) element.Node // Draws an option. Nil draws its [Item].
	Filter   Filter                                     // Search field for the options. The best matches come first.
	OnCustom func(query string)                         // Called when the user chooses what is in the filter instead of an option. Nil does not offer it.
}

// RadioGroupProps are the props of a [RadioGroup].
type RadioGroupProps[T comparable] struct {
	Field[T]
	Choices[T]
}

// RadioGroup shows all options, in its FlexDirection, one of which is chosen.
func RadioGroup[T comparable](props RadioGroupProps[T]) *element.Element {
	return choice.RadioGroup(choice.RadioGroupProps[T, Choice[T], Entry[Choice[T]]]{
		Field: widget.Field[T]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Choices: choice.Choices[T, Choice[T], Entry[Choice[T]]]{
			Options: widget.Options(props.Options, func(o Choice[T]) (widget.Item, T) {
				return widget.ItemOf(o.Item), o.Value
			}),
			Render: props.Render, Filter: widget.Filter(props.Filter), OnCustom: props.OnCustom,
		},
	})
}

// SelectProps are the props of a [Select].
type SelectProps[T comparable] struct {
	Field[T]
	Choices[T]
	Placeholder string // Text to show while no option has the value.
}

// Select shows the option that is chosen, and opens a list of all of them to choose another.
func Select[T comparable](props SelectProps[T]) *element.Element {
	return choice.Select(choice.SelectProps[T, Choice[T], Entry[Choice[T]]]{
		Field: widget.Field[T]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Choices: choice.Choices[T, Choice[T], Entry[Choice[T]]]{
			Options: widget.Options(props.Options, func(o Choice[T]) (widget.Item, T) {
				return widget.ItemOf(o.Item), o.Value
			}),
			Render: props.Render, Filter: widget.Filter(props.Filter), OnCustom: props.OnCustom,
		},
		Placeholder: props.Placeholder,
	})
}

// MultiSelectProps are the props of a [MultiSelect].
type MultiSelectProps[T comparable] struct {
	Field[[]T]
	Choices[T]
	Min      int             // Fewest options to choose.
	Max      int             // Most options to choose. Zero is any number.
	OnSubmit func(value []T) // Called on Enter if Min are chosen. Without it, Enter submits the [Form] around it.
}

// MultiSelect shows a list of options, any number of which are chosen.
func MultiSelect[T comparable](props MultiSelectProps[T]) *element.Element {
	return choice.MultiSelect(choice.MultiSelectProps[T, Choice[T], Entry[Choice[T]]]{
		Field: widget.Field[[]T]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Choices: choice.Choices[T, Choice[T], Entry[Choice[T]]]{
			Options: widget.Options(props.Options, func(o Choice[T]) (widget.Item, T) {
				return widget.ItemOf(o.Item), o.Value
			}),
			Render: props.Render, Filter: widget.Filter(props.Filter), OnCustom: props.OnCustom,
		},
		Min: props.Min, Max: props.Max, OnSubmit: props.OnSubmit,
	})
}

// Pick is what can be chosen in a [FilePicker].
type Pick uint8

// Things to pick.
const (
	PickFiles Pick = iota // Files.
	PickDirs              // Directories.
	PickAny               // Both.
)

// FilePickerProps are the props of a [FilePicker]. Its value is the path that is chosen.
type FilePickerProps struct {
	Field[string]
	Dir             state.Prop[string] // Directory to show. If it is empty, that is the working directory.
	Selected        state.Prop[string] // Path of the entry that the user is on.
	Pick            Pick               // What can be chosen.
	Extensions      []string           // Extensions of files that can be chosen, such as ".go". None is any.
	ShowHidden      bool               // Shows hidden files before the user asks for them.
	ShowSize        bool               // Shows the size of files.
	ShowPermissions bool               // Shows the permissions of files and directories.
}

// FilePicker browses directories to choose a file from.
func FilePicker(props FilePickerProps) *element.Element {
	return choice.FilePicker(choice.FilePickerProps{
		Field: widget.Field[string]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Dir: props.Dir, Selected: props.Selected, Pick: int(props.Pick), Extensions: props.Extensions,
		ShowHidden: props.ShowHidden, ShowSize: props.ShowSize, ShowPermissions: props.ShowPermissions,
	})
}
