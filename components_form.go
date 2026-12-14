package matrix

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// ErrFormAborted is returned by [Form.Run] when the user cancels a form before completion.
var ErrFormAborted = errors.New("matrix: form aborted")

// ValidateNotEmpty returns a validator rejecting blank or whitespace-only strings.
func ValidateNotEmpty() func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("value cannot be empty")
		}
		return nil
	}
}

// ValidateMinLength returns a validator requiring at least n Unicode characters.
func ValidateMinLength(n int) func(string) error {
	return func(s string) error {
		if utf8.RuneCountInString(s) < n {
			if n == 1 {
				return errors.New("must be at least 1 character")
			}
			return fmt.Errorf("must be at least %d characters", n)
		}
		return nil
	}
}

// ValidateMaxLength returns a validator allowing at most n Unicode characters.
func ValidateMaxLength(n int) func(string) error {
	return func(s string) error {
		if utf8.RuneCountInString(s) > n {
			if n == 1 {
				return errors.New("must be at most 1 character")
			}
			return fmt.Errorf("must be at most %d characters", n)
		}
		return nil
	}
}

// ValidateLength returns a validator requiring between minLen and maxLen Unicode characters (inclusive).
func ValidateLength(minLen, maxLen int) func(string) error {
	return func(s string) error {
		n := utf8.RuneCountInString(s)
		if n < minLen || n > maxLen {
			if minLen == maxLen {
				if minLen == 1 {
					return errors.New("must be exactly 1 character")
				}
				return fmt.Errorf("must be exactly %d characters", minLen)
			}
			return fmt.Errorf("must be between %d and %d characters", minLen, maxLen)
		}
		return nil
	}
}

// ValidateOneOf returns a validator accepting only values present in options.
func ValidateOneOf(options ...string) func(string) error {
	allowed := slices.Clone(options)
	return func(s string) error {
		if !slices.Contains(allowed, s) {
			return fmt.Errorf("must be one of: %s", strings.Join(allowed, ", "))
		}
		return nil
	}
}

type formFieldRenderCtx struct {
	th        Theme
	fieldID   string
	autoFocus bool
	errMsg    string
	onChange  func()
	onSubmit  func()
}

// FormField is implemented by declarative form field builders ([FieldInput], [FieldText],
// [FieldSelect], [FieldMultiSelect], [FieldConfirm], [FieldFilePicker], and [FieldNote]).
type FormField interface {
	GetKey() string
	ValidateValue() error
	Skip() bool
	render(rc formFieldRenderCtx) Node
	runAccessible(r *bufio.Reader, w io.Writer) error
}

type fieldMeta struct {
	key     string
	title   string
	titleFn func() string
	desc    string
	descFn  func() string
}

func (m fieldMeta) resolvedTitle() string {
	if m.titleFn != nil {
		return m.titleFn()
	}
	return m.title
}

func (m fieldMeta) resolvedDesc() string {
	if m.descFn != nil {
		return m.descFn()
	}
	return m.desc
}

func renderFieldBlock(th Theme, key, title, desc, errMsg string, control Node) Node {
	var titleNode, descNode, errNode Node
	if title != "" {
		titleNode = Text(title, NewStyle().FGColor(th.FGHighlight).Bold())
	}
	if desc != "" {
		descNode = Text(desc, NewStyle().FGColor(th.FGSecondary))
	}
	if errMsg != "" {
		errNode = Text("✕ "+errMsg, NewStyle().FGColor(th.Error).Bold())
	}
	return Col(Props{Key: key, Style: NewStyle().WPct(100)},
		titleNode, descNode, control, errNode,
	)
}

func fieldRole(errMsg string) ColorRole {
	if errMsg != "" {
		return RoleDanger
	}
	return RoleDefault
}

// FieldInput is a declarative single-line text input field backed by [Input].
type FieldInput struct {
	meta        fieldMeta
	placeholder string
	password    bool
	echoNone    bool
	charLimit   int
	suggestions []string
	val         *string
	own         string
	validate    func(string) error
}

// NewFieldInput creates a new [FieldInput] builder.
func NewFieldInput() *FieldInput { return &FieldInput{} }

// Key sets the field identifier.
func (f *FieldInput) Key(k string) *FieldInput { f.meta.key = k; return f }

// Title sets a static prompt title.
func (f *FieldInput) Title(s string) *FieldInput { f.meta.title = s; f.meta.titleFn = nil; return f }

// TitleFunc sets a dynamically evaluated prompt title.
func (f *FieldInput) TitleFunc(fn func() string) *FieldInput { f.meta.titleFn = fn; return f }

