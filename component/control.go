package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/choice"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// TextField holds common props shared by [Input] and [TextArea].
type TextField struct {
	Field[string]
	Ref         state.Ref[TextHandle] // Receives a [TextHandle] while the field is mounted.
	Placeholder string                // Placeholder text displayed when the value is empty.
	MaxLength   int                   // Maximum character count; zero means unlimited.
	OnSubmit    func(value string)    // Called on submit; if nil, submits the enclosing [Form].
	OnCaretMove func(TextCaret)       // Called when the caret position or selection changes.
}

// TextHandle provides programmatic editing for a mounted [Input] or [TextArea]. Its zero value is a no-op.
type TextHandle struct {
	*element.Host
}

// Caret returns the current caret position and selection range.
func (h TextHandle) Caret() TextCaret {
	return TextCaret(input.CaretOf(h.Host))
}

// Select sets the selection between byte offsets anchor and offset, placing the caret at offset. Passing equal offsets
// moves the caret without selecting text.
func (h TextHandle) Select(anchor, offset int) {
	input.Select(h.Host, anchor, offset)
}

// Insert replaces the current selection with text, or inserts text at the caret if nothing is selected.
func (h TextHandle) Insert(text string) {
	input.Insert(h.Host, text)
}

// Replace replaces the byte range [start, end) with text and places the caret after the inserted text.
func (h TextHandle) Replace(start, end int, text string) {
	input.Replace(h.Host, start, end, text)
}

// TextCaret describes the caret position and selection in a [TextField].
type TextCaret struct {
	Line   int        // 0-based line index containing the caret.
	Column int        // 0-based character column within the line.
	Offset int        // Byte offset of the caret within the text value.
	Anchor int        // Byte offset of the selection anchor; equals Offset when nothing is selected.
	Screen style.Rect // Screen cell bounds of the caret, suitable for [PopoverProps.Anchor]; empty when scrolled out of view.
}

// InputProps configures an [Input].
type InputProps struct {
	TextField
	Prefix      string   // Static text displayed before the value.
	Suffix      string   // Static text displayed after the value.
	Mask        rune     // Replacement rune displayed for each character (for example, '•' for passwords); masked input cannot be copied.
	Suggestions []string // Autocomplete candidates for the typed text.
}

// NoEcho is an [InputProps.Mask] value that hides all input, concealing its length.
const NoEcho rune = -1

// Input renders a single-line text input that submits on Enter. By default it matches the height of a [Button]; set
// Height to 1 for a single row, or Material to [style.Plain] to omit its border box.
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

// TextAreaProps configures a [TextArea].
type TextAreaProps struct {
	TextField
	Lines
	Rows           int         // Visible line count; zero defaults to 3.
	MaxRows        int         // Maximum height in lines when auto-growing; zero disables auto-growth.
	MaxLines       int         // Maximum number of lines accepted; zero means unlimited.
	ActiveLine     bool        // Highlights the caret's line; LineNumbers also enables this.
	SubmitOnEnter  bool        // Makes Enter submit and Shift+Enter insert a newline; otherwise Enter inserts a newline and Ctrl+Enter submits.
	ExternalEditor bool        // Opens the text in $EDITOR when the user presses Ctrl+G.
	OnEditorError  func(error) // Called if launching or reading from the external editor fails; the value remains unchanged.
}

// TextArea renders a multi-line text editor.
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

// Number holds common numeric field props shared by [NumberInput] and [Slider]. Use [state.Binding.Map] to bind an int.
type Number struct {
	Field[float64]
	Min  float64 // Minimum allowed value.
	Max  float64 // Maximum allowed value; when both Min and Max are zero, [Slider] defaults to [0, 100] and [NumberInput] is unbounded.
	Step float64 // Increment size; zero defaults to 1/20 of the range for [Slider] and 1 for [NumberInput].
}

// NumberInputProps configures a [NumberInput].
type NumberInputProps struct {
	Number
	Prefix string // Static text displayed before the value.
	Suffix string // Static text displayed after the value, such as a unit.
}

// NumberInput renders a text input for numeric values. Arrow keys increment or decrement the value by Step.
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

// SliderProps configures a [Slider].
type SliderProps struct {
	Number
	Ticks     int  // Number of intervals marked along the track.
	ShowValue bool // Displays the current value after the track.
}

// Slider renders a track for selecting a numeric value, oriented along FlexDirection.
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

// ToggleProps configures a [Checkbox], [Switch], or [Toggle]. Value indicates whether the control is on; setting State
// to [style.Mixed] renders an indeterminate state.
type ToggleProps struct {
	Field[bool]
	Icon Icon // Icon displayed before the label.
}

// Checkbox renders a checkable boolean input.
func Checkbox(props ToggleProps) *element.Element {
	return input.Checkbox(input.ToggleProps{
		Field: widget.Field[bool]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Icon: widget.Icon(props.Icon),
	})
}

// Switch renders an on/off toggle switch.
func Switch(props ToggleProps) *element.Element {
	return input.Switch(input.ToggleProps{
		Field: widget.Field[bool]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Icon: widget.Icon(props.Icon),
	})
}

// Toggle renders a button that stays pressed while active.
func Toggle(props ToggleProps) *element.Element {
	return input.Toggle(input.ToggleProps{
		Field: widget.Field[bool]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Icon: widget.Icon(props.Icon),
	})
}

// Choices holds common option-list props shared by [RadioGroup], [Select], and [MultiSelect].
type Choices[T comparable] struct {
	Options  []Choice[T]                                // Available options.
	Render   func(option Entry[Choice[T]]) element.Node // Renders an option; nil uses the default [Item] layout.
	Filter   Filter                                     // Search input for filtering options; results are ranked by match quality.
	OnCustom func(query string)                         // Called when the user submits the raw filter query instead of an option; nil disables custom values.
}

// RadioGroupProps configures a [RadioGroup].
type RadioGroupProps[T comparable] struct {
	Field[T]
	Choices[T]
}

// RadioGroup renders a single-selection list of options laid out along FlexDirection.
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

// SelectProps configures a [Select].
type SelectProps[T comparable] struct {
	Field[T]
	Choices[T]
	Placeholder string // Text displayed when no option matches the current value.
}

// Select renders a dropdown button showing the selected option and opening a list to pick another.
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

// MultiSelectProps configures a [MultiSelect].
type MultiSelectProps[T comparable] struct {
	Field[[]T]
	Choices[T]
	Min      int             // Minimum number of selections required.
	Max      int             // Maximum number of selections allowed; zero means unlimited.
	OnSubmit func(value []T) // Called on Enter once at least Min options are selected; if nil, Enter submits the enclosing [Form].
}

// MultiSelect renders a list of options allowing multiple selections.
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

// Pick specifies which filesystem entries a [FilePicker] allows selecting.
type Pick uint8

// Selection modes for [FilePicker].
const (
	PickFiles Pick = iota // Files only.
	PickDirs              // Directories only.
	PickAny               // Files or directories.
)

// FilePickerProps configures a [FilePicker]. Value holds the chosen path.
type FilePickerProps struct {
	Field[string]
	Dir             state.Prop[string] // Directory to display; defaults to the current working directory when empty.
	Selected        state.Prop[string] // Path of the currently highlighted entry.
	Pick            Pick               // Entry kinds that can be selected.
	Extensions      []string           // Allowed file extensions (for example, ".go"); empty allows all files.
	ShowHidden      bool               // Displays hidden entries initially.
	ShowSize        bool               // Displays file sizes.
	ShowPermissions bool               // Displays file and directory permissions.
}

// FilePicker renders a directory browser for selecting files or directories.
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