// Description sets static helper text below the title.
func (f *FieldInput) Description(s string) *FieldInput {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated helper text below the title.
func (f *FieldInput) DescriptionFunc(fn func() string) *FieldInput { f.meta.descFn = fn; return f }

// Placeholder sets the empty-input placeholder text.
func (f *FieldInput) Placeholder(s string) *FieldInput { f.placeholder = s; return f }

// Password masks typed characters when enabled.
func (f *FieldInput) Password(enabled bool) *FieldInput { f.password = enabled; return f }

// EchoNone hides typed characters completely so input length is not leaked.
func (f *FieldInput) EchoNone(enabled bool) *FieldInput { f.echoNone = enabled; return f }

// CharLimit sets the maximum grapheme cluster count (<= 0 means unlimited).
func (f *FieldInput) CharLimit(n int) *FieldInput { f.charLimit = n; return f }

// Suggestions sets inline autocomplete candidates matched case-insensitively by prefix.
func (f *FieldInput) Suggestions(suggestions ...string) *FieldInput {
	f.suggestions = slices.Clone(suggestions)
	return f
}

// Value binds the field to a caller-owned string pointer.
func (f *FieldInput) Value(ptr *string) *FieldInput { f.val = ptr; return f }

// Validate attaches a validation function checked before advancing or submitting.
func (f *FieldInput) Validate(fn func(string) error) *FieldInput { f.validate = fn; return f }

func (f *FieldInput) valuePtr() *string {
	if f.val != nil {
		return f.val
	}
	return &f.own
}

// GetKey returns the field key.
func (f *FieldInput) GetKey() string { return f.meta.key }

// ValidateValue validates the current field value.
func (f *FieldInput) ValidateValue() error {
	if f.validate != nil {
		return f.validate(*f.valuePtr())
	}
	return nil
}

// Skip reports whether this field takes no interactive input focus.
func (f *FieldInput) Skip() bool { return false }

func (f *FieldInput) render(rc formFieldRenderCtx) Node {
	ptr := f.valuePtr()
	ctrl := Input(InputProps{
		ID:          rc.fieldID,
		AutoFocus:   rc.autoFocus,
		Value:       ptr,
		Placeholder: f.placeholder,
		Password:    f.password,
		EchoNone:    f.echoNone,
		CharLimit:   f.charLimit,
		Suggestions: f.suggestions,
		Role:        fieldRole(rc.errMsg),
		OnChange: func(v string) {
			*ptr = v
			rc.onChange()
		},
		OnSubmit: func(string) {
			rc.onSubmit()
		},
	})
	return renderFieldBlock(rc.th, rc.fieldID, f.meta.resolvedTitle(), f.meta.resolvedDesc(), rc.errMsg, ctrl)
}

// FieldText is a declarative multi-line text field backed by [TextArea].
type FieldText struct {
	meta            fieldMeta
	placeholder     string
	rows            int
	showLineNumbers bool
	softWrap        bool
	charLimit       int
	maxLines        int
	externalEditor  bool
	val             *string
	own             string
	validate        func(string) error
}

// NewFieldText creates a new [FieldText] builder.
func NewFieldText() *FieldText { return &FieldText{} }

// Key sets the field identifier.
func (f *FieldText) Key(k string) *FieldText { f.meta.key = k; return f }

// Title sets a static prompt title.
func (f *FieldText) Title(s string) *FieldText { f.meta.title = s; f.meta.titleFn = nil; return f }

// TitleFunc sets a dynamically evaluated prompt title.
func (f *FieldText) TitleFunc(fn func() string) *FieldText { f.meta.titleFn = fn; return f }

// Description sets static helper text below the title.
func (f *FieldText) Description(s string) *FieldText {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated helper text below the title.
func (f *FieldText) DescriptionFunc(fn func() string) *FieldText { f.meta.descFn = fn; return f }

// Placeholder sets the empty-editor placeholder text.
func (f *FieldText) Placeholder(s string) *FieldText { f.placeholder = s; return f }

// Rows sets the visible row height of the text editor.
func (f *FieldText) Rows(n int) *FieldText { f.rows = n; return f }

// ShowLineNumbers toggles line number display in the editor gutter.
func (f *FieldText) ShowLineNumbers(show bool) *FieldText { f.showLineNumbers = show; return f }

// SoftWrap toggles visual soft-wrapping of long lines at the editor width.
func (f *FieldText) SoftWrap(enabled bool) *FieldText { f.softWrap = enabled; return f }

// CharLimit sets the maximum total grapheme cluster count including newlines (<= 0 means unlimited).
func (f *FieldText) CharLimit(n int) *FieldText { f.charLimit = n; return f }

// MaxLines sets the maximum logical line count (<= 0 means unlimited).
func (f *FieldText) MaxLines(n int) *FieldText { f.maxLines = n; return f }

// ExternalEditor enables launching $VISUAL/$EDITOR via Ctrl+G (or Ctrl+X without selection).
func (f *FieldText) ExternalEditor(enabled bool) *FieldText { f.externalEditor = enabled; return f }

// Value binds the field to a caller-owned string pointer.
func (f *FieldText) Value(ptr *string) *FieldText { f.val = ptr; return f }

// Validate attaches a validation function checked before advancing or submitting.
func (f *FieldText) Validate(fn func(string) error) *FieldText { f.validate = fn; return f }

func (f *FieldText) valuePtr() *string {
	if f.val != nil {
		return f.val
	}
	return &f.own
}

// GetKey returns the field key.
func (f *FieldText) GetKey() string { return f.meta.key }

// ValidateValue validates the current field value.
func (f *FieldText) ValidateValue() error {
	if f.validate != nil {
		return f.validate(*f.valuePtr())
	}
	return nil
}

// Skip reports whether this field takes no interactive input focus.
func (f *FieldText) Skip() bool { return false }

func (f *FieldText) render(rc formFieldRenderCtx) Node {
	ptr := f.valuePtr()
	ctrl := TextArea(TextAreaProps{
		ID:              rc.fieldID,
		AutoFocus:       rc.autoFocus,
		Value:           ptr,
		Placeholder:     f.placeholder,
		Rows:            f.rows,
		ShowLineNumbers: f.showLineNumbers,
		SoftWrap:        f.softWrap,
		CharLimit:       f.charLimit,
		MaxLines:        f.maxLines,
		ExternalEditor:  f.externalEditor,
		Role:            fieldRole(rc.errMsg),
		OnChange: func(v string) {
			*ptr = v
			rc.onChange()
		},
		OnSubmit: func(string) {
			rc.onSubmit()
		},
	})
	return renderFieldBlock(rc.th, rc.fieldID, f.meta.resolvedTitle(), f.meta.resolvedDesc(), rc.errMsg, ctrl)
}

// FieldSelect is a declarative single-choice dropdown field backed by [Select].
type FieldSelect[T comparable] struct {
	meta       fieldMeta
	options    []Choice[T]
	optionsFn  func() []Choice[T]
	filterable bool
	val        *T
	own        T
	validate   func(T) error
}

// NewFieldSelect creates a new [FieldSelect] builder.
func NewFieldSelect[T comparable]() *FieldSelect[T] { return &FieldSelect[T]{} }

// Key sets the field identifier.
func (f *FieldSelect[T]) Key(k string) *FieldSelect[T] { f.meta.key = k; return f }

// Title sets a static prompt title.
func (f *FieldSelect[T]) Title(s string) *FieldSelect[T] {
	f.meta.title = s
	f.meta.titleFn = nil
	return f
}

// TitleFunc sets a dynamically evaluated prompt title.
func (f *FieldSelect[T]) TitleFunc(fn func() string) *FieldSelect[T] { f.meta.titleFn = fn; return f }

// Description sets static helper text below the title.
func (f *FieldSelect[T]) Description(s string) *FieldSelect[T] {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated helper text below the title.
func (f *FieldSelect[T]) DescriptionFunc(fn func() string) *FieldSelect[T] {
	f.meta.descFn = fn
	return f
}

// Options sets static selectable choices.
func (f *FieldSelect[T]) Options(opts ...Choice[T]) *FieldSelect[T] {
	f.options = slices.Clone(opts)
	f.optionsFn = nil
	return f
}

// OptionsFunc sets a dynamically evaluated list of selectable choices.
func (f *FieldSelect[T]) OptionsFunc(fn func() []Choice[T]) *FieldSelect[T] {
	f.optionsFn = fn
	return f
}

// Filterable enables live fuzzy filtering inside the dropdown menu.
func (f *FieldSelect[T]) Filterable(enabled bool) *FieldSelect[T] {
	f.filterable = enabled
	return f
}

// Value binds the field to a caller-owned value pointer.
func (f *FieldSelect[T]) Value(ptr *T) *FieldSelect[T] { f.val = ptr; return f }

// Validate attaches a validation function checked before advancing or submitting.
func (f *FieldSelect[T]) Validate(fn func(T) error) *FieldSelect[T] { f.validate = fn; return f }

func (f *FieldSelect[T]) valuePtr() *T {
	if f.val != nil {
		return f.val
	}
	return &f.own
}

func (f *FieldSelect[T]) resolvedOptions() []Choice[T] {
	if f.optionsFn != nil {
		return f.optionsFn()
	}
	return f.options
}

// GetKey returns the field key.
func (f *FieldSelect[T]) GetKey() string { return f.meta.key }

// ValidateValue validates the current field value.
func (f *FieldSelect[T]) ValidateValue() error {
	if f.validate != nil {
		return f.validate(*f.valuePtr())
	}
	return nil
}

// Skip reports whether this field takes no interactive input focus.
func (f *FieldSelect[T]) Skip() bool { return false }

func (f *FieldSelect[T]) render(rc formFieldRenderCtx) Node {
	ptr := f.valuePtr()
	ctrl := Select(SelectProps[T]{
		ID:         rc.fieldID,
		AutoFocus:  rc.autoFocus,
		Options:    f.resolvedOptions(),
		Value:      ptr,
		Filterable: f.filterable,
		Compact:    true,
		Role:       fieldRole(rc.errMsg),
		Style:      NewStyle().WPct(100),
		OnChange: func(v T) {
			*ptr = v
			rc.onChange()
		},
	})
	return renderFieldBlock(rc.th, rc.fieldID, f.meta.resolvedTitle(), f.meta.resolvedDesc(), rc.errMsg, ctrl)
}

// FieldMultiSelect is a declarative multi-choice field backed by [MultiSelect].
type FieldMultiSelect[T comparable] struct {
	meta       fieldMeta
	options    []Choice[T]
	optionsFn  func() []Choice[T]
	limit      int
	minSelect  int
	filterable bool
	height     int
	val        *[]T
	own        []T
	validate   func([]T) error
}

// NewFieldMultiSelect creates a new [FieldMultiSelect] builder.
func NewFieldMultiSelect[T comparable]() *FieldMultiSelect[T] { return &FieldMultiSelect[T]{} }

// Key sets the field identifier.
func (f *FieldMultiSelect[T]) Key(k string) *FieldMultiSelect[T] { f.meta.key = k; return f }

// Title sets a static prompt title.
func (f *FieldMultiSelect[T]) Title(s string) *FieldMultiSelect[T] {
	f.meta.title = s
	f.meta.titleFn = nil
	return f
}

// TitleFunc sets a dynamically evaluated prompt title.
func (f *FieldMultiSelect[T]) TitleFunc(fn func() string) *FieldMultiSelect[T] {
	f.meta.titleFn = fn
	return f
}

// Description sets static helper text below the title.
func (f *FieldMultiSelect[T]) Description(s string) *FieldMultiSelect[T] {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated helper text below the title.
func (f *FieldMultiSelect[T]) DescriptionFunc(fn func() string) *FieldMultiSelect[T] {
	f.meta.descFn = fn
	return f
}

// Options sets static selectable choices.
func (f *FieldMultiSelect[T]) Options(opts ...Choice[T]) *FieldMultiSelect[T] {
	f.options = slices.Clone(opts)
	f.optionsFn = nil
	return f
}

// OptionsFunc sets a dynamically evaluated list of selectable choices.
func (f *FieldMultiSelect[T]) OptionsFunc(fn func() []Choice[T]) *FieldMultiSelect[T] {
	f.optionsFn = fn
	return f
}

// Limit sets the maximum number of selectable items (<= 0 means unlimited).
func (f *FieldMultiSelect[T]) Limit(n int) *FieldMultiSelect[T] { f.limit = n; return f }

// MinSelect sets the minimum number of selections required before advancing or submitting.
func (f *FieldMultiSelect[T]) MinSelect(n int) *FieldMultiSelect[T] { f.minSelect = n; return f }

// Filterable enables live fuzzy filtering over the multi-select options.
func (f *FieldMultiSelect[T]) Filterable(enabled bool) *FieldMultiSelect[T] {
	f.filterable = enabled
	return f
}

// Height sets the visible option row count (<= 0 uses [MultiSelect]'s default height).
func (f *FieldMultiSelect[T]) Height(rows int) *FieldMultiSelect[T] { f.height = rows; return f }

// Value binds the field to a caller-owned slice pointer.
func (f *FieldMultiSelect[T]) Value(ptr *[]T) *FieldMultiSelect[T] { f.val = ptr; return f }

// Validate attaches a validation function checked before advancing or submitting.
func (f *FieldMultiSelect[T]) Validate(fn func([]T) error) *FieldMultiSelect[T] {
	f.validate = fn
	return f
}

func (f *FieldMultiSelect[T]) valuePtr() *[]T {
	if f.val != nil {
		return f.val
	}
	return &f.own
}

func (f *FieldMultiSelect[T]) resolvedOptions() []Choice[T] {
	if f.optionsFn != nil {
		return f.optionsFn()
	}
	return f.options
}

// GetKey returns the field key.
func (f *FieldMultiSelect[T]) GetKey() string { return f.meta.key }

// ValidateValue validates the current field selection.
func (f *FieldMultiSelect[T]) ValidateValue() error {
	cur := *f.valuePtr()
	if f.minSelect > 0 && len(cur) < f.minSelect {
		return fmt.Errorf("select at least %d item(s)", f.minSelect)
	}
	if f.limit > 0 && len(cur) > f.limit {
		return fmt.Errorf("select at most %d item(s)", f.limit)
	}
	if f.validate != nil {
		return f.validate(cur)
	}
	return nil
}

// Skip reports whether this field takes no interactive input focus.
func (f *FieldMultiSelect[T]) Skip() bool { return false }

func (f *FieldMultiSelect[T]) render(rc formFieldRenderCtx) Node {
	ptr := f.valuePtr()
	ctrl := MultiSelect(MultiSelectProps[T]{
		ID:         rc.fieldID,
		AutoFocus:  rc.autoFocus,
		Options:    f.resolvedOptions(),
		Value:      ptr,
		Limit:      f.limit,
		MinSelect:  f.minSelect,
		Height:     f.height,
		Filterable: f.filterable,
		Role:       fieldRole(rc.errMsg),
		OnChange: func(v []T) {
			*ptr = v
			rc.onChange()
		},
		OnSubmit: func([]T) {
			rc.onSubmit()
		},
	})
	return renderFieldBlock(rc.th, rc.fieldID, f.meta.resolvedTitle(), f.meta.resolvedDesc(), rc.errMsg, ctrl)
}

// FieldConfirm is a declarative boolean confirmation field backed by [Confirm].
type FieldConfirm struct {
	meta        fieldMeta
	affirmative string
	negative    string
	val         *bool
	own         bool
}

// NewFieldConfirm creates a new [FieldConfirm] builder.
func NewFieldConfirm() *FieldConfirm { return &FieldConfirm{} }

// Key sets the field identifier.
func (f *FieldConfirm) Key(k string) *FieldConfirm { f.meta.key = k; return f }

// Title sets a static prompt title.
func (f *FieldConfirm) Title(s string) *FieldConfirm {
	f.meta.title = s
	f.meta.titleFn = nil
	return f
}

// TitleFunc sets a dynamically evaluated prompt title.
func (f *FieldConfirm) TitleFunc(fn func() string) *FieldConfirm { f.meta.titleFn = fn; return f }

// Description sets static helper text below the title.
func (f *FieldConfirm) Description(s string) *FieldConfirm {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated helper text below the title.
func (f *FieldConfirm) DescriptionFunc(fn func() string) *FieldConfirm {
	f.meta.descFn = fn
	return f
}

// Affirmative sets the label for the true choice (defaults to "Yes").
func (f *FieldConfirm) Affirmative(s string) *FieldConfirm { f.affirmative = s; return f }

// Negative sets the label for the false choice (defaults to "No").
func (f *FieldConfirm) Negative(s string) *FieldConfirm { f.negative = s; return f }

// Value binds the field to a caller-owned bool pointer.
func (f *FieldConfirm) Value(ptr *bool) *FieldConfirm { f.val = ptr; return f }

func (f *FieldConfirm) valuePtr() *bool {
	if f.val != nil {
		return f.val
	}
	return &f.own
}

func (f *FieldConfirm) labels() (aff, neg string) {
	aff, neg = f.affirmative, f.negative
	if aff == "" {
		aff = "Yes"
	}
	if neg == "" {
		neg = "No"
	}
	return aff, neg
}

// GetKey returns the field key.
func (f *FieldConfirm) GetKey() string { return f.meta.key }

// ValidateValue always returns nil for confirmation fields.
func (f *FieldConfirm) ValidateValue() error { return nil }

// Skip reports whether this field takes no interactive input focus.
func (f *FieldConfirm) Skip() bool { return false }

func (f *FieldConfirm) render(rc formFieldRenderCtx) Node {
	ptr := f.valuePtr()
	aff, neg := f.labels()
	ctrl := Confirm(ConfirmProps{
		ID:          rc.fieldID,
		AutoFocus:   rc.autoFocus,
		Affirmative: aff,
		Negative:    neg,
		Value:       ptr,
		Inline:      true,
		Role:        fieldRole(rc.errMsg),
		OnChange: func(v bool) {
			*ptr = v
			rc.onChange()
		},
		OnSubmit: func(v bool) {
			*ptr = v
			rc.onSubmit()
		},
	})
	return renderFieldBlock(rc.th, rc.fieldID, f.meta.resolvedTitle(), f.meta.resolvedDesc(), rc.errMsg, ctrl)
}

// FieldFilePicker is a declarative filesystem selection field backed by [FilePicker].
type FieldFilePicker struct {
	meta              fieldMeta
	dir               string
	allowedExtensions []string
	dirAllowed        bool
	fileAllowed       bool
	showHidden        bool
	height            int
	val               *string
	own               string
	validate          func(string) error
}

// NewFieldFilePicker creates a new [FieldFilePicker] builder.
func NewFieldFilePicker() *FieldFilePicker { return &FieldFilePicker{} }

// Key sets the field identifier.
func (f *FieldFilePicker) Key(k string) *FieldFilePicker { f.meta.key = k; return f }

// Title sets a static prompt title.
func (f *FieldFilePicker) Title(s string) *FieldFilePicker {
	f.meta.title = s
	f.meta.titleFn = nil
	return f
}

// TitleFunc sets a dynamically evaluated prompt title.
func (f *FieldFilePicker) TitleFunc(fn func() string) *FieldFilePicker { f.meta.titleFn = fn; return f }

// Description sets static helper text below the title.
func (f *FieldFilePicker) Description(s string) *FieldFilePicker {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated helper text below the title.
func (f *FieldFilePicker) DescriptionFunc(fn func() string) *FieldFilePicker {
	f.meta.descFn = fn
	return f
}

// Dir sets the initial directory displayed by the picker.
func (f *FieldFilePicker) Dir(dir string) *FieldFilePicker { f.dir = dir; return f }

// AllowedExtensions restricts selectable files to matching extensions.
func (f *FieldFilePicker) AllowedExtensions(exts ...string) *FieldFilePicker {
	f.allowedExtensions = slices.Clone(exts)
	return f
}

// DirAllowed permits selecting directories.
func (f *FieldFilePicker) DirAllowed(allowed bool) *FieldFilePicker { f.dirAllowed = allowed; return f }

// FileAllowed permits selecting files.
func (f *FieldFilePicker) FileAllowed(allowed bool) *FieldFilePicker {
	f.fileAllowed = allowed
	return f
}

// ShowHidden configures whether hidden entries are shown initially.
func (f *FieldFilePicker) ShowHidden(show bool) *FieldFilePicker { f.showHidden = show; return f }

// Height sets the picker height in terminal rows.
func (f *FieldFilePicker) Height(rows int) *FieldFilePicker { f.height = rows; return f }

// Value binds the field to a caller-owned path pointer.
func (f *FieldFilePicker) Value(ptr *string) *FieldFilePicker { f.val = ptr; return f }

// Validate attaches a validation function checked before advancing or submitting.
func (f *FieldFilePicker) Validate(fn func(string) error) *FieldFilePicker { f.validate = fn; return f }

func (f *FieldFilePicker) valuePtr() *string {
	if f.val != nil {
		return f.val
	}
	return &f.own
}

// GetKey returns the field key.
func (f *FieldFilePicker) GetKey() string { return f.meta.key }

// ValidateValue validates the currently selected path.
func (f *FieldFilePicker) ValidateValue() error {
	if f.validate != nil {
		return f.validate(*f.valuePtr())
	}
	return nil
}

// Skip reports whether this field takes no interactive input focus.
func (f *FieldFilePicker) Skip() bool { return false }

func (f *FieldFilePicker) render(rc formFieldRenderCtx) Node {
	ptr := f.valuePtr()
	h := f.height
	if h <= 0 {
		h = 8
	}
	picker := FilePicker(FilePickerProps{
		ID:                rc.fieldID,
		AutoFocus:         rc.autoFocus,
		Dir:               f.dir,
		AllowedExtensions: f.allowedExtensions,
		DirAllowed:        f.dirAllowed,
		FileAllowed:       f.fileAllowed,
		ShowHidden:        f.showHidden,
		Height:            h,
		OnSelect: func(path string) {
			*ptr = path
			rc.onChange()
		},
	})
	var picked Node
	if *ptr != "" {
		picked = Text("✓ "+*ptr, NewStyle().FGColor(rc.th.Success).Truncate())
	}
	ctrl := Col(Props{Style: NewStyle().WPct(100)}, picker, picked)
	return renderFieldBlock(rc.th, rc.fieldID, f.meta.resolvedTitle(), f.meta.resolvedDesc(), rc.errMsg, ctrl)
}

// FieldNote displays non-editable title and description text inside a [FormGroup].
type FieldNote struct {
	meta      fieldMeta
	nextLabel string
	markdown  bool
}

// NewFieldNote creates a new [FieldNote] builder.
func NewFieldNote() *FieldNote { return &FieldNote{} }

// Key sets the field identifier.
func (f *FieldNote) Key(k string) *FieldNote { f.meta.key = k; return f }

// Title sets a static note heading.
func (f *FieldNote) Title(s string) *FieldNote { f.meta.title = s; f.meta.titleFn = nil; return f }

// TitleFunc sets a dynamically evaluated note heading.
func (f *FieldNote) TitleFunc(fn func() string) *FieldNote { f.meta.titleFn = fn; return f }

// Description sets static note body text.
func (f *FieldNote) Description(s string) *FieldNote {
	f.meta.desc = s
	f.meta.descFn = nil
	return f
}

// DescriptionFunc sets dynamically evaluated note body text.
func (f *FieldNote) DescriptionFunc(fn func() string) *FieldNote { f.meta.descFn = fn; return f }

// NextLabel overrides the enclosing group's advance button label (and accessible continuation prompt).
func (f *FieldNote) NextLabel(s string) *FieldNote { f.nextLabel = s; return f }

// Markdown toggles native CommonMark/GFM rendering of the note description via [Markdown].
func (f *FieldNote) Markdown(enabled bool) *FieldNote { f.markdown = enabled; return f }

// GetKey returns the field key.
func (f *FieldNote) GetKey() string { return f.meta.key }

// ValidateValue always returns nil for note fields.
func (f *FieldNote) ValidateValue() error { return nil }

// Skip reports true because notes carry no focusable input control.
func (f *FieldNote) Skip() bool { return true }

func (f *FieldNote) render(rc formFieldRenderCtx) Node {
	title := f.meta.resolvedTitle()
	desc := f.meta.resolvedDesc()
	var titleNode, descNode Node
	if title != "" {
		titleNode = Text(title, NewStyle().FGColor(rc.th.Primary).Bold())
	}
	if desc != "" {
		if f.markdown {
			descNode = Markdown(MarkdownProps{Content: desc})
		} else {
			descNode = Text(desc, NewStyle().FGColor(rc.th.FG))
		}
	}
	return Surface(SurfaceProps{
		Elevation: 1,
		Tinted:    true,
		Role:      RolePrimary,
		Style:     NewStyle().WPct(100).Col().PadXY(1, 0),
	}, titleNode, descNode).Key(rc.fieldID)
}

// FormGroup groups one or more [FormField] items into one step of a [Form].
type FormGroup struct {
	title       string
	description string
	fields      []FormField
	hideFn      func() bool
}

// NewFormGroup creates a [FormGroup] containing the non-nil fields in order.
func NewFormGroup(fields ...FormField) *FormGroup {
	clean := make([]FormField, 0, len(fields))
	for _, f := range fields {
		if f != nil {
			clean = append(clean, f)
		}
	}
	return &FormGroup{fields: clean}
}

// Title sets the group heading shown above its fields.
func (g *FormGroup) Title(s string) *FormGroup { g.title = s; return g }

// Description sets helper text shown below the group heading.
func (g *FormGroup) Description(s string) *FormGroup { g.description = s; return g }

// HideWhen registers a dynamic predicate; when it returns true the group is skipped.
func (g *FormGroup) HideWhen(fn func() bool) *FormGroup { g.hideFn = fn; return g }

func (g *FormGroup) isHidden() bool {
	return g == nil || (g.hideFn != nil && g.hideFn())
}

// Form orchestrates one or more [FormGroup] steps as either a live Matrix VDOM UI ([Form.View] /
// [Form.Run]) or a sequential accessible line-mode prompt ([Form.WithAccessible]).
type Form struct {
	title         string
	groups        []*FormGroup
	accessible    bool
	accessibleSet bool
	in            io.Reader
	out           io.Writer
	submitLabel   string
}

// NewForm constructs a declarative [Form] from one or more [FormGroup] steps.
func NewForm(groups ...*FormGroup) *Form {
	clean := make([]*FormGroup, 0, len(groups))
	for _, g := range groups {
		if g != nil {
			clean = append(clean, g)
		}
	}
	return &Form{groups: clean}
}

// WithTitle sets an optional title displayed at the top of the form.
func (f *Form) WithTitle(s string) *Form { f.title = s; return f }

// WithAccessible explicitly enables or disables line-oriented accessible mode in [Form.Run].
func (f *Form) WithAccessible(enabled bool) *Form {
	f.accessible = enabled
	f.accessibleSet = true
	return f
}

// WithIO binds custom input and output streams for [Form.Run].
func (f *Form) WithIO(in io.Reader, out io.Writer) *Form {
	f.in = in
	f.out = out
	return f
}

// WithSubmitLabel overrides the final step button label (defaults to "Submit").
func (f *Form) WithSubmitLabel(s string) *Form { f.submitLabel = s; return f }

func (f *Form) visibleGroupIndices() []int {
	vis := make([]int, 0, len(f.groups))
	for i, g := range f.groups {
		if !g.isHidden() {
			vis = append(vis, i)
		}
	}
	return vis
}

type formViewProps struct {
	form       *Form
	onComplete func()
	onCancel   func()
}

var formViewComp = Component(func(c *Ctx, p formViewProps) Node {
	th := UseTheme(c)
	app := UseApp(c)
	formID := UseID(c)

	_, bumpRev := UseUpdater(c, 0)
	groupIdx, setGroupIdx := UseStateInit(c, func() int {
		if vis := p.form.visibleGroupIndices(); len(vis) > 0 {
			return vis[0]
		}
		return 0
	})
	errs, setErrs := UseState(c, map[int]string(nil))

	vis := p.form.visibleGroupIndices()
	if len(vis) == 0 {
		submitLbl := p.form.submitLabel
		if submitLbl == "" {
			submitLbl = "Submit"
		}
		return Card(CardProps{
			Title: p.form.title,
			Style: NewStyle().WPct(100),
			Action: Button(ButtonProps{
				ID:        suffixID(formID, "submit"),
				AutoFocus: true,
				Label:     submitLbl,
				Compact:   true,
				Variant:   ButtonSolid,
				Role:      RolePrimary,
				OnClick:   p.onComplete,
			}),
		})
	}

	visPos := slices.Index(vis, groupIdx)
	if visPos < 0 {
		visPos = 0
		for i, gi := range vis {
			if gi >= groupIdx {
				visPos = i
				break
			}
			visPos = i
		}
		groupIdx = vis[visPos]
	}

	curGroup := p.form.groups[groupIdx]
	hasPrev := visPos > 0
	hasNext := visPos < len(vis)-1

	fieldID := func(gIdx, fIdx int) string {
		return fmt.Sprintf("%s-g%d-f%d", formID, gIdx, fIdx)
	}

	firstInteractive := -1
	for i, field := range curGroup.fields {
		if !field.Skip() {
			firstInteractive = i
			break
		}
	}

	tryAdvance := func() {
		nextErrs := make(map[int]string)
		firstErr := -1
		for i, field := range curGroup.fields {
			if err := field.ValidateValue(); err != nil {
				nextErrs[i] = err.Error()
				if firstErr < 0 {
					firstErr = i
				}
			}
		}
		if len(nextErrs) > 0 {
			setErrs(nextErrs)
			if firstErr >= 0 {
				app.SetFocus(fieldID(groupIdx, firstErr))
			}
			return
		}
		setErrs(nil)
		nextVis := p.form.visibleGroupIndices()
		for _, gi := range nextVis {
			if gi > groupIdx {
				setGroupIdx(gi)
				return
			}
		}
		if p.onComplete != nil {
			p.onComplete()
		}
	}

	goBack := func() {
		if !hasPrev {
			return
		}
		setErrs(nil)
		setGroupIdx(vis[visPos-1])
	}

	onFieldChange := func(idx int) {
		if _, has := errs[idx]; has {
			next := maps.Clone(errs)
			delete(next, idx)
			setErrs(next)
		}
		bumpRev(func(n int) int { return n + 1 })
	}

	onFieldSubmit := func(idx int) {
		if err := curGroup.fields[idx].ValidateValue(); err != nil {
			next := maps.Clone(errs)
			if next == nil {
				next = make(map[int]string)
			}
			next[idx] = err.Error()
			setErrs(next)
			return
		}
		if _, has := errs[idx]; has {
			next := maps.Clone(errs)
			delete(next, idx)
			setErrs(next)
		}
		for j := idx + 1; j < len(curGroup.fields); j++ {
			if !curGroup.fields[j].Skip() {
				app.SetFocus(fieldID(groupIdx, j))
				return
			}
		}
		tryAdvance()
	}

	noteNextLabel := ""
	fieldNodes := make([]Node, 0, len(curGroup.fields))
	for i, field := range curGroup.fields {
		idx := i
		if note, ok := field.(*FieldNote); ok && note.nextLabel != "" {
			noteNextLabel = note.nextLabel
		}
		fieldNodes = append(fieldNodes, field.render(formFieldRenderCtx{
			th:        th,
			fieldID:   fieldID(groupIdx, idx),
			autoFocus: idx == firstInteractive,
			errMsg:    errs[idx],
			onChange:  func() { onFieldChange(idx) },
			onSubmit:  func() { onFieldSubmit(idx) },
		}))
	}

	nextLabel := p.form.submitLabel
	if nextLabel == "" {
		nextLabel = "Submit"
	}
	if hasNext {
		nextLabel = "Next"
	}
	if noteNextLabel != "" {
		nextLabel = noteNextLabel
	}

	var backBtn Node
	if hasPrev {
		backBtn = Button(ButtonProps{
			ID:      suffixID(formID, "back"),
			Label:   "Back",
			Compact: true,
			Variant: ButtonFlat,
			OnClick: goBack,
		})
	}
	nextBtn := Button(ButtonProps{
		ID:        suffixID(formID, "next"),
		AutoFocus: firstInteractive < 0,
		Label:     nextLabel,
		Compact:   true,
		Variant:   ButtonSolid,
		Role:      RolePrimary,
		OnClick:   tryAdvance,
	})

	var stepBadge Node
	if len(vis) > 1 {
		stepBadge = Text(
			fmt.Sprintf("Step %d of %d", visPos+1, len(vis)),
			NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed(),
		)
	}

	var headerNode Node
	title := p.form.title
	if title == "" {
		title = curGroup.title
	}
	subtitle := curGroup.description
	if p.form.title != "" && curGroup.title != "" {
		subtitle = curGroup.title
		if curGroup.description != "" {
			subtitle += " — " + curGroup.description
		}
	}
	if title != "" || subtitle != "" || stepBadge != nil {
		var leftCol Node
		if title != "" || subtitle != "" {
			var tNode, sNode Node
			if title != "" {
				tNode = Text(title, NewStyle().FGColor(th.FGHighlight).Bold().Truncate())
			}
			if subtitle != "" {
				sNode = Text(subtitle, NewStyle().FGColor(th.FGSecondary).Truncate())
			}
			leftCol = Col(Props{Style: NewStyle().Grow(1).Clip()}, tNode, sNode)
		}
		headerNode = Row(Props{Style: NewStyle().WPct(100).Justify(JustifySpaceBetween).Align(AlignCenter).GapAll(1)},
			leftCol, stepBadge,
		)
	}

	body := Col(Props{
		Key:   fmt.Sprintf("form-step-%d", groupIdx),
		Style: NewStyle().WPct(100).GapAll(1),
	}, fieldNodes...)

	footer := Row(Props{Style: NewStyle().GapAll(1).Align(AlignCenter)}, backBtn, nextBtn)

	return Box(Props{
		Style: NewStyle().WPct(100),
		OnKeyDown: func(ev *KeyEvent) {
			if ev.Key == KeyEscape && p.onCancel != nil {
				ev.StopPropagation()
				ev.PreventDefault()
				p.onCancel()
			}
		},
	}, Card(CardProps{
		Header: headerNode,
		Action: footer,
		Style:  NewStyle().WPct(100),
	}, body))
})

// View returns an embeddable Matrix [Node] rendering the form inside any Matrix application.
func (f *Form) View(onComplete func(), onCancel func()) Node {
	return formViewComp(formViewProps{
		form:       f,
		onComplete: onComplete,
		onCancel:   onCancel,
	})
}

type formRunnerProps struct {
	form       *Form
	onComplete func()
	onCancel   func()
}

var formRunnerComp = Component(func(c *Ctx, p formRunnerProps) Node {
	app := UseApp(c)
	return p.form.View(
		func() {
			if p.onComplete != nil {
				p.onComplete()
			}
			app.Quit()
		},
		func() {
			if p.onCancel != nil {
				p.onCancel()
			}
			app.Quit()
		},
	)
})

// Run executes the form inline (via [WithInline] by default) or in accessible line-oriented mode
// when [Form.WithAccessible](true) was set or the environment sets ACCESSIBLE or TERM=dumb.
func (f *Form) Run(ctx context.Context, opts ...Option) error {
	if ctx == nil {
		ctx = context.Background()
	}
	o := buildOptions(opts)

	useAccessible := f.accessible
	if !f.accessibleSet {
		env := o.Env
		if !o.HasEnv {
			env = os.Environ()
		}
		useAccessible = isAccessibleEnv(env)
	}
	if useAccessible {
		in, out := f.in, f.out
		if in == nil {
			in = o.Input
		}
		if out == nil {
			out = o.Output
		}
		return f.runAccessible(ctx, in, out)
	}

	var completed, canceled atomic.Bool
	runOpts := make([]Option, 0, len(opts)+2)
	runOpts = append(runOpts, WithInline())
	if f.in != nil || f.out != nil {
		runOpts = append(runOpts, WithIO(f.in, f.out))
	}
	runOpts = append(runOpts, opts...)

	el := formRunnerComp(formRunnerProps{
		form:       f,
		onComplete: func() { completed.Store(true) },
		onCancel:   func() { canceled.Store(true) },
	})
	if err := RunContext(ctx, el, runOpts...); err != nil {
		return err
	}
	if canceled.Load() && !completed.Load() {
		return ErrFormAborted
	}
	return nil
}
