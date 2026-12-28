package matrix

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ButtonVariant selects one appearance for a [Button].
type ButtonVariant uint8

// ButtonVariant constants select button surface styles and elevations.
const (
	// ButtonDefault uses the theme's standard raised Neo morphonic surface.
	ButtonDefault ButtonVariant = iota
	// ButtonText renders a borderless, zero-elevation compact text button.
	ButtonText
	// ButtonFlat renders a zero-elevation flat Neo surface with a subtle accent tint.
	ButtonFlat
	// ButtonRaised renders an elevated Neo surface that lifts further on hover.
	ButtonRaised
	// ButtonSolid renders a solid accent-filled surface ([RolePrimary] by default) for primary actions.
	ButtonSolid
	// ButtonFilled renders an opaque neutral-filled raised surface for contrast inside cards.
	ButtonFilled
)

// ButtonProps configures a tactile Neo morphonic [Button].
type ButtonProps struct {
	Variant    ButtonVariant // Visual style preset (defaults to [ButtonDefault]).
	Label      string        // Text label displayed inside the button.
	Icon       string        // Leading text or glyph icon placed before Label.
	VectorIcon IconName      // Built-in vector icon; without Label, Icon, and children the button is a small round chip around it.
	Glass      bool          // Enables translucent frosted-glass surface material.
	Tinted     bool          // Mixes the active accent color into the surface material.
	Convex     bool          // Uses dome-lit convex surface relief.
	Borderless bool          // Hides the 1px border hairline while keeping directional shadow relief.
	Shadow     bool          // Casts a directional drop shadow halo around the button.
	Elevation  int           // Resting surface elevation in [-5, 5] (0 uses the variant default).
	Hover      int           // Elevation delta applied on hover or focus.
	Active     int           // Surface elevation while pressed (0 defaults to -2, or -1 for [ButtonRaised]).
	Rounded    Radius        // Corner rounding preset ([RadiusAuto] defaults to [RadiusPill] for standalone vector buttons).
	Role       ColorRole     // Semantic accent color role ([ButtonSolid] defaults to [RolePrimary]).
	HoverRole  ColorRole     // Semantic foreground color role applied while hovered, focused, or pressed.

	Toggle         bool   // Toggles a checked state on each activation.
	Checked        *bool  // When set, the parent owns the value.
	DefaultChecked bool   // Initial toggle state when Checked is nil.
	Loading        bool   // Replaces the icon with a spinner and blocks activation.
	Disabled       bool   // Disables focus, pointer cursor, and activation.
	Pulse          bool   // Animates an outward pulsing wave ring when animations are enabled.
	Coalesce       bool   // Animates an inward coalescing wave ring when animations are enabled.
	Compact        bool   // Renders a 1-row capsule instead of a 3-row button (always active for [ButtonText]). A chip has one size.
	ID             string // Focus and element identifier (auto-generated when empty).
	AutoFocus      bool   // Requests focus automatically when mounted.
	Style          Style  // Layout and visual style overrides.

	OnClick  func()     // Called when the button is clicked or activated with Enter or Space.
	OnChange func(bool) // Called with the next checked state when a Toggle button changes.

	closes bool // Takes the close tokens of the theme while hovered or focused.
}

// Button renders an interactive Neo morphonic button. It stays down as long as the mouse button or key
// that presses it, where the terminal reports releases. With only a VectorIcon it is a chip,
// round for [RadiusPill], which is the default.
func Button(props ButtonProps, children ...Node) *Element {
	return buttonComp(props, children...)
}

// ButtonGroupProps configures a shared Neo morphonic [ButtonGroup] container.
type ButtonGroupProps struct {
	Elevation int    // Surface elevation in [-5, 5] (0 defaults to 2).
	Vertical  bool   // Stacks child buttons vertically instead of horizontally.
	Glass     bool   // Enables translucent frosted-glass surface material.
	Tinted    bool   // Mixes the active accent color into the surface material.
	Rounded   Radius // Corner rounding preset ([RadiusAuto] defaults to [RadiusLG]).
	Gap       int    // Spacing in cells between child buttons (<= 0 defaults to 1 when Style.Gap is 0).
	Style     Style  // Layout and visual style overrides.
	ID        string // Element identifier for the group container.
}

// ButtonGroup arranges buttons inside a shared raised morphonic bar.
func ButtonGroup(props ButtonGroupProps, children ...Node) *Element {
	elev := props.Elevation
	if elev == 0 {
		elev = 2
	}
	rad := props.Rounded
	if rad == RadiusAuto {
		rad = RadiusLG
	}
	st := props.Style
	if props.Vertical {
		st.FlexDirection = FlexColumn
	} else {
		st.FlexDirection = FlexRow
	}
	st.AlignItems = AlignCenter
	if props.Vertical {
		st.AlignItems = AlignStretch
	}
	if st.AlignSelf == AlignAuto || st.AlignSelf == AlignStretch {
		st.AlignSelf = AlignStart
	}
	if st.Padding == (Edges{}) {
		st.Padding = XY(1, 0)
	}
	if props.Gap > 0 {
		st.Gap = props.Gap
	} else if st.Gap == 0 {
		st.Gap = 1
	}
	st.FlexShrink = -1
	return Surface(SurfaceProps{
		ID:        props.ID,
		Elevation: elev,
		Glass:     props.Glass,
		Tinted:    props.Tinted,
		Rounded:   rad,
		Style:     st,
	}, children...)
}

// InputProps configures a grapheme-aware single-line Neo [Input].
type InputProps struct {
	Value        *string            // When set, the parent owns the value.
	DefaultValue string             // Initial text value when Value is nil.
	Placeholder  string             // Muted hint text shown when the input is empty.
	Prefix       string             // Fixed text displayed before the editable field.
	Suffix       string             // Fixed text displayed after the editable field.
	Password     bool               // Masks each grapheme cluster with MaskRune. Masked text cannot be copied or cut, and counts as one word.
	EchoNone     bool               // Password mode with zero visible mask characters so length is not leaked.
	MaskRune     rune               // Replacement rune used in Password mode (0 defaults to '•').
	CharLimit    int                // Maximum grapheme cluster count (<= 0 means unlimited).
	Suggestions  []string           // Inline autocomplete suggestions matched case-insensitively by prefix.
	Validate     func(string) error // Validates the current value and supplies an error message below the input.
	Error        string             // External validation error override; takes precedence over Validate.
	Disabled     bool               // Disables focus, editing, and submission.
	ReadOnly     bool               // Allows focus and cursor movement while blocking text edits.
	Framed       bool               // Renders a 3-row carved morphonic frame instead of a 1-row capsule well.
	Frameless    bool               // Renders a flat 1-row input without a morphonic surface border.
	Role         ColorRole          // Semantic accent color role (overridden by [RoleDanger] on validation error).
	Rounded      Radius             // Corner rounding preset ([RadiusAuto] defaults to [RadiusPill] when not Framed).
	ID           string             // Focus and element identifier (auto-generated when empty).
	AutoFocus    bool               // Requests focus automatically when mounted.
	Style        Style              // Layout and visual style overrides.
	OnChange     func(string)       // Called whenever the text value changes.
	OnSubmit     func(string)       // Called with the current value when Enter is pressed. Without it Enter goes to the elements around the input.
	OnValidate   func(error)        // Called when validation runs or its error changes.
	OnKeyDown    func(*KeyEvent)    // Called before built-in key handling; call PreventDefault or StopPropagation to skip it.
	OnPaste      func(*PasteEvent)  // Called before built-in paste insertion; call PreventDefault or StopPropagation to skip it.

	tabIndex int // As [Props.TabIndex].
}

// Input renders a grapheme-aware single-line Neo morphonic text input. Pasted text becomes one line: line
// breaks at its start and end are dropped, and each one in between becomes a space.
func Input(props InputProps) *Element {
	return inputComp(props)
}

// TextCaret reports the logical and screen position of a [TextArea] cursor.
type TextCaret struct {
	Row        int  // Zero-based logical line index.
	Col        int  // Zero-based grapheme column within Row.
	ByteOffset int  // UTF-8 byte offset within the text value.
	ScreenRect Rect // 1x1 cell rectangle of the caret in terminal coordinates, or zero if off-screen.
}

// TextAreaHandle exposes imperative editing actions on a mounted [TextArea].
type TextAreaHandle struct {
	Insert       func(text string)                         // Inserts text at the current caret, replacing any selection.
	ReplaceRange func(startByte, endByte int, text string) // Replaces the UTF-8 byte range [startByte, endByte) with text and places the caret after text.
	SetCaret     func(byteOffset int)                      // Moves the caret to byteOffset and clears any selection.
	Caret        func() TextCaret                          // Returns the latest caret state.
}

// TextAreaProps configures a multi-line grapheme-aware Neo [TextArea].
type TextAreaProps struct {
	Value               *string                                  // When set, the parent owns the value.
	DefaultValue        string                                   // Initial text value when Value is nil.
	Placeholder         string                                   // Muted hint text shown on the first line when the editor is empty.
	Rows                int                                      // Minimum visible text rows (<= 0 defaults to 3).
	MinRows             int                                      // Minimum visible text rows when auto-growing with MaxRows (<= 0 defaults to max(1, Rows)).
	MaxRows             int                                      // Maximum auto-grown visible text rows when Style.Height is auto (<= 0 disables auto-grow).
	SubmitOnEnter       bool                                     // Submits on bare Enter and inserts newlines on Shift+Enter, Alt+Enter, and Ctrl+Enter. Ctrl+J inserts one in any case.
	ShowLineNumbers     bool                                     // Renders a 1-based line-number gutter on the left.
	HighlightActiveLine bool                                     // Tints the caret's row while focused (enabled automatically when ShowLineNumbers is true).
	Frameless           bool                                     // Renders a flat editor without a morphonic surface border, reserving zero perimeter rows.
	SoftWrap            bool                                     // Visually wrap long lines at available width while preserving logical '\n' lines.
	CharLimit           int                                      // Maximum total grapheme cluster count including newlines (<= 0 means unlimited).
	MaxLines            int                                      // Maximum logical line count (<= 0 means unlimited).
	ExternalEditor      bool                                     // Enable Ctrl+G (and Ctrl+X without selection) to edit in $VISUAL/$EDITOR. A line break the editor puts at the end of a text without one is dropped.
	Disabled            bool                                     // Disables focus, editing, selection, and submission.
	ReadOnly            bool                                     // Allows focus, scrolling, and copying while blocking edits.
	Rounded             Radius                                   // Corner rounding preset for the framed editor surface.
	Role                ColorRole                                // Semantic accent color role for the editor surface.
	ID                  string                                   // Focus and element identifier (auto-generated when empty).
	AutoFocus           bool                                     // Requests focus automatically when mounted.
	Style               Style                                    // Layout and visual style overrides.
	Highlights          func(line int, text string) []StyleRange // Optional byte-range highlights per logical line, painted beneath selection.
	HandleRef           *Ref[*TextAreaHandle]                    // Populated with live imperative editing methods while mounted.
	OnChange            func(string)                             // Called whenever the text content changes.
	OnSubmit            func(string)                             // Called with the current text on submission (Ctrl+Enter or Alt+Enter by default, or Enter when SubmitOnEnter is true). Without it these keys go to the elements around the editor.
	OnKeyDown           func(*KeyEvent)                          // Called before built-in key handling; call PreventDefault or StopPropagation to skip it.
	OnPaste             func(*PasteEvent)                        // Called before built-in paste insertion; call PreventDefault or StopPropagation to skip it.
	OnCaretChange       func(TextCaret)                          // Called whenever the caret logical or screen position changes.
	OnEditorError       func(error)                              // Called when the external editor cannot be found or run, or ends with a failure, which leaves the text as it was, and when the terminal could not be restored after it.
}

// TextArea renders a multi-line grapheme-aware Neo morphonic editor.
func TextArea(props TextAreaProps) *Element {
	return textAreaComp(props)
}

// SwitchProps configures a tactile Neo SDF pill toggle [Switch].
type SwitchProps struct {
	Checked        *bool      // When set, the parent owns the value.
	DefaultChecked bool       // Initial toggle state when Checked is nil.
	Label          string     // Optional text label rendered beside the switch.
	Disabled       bool       // Disables focus and toggling.
	Tinted         bool       // Tints the switch track with the active accent color.
	Elevation      int        // Track relief depth (0 uses the default depth of 2).
	Role           ColorRole  // Semantic accent color role for the active track.
	ID             string     // Focus and element identifier (auto-generated when empty).
	AutoFocus      bool       // Requests focus automatically when mounted.
	Style          Style      // Layout and visual style overrides.
	OnChange       func(bool) // Called with the next state when the switch toggles.
}

// Switch renders a tactile Neo morphonic toggle switch with convex knob and optional label.
func Switch(props SwitchProps) *Element {
	return switchComp(props)
}

// CheckboxProps configures a tactile Neo SDF [Checkbox].
type CheckboxProps struct {
	Checked        *bool      // When set, the parent owns the value.
	DefaultChecked bool       // Initial checked state when Checked is nil.
	Indeterminate  bool       // Displays a mixed-state horizontal bar instead of a checkmark.
	Label          string     // Optional text label rendered beside the checkbox.
	Disabled       bool       // Disables focus and toggling.
	Role           ColorRole  // Semantic accent color role when checked or indeterminate.
	ID             string     // Focus and element identifier (auto-generated when empty).
	AutoFocus      bool       // Requests focus automatically when mounted.
	Style          Style      // Layout and visual style overrides.
	OnChange       func(bool) // Called with the next checked state when toggled.
}

// Checkbox renders a tactile Neo morphonic checkbox with vector checkmark or indeterminate bar.
func Checkbox(props CheckboxProps) *Element {
	return checkboxComp(props)
}

// Choice is an option in a [RadioGroup], [Select], or [MultiSelect].
type Choice[T comparable] struct {
	Label       string   // Display text shown for this option.
	Value       T        // Comparable value emitted when this option is selected.
	Disabled    bool     // Prevents this option from being selected.
	Description string   // Optional secondary text rendered beside Label.
	Group       string   // Optional section heading grouping related choices.
	Badge       string   // Optional short trailing tag or status label.
	Keywords    []string // Extra search terms for the filter of a [Select] or [MultiSelect].
}

// OptionState describes the visual and interaction state of an option row in [Select] or [MultiSelect].
type OptionState struct {
	Selected    bool // Whether the option is currently selected.
	Highlighted bool // Whether the option is currently highlighted by keyboard or hover.
	Disabled    bool // Whether the option cannot be chosen.
}

// RadioGroupProps configures a tactile Neo [RadioGroup].
type RadioGroupProps[T comparable] struct {
	Options      []Choice[T] // Choices presented in the radio group.
	Value        *T          // When set, the parent owns the value.
	DefaultValue T           // Initial selected value when Value is nil.
	Horizontal   bool        // Arranges choices as a horizontal row of pills instead of a vertical list.
	Disabled     bool        // Disables focus and selection for the entire group.
	Role         ColorRole   // Semantic accent color role for the selected choice.
	ID           string      // Focus and element identifier (auto-generated when empty).
	AutoFocus    bool        // Requests focus automatically when mounted.
	Style        Style       // Layout and visual style overrides.
	OnChange     func(T)     // Called with the newly selected value.
}

// RadioGroup renders an interactive Neo morphonic radio group. The keys that move through a [Select]
// or [MultiSelect] select here as they go, and a step past the last choice wraps around. With no choice
// selected, a focused group marks the one that Space and Enter select.
func RadioGroup[T comparable](props RadioGroupProps[T]) *Element {
	return genericComponent("RadioGroup", props, func(c *Ctx, p RadioGroupProps[T]) Node {
		th := UseTheme(c)
		ctl := useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled)

		curVal, setCurVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)

		var cw choiceWindow[T]
		choose := func(row int) bool {
			o, ok := cw.option(row)
			if !ok || p.Disabled || o.Value == curVal {
				return false
			}
			setCurVal(o.Value)
			return true
		}
		cw = useChoiceWindow(c, choiceWindowOpts[T]{
			options:     p.Options,
			wrap:        true,
			follow:      func(o Choice[T]) bool { return o.Value == curVal },
			computePage: func(count int) int { return count },
			onSelect:    func(row int, _ bool) bool { return choose(row) },
		})

		accent := th.accentOr(p.Role, th.Primary)
		// A click leaves the ring off the choice it selects, but the keyboard's place among unselected ones always shows.
		marked := func(s choiceRow) bool {
			return s.current && (ctl.ring || ctl.focus.Focused && !s.selected)
		}
		view := choiceRowsView[T]{
			theme:    &th,
			style:    NewStyle().Row().H(Cells(1)).Align(AlignCenter).Clip(),
			focused:  ctl.ring,
			disabled: p.Disabled,
			selected: func(o Choice[T]) bool { return o.Value == curVal },
			commit: func(row int) {
				ctl.focus.Focus()
				choose(row)
			},
			ink: func(s *choiceRow) {
				if s.disabled {
					if s.selected {
						s.attrs = AttrBold
					}
					return
				}
				s.fg, s.bg, s.attrs = th.FGSecondary, NoColor, 0
				switch {
				case s.selected:
					s.bg, s.attrs = Mix(th.BGSecondary, accent, .16), AttrBold
					s.fg = readableInk(accent, s.bg)
					if p.Horizontal && marked(*s) {
						s.fg, s.bg = contrastInk(accent), accent
						s.sideFG = s.fg
					}
				case marked(*s):
					s.fg, s.bg, s.attrs = th.Primary, th.BGSecondaryHover, AttrUnderline
				case s.hovered:
					s.fg, s.bg = th.FG, th.BGTinted
				}
				if !p.Horizontal {
					s.bg = NoColor
				}
			},
		}

		st := p.Style
		if p.Horizontal {
			width := 0
			for _, o := range p.Options {
				width = max(width, choiceWidth(o))
			}
			view.style = view.style.Grow(1).Basis(Cells(width + 6)).Justify(JustifyCenter).Pad(XY(2, 0)).BGColor(th.BGInset).Surface()
			view.style.SurfaceBorderless, view.style.SurfaceRadius = true, RadiusPill
			st.FlexDirection = FlexRow
			st.FlexWrap = Wrap
			if st.Gap == 0 && !st.ColGap.Set {
				st.ColGap = Int(1)
			}
		} else {
			// The orb's raster is wider than one cell, so it takes the gap before the label as well.
			view.indicator = func(s choiceRow) Node {
				return graphic(radioGraphic{Checked: s.selected, Focused: marked(s), Disabled: s.disabled, Role: p.Role}, Props{Style: NewStyle().W(Cells(2)).H(Cells(1)).Shrink(0)})
			}
			st.FlexDirection = FlexColumn
			if st.Gap == 0 {
				st.Gap = 1
			}
		}
		st.FlexShrink = -1

		ctl.props.Style = st
		ctl.props.OnKeyDown = func(ev *KeyEvent) {
			if !cw.navKey(ev, true) && pressesControl(ev) && choose(cw.selected) {
				ev.consume()
			}
		}
		return Box(ctl.props, cw.renderRows(view)...)
	})
}

// SliderProps configures a tactile Neo SDF range [Slider].
type SliderProps struct {
	Value        *float64      // When set, the parent owns the value.
	DefaultValue float64       // Initial value when Value is nil.
	Min          float64       // Lower bound of the range (swapped with Max if Min > Max).
	Max          float64       // Upper bound of the range (defaults to 100 when Min and Max are both 0).
	Step         float64       // Increment for keyboard steps and snap rounding (<= 0 defaults to (Max-Min)/20).
	Ticks        int           // Number of tick intervals drawn along the track (values < 2 hide ticks).
	Elevation    int           // Track relief depth (0 uses the default depth of 2).
	Label        string        // Optional text label rendered before the slider track.
	ShowValue    bool          // Displays the formatted numeric value after the slider track.
	Disabled     bool          // Disables focus, keyboard stepping, and mouse scrubbing.
	Role         ColorRole     // Semantic accent color role for the filled track and value text.
	ID           string        // Focus and element identifier (auto-generated when empty).
	AutoFocus    bool          // Requests focus automatically when mounted.
	Style        Style         // Layout and visual style overrides.
	OnChange     func(float64) // Called whenever the slider value changes.
}

// Slider renders a tactile Neo morphonic range slider supporting keyboard & mouse drag scrubbing.
func Slider(props SliderProps) *Element {
	return sliderComp(props)
}

// SelectProps configures a tactile Neo dropdown [Select].
type SelectProps[T comparable] struct {
	Options             []Choice[T]                       // Choices shown in the dropdown menu.
	Value               *T                                // When set, the parent owns the value.
	DefaultValue        T                                 // Initial selected value when Value is nil.
	Placeholder         string                            // Trigger text shown when no option matches the current value (defaults to "Select…").
	Filterable          bool                              // Adds a fuzzy filter input at the top of the open menu.
	FilterPlaceholder   string                            // Placeholder text for the filter input (defaults to "Filter…").
	AllowCustom         bool                              // Shows a selectable custom entry row when the query of Filterable or FilterQuery, one of which it needs, is not exactly an option label.
	OnCustom            func(string)                      // Called when the user confirms a custom freeform query while AllowCustom is true.
	FilterQuery         *string                           // Controlled filter query owned by the parent.
	OnFilterChange      func(string)                      // Called whenever the filter query changes.
	DisableClientFilter bool                              // Skips built-in client-side filtering and displays Options as supplied.
	Loading             bool                              // Displays a loading indicator inside the open menu while options are loading.
	RenderOption        func(Choice[T], OptionState) Node // Optional custom row renderer for each option.
	Disabled            bool                              // Disables focus and prevents opening the menu.
	Compact             bool                              // Renders a 1-row trigger instead of a 3-row trigger.
	Role                ColorRole                         // Semantic accent color role for the trigger and arrow.
	ID                  string                            // Focus and element identifier (auto-generated when empty).
	AutoFocus           bool                              // Requests focus automatically when mounted.
	Style               Style                             // Layout and visual style overrides for the trigger.
	OnChange            func(T)                           // Called with the selected value when another option is chosen.
}

// Select renders a tactile Neo dropdown trigger and floating [Portal] menu.
//
// A filter ranks the options as a [CommandPalette] does its commands, highlights the best one, and finds words in
// the group, the description, and the keywords as well; white space around the query does not count. It opens with
// any character that is typed, and Enter chooses. Escape clears the query first, with the highlight staying on its
// option, and closes the menu then.
func Select[T comparable](props SelectProps[T]) *Element {
	return genericComponent("Select", props, func(c *Ctx, p SelectProps[T]) Node {
		th := UseTheme(c)
		words := UseWords(c)
		win := UseWindowSize(c)
		ctl := useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled)
		measureRef, trigRect := UseMeasure(c)

		open, setOpen := UseState(c, false)
		allowEmptyMenu := p.Loading || p.AllowCustom || p.OnFilterChange != nil
		fb := useFilterBar(c, filterBarOpts{
			Parent: ctl.focus, Interactive: p.Filterable, Query: p.FilterQuery, OnChange: p.OnFilterChange,
		})
		if open && (!fb.hasFocus || p.Disabled || (len(p.Options) == 0 && !allowEmptyMenu)) {
			open = false
			setOpen(false)
			fb.close(p.FilterQuery == nil, false)
		}
		curVal, setCurVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
		loading := useLoadingLine(c, &th, &words, open && p.Loading)

		customQuery := customChoiceQuery(p.Options, fb.match, p.AllowCustom && !p.Disabled)
		customLabel := ""
		if customQuery != "" {
			customLabel = "+ " + words.UseTyped(customQuery)
		}

		activeLabel := p.Placeholder
		if activeLabel == "" {
			activeLabel = words.Select
		}
		matchIdx := -1
		maxOptW := 0
		for i, o := range p.Options {
			maxOptW = max(maxOptW, choiceWidth(o), StringWidth(o.Group))
			if o.Value == curVal {
				activeLabel = o.Label
				matchIdx = i
			}
		}
		maxOptW = max(maxOptW, StringWidth(customLabel))

		filterRows := 0
		if p.Filterable {
			filterRows = 1
		}
		var menu Rect
		cw := useChoiceWindow(c, choiceWindowOpts[T]{
			options:             p.Options,
			query:               fb.match,
			disableClientFilter: p.DisableClientFilter,
			customQuery:         customQuery,
			hoverMoves:          true,
			computePage: func(count int) int {
				extraLoading := 0
				if p.Loading && count > 0 {
					extraLoading = 1
				}
				headerRows := filterRows + extraLoading
				menuRows := max(1, count) + headerRows
				menuW := min(max(16, win.W-2), max(16, trigRect.W, maxOptW+6))
				menu = anchorPanel(win, trigRect, menuW, menuRows+2, false, false)
				minMenuH := 3 + headerRows
				// If neither side can fit a framed row, float across the trigger.
				if menu.H < minMenuH {
					menu.H = min(win.H, menuRows+2)
					menu.Y = max(0, min(menu.Y, win.H-menu.H))
				}
				return max(1, menu.H-2-headerRows)
			},
		})

		closeMenu := func() {
			setOpen(false)
			fb.close(p.FilterQuery == nil, true)
		}
		show := func() bool {
			if !cw.openAt(matchIdx) && !allowEmptyMenu {
				return false
			}
			setOpen(true)
			if p.Filterable {
				fb.open()
			}
			return true
		}

		commit := func(row int) {
			if o, ok := cw.option(row); ok {
				closeMenu()
				if o.Value != curVal {
					setCurVal(o.Value)
				}
			} else if cw.isCustom(row) {
				closeMenu()
				if p.OnCustom != nil {
					p.OnCustom(customQuery)
				}
			}
		}

		compact := p.Compact || th.Density == DensityCompact
		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Cells(24)
		}
		if st.Height.IsAuto() {
			if compact {
				st.Height = Cells(1)
			} else {
				st.Height = Cells(3)
			}
		}
		if st.Padding == (Edges{}) {
			if compact {
				st.Padding = XY(2, 0)
			} else {
				st.Padding = XY(1, 0)
			}
		}
		if compact && !st.BG.IsSet() {
			st.BG = Mix(th.BGInset, th.BGSecondary, .42)
			if ctl.hovered {
				st.BG = Mix(th.BGInset, th.BGSecondary, .72)
			}
		}
		st.FlexDirection = FlexRow
		st.JustifyContent = JustifySpaceBetween
		st.AlignItems = AlignCenter
		st.Gap = 1
		st.Overflow = OverflowHidden
		if st.MinHeight.IsAuto() {
			st.MinHeight = Cells(1) // The label stays, also in a column that is too short.
		}

		lblFG := th.FG
		if matchIdx < 0 {
			lblFG = th.FGSecondary
		}
		arrowFG := th.accentOr(p.Role, th.Primary)
		if p.Disabled {
			lblFG, arrowFG = th.disabledInk(), th.disabledInk()
		} else {
			st.MouseShape = MouseShapePointer
		}
		arrow := "▾"
		if open {
			arrow = "▴"
		}

		var popup Node
		if open && (len(p.Options) > 0 || allowEmptyMenu) {
			var filterBar Node
			if p.Filterable {
				ph := p.FilterPlaceholder
				if ph == "" {
					ph = words.Filter
				}
				filterBar = fb.render(th, filterBarView{
					Placeholder: ph,
					AlwaysShow:  true,
					OnNavKey: func(ev *KeyEvent) {
						cw.navKey(ev, false)
						ev.consume()
					},
					OnSubmit: func(string) { commit(cw.selected) },
					OnTab:    closeMenu, // Focus is on the trigger again, and the key moves it on from there.
					OnEscape: fb.escape(closeMenu),
				})
			}

			rows := cw.renderRows(choiceRowsView[T]{
				theme:    &th,
				style:    choiceListRow,
				focused:  true,
				loading:  loading,
				empty:    words.NoMatches,
				custom:   customLabel,
				selected: func(o Choice[T]) bool { return o.Value == curVal },
				indicator: func(s choiceRow) Node {
					mark := "  "
					if s.selected {
						mark = "✓ "
					}
					return Text(mark, Style{FG: s.fg, Attrs: s.attrs, TextWrap: WrapNone, FlexShrink: -1})
				},
				render: p.RenderOption,
				commit: commit,
			})
			menuStyle := anchoredStyle(menu).Col().Clip()
			menuStyle.surfaceFloats = true
			popup = Portal(PortalProps{ZIndex: overlayLevel(c, zLayerSelect, 0)},
				Box(Props{
					Style:   NewStyle().W(Pct(100)).H(Pct(100)),
					OnWheel: wheelRows(cw.moveBy),
					OnClick: func(ev *MouseEvent) {
						ev.StopPropagation()
						closeMenu()
					},
				},
					Surface(SurfaceProps{
						Elevation: 3,
						Opaque:    true,
						Rounded:   RadiusLG,
						Style:     menuStyle,
						OnClick:   stopClick,
					}, filterBar, Fragment(rows...)),
				),
			)
		}

		ctl.props.Ref = measureRef
		ctl.props.OnClick = func(ev *MouseEvent) {
			if p.Disabled {
				return
			}
			ev.StopPropagation()
			ctl.focus.Focus()
			if open {
				closeMenu()
			} else {
				show()
			}
		}
		ctl.props.OnKeyDown = func(ev *KeyEvent) {
			if p.Disabled {
				return
			}
			if !open {
				query, typing := fb.typed(ev)
				if typing || pressesControl(ev) || ev.Mod == ModNone && ev.Key == KeyDown {
					ev.consume()
					if show() && typing {
						fb.openWith(query)
					}
				}
				return
			}
			// An open menu keeps its keys from the view behind it, also those that move nothing.
			if cw.navKey(ev, !p.Filterable) {
				ev.consume()
				return
			}
			switch {
			case (ev.Key == KeyTab || ev.Key == KeyBackTab) && !ev.Mod.Has(ModAlt):
				closeMenu()
				return
			case ev.Mod != ModNone:
				return
			case ev.Key == KeyEscape:
				closeMenu()
			case ev.Key == KeyEnter, ev.Key == KeySpace && !p.Filterable:
				commit(cw.selected)
			default:
				return
			}
			ev.consume()
		}
		return Surface(SurfaceProps{
			host:      &ctl.props,
			Elevation: -2,
			Pressed:   open,
			Active:    -2,
			IsActive:  open,
			Hovered:   ctl.hovered,
			Focused:   ctl.ring,
			Role:      p.Role,
			Style:     st,
		},
			Text(activeLabel, Style{FG: lblFG, TextWrap: WrapTruncate, FlexGrow: 1}),
			Text(arrow, NewStyle().FGColor(arrowFG).WrapMode(WrapNone).Shrink(0)),
			popup,
		)
	})
}

// MultiSelectProps configures a multi-option checklist [MultiSelect] with optional fuzzy filtering.
type MultiSelectProps[T comparable] struct {
	Options             []Choice[T]                       // Choices displayed in the checklist.
	Value               *[]T                              // When set, the parent owns the selected values.
	DefaultValue        []T                               // Initial selected values when Value is nil.
	Limit               int                               // Maximum number of selectable options (<= 0 means unlimited).
	MinSelect           int                               // Minimum selections required before OnSubmit fires.
	Height              int                               // Visible option rows (default min(8, max(1, len(Options)))).
	Filterable          bool                              // Enables an inline fuzzy filter bar above the option list.
	AllowCustom         bool                              // Shows a selectable custom entry row when the query of Filterable or FilterQuery, one of which it needs, is not exactly an option label.
	OnCustom            func(string)                      // Called when the user confirms a custom freeform query while AllowCustom is true.
	FilterQuery         *string                           // Controlled filter query owned by the parent.
	OnFilterChange      func(string)                      // Called whenever the filter query changes.
	DisableClientFilter bool                              // Skips built-in client-side filtering and displays Options as supplied.
	Loading             bool                              // Displays a loading indicator inside the checklist while options are loading.
	RenderOption        func(Choice[T], OptionState) Node // Optional custom row renderer for each option.
	Disabled            bool                              // Disables focus, filtering, toggling, and submission.
	Role                ColorRole                         // Semantic accent color role for checkbox indicators and focus frame.
	ID                  string                            // Focus and element identifier (auto-generated when empty).
	AutoFocus           bool                              // Requests focus automatically when mounted.
	Style               Style                             // Layout and visual style overrides.
	OnChange            func([]T)                         // Called with the updated slice whenever selections change.
	OnSubmit            func([]T)                         // Called with a copy of the selected values on Enter when MinSelect is met.
}

// MultiSelect renders a windowed multi-selection list reusing [Checkbox] indicators, fuzzy filtering,
// keyboard navigation, mouse click/wheel scrolling, and selection limits. The filter finds and ranks options as
// that of a [Select] does. It is a bar as in a [VirtualList], so Enter keeps the query and returns to the list, where
// options are toggled, and Escape clears it and closes the bar at once.
func MultiSelect[T comparable](props MultiSelectProps[T]) *Element {
	return genericComponent("MultiSelect", props, func(c *Ctx, p MultiSelectProps[T]) Node {
		th := UseTheme(c)
		words := UseWords(c)
		ctl := useControl(c, fieldControl, p.ID, p.AutoFocus, p.Disabled)
		measureRef, bodyRect := UseMeasure(c)

		selected, setSelected := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
		filterActive := p.Filterable && !p.Disabled
		fb := useFilterBar(c, filterBarOpts{
			Parent: ctl.focus, Interactive: p.Filterable, Disabled: p.Disabled, Query: p.FilterQuery, OnChange: p.OnFilterChange,
		})
		loading := useLoadingLine(c, &th, &words, p.Loading)

		customQuery := customChoiceQuery(p.Options, fb.match, p.AllowCustom)
		customLabel := ""
		if customQuery != "" {
			customLabel = "+ " + words.UseTyped(customQuery)
		}

		cw := useChoiceWindow(c, choiceWindowOpts[T]{
			options:             p.Options,
			query:               fb.match,
			disableClientFilter: p.DisableClientFilter,
			customQuery:         customQuery,
			height:              bodyRect.H,
			computePage: func(count int) int {
				if bodyRect.H > 0 {
					return bodyRect.H
				}
				if p.Height > 0 {
					return p.Height
				}
				return min(8, max(1, count))
			},
		})
		visRows := p.Height
		if visRows <= 0 {
			visRows = min(8, max(1, len(cw.rows)))
		}

		toggleValue := func(v T) {
			if idx := slices.Index(selected, v); idx >= 0 {
				nextSel := make([]T, 0, len(selected)-1)
				nextSel = append(nextSel, selected[:idx]...)
				nextSel = append(nextSel, selected[idx+1:]...)
				setSelected(nextSel)
				return
			}
			if p.Limit > 0 && len(selected) >= p.Limit {
				return
			}
			nextSel := make([]T, len(selected)+1)
			copy(nextSel, selected)
			nextSel[len(selected)] = v
			setSelected(nextSel)
		}

		toggleAll := func() {
			if p.Disabled || p.Limit > 0 || len(cw.filtered) == 0 {
				return
			}
			allSel := true
			hasEnabled := false
			for _, fc := range cw.filtered {
				o := p.Options[fc.index]
				if o.Disabled {
					continue
				}
				hasEnabled = true
				if !slices.Contains(selected, o.Value) {
					allSel = false
					break
				}
			}
			if !hasEnabled {
				return
			}
			if allSel {
				nextSel := make([]T, 0, len(selected))
				for _, v := range selected {
					inFiltered := false
					for _, fc := range cw.filtered {
						o := p.Options[fc.index]
						if !o.Disabled && o.Value == v {
							inFiltered = true
							break
						}
					}
					if !inFiltered {
						nextSel = append(nextSel, v)
					}
				}
				setSelected(nextSel)
				return
			}
			nextSel := slices.Clone(selected)
			for _, fc := range cw.filtered {
				o := p.Options[fc.index]
				if !o.Disabled && !slices.Contains(nextSel, o.Value) {
					nextSel = append(nextSel, o.Value)
				}
			}
			setSelected(nextSel)
		}

		submit := func() {
			if p.Disabled || p.OnSubmit == nil {
				return
			}
			if p.MinSelect > 0 && len(selected) < p.MinSelect {
				return
			}
			p.OnSubmit(slices.Clone(selected))
		}

		commit := func(row int) {
			if p.Disabled {
				return
			}
			ctl.focus.Focus()
			if o, ok := cw.option(row); ok {
				toggleValue(o.Value)
			} else if cw.isCustom(row) {
				fb.close(p.FilterQuery == nil, true)
				if p.OnCustom != nil {
					p.OnCustom(customQuery)
				}
			}
		}

		// The bar above the list holds the filter and the count. Without a filter it is there when a minimum has to be met.
		var bar Node
		barRows := 0
		if filterActive || p.MinSelect > 0 && !p.Disabled {
			barRows = 1
			countText := ""
			countFG := th.FGSecondary
			switch {
			case len(selected) < p.MinSelect:
				countText = words.AtLeast(len(selected), p.MinSelect)
				countFG = th.Warning
			case p.Limit > 0:
				countText = fmt.Sprintf("%d/%d", len(selected), p.Limit)
			case len(selected) > 0:
				countText = words.Selected(len(selected))
			}
			countNode := filterCountNode(countFG, countText)
			if !filterActive {
				bar = Row(Props{Key: "ms-count", Style: NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).Pad(XY(1, 0)).Justify(JustifyEnd)}, countNode)
			} else {
				bar = fb.render(th, filterBarView{
					Placeholder: words.Filter,
					IdleHint:    words.FilterHint,
					AlwaysShow:  true,
					Trailing:    countNode,
					OnNavKey:    func(ev *KeyEvent) { cw.navKey(ev, false) },
					OnSubmit: func(string) {
						if cw.isCustom(cw.selected) {
							commit(cw.selected)
							return
						}
						fb.close(false, true)
					},
				})
			}
		}

		rows := cw.renderRows(choiceRowsView[T]{
			theme:    &th,
			style:    choiceListRow,
			focused:  fb.hasFocus,
			disabled: p.Disabled,
			full:     p.Limit > 0 && len(selected) >= p.Limit,
			loading:  loading,
			empty:    words.NoMatches,
			custom:   customLabel,
			selected: func(o Choice[T]) bool { return slices.Contains(selected, o.Value) },
			indicator: func(s choiceRow) Node {
				return graphic(checkboxGraphic{
					Checked:  s.selected,
					Focused:  s.current && ctl.ring && !s.disabled,
					Disabled: s.disabled || s.limited,
					Role:     p.Role,
				}, Props{Style: NewStyle().W(Cells(3)).H(Cells(1)).Shrink(0).WithMargin(TRBL(0, 1, 0, 0))})
			},
			render: p.RenderOption,
			commit: commit,
		})
		// The loading line stays in place above a list that scrolls.
		var loadingBar Node
		if p.Loading && len(cw.rows) > 0 {
			loadingBar, rows = rows[0], rows[1:]
			barRows++
		}

		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Pct(100)
		}
		if st.Height.IsAuto() {
			st.Height = Cells(visRows + barRows + 2 + st.Padding.Vertical())
		}
		st.FlexDirection = FlexColumn

		ctl.props.OnKeyDown = func(ev *KeyEvent) {
			if p.Disabled || fb.editing {
				return
			}
			if cw.navKey(ev, !p.Filterable) {
				return
			}
			query, typing := fb.typed(ev)
			switch {
			case ev.Key == KeySpace && ev.Mod == ModNone:
				commit(cw.selected)
			case ev.Key == KeyEnter && ev.Mod == ModNone:
				if cw.isCustom(cw.selected) {
					commit(cw.selected)
				} else {
					submit()
				}
			case ev.Matches("alt+a"):
				toggleAll()
			case fb.handleKey(ev):
				return
			case typing:
				fb.openWith(query)
			default:
				return
			}
			ev.consume()
		}
		return Surface(SurfaceProps{
			host:      &ctl.props,
			Elevation: -2,
			Role:      p.Role,
			Focused:   fb.hasFocus,
			Style:     st,
		},
			bar,
			loadingBar,
			Row(Props{
				Ref:     measureRef,
				Style:   NewStyle().W(Pct(100)).Grow(1).Clip(),
				OnWheel: cw.wheel,
			},
				Col(Props{Style: NewStyle().Grow(1).H(Pct(100)).Clip()}, rows...),
				cw.bar,
			),
		)
	})
}

// ConfirmProps configures a binary confirmation prompt [Confirm].
type ConfirmProps struct {
	Title        string     // Primary prompt heading.
	Description  string     // Secondary explanatory text shown under or beside Title.
	Affirmative  string     // Label for true choice (default "Yes").
	Negative     string     // Label for false choice (default "No").
	Value        *bool      // When set, the parent owns the value.
	DefaultValue bool       // Initial highlighted choice when Value is nil.
	Disabled     bool       // Disables focus, key shortcuts, and button clicks.
	Inline       bool       // Render title and Yes/No controls on a single horizontal row.
	Role         ColorRole  // Semantic accent color role for the active choice and surface.
	ID           string     // Focus and element identifier (auto-generated when empty).
	AutoFocus    bool       // Requests focus automatically when mounted.
	Style        Style      // Layout and visual style overrides.
	OnChange     func(bool) // Called whenever the highlighted choice changes.
	OnSubmit     func(bool) // Called when the user confirms via click, Enter, Space, y, or n.
}

// Confirm renders an interactive binary confirmation prompt with single-key (y/n),
// toggle navigation (arrows/Tab/h/l), and clickable affirmative/negative buttons.
func Confirm(props ConfirmProps) *Element {
	return confirmComp(props)
}

const (
	controlRowFrac     = 0.92
	checkboxSidePx     = 22.0
	checkboxRadiusPx   = 4.0
	checkboxUnit       = (16.0 / 24.0 * 1.6) / (checkboxSidePx / 2)
	controlScale       = controlRowFrac / checkboxSidePx
	switchRailPx       = 18.0
	switchKnobPx       = 14.0
	switchRailAspc     = 37.2 / 18.0
	radioSidePx        = 18.0
	radioDotFrac       = 0.5
	switchDefaultDepth = 2
	rangeDefaultDepth  = 2
)

const (
	buttonWaveCycle = 6 * time.Second
	buttonWaveSteps = 48
	buttonWaveTick  = buttonWaveCycle / buttonWaveSteps
)

// controlKind says when a control shows that it has the focus.
type controlKind uint8

const (
	pushControl  controlKind = iota // Acts on a key or a click: shows the focus the keyboard gave it.
	fieldControl                    // Takes what is typed: always shows where that goes.
)

// control is what every interactive component has in one render.
type control struct {
	focus   FocusHandle
	ring    bool  // The control shows its focus.
	hovered bool  // The pointer is on it and it is enabled.
	props   Props // Focus and hover of the element that is the control.
}

func useControl(c *Ctx, kind controlKind, id string, autoFocus, disabled bool) control {
	focus := UseFocus(c, FocusOpts{ID: id, AutoFocus: autoFocus, Disabled: disabled})
	ctl := usePointerControl(c, disabled)
	ctl.focus, ctl.ring = focus, focus.Visible || kind == fieldControl && focus.Focused
	ctl.props.ID, ctl.props.Focusable, ctl.props.AutoFocus, ctl.props.TabIndex = focus.ID, !disabled, !disabled && autoFocus, 0
	return ctl
}

// usePointerControl returns a control that the focus passes by.
func usePointerControl(c *Ctx, disabled bool) control {
	hovered, setHovered := UseState(c, false)
	return control{hovered: hovered && !disabled, props: Props{
		TabIndex:     -1,
		OnMouseEnter: func(*MouseEvent) { setHovered(true) },
		OnMouseLeave: func(*MouseEvent) { setHovered(false) },
	}}
}

// pressesControl reports whether ev is one of the keys that do what a click does.
func pressesControl(ev *KeyEvent) bool {
	return (ev.Key == KeyEnter || ev.Key == KeySpace) && ev.Mod == ModNone
}

// onPress has a click, Enter, and Space call fn.
func (ctl *control) onPress(fn func()) {
	ctl.props.OnClick = func(ev *MouseEvent) {
		ev.StopPropagation()
		fn()
	}
	ctl.props.OnKeyDown = func(ev *KeyEvent) {
		if pressesControl(ev) {
			ev.consume()
			fn()
		}
	}
}

// buttonFlash is the time a pressed button stays down at least.
const buttonFlash = 120 * time.Millisecond

// useHold returns whether a control is held down, and a func that has an input, which is down, hold it. The
// hold ends with the press of that input, with the focus of the control, and when the control is inert. Until
// then no other input takes it over.
func useHold(c *Ctx, focused, inert bool) (bool, func(heldInput)) {
	app := c.app()
	by, setBy := UseState(c, hold{})
	UseEffect(c, func() Cleanup {
		if !focused || inert {
			setBy(hold{})
		}
		return nil
	}, focused, inert)
	held := useRootValue(c, &app.heldSubs, func() bool { return app.holding(by) }) && !inert
	return held, func(in heldInput) {
		if !app.holding(by) && !inert {
			setBy(app.hold(in))
		}
	}
}

// usePress has a press of ctl call fn, and returns whether it is down: as long as the mouse button or
// the key is held, where the terminal reports the end of that, and for [buttonFlash] with animations.
func usePress(c *Ctx, ctl *control, animated, inert bool, fn func()) bool {
	app := c.app()
	held, takeHold := useHold(c, ctl.focus.Focused, inert)
	flash, setFlash := UseUpdater(c, uint64(0))
	UseEffect(c, func() Cleanup {
		if flash == 0 {
			return nil
		}
		return app.Clock().AfterFunc(buttonFlash, func() { setFlash(func(uint64) uint64 { return 0 }) })
	}, flash)

	ctl.onPress(func() {
		if inert {
			return
		}
		if animated {
			setFlash(incrementCounter)
		}
		fn()
	})
	press := ctl.props.OnKeyDown
	ctl.props.OnKeyDown = func(ev *KeyEvent) {
		if pressesControl(ev) && app.reportsRelease(ev.Key) {
			takeHold(heldInput{ev.Key})
		}
		press(ev)
	}
	ctl.props.OnMouseDown = func(ev *MouseEvent) {
		if ev.Button == MouseLeft {
			takeHold(heldInput{})
		}
	}
	return held || flash > 0
}

// unfocusableButtonProps configures a button that is part of the control with focus.
type unfocusableButtonProps struct {
	props ButtonProps
	focus FocusHandle
	ring  bool
}

var buttonComp = Component(func(c *Ctx, p ButtonProps) Node {
	return renderButton(c, p, useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled))
})

var unfocusableButtonComp = Component(func(c *Ctx, p unfocusableButtonProps) Node {
	ctl := usePointerControl(c, p.props.Disabled)
	ctl.focus, ctl.ring, ctl.props.ID = p.focus, p.ring, p.props.ID
	return renderButton(c, p.props, ctl)
})

func renderButton(c *Ctx, p ButtonProps, ctl control) Node {
	th := UseTheme(c)
	inert := p.Disabled || p.Loading
	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, inert, p.OnChange)
	down := usePress(c, &ctl, th.Animations, inert, func() {
		if p.Toggle {
			toggle()
		}
		if p.OnClick != nil {
			p.OnClick()
		}
	})
	wantWave := (p.Pulse || p.Coalesce) && !p.Disabled && th.Animations
	waveStep := usePhase(c, wantWave, buttonWaveTick, buttonWaveSteps)
	spinTick := usePhase(c, p.Loading && th.Animations, 80*time.Millisecond, len(spinnerFrames))

	variant := p.Variant
	solid := variant == ButtonSolid
	baseElev, hoverDelta, activeElev := p.Elevation, p.Hover, p.Active
	borderless := p.Borderless || variant == ButtonText
	// A lone icon is drawn as a chip, which has the relief that the props ask for and none of its own.
	lone := p.VectorIcon != IconNone && p.Icon == "" && p.Label == "" && len(c.Children()) == 0 && !p.Loading && !p.Toggle
	if !lone {
		if variant != ButtonText && variant != ButtonFlat {
			baseElev = cmp.Or(baseElev, 2)
		}
		if variant == ButtonRaised {
			hoverDelta, activeElev = cmp.Or(hoverDelta, 1), cmp.Or(activeElev, -1)
		}
		activeElev = cmp.Or(activeElev, -2)
	}

	isToggled := p.Toggle && checked
	isPressed := !p.Disabled && (down || isToggled)
	lifted := ctl.hovered || ctl.ring

	if isToggled && baseElev >= 0 {
		baseElev = -2
		hoverDelta = 0
	}

	st := p.Style
	if !inert {
		st.MouseShape = MouseShapePointer
	}
	if solid && p.Role == RoleDefault {
		p.Role = RolePrimary
	}
	wave := 0.0
	if wantWave {
		wave = float64(waveStep+1) / float64(buttonWaveSteps)
	}
	var chip *iconChip
	var parts []Node
	if lone {
		if st.Width.IsAuto() {
			st.Width = Cells(3)
			if variant == ButtonText {
				st.Width = Cells(2)
			}
		}
		if st.Height.IsAuto() {
			st.Height = Cells(2)
			if variant == ButtonText {
				st.Height = Cells(1)
			}
		}
		st.FlexShrink = -1
		p.Rounded = cmp.Or(p.Rounded, RadiusPill)
		chip = &iconChip{Icon: p.VectorIcon, Variant: variant, HoverRole: p.HoverRole, Hovered: ctl.hovered, Disabled: p.Disabled}
	} else {
		if p.Loading {
			p.Icon = spinnerFrames[spinTick]
		}
		st, parts = buttonFace(c, &th, p, st, &ctl, isPressed, isToggled)
	}

	return Surface(SurfaceProps{
		chip:         chip,
		host:         &ctl.props,
		Elevation:    baseElev,
		Hover:        hoverDelta,
		Active:       activeElev,
		Pressed:      isPressed,
		Convex:       p.Convex,
		Glass:        p.Glass,
		Filled:       solid,
		Opaque:       variant == ButtonFilled,
		Tinted:       p.Tinted,
		Borderless:   borderless,
		Shadow:       p.Shadow,
		Rounded:      p.Rounded,
		Role:         p.Role,
		Hovered:      lifted,
		Focused:      ctl.ring,
		IsActive:     isPressed,
		Wave:         wave,
		WaveCoalesce: p.Coalesce,
		Style:        st,
	}, parts...)
}

// buttonFace adds the colors, size, and layout of a button to st and returns them with its icon and label.
func buttonFace(c *Ctx, th *Theme, p ButtonProps, st Style, ctl *control, pressed, toggled bool) (Style, []Node) {
	variant, icon := p.Variant, p.Icon
	solid, filled := variant == ButtonSolid, variant == ButtonFilled
	borderless := p.Borderless || variant == ButtonText
	lifted := ctl.hovered || ctl.ring

	if variant == ButtonText && st.AlignSelf == AlignAuto {
		st.AlignSelf = AlignCenter
	}
	if variant == ButtonText && !st.BG.IsSet() {
		accent := th.accentOr(p.Role, th.Primary)
		if pressed {
			st.BG = Mix(th.BGSecondary, accent, .22)
		} else if lifted {
			st.BG = Mix(th.BGSecondary, accent, .12)
		}
	}
	roleFG := NoColor
	if p.Disabled {
		st.FG = th.disabledInk()
		if !borderless {
			st.BG = th.BGSecondary
		}
	} else if p.closes && lifted && !pressed {
		st.FG, st.BG = th.CloseFocused, th.CloseBGFocused
		if ctl.hovered {
			st.FG, st.BG = th.CloseHover, th.CloseBGHover
		}
	} else if p.HoverRole != RoleDefault && (lifted || pressed) {
		roleFG = th.RoleColor(p.HoverRole)
	} else if variant == ButtonText && ctl.ring && !pressed {
		roleFG = th.accentOr(p.Role, th.FGHighlight)
	}
	// Text and custom children inherit the same contrast and interaction
	// colors from Surface. Keep the control silhouette visible inside a card.
	if !st.BG.IsSet() && !solid && !p.Glass && !p.Tinted && !borderless {
		if filled {
			if th.Mode == ModeLight {
				st.BG = th.ShadowLight
			} else {
				st.BG = Mix(th.BGSecondary, th.ShadowLight, .55)
			}
			if lifted {
				st.BG = Mix(st.BG, th.Primary, .10)
			}
		} else {
			accent := th.RoleColor(p.Role)
			if p.Role == RoleDefault && (lifted || pressed) {
				accent = th.Primary
			}
			amount := .09
			if variant == ButtonFlat {
				amount = .045
			}
			if p.Role != RoleDefault {
				amount = .14
			}
			if lifted {
				amount += .065
			}
			if pressed {
				amount += .09
			}
			base := th.BGSecondary
			if Use(c, surfaceDepthContext) < 0 && th.Mode == ModeLight {
				// A recessed surface in light mode is the gray this fill would be, so the control takes a lighter one and
				// keeps its outline.
				base = Mix(th.BG, NeoWhite, .7)
			}
			st.BG = Mix(base, accent, amount)
		}
	}
	if roleFG.IsSet() {
		ground := th.BG
		if solid {
			ground = th.accentOr(p.Role, th.Primary)
		}
		st.FG = readableInk(roleFG, st.BG.BlendOver(ground))
	}
	var attrs TextAttr
	if solid || toggled || ctl.ring {
		attrs = AttrBold
	}

	compact := p.Compact || variant == ButtonText || th.Density == DensityCompact
	if st.Height.IsAuto() {
		if compact {
			st.Height = Cells(1)
		} else {
			st.Height = Cells(3)
		}
	}

	var parts []Node
	if icon != "" {
		parts = append(parts, Text(icon, Style{Attrs: attrs, TextWrap: WrapNone, FlexShrink: -1}))
	} else if p.VectorIcon != IconNone {
		iconColor := st.FG
		if !iconColor.IsSet() && solid {
			iconColor = contrastInk(th.accentOr(p.Role, th.Primary))
		}
		parts = append(parts, graphic(iconGraphic{
			Name:  p.VectorIcon,
			Color: iconColor,
			Role:  p.Role,
			Bold:  attrs&AttrBold != 0,
		}, Props{Style: NewStyle().W(Cells(2)).H(Cells(1)).Shrink(0)}))
	}
	if p.Label != "" {
		parts = append(parts, Text(p.Label, Style{Attrs: attrs, TextWrap: WrapTruncate}))
	}
	parts = append(parts, c.Children()...)

	st.FlexDirection = FlexRow
	st.JustifyContent = JustifyCenter
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.Overflow = OverflowHidden
	if st.MinHeight.IsAuto() {
		st.MinHeight = Cells(1) // The label stays, also in a column that is too short.
	}
	if st.Padding == (Edges{}) {
		// The painted edge already contributes one column on each side; single-glyph
		// compact surfaced buttons need zero extra interior spaces so they stay tight.
		singleGlyph := compact && !borderless && len(c.Children()) == 0 && p.VectorIcon == IconNone &&
			len([]rune(icon))+len([]rune(p.Label)) == 1
		pad := 1
		if singleGlyph {
			pad = 0
		} else if !compact && st.FlexGrow == 0 {
			pad = max(pad, th.Density.padding()-1)
		}
		st.Padding = XY(pad, 0)
	}
	return st, parts
}

type inputSuggestion struct {
	full   string
	suffix string
}

type inputSugCycle struct {
	val string
	idx int
}

// matchPrefixSuffix matches prefix against candidate case-insensitively by rune and returns the
// remaining non-empty suffix of candidate.
func matchPrefixSuffix(prefix, candidate string) (string, bool) {
	if prefix == "" {
		return "", false
	}
	pr := []rune(prefix)
	cr := []rune(candidate)
	if len(cr) <= len(pr) {
		return "", false
	}
	for i, r := range pr {
		if unicode.ToLower(cr[i]) != unicode.ToLower(r) {
			return "", false
		}
	}
	return string(cr[len(pr):]), true
}

// fieldFrame draws a text field: a sunken surface, or only the box of it when frameless.
func fieldFrame(frameless bool, p SurfaceProps, children ...Node) *Element {
	if frameless {
		p.host.Style = p.Style
		return Box(*p.host, children...)
	}
	p.Elevation = -2
	return Surface(p, children...)
}

var inputComp = Component(func(c *Ctx, p InputProps) Node {
	th := UseTheme(c)
	mask := ""
	if !p.EchoNone {
		mask = string(cmp.Or(p.MaskRune, '•'))
	}
	ed := useEditor(c, editorOpts{
		id:         p.ID,
		autoFocus:  p.AutoFocus,
		disabled:   p.Disabled,
		value:      p.Value,
		initial:    p.DefaultValue,
		onChange:   p.OnChange,
		limits:     textLimits{maxChars: p.CharLimit, single: true, masked: p.Password || p.EchoNone, fixed: p.ReadOnly},
		mask:       mask,
		rowsWanted: func(int) int { return 1 },
	})
	val, clusters := ed.text.val, ed.text.lines[0]
	sugCycle, setSugCycle := UseState(c, inputSugCycle{})
	everValidated := UseRef(c, false)

	// Validation: Error overrides Validate; notify parent via OnValidate when changed.
	var valErr error
	if p.Validate != nil {
		valErr = p.Validate(val)
	}
	errMsg := p.Error
	if errMsg == "" && valErr != nil {
		errMsg = valErr.Error()
	}
	if p.Validate != nil || p.Error != "" {
		everValidated.Current = true
	}
	reportErr := valErr
	if p.Error != "" {
		if valErr == nil || valErr.Error() != p.Error {
			reportErr = errors.New(p.Error)
		}
	}
	onValidate := UseEffectEvent(c, func(err error) {
		if p.OnValidate != nil {
			p.OnValidate(err)
		}
	})
	hasValidator := p.Validate != nil || p.Error != ""
	UseEffect(c, func() Cleanup {
		if everValidated.Current {
			onValidate(reportErr)
		}
		return nil
	}, val, errMsg, hasValidator)

	// Inline autocomplete suggestions (disabled in read-only, password, echo-none, mid-line cursor, or at CharLimit).
	var sugMatches []inputSuggestion
	if len(p.Suggestions) > 0 && val != "" && !p.Disabled && !p.ReadOnly && !p.Password && !p.EchoNone &&
		ed.text.caret.col == len(clusters) && ed.text.anchor == ed.text.caret && (p.CharLimit <= 0 || len(clusters) < p.CharLimit) {
		for _, cand := range p.Suggestions {
			if suffix, ok := matchPrefixSuffix(val, cand); ok {
				if p.CharLimit > 0 {
					rem := p.CharLimit - len(clusters)
					sufCl := splitGraphemes(suffix)
					if len(sufCl) > rem {
						suffix = strings.Join(sufCl[:max(0, rem)], "")
					}
				}
				if suffix != "" {
					sugMatches = append(sugMatches, inputSuggestion{full: cand, suffix: suffix})
				}
			}
		}
	}
	sugIdx := 0
	if len(sugMatches) > 0 && sugCycle.val == val {
		sugIdx = ((sugCycle.idx % len(sugMatches)) + len(sugMatches)) % len(sugMatches)
	}
	var ghost, sugTarget string
	if len(sugMatches) > 0 && ed.focus.Focused {
		cand := sugMatches[sugIdx]
		sugCl := splitGraphemes(cand.full)
		if p.CharLimit > 0 && len(sugCl) > p.CharLimit {
			sugCl = sugCl[:p.CharLimit]
		}
		if target := strings.Join(sugCl, ""); target != val {
			ghost, sugTarget = cand.suffix, target
		}
	}

	fg := th.FG
	if p.Disabled {
		fg = th.disabledInk()
	}
	row := &ed.rows[0]
	// The tint is one that also shows on the background of a focused field.
	spans := ed.rowSpans(row, Style{FG: fg}, Style{FG: th.FGHighlight, BG: th.Primary.Alpha(.32)}, nil)
	if val == "" && p.Placeholder != "" {
		if !p.Disabled {
			fg = th.FGSecondary
		}
		spans = []Span{S(Truncate(p.Placeholder, ed.width, "…"), Style{FG: fg})}
	}
	if room := ed.width - ed.caretX; ghost != "" && room > 0 {
		line := [][]string{splitGraphemes(ghost)}
		ghostRow := &textRows(line, 0)[0]
		spans = append(spans, ghostRow.spans(line[0], 0, room, NewStyle().FGColor(th.FGSecondary).Dim(), nil)...)
		if ghostRow.bidi != nil {
			row = ghostRow
		}
	}
	textCell := Box(ed.viewport(&th, NewStyle().Grow(1).H(Cells(1)).Clip()), row.element(Style{TextWrap: WrapNone}, spans))

	var children []Node
	if p.Prefix != "" {
		preFG := th.Primary
		if p.Disabled {
			preFG = th.disabledInk()
		}
		children = append(children, Text(p.Prefix, NewStyle().FGColor(preFG).WrapMode(WrapNone).Shrink(0)))
	}
	children = append(children, textCell)
	if p.Suffix != "" {
		sufFG := th.FGSecondary
		if p.Disabled {
			sufFG = th.disabledInk()
		}
		children = append(children, Text(p.Suffix, NewStyle().FGColor(sufFG).WrapMode(WrapNone).Shrink(0)))
	}

	role := p.Role
	if errMsg != "" {
		role = RoleDanger
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	surfH := st.Height
	if surfH.IsAuto() {
		if p.Framed {
			surfH = Cells(3)
		} else {
			surfH = Cells(1)
		}
	}
	if st.Padding == (Edges{}) && !p.Frameless {
		if !p.Framed && p.Prefix != "" {
			st.Padding = XY(2, 0)
		} else {
			st.Padding = XY(1, 0)
		}
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.MouseShape = MouseShapeText
	if !st.BG.IsSet() && !p.Framed && !p.Frameless {
		st.BG = th.BGInset
		if ed.ring {
			st.BG = th.FGHighlightBG
		} else if ed.hovered {
			st.BG = Mix(th.BGInset, th.BGSecondary, .45)
		}
		if errMsg != "" && !p.Disabled {
			st.BG = Mix(st.BG, th.Error, .18)
		}
	}

	outerSt, st := st.splitOuter()
	outerSt.FlexDirection = FlexColumn
	st.Width, st.Height, st.FlexShrink = Pct(100), surfH, -1

	rad := p.Rounded
	if rad == RadiusAuto && !p.Framed {
		rad = RadiusPill
	}

	ed.props.TabIndex = p.tabIndex
	ed.props.OnPaste = ed.paste(p.OnPaste)
	ed.props.OnKeyDown = ed.keyDown(p.OnKeyDown, func(ev *KeyEvent) bool {
		cycle := func(by int) {
			setSugCycle(inputSugCycle{val: val, idx: (sugIdx + by + len(sugMatches)) % len(sugMatches)})
		}
		switch {
		case ev.Key == KeyEnter && ev.Mod == ModNone && p.OnSubmit != nil:
			p.OnSubmit(ed.model.snapshot().live.val)
		case ev.Matches("ctrl+n") && len(sugMatches) > 0:
			cycle(1)
		case ev.Matches("ctrl+p") && len(sugMatches) > 0:
			cycle(-1)
		case (ev.Key == KeyTab || ev.Key == KeyRight) && ev.Mod == ModNone && sugTarget != "":
			ed.act(func(e *textEdit) { e.replace(0, len(e.val), sugTarget, false) })
		default:
			return false
		}
		return true
	})

	surf := fieldFrame(p.Frameless, SurfaceProps{
		host:       &ed.props,
		Borderless: !p.Framed,
		Rounded:    rad,
		Role:       role,
		Hovered:    ed.hovered,
		Focused:    ed.ring,
		Style:      st,
	}, children...).Key("input-surf")

	var errNode Node
	if errMsg != "" {
		errNode = Text(errMsg, NewStyle().FGColor(th.Error).H(Cells(1)).Shrink(0).WrapMode(WrapTruncate).Pad(XY(1, 0))).Key("input-err")
	}
	return Col(Props{Style: outerSt}, surf, errNode)
})

func resolveEditorCmd(path string) (*exec.Cmd, error) {
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor != "" {
		parts := splitShellWords(editor)
		if len(parts) > 0 && parts[0] != "" {
			args := append(parts[1:], path)
			return exec.Command(parts[0], args...), nil
		}
	}
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = []string{"notepad"}
	} else {
		candidates = []string{"vi", "nano"}
	}
	for _, bin := range candidates {
		if resolved, err := exec.LookPath(bin); err == nil {
			return exec.Command(resolved, path), nil
		}
	}
	return nil, errors.New("matrix: no external editor found (set $VISUAL or $EDITOR)")
}

// editExternally has the user edit val in their editor and returns the result, or val with an error if
// there is none.
func editExternally(app AppHandle, val string) (string, error) {
	f, err := os.CreateTemp("", "matrix-edit-*.txt")
	if err != nil {
		return val, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(val)
	if err = errors.Join(err, f.Close()); err != nil {
		return val, err
	}
	cmd, err := resolveEditorCmd(f.Name())
	if err != nil {
		return val, err
	}
	err = app.Exec(cmd)
	// An editor that did its part can still be followed by a failure to take the terminal back.
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		return val, err
	}
	data, readErr := os.ReadFile(f.Name())
	if readErr != nil {
		return val, errors.Join(err, readErr)
	}
	edited := string(data)
	if !strings.HasSuffix(unixBreaks(val), "\n") {
		edited = strings.TrimSuffix(strings.TrimSuffix(edited, "\n"), "\r")
	}
	return edited, err
}

var textAreaComp = Component(func(c *Ctx, p TextAreaProps) Node {
	th := UseTheme(c)
	app := UseApp(c)

	// Keep the intrinsic height independent from the last constrained
	// viewport, so shrinking a form cannot permanently collapse its editor.
	rows := p.Rows
	if rows <= 0 {
		rows = 3
	}
	autoGrow := p.Style.Height.IsAuto() && p.MaxRows > 0
	minRows, maxRows := rows, rows
	if autoGrow {
		minRows = p.MinRows
		if minRows <= 0 {
			minRows = max(1, p.Rows)
		}
		maxRows = p.MaxRows
		minRows = min(minRows, maxRows)
	}
	rowsWanted := func(n int) int { return clamp(n, minRows, maxRows) }

	ed := useEditor(c, editorOpts{
		id:         p.ID,
		autoFocus:  p.AutoFocus,
		disabled:   p.Disabled,
		value:      p.Value,
		initial:    p.DefaultValue,
		onChange:   p.OnChange,
		limits:     textLimits{maxChars: p.CharLimit, maxLines: p.MaxLines, fixed: p.ReadOnly},
		wrap:       p.SoftWrap,
		numbered:   p.ShowLineNumbers,
		rowsWanted: rowsWanted,
	})
	val := ed.text.val

	onCaretChange := UseEffectEvent(c, func(tc TextCaret) {
		if p.OnCaretChange != nil {
			p.OnCaretChange(tc)
		}
	})
	hasCaretCb := p.OnCaretChange != nil
	caret := ed.caret()
	UseLayoutEffect(c, func() Cleanup {
		if hasCaretCb {
			onCaretChange(caret)
		}
		return nil
	}, hasCaretCb, caret)

	handle := TextAreaHandle{
		Insert: UseEffectEvent(c, func(text string) {
			ed.act(func(e *textEdit) { e.insert(text, false) })
		}),
		ReplaceRange: UseEffectEvent(c, func(from, to int, text string) {
			ed.act(func(e *textEdit) {
				from := clamp(from, 0, len(e.val))
				to := clamp(to, from, len(e.val))
				for from < len(e.val) && !utf8.RuneStart(e.val[from]) {
					from--
				}
				for to < len(e.val) && !utf8.RuneStart(e.val[to]) {
					to++
				}
				e.replace(from, to, text, false)
			})
		}),
		SetCaret: UseEffectEvent(c, func(byteOffset int) {
			ed.act(func(e *textEdit) { e.place(e.pos(byteOffset), false) })
		}),
		Caret: UseEffectEvent(c, ed.liveCaret),
	}
	UseImperativeHandle(c, p.HandleRef, func() *TextAreaHandle { return &handle }, OnMount)

	base, selected := Style{FG: th.FG}, NewStyle().FGColor(th.FGHighlight).BGColor(th.FGHighlightBG)
	placeholderFG := th.FGSecondary
	if p.Disabled {
		base.FG, placeholderFG = th.disabledInk(), th.disabledInk()
	}
	hiRow := -1
	var highlights []StyleRange
	bottom := min(len(ed.rows), ed.top+ed.height)
	rowNodes := make([]Node, 0, bottom-ed.top)
	for i := ed.top; i < bottom; i++ {
		t := &ed.rows[i]
		numFG := placeholderFG
		style := NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).WrapMode(WrapNone)
		if t.row == ed.text.caret.row && ed.ring {
			numFG = th.Primary
			if p.ShowLineNumbers || p.HighlightActiveLine {
				style.BG = th.Primary.Alpha(.08)
			}
		}
		var spans []Span
		if ed.gutter > 0 {
			number := ""
			if t.start == 0 {
				number = strconv.Itoa(t.row + 1)
			}
			spans = append(spans, S(fmt.Sprintf("%*s  ", ed.gutter-2, number), Style{FG: numFG}))
		}
		if val == "" {
			spans = append(spans, S(Truncate(ExpandTabs(p.Placeholder, textTabWidth), ed.width, "…"), Style{FG: placeholderFG}))
		} else {
			if p.Highlights != nil && t.row != hiRow {
				hiRow, highlights = t.row, p.Highlights(t.row, strings.Join(ed.text.lines[t.row], ""))
			}
			spans = append(spans, ed.rowSpans(t, base, selected, highlights)...)
		}
		rowNodes = append(rowNodes, t.element(style, spans).Key(strconv.Itoa(i)))
	}

	chrome := 2
	if p.Frameless {
		chrome = 0
	}
	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if !p.Frameless && st.Padding == (Edges{}) {
		st.Padding = XY(1, 0)
	}
	if st.Height.IsAuto() {
		targetH := Cells(rowsWanted(len(ed.rows)) + chrome + st.Padding.Vertical())
		if st.FlexGrow > 0 || !st.FlexBasis.IsAuto() {
			if st.MinHeight.IsAuto() {
				st.MinHeight = targetH
			}
			if autoGrow && st.MaxHeight.IsAuto() {
				st.MaxHeight = Cells(maxRows + chrome + st.Padding.Vertical())
			}
		} else {
			st.Height = targetH
		}
	}
	st.MouseShape = MouseShapeText

	ed.props.OnPaste = ed.paste(p.OnPaste)
	ed.props.OnKeyDown = ed.keyDown(p.OnKeyDown, func(ev *KeyEvent) bool {
		enter := ev.Key == KeyEnter
		chord := enter && ev.Mod&(ModCtrl|ModAlt) != 0
		submit, newline := chord, enter && ev.Mod&^ModShift == 0 || ev.Matches("ctrl+j")
		if p.SubmitOnEnter {
			submit = enter && ev.Mod == ModNone
			newline = chord || newline && !submit
		}
		live := ed.model.snapshot().live
		switch {
		case submit && p.OnSubmit != nil:
			p.OnSubmit(live.val)
		case newline:
			ed.act(func(e *textEdit) { e.insert("\n", true) })
		case p.ExternalEditor && !p.ReadOnly && (ev.Matches("ctrl+g") || ev.Matches("ctrl+x") && live.caret == live.anchor):
			edited, err := editExternally(app, live.val)
			if unixBreaks(edited) != unixBreaks(live.val) {
				ed.act(func(e *textEdit) { e.replace(0, len(e.val), edited, false) })
			}
			if err != nil && p.OnEditorError != nil {
				p.OnEditorError(err)
			}
		default:
			return false
		}
		return true
	})
	view := ed.viewport(&th, NewStyle().W(Pct(100)).Grow(1).Clip())
	view.OnWheel = wheelRows(ed.scroll)
	return fieldFrame(p.Frameless, SurfaceProps{
		host:    &ed.props,
		Rounded: p.Rounded,
		Role:    p.Role,
		Focused: ed.ring,
		Style:   st,
	}, Col(view, rowNodes...))
})

// controlRaster is the drawing of a sunken indicator in pixels: a switch, a checkbox, or a radio button.
type controlRaster struct {
	morphLighting
	canvas, body, lit, dark, border rgbF

	cx, cy, half float64                      // Center and half the height.
	shape        func(fx, fy float64) float64 // Signed distance from its outline.
}

// newControlRaster centers an indicator of sidePx, relative to that of a checkbox, in fb.
func newControlRaster(fb *Framebuffer, th *Theme, sidePx float64, ml morphLighting) controlRaster {
	h := float64(fb.Height) * 0.5
	return controlRaster{
		morphLighting: ml,
		canvas:        okRGB(th.BG),
		body:          okRGB(ml.bodyOK),
		lit:           okRGB(ml.lightPeak),
		dark:          okRGB(ml.darkPeak),
		border:        okRGB(th.Border.BlendOver(th.BG)),
		cx:            float64(fb.Width) * 0.5,
		cy:            h,
		half:          max(3.0, h*sidePx*controlScale),
	}
}

// well returns body with the shadow and the light that fall into it over the edge. soft and off are parts of half.
func (cr *controlRaster) well(fx, fy float64, body rgbF, soft, off, wd, wl float64) rgbF {
	offX, offY := cr.lx*cr.half*off, cr.ly*cr.half*off
	return insetWell(cr.shape(fx+offX, fy+offY), cr.shape(fx-offX, fy-offY), max(1.0, cr.half*soft), body, cr.dark, cr.lit, wd, wl)
}

// paint fills the shape with what inside returns for a pixel at dist from the outline.
func (cr *controlRaster) paint(fb *Framebuffer, inside func(fx, fy, dist float64) rgbF) {
	shadeFramebuffer(fb, func(fx, fy float64) (float64, float64, float64) {
		out := cr.canvas
		dist := cr.shape(fx, fy)
		if cov := clamp01(0.5 - dist); cov > 0 {
			out = mixRGB(out, inside(fx, fy, dist), cov)
		}
		return out[0], out[1], out[2]
	})
}

// controlFocus is the color that shows focus on a control, which is filled with the accent of role if on is true.
func controlFocus(th *Theme, role ColorRole, on bool) Color {
	if on && (role == RoleDefault || role == RolePrimary) {
		return th.FGHighlight
	}
	return th.Primary
}

type switchGraphic struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Tinted   bool
	Depth    int
	Role     ColorRole
}

func (d switchGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	material := th.BG
	if d.Tinted {
		material = Mix(th.BG, th.RoleColor(d.Role), 0.02)
	}
	cr := newControlRaster(fb, th, switchRailPx, controlWell(material, 0.25, -2, d.Depth, switchDefaultDepth, th, th.Light))
	railOK, knobOK := cr.bodyOK, NeoWhite
	if d.Checked {
		railOK = th.accentOr(d.Role, th.Primary)
	}
	if d.Disabled {
		railOK, knobOK = material, th.disabledInk()
		if d.Checked {
			railOK = Mix(th.BG, th.FG, 0.10)
		}
	}
	rail, knob, focusRing := okRGB(railOK), okRGB(knobOK), okRGB(controlFocus(th, d.Role, d.Checked))

	hy := cr.half
	hx := min(cr.cx-0.5, hy*switchRailAspc)
	cr.shape = func(fx, fy float64) float64 { return sdRoundedBox(fx, fy, cr.cx, cr.cy, hx, hy, hy) }
	knobR := max(2.0, hy*switchKnobPx/switchRailPx)
	knobCX := (cr.cx - hx) + hy
	if d.Checked {
		knobCX = (cr.cx + hx) - hy
	}

	cr.paint(fb, func(fx, fy, dist float64) rgbF {
		in := rail
		if d.Disabled {
			in = mixRGB(in, cr.border, clamp01(dist+1.0))
		} else {
			in = cr.well(fx, fy, rail, 0.36, 0.24, 0.70, 0.64)
			if d.Focused {
				in = mixRGB(in, focusRing, clamp01(1.0+dist/1.6)*0.88)
			}
			dShd := math.Hypot(fx-(knobCX-cr.lx*1.2), fy-(cr.cy-cr.ly*1.2)) - knobR
			in = mixRGB(in, cr.dark, gaussianShadowWeight(dShd, max(1.0, knobR*0.40))*0.60)
		}
		if kc := clamp01(0.5 - (math.Hypot(fx-knobCX, fy-cr.cy) - knobR)); kc > 0 {
			kcol := knob
			if !d.Disabled {
				kcol = raisedKnob((fx-knobCX)/knobR, (fy-cr.cy)/knobR, cr.morphLighting, knob, cr.dark, cr.lit)
			}
			in = mixRGB(in, kcol, kc)
		}
		return in
	})
}

func (d switchGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	accent := th.accentOr(d.Role, th.Primary)
	rail := Mix(th.BGSecondary, th.FG, depthTone(.22, d.Depth, switchDefaultDepth))
	if d.Tinted {
		rail = Mix(rail, accent, .18)
	}
	if d.Focused && !d.Checked {
		if th.Mode == ModeLight {
			rail = Mix(rail, th.ShadowDark, .16)
		} else {
			rail = Mix(rail, th.FG, .14)
		}
	}
	if d.Checked {
		rail = accent
		if d.Focused {
			rail = Mix(accent, controlFocus(th, d.Role, true), .35)
		}
	}
	if d.Disabled {
		rail = Mix(rail, th.BGSecondary, .62)
	}

	if buf.Caps.RoundedCaps && th.RenderMode != RenderText && r.W >= 4 {
		knob := 1
		if d.Checked {
			knob = r.W - 2
		}
		knobFG := NeoWhite
		if d.Disabled {
			knobFG = th.disabledInk()
		}
		buf.setCell(r.X, r.Y, Cell{Rune: '\uE0B6', Width: 1, FG: rail})
		buf.fillRect(Rect{r.X + 1, r.Y, r.W - 2, 1}, rail, ' ')
		buf.setCell(r.X+r.W-1, r.Y, Cell{Rune: '\uE0B4', Width: 1, FG: rail})
		buf.setCell(r.X+knob, r.Y, Cell{Rune: '●', Width: 1, FG: knobFG, BG: rail, Attrs: AttrBold})
		return
	}

	// Universal Unicode 1.1 sleek track + circular thumb (zero ANSI block bricks).
	if d.Checked {
		track := accent
		knobFG := accent
		if th.Mode == ModeDark {
			knobFG = Mix(accent, NeoWhite, .35)
		}
		if d.Focused {
			track = Mix(accent, controlFocus(th, d.Role, true), .35)
			knobFG = th.FGHighlight
		}
		if d.Disabled {
			track = th.disabledInk()
			knobFG = track
		}
		buf.rail(r.X, r.Y, max(1, r.W-2), track)
		buf.setRune(r.X+max(1, r.W-2), r.Y, '●', knobFG, NoColor)
		return
	}
	knobFG := th.FGSecondary
	trackFG := th.Border
	if d.Focused && !d.Disabled {
		knobFG = accent
		trackFG = Mix(th.Border, accent, .45)
	}
	if d.Disabled {
		knobFG = th.disabledInk()
		trackFG = knobFG
	}
	buf.setRune(r.X, r.Y, '○', knobFG, NoColor)
	for x := r.X + 1; x < r.X+r.W-1; x++ {
		buf.setRune(x, r.Y, '─', trackFG, NoColor)
	}
}

// useToggle returns whether a toggle is on and what switches it over, unless it is disabled.
func useToggle(c *Ctx, value *bool, initial, disabled bool, onChange func(bool)) (bool, func()) {
	checked, set := useControlValue(c, value, initial, onChange)
	return checked, func() {
		if !disabled {
			set(!checked)
		}
	}
}

// toggleRow draws a toggle: its indicator and its label.
func toggleRow(th *Theme, ctl control, disabled bool, st Style, label string, indicator Node) Node {
	var lblNode Node
	if label != "" {
		lblSt := Style{FG: th.FG, TextWrap: WrapNone, FlexShrink: -1}
		if ctl.ring {
			lblSt.FG, lblSt.Attrs = th.Primary, AttrBold
		}
		if disabled {
			lblSt.FG, lblSt.Attrs = th.disabledInk(), AttrDim
		}
		lblNode = Text(label, lblSt)
	}

	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.FlexShrink = -1
	if !disabled {
		st.MouseShape = MouseShapePointer
	}
	ctl.props.Style = st
	return Box(ctl.props, indicator, lblNode)
}

var switchComp = Component(func(c *Ctx, p SwitchProps) Node {
	th := UseTheme(c)
	ctl := useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled)
	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, p.Disabled, p.OnChange)
	ctl.onPress(toggle)

	depth := controlDepth(p.Elevation, switchDefaultDepth)
	pillNode := graphic(switchGraphic{Checked: checked, Focused: ctl.ring, Disabled: p.Disabled,
		Tinted: p.Tinted, Depth: depth, Role: p.Role}, Props{Style: NewStyle().W(Cells(4)).H(Cells(1)).Shrink(0)})

	return toggleRow(&th, ctl, p.Disabled, p.Style, p.Label, pillNode)
})

type checkboxGraphic struct {
	Checked       bool
	Indeterminate bool
	Focused       bool
	Disabled      bool
	Role          ColorRole
}

func (d checkboxGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	cr := newControlRaster(fb, th, checkboxSidePx, resolveMorphLighting(-2, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light))
	selected := d.Checked || d.Indeterminate
	tile, markOK := cr.body, th.disabledInk()
	if d.Disabled {
		tile = cr.canvas
	} else if selected {
		tileOK := th.accentOr(d.Role, th.Primary)
		tile, markOK = okRGB(tileOK), contrastInk(tileOK)
	}
	mark, focusRing := okRGB(markOK), okRGB(controlFocus(th, d.Role, selected))

	cx, cy, h := cr.cx, cr.cy, cr.half
	rad := h * checkboxRadiusPx / (checkboxSidePx / 2)
	cr.shape = func(fx, fy float64) float64 { return sdRoundedBox(fx, fy, cx, cy, h, h, rad) }
	u := h * checkboxUnit

	cr.paint(fb, func(fx, fy, dist float64) rgbF {
		in := tile
		if !selected && !d.Disabled {
			in = cr.well(fx, fy, tile, 0.28, 0.22, 0.48, 0.42)
		}
		if d.Focused {
			in = mixRGB(in, focusRing, clamp01(dist+2))
		} else if !selected {
			in = mixRGB(in, cr.border, clamp01(dist+1.5))
		}
		switch {
		case d.Indeterminate:
			dm := sdSegment(fx, fy, cx-5*u, cy, cx+5*u, cy) - max(0.7, u*0.625)
			in = mixRGB(in, mark, clamp01(0.5-dm))
		case d.Checked:
			d1 := sdSegment(fx, fy, cx-4*u, cy-0.25*u, cx-1*u, cy+2.5*u)
			d2 := sdSegment(fx, fy, cx-1*u, cy+2.5*u, cx+4*u, cy-2.5*u)
			in = mixRGB(in, mark, clamp01(0.5-(min(d1, d2)-max(0.8, u))))
		}
		return in
	})
}

func (d checkboxGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	accent := th.accentOr(d.Role, th.Primary)
	selected := d.Checked || d.Indeterminate
	if !selected && buf.Caps.ColorProfile >= ProfileNone {
		buf.setRune(r.X+r.W/2, r.Y, '□', NoColor, NoColor) // An empty tile needs color to show.
		return
	}
	tile, glyph := accent, '✓'
	switch {
	case d.Indeterminate:
		glyph = '−'
	case !selected:
		tile, glyph = Mix(th.BGSecondary, th.FG, .22), ' '
		if d.Focused {
			tile = Mix(tile, accent, .35)
		}
	}
	if d.Disabled {
		tile = Mix(tile, th.BGSecondary, .55)
	}
	ink := contrastInk(tile)
	if d.Disabled {
		ink = th.disabledInk()
	}
	if d.Focused && selected && !d.Disabled {
		tile = Mix(tile, th.ShadowLight, .18)
	}
	attrs := AttrBold
	if th.RenderMode == RenderText && r.W >= 3 {
		buf.setCell(r.X, r.Y, Cell{Rune: ' ', Width: 1, FG: ink, BG: tile})
		buf.setCell(r.X+1, r.Y, Cell{Rune: glyph, Width: 1, FG: ink, BG: tile, Attrs: attrs})
		buf.setCell(r.X+2, r.Y, Cell{Rune: ' ', Width: 1, FG: ink, BG: tile})
		return
	}
	if buf.Caps.RoundedCaps && r.W >= 3 {
		buf.setCell(r.X, r.Y, Cell{Rune: '\uE0B6', Width: 1, FG: tile})
		buf.setCell(r.X+1, r.Y, Cell{Rune: glyph, Width: 1, FG: ink, BG: tile, Attrs: attrs})
		buf.setCell(r.X+2, r.Y, Cell{Rune: '\uE0B4', Width: 1, FG: tile})
		return
	}
	buf.setCell(r.X, r.Y, Cell{Rune: '▐', Width: 1, FG: tile})
	buf.setCell(r.X+1, r.Y, Cell{Rune: glyph, Width: 1, FG: ink, BG: tile, Attrs: attrs})
	buf.setCell(r.X+2, r.Y, Cell{Rune: '▌', Width: 1, FG: tile})
}

var checkboxComp = Component(func(c *Ctx, p CheckboxProps) Node {
	th := UseTheme(c)
	ctl := useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled)
	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, p.Disabled, p.OnChange)
	ctl.onPress(toggle)

	boxNode := graphic(checkboxGraphic{Checked: checked, Indeterminate: p.Indeterminate, Focused: ctl.ring,
		Disabled: p.Disabled, Role: p.Role}, Props{Style: NewStyle().W(Cells(3)).H(Cells(1)).Shrink(0)})

	return toggleRow(&th, ctl, p.Disabled, p.Style, p.Label, boxNode)
})

type radioGraphic struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Role     ColorRole
}

func (d radioGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	cr := newControlRaster(fb, th, radioSidePx, resolveMorphLighting(-2, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light))
	accent := th.accentOr(d.Role, th.Primary)
	if d.Disabled {
		accent = th.disabledInk()
	}
	orb, orbLit := okRGB(accent), okRGB(accent.DeltaL(0.12))
	edge := cr.border
	if d.Focused {
		edge = okRGB(th.Primary)
	} else if d.Checked {
		edge = orb
	}
	cr.shape = func(fx, fy float64) float64 { return math.Hypot(fx-cr.cx, fy-cr.cy) - cr.half }
	orbR := cr.half * radioDotFrac

	cr.paint(fb, func(fx, fy, dist float64) rgbF {
		var in rgbF
		if d.Disabled {
			in = mixRGB(cr.canvas, cr.border, clamp01(dist+1.0))
		} else {
			in = mixRGB(cr.well(fx, fy, cr.body, 0.35, 0.25, 0.78, 0.74), edge, clamp01(dist+1.8))
		}
		if d.Checked {
			if oc := clamp01(0.5 - (dist + cr.half - orbR)); oc > 0 {
				spec := lightSpec((fx-cr.cx)/orbR, (fy-cr.cy)/orbR, cr.morphLighting)
				in = mixRGB(in, mixRGB(orb, orbLit, spec*0.5), oc)
			}
		}
		return in
	})
}

func (d radioGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	ch, fg := '○', th.FGSecondary
	var attrs TextAttr
	if d.Checked {
		ch, fg = '●', th.accentOr(d.Role, th.Primary)
		if d.Focused {
			attrs = AttrBold
		}
	} else if d.Focused {
		fg = th.Primary
	}
	if d.Disabled {
		fg = th.disabledInk()
	}
	buf.setCell(r.X, r.Y, Cell{Rune: ch, Width: 1, FG: fg, Attrs: attrs})
}

type sliderGraphic struct {
	Ratio   float64
	Hovered bool
	Focused bool
	Active  bool
	Depth   int
	Ticks   int
	Accent  Color
}

func (d sliderGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	ratio := clamp01(d.Ratio)
	steps := d.Ticks
	if steps < 2 {
		steps = 0
	}
	alphaOut := caps.KittyGraphics || caps.ITerm2Graphics
	canvas := okRGB(th.BG)
	trackCol := Mix(th.BG, th.FG, 0.10)
	if th.Mode == ModeLight {
		trackCol = Mix(th.BG, th.FG, 0.11)
	}
	track := okRGB(trackCol)
	acc := okRGB(d.Accent)
	knob := okRGB(th.FG)
	prim := okRGB(th.Primary)
	shdCol := okRGB(NeoBlack)
	shdAlpha := 0.45
	if th.Mode == ModeLight {
		shdAlpha = 0.22
	}

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	cy := physH * 0.5
	baseKnobR := min(physW*0.45, min(6.0, max(4.0, physH*0.30)))
	knobR := baseKnobR
	if d.Active {
		knobR = baseKnobR * 1.15
	} else if d.Hovered {
		knobR = baseKnobR * 1.10
	}
	hy := max(1.8, min(2.0, physH*0.10))
	cx := physW * 0.5
	padX := baseKnobR + 3.5
	travel := max(0, physW-2*padX)
	hx := max(hy, physW*0.5-0.5)
	knobCX := padX + ratio*travel
	tickX0, tickPitch := padX, 0.0
	if steps > 0 {
		tickPitch = travel / float64(steps)
	}
	tickR := max(1.3, hy*0.55)
	reached := ratio + 1e-4

	shadeMorphFramebuffer(fb, alphaOut, canvas, func(fx, fy float64, out *morphLayer) {
		// Clean pill track + accent fill.
		dist := sdRoundedBox(fx, fy, cx, cy, hx, hy, hy)
		if cov := clamp01(0.5 - dist); cov > 0 {
			in := track
			if fx <= knobCX {
				fillCov := clamp01(knobCX - fx + 0.5)
				in = mixRGB(in, acc, fillCov)
			}
			if tickPitch > 0 {
				j := int(math.Round((fx - tickX0) / tickPitch))
				for i := max(0, j-1); i <= min(steps, j+1); i++ {
					tc := clamp01(0.5 - (math.Hypot(fx-(tickX0+float64(i)*tickPitch), fy-cy) - tickR))
					if tc <= 0 {
						continue
					}
					if float64(i)/float64(steps) <= reached {
						in = mixRGB(in, knob, tc*0.45)
					} else {
						in = mixRGB(in, acc, tc*0.35)
					}
				}
			}
			out.over(in, cov)
		}

		// Soft drop shadow beneath knob.
		dShd := math.Hypot(fx-knobCX, fy-(cy+1.4)) - knobR
		if sw := gaussianShadowWeight(dShd, max(1.6, knobR*0.38)) * shdAlpha; sw > 0.004 {
			out.over(shdCol, sw)
		}

		// Hover halo or crisp keyboard focus ring.
		dk := math.Hypot(fx-knobCX, fy-cy) - knobR
		if d.Focused || d.Active {
			ring := clamp01(0.5-(dk-2.6)) - clamp01(0.5-(dk-0.8))
			if ring > 0 {
				rc := prim
				if d.Active {
					rc = acc
				}
				out.over(rc, ring*0.92)
			}
		} else if d.Hovered {
			halo := clamp01(0.5 - (dk - 3.2))
			if halo > 0 {
				out.over(acc, halo*0.20)
			}
		}

		// Crisp solid circular knob.
		if kc := clamp01(0.5 - dk); kc > 0 {
			k := knob
			if d.Active {
				k = mixRGB(knob, acc, 0.22)
			}
			out.over(k, kc)
		}
	})
}

func (d sliderGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	py := r.Y + r.H/2
	thumb := int(math.Round(d.Ratio * float64(r.W-1)))
	track := Mix(th.BGSecondary, th.FG, depthTone(.16, d.Depth, rangeDefaultDepth))
	if th.Mode == ModeLight {
		track = Mix(th.BGInset, th.ShadowDark, .16)
	}
	buf.rail(r.X, py, thumb, d.Accent)
	buf.rail(r.X+thumb+1, py, r.W-thumb-1, track)
	if ticks := min(d.Ticks, r.W-1); ticks >= 2 {
		for j := 0; j <= ticks; j++ {
			i := (j*(r.W-1) + ticks/2) / ticks
			if i == thumb {
				continue
			}
			if i < thumb {
				buf.setRune(r.X+i, py, '•', d.Accent, NoColor)
			} else {
				buf.setRune(r.X+i, py, '·', track, NoColor)
			}
		}
	}
	outerBG := buf.bgOr(r.X+thumb, py, th.BG)
	knobFG := th.FG
	knobBG := outerBG
	var attrs TextAttr
	switch {
	case d.Active:
		knobFG = contrastInk(d.Accent)
		knobBG = d.Accent
		attrs = AttrBold
	case d.Focused:
		knobFG = d.Accent
		knobBG = Mix(outerBG, d.Accent, 0.22)
		attrs = AttrBold
	case d.Hovered:
		knobFG = th.FGHighlight
		attrs = AttrBold
	}
	buf.setCell(r.X+thumb, py, Cell{Rune: '●', Width: 1, FG: knobFG, BG: knobBG, Attrs: attrs})
}

var sliderComp = Component(func(c *Ctx, p SliderProps) Node {
	th := UseTheme(c)
	ctl := useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled)
	dragging, grab := useHold(c, ctl.focus.Focused, p.Disabled)

	// Keep every value inside the bounds given. Only an unset range defaults.
	minV, maxV := p.Min, p.Max
	if maxV < minV {
		minV, maxV = maxV, minV
	}
	if minV == 0 && maxV == 0 {
		maxV = 100
	}
	step := p.Step
	if step <= 0 {
		step = (maxV - minV) / 20.0
	}
	if step <= 0 {
		step = 1
	}

	current, setVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
	val := min(maxV, max(minV, current))
	ratio := 0.0
	if maxV > minV {
		ratio = clamp01((val - minV) / (maxV - minV))
	}

	commitVal := func(next float64) {
		if p.Disabled {
			return
		}
		if p.Step > 0 && next > minV && next < maxV {
			steps := math.Round((next - minV) / p.Step)
			next = minV + steps*p.Step
			// Drop the binary rounding error a decimal step accumulates.
			if d := stepDecimals(p.Step, minV); d >= 0 && math.Abs(next)*math.Pow10(d) < 1<<53 {
				next = math.Round(next*math.Pow10(d)) / math.Pow10(d)
			}
		}
		if next = min(maxV, max(minV, next)); next != current {
			setVal(next)
		}
	}

	scrubAt := func(ev *MouseEvent) {
		localX := ev.LocalX
		w := max(2, ev.CurrentTarget.ContentRect().W)
		r := clamp01(float64(localX) / float64(w-1))
		commitVal(minV + r*(maxV-minV))
	}

	accent, ink := th.accentOr(p.Role, th.Primary), roleInk(c, &th, p.Role)
	if p.Disabled {
		accent, ink = th.disabledInk(), th.disabledInk()
	}
	depth := controlDepth(p.Elevation, rangeDefaultDepth)

	trackStyle := NewStyle().Grow(1).H(Cells(1))
	if !p.Style.Height.IsAuto() {
		trackStyle = NewStyle().Grow(1).H(Pct(100))
	}
	trackBox := graphic(sliderGraphic{
		Ratio:   ratio,
		Hovered: ctl.hovered,
		Focused: ctl.ring,
		Active:  dragging,
		Depth:   depth,
		Ticks:   p.Ticks,
		Accent:  accent,
	}, Props{
		Style:        trackStyle,
		OnMouseEnter: ctl.props.OnMouseEnter,
		OnMouseLeave: ctl.props.OnMouseLeave,
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button == MouseLeft && !p.Disabled {
				ev.StopPropagation()
				grab(heldInput{})
				scrubAt(ev)
			}
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag && ev.Button == MouseLeft && dragging {
				ev.StopPropagation()
				scrubAt(ev)
			}
		},
	})

	var beforeNode, afterNode Node
	if p.Label != "" {
		lblFG := th.FG
		var lblAttrs TextAttr
		if p.Disabled {
			lblFG = th.disabledInk()
			lblAttrs |= AttrDim
		} else if ctl.ring {
			lblFG = ink
			lblAttrs |= AttrBold
		}
		beforeNode = Text(p.Label, Style{FG: lblFG, Attrs: lblAttrs, TextWrap: WrapTruncate})
	}
	if p.ShowValue {
		// Write the value with the decimals its step has, so 0.003 does not read "0" nor a million "1e+06".
		dec := stepDecimals(step, minV)
		if dec < 0 {
			dec = max(2, -int(math.Floor(math.Log10(step))))
		}
		format := func(x float64) string { return strconv.FormatFloat(x, 'f', dec, 64) }
		valStr := format(val)
		width := max(len(valStr), len(format(minV)), len(format(maxV)))
		if step != math.Trunc(step) && width < 4 {
			width = 4
		}
		afterNode = Text(valStr, NewStyle().W(Cells(width)).AlignText(TextRight).FGColor(ink).Bold().WrapMode(WrapNone).Shrink(0))
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.FlexShrink = -1
	if !p.Disabled {
		st.MouseShape = MouseShapePointer
	}

	// Only the track answers the pointer.
	ctl.props.OnMouseEnter, ctl.props.OnMouseLeave = nil, nil
	ctl.props.Style = st
	ctl.props.OnKeyDown = func(ev *KeyEvent) {
		if ev.Mod != ModNone {
			return
		}
		next := val
		switch ev.Key {
		case KeyLeft, KeyDown:
			next = minV + (math.Ceil((val-minV)/step-1e-9)-1)*step
		case KeyRight, KeyUp:
			next = minV + (math.Floor((val-minV)/step+1e-9)+1)*step
		case KeyHome:
			next = minV
		case KeyEnd:
			next = maxV
		case KeyPageDown:
			next -= step * 4
		case KeyPageUp:
			next += step * 4
		default:
			return
		}
		ev.consume()
		commitVal(next)
	}
	return Box(ctl.props, beforeNode, trackBox, afterNode)
})

// stepDecimals is the number of decimal places the values are written with,
// or -1 when that exceeds what a float64 carries exactly.
func stepDecimals(vals ...float64) int {
	d := 0
	for _, v := range vals {
		s := strconv.FormatFloat(v, 'f', -1, 64)
		if i := strings.IndexByte(s, '.'); i >= 0 {
			d = max(d, len(s)-i-1)
		}
	}
	if d > 12 {
		return -1
	}
	return d
}

type choiceRowKind uint8

const (
	choiceRowOption choiceRowKind = iota
	choiceRowGroup
	choiceRowCustom
)

type choiceDisplayRow struct {
	kind       choiceRowKind
	filteredAt int
	group      string
}

// customChoiceQuery returns query if it can be chosen as it is: if that is allowed and no option has it as a label.
func customChoiceQuery[T comparable](options []Choice[T], query string, allowed bool) string {
	if !allowed || slices.ContainsFunc(options, func(o Choice[T]) bool { return StripANSI(o.Label) == query }) {
		return ""
	}
	return query
}

func buildChoiceRows[T comparable](options []Choice[T], filtered []rankedMatch, customQuery string) []choiceDisplayRow {
	rows := make([]choiceDisplayRow, 0, len(filtered)+1)
	lastGroup := ""
	for i, fc := range filtered {
		g := options[fc.index].Group
		if g != "" && g != lastGroup {
			rows = append(rows, choiceDisplayRow{kind: choiceRowGroup, group: g})
			lastGroup = g
		} else if g == "" {
			lastGroup = ""
		}
		rows = append(rows, choiceDisplayRow{kind: choiceRowOption, filteredAt: i})
	}
	if customQuery != "" {
		rows = append(rows, choiceDisplayRow{kind: choiceRowCustom})
	}
	return rows
}

// choiceWidth is the number of cells the label, description, and badge of o take side by side.
func choiceWidth[T comparable](o Choice[T]) int {
	w := StringWidth(o.Label)
	for _, side := range []string{o.Description, o.Badge} {
		if side != "" {
			w += 1 + StringWidth(side)
		}
	}
	return w
}

// useLoadingLine returns the text of an option list's loading line with its spinner, or "" when nothing loads.
func useLoadingLine(c *Ctx, th *Theme, words *Words, loading bool) string {
	tick := usePhase(c, loading && th.Animations, 80*time.Millisecond, len(spinnerFrames))
	if !loading {
		return ""
	}
	return spinnerFrames[tick] + " " + words.Loading
}

// choiceListRow is the box of a row in a [Select] or [MultiSelect].
var choiceListRow = Style{
	Width:      Pct(100),
	Height:     Cells(1),
	Padding:    XY(1, 0),
	AlignItems: AlignCenter,
	Overflow:   OverflowHidden,
	FlexShrink: -1,
}

// choiceRow is the state of a choice's row and the ink that state gives it.
type choiceRow struct {
	selected bool
	current  bool // The keyboard acts on this row.
	hovered  bool
	disabled bool
	limited  bool // Cannot be selected before another choice is not.

	fg, bg Color
	attrs  TextAttr
	sideFG Color // Ink of the description and the badge, where the theme's does not suit bg.
}

// choiceRowsView says how [choiceWindow.renderRows] draws the rows of one component.
type choiceRowsView[T comparable] struct {
	theme     *Theme
	style     Style  // Box of every row. Centered rows keep their parts together.
	focused   bool   // The keyboard is on the list.
	disabled  bool   // Every choice is disabled.
	full      bool   // Only selected choices can be toggled.
	loading   string // Line above the rows, if any.
	empty     string // Line in place of the rows when there are none and none are loading.
	custom    string // Label of the row that offers the query itself.
	selected  func(Choice[T]) bool
	indicator func(choiceRow) Node // Drawn before the label.
	ink       func(*choiceRow)     // Changes the ink of a list row.
	render    func(Choice[T], OptionState) Node
	commit    func(row int) // Called for a click, with the highlight on row.
}

// renderRows draws the rows in the window: group headings, choices, and the row for a custom entry.
func (cw *choiceWindow[T]) renderRows(v choiceRowsView[T]) []Node {
	th := v.theme
	line := func(key, text string, attrs TextAttr) Node {
		return Text(text, Style{FG: th.FGSecondary, Attrs: attrs, Padding: v.style.Padding, Width: Pct(100), Height: Cells(1), TextWrap: WrapTruncate, FlexShrink: -1}).Key(key)
	}
	nodes := make([]Node, 0, 1+cw.end-cw.top)
	if v.loading != "" {
		nodes = append(nodes, line("loading", v.loading, 0))
	} else if len(cw.rows) == 0 && v.empty != "" {
		nodes = append(nodes, line("empty", v.empty, 0))
	}
	for i := cw.top; i < cw.end; i++ {
		row := cw.rows[i]
		if row.kind == choiceRowGroup {
			nodes = append(nodes, line("group-"+strconv.Itoa(i), row.group, AttrBold))
			continue
		}
		key, o := "custom", Choice[T]{Label: v.custom}
		s := choiceRow{current: i == cw.selected, hovered: i == cw.hover, fg: th.Primary}
		var positions []int
		if row.kind == choiceRowOption {
			fc := cw.filtered[row.filteredAt]
			key, o, positions = "option-"+strconv.Itoa(fc.index), cw.options[fc.index], fc.positions
			s.selected, s.fg = v.selected(o), th.FG
			s.disabled = v.disabled || o.Disabled
			s.limited = v.full && !s.selected
		}
		lit := s.current && v.focused
		switch {
		case s.disabled:
			s.fg, s.attrs = th.disabledInk(), AttrDim
		case lit:
			s.fg, s.bg, s.attrs = th.Primary, th.FGHighlightBG, AttrBold
		case s.current:
			s.bg = th.BGTinted
		case s.hovered:
			s.bg = th.BGSecondaryHover
		case s.selected:
			s.attrs = AttrBold
		}
		if s.limited {
			s.attrs |= AttrDim
		}
		if v.ink != nil {
			v.ink(&s)
		}

		var parts []Node
		if row.kind == choiceRowOption && v.render != nil {
			parts = []Node{v.render(o, OptionState{Selected: s.selected, Highlighted: s.current || s.hovered, Disabled: s.disabled || s.limited})}
		} else {
			if row.kind == choiceRowOption && v.indicator != nil {
				parts = append(parts, v.indicator(s))
			}
			parts = append(parts, choiceLabelParts(th, o, positions, s, lit, v.style.JustifyContent != JustifyCenter)...)
		}
		st := v.style
		if s.bg.IsSet() {
			st.BG = s.bg
		}
		if !s.disabled && !s.limited {
			st.MouseShape = MouseShapePointer
		}
		nodes = append(nodes, Row(Props{
			Key:   key,
			Style: st,
			OnMouseEnter: func(*MouseEvent) {
				if !s.disabled {
					cw.setHover(i)
				}
			},
			OnMouseLeave: func(*MouseEvent) { cw.setHover(-1) },
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if !s.disabled {
					cw.point(i)
					v.commit(i)
				}
			},
		}, parts...))
	}
	return nodes
}

// choiceLabelParts draws the label, description, and badge of o. With grow they fill the row, which
// puts the badge at its end.
func choiceLabelParts[T comparable](th *Theme, o Choice[T], positions []int, s choiceRow, lit, grow bool) []Node {
	label := Style{FG: s.fg, Attrs: s.attrs, TextWrap: WrapTruncate}
	side := Style{FG: th.FGSecondary, Margin: TRBL(0, 0, 0, 1)}
	if s.disabled || s.limited {
		lit = false
		side.FG, side.Attrs = th.disabledInk(), AttrDim
	}
	description, badge := side, side
	if grow && o.Description != "" {
		description.FlexGrow = 1
	} else if grow {
		label.FlexGrow = 1
	}
	if lit {
		badge.FG, badge.Attrs = th.Primary, AttrBold
	} else {
		description.Attrs = AttrDim
	}
	if s.sideFG.IsSet() {
		description.FG, badge.FG = s.sideFG, s.sideFG
	}

	// The label says which choice this is, so it keeps its width and the description beside it gives way first.
	if o.Description != "" {
		label.MinWidth = Cells(min(StringWidth(o.Label), choiceLabelKept))
	}
	nodes := make([]Node, 0, 3)
	if len(positions) == 0 {
		nodes = append(nodes, Text(o.Label, label))
	} else {
		plain := Style{FG: s.fg, Attrs: s.attrs}
		match := Style{FG: th.Primary, Attrs: s.attrs | AttrBold | AttrUnderline}
		label.FG, label.Attrs = NoColor, 0
		nodes = append(nodes, RichText(Props{Style: label}, styleRuneIndices(StripANSI(o.Label), positions, match, plain)...))
	}
	if o.Description != "" {
		description.TextWrap = WrapTruncate
		nodes = append(nodes, Text(o.Description, description))
	}
	if o.Badge != "" {
		badge.TextWrap, badge.FlexShrink = WrapNone, -1
		nodes = append(nodes, Text(o.Badge, badge))
	}
	return nodes
}

// choiceLabelKept is the width a choice's label keeps beside a description, in cells.
const choiceLabelKept = 32

type choiceWindowOpts[T comparable] struct {
	options             []Choice[T]
	query               string // Without white space around it.
	disableClientFilter bool
	customQuery         string
	hoverMoves          bool                 // The pointer moves the highlight.
	wrap                bool                 // A step past the last choice leads to the first, and back.
	follow              func(Choice[T]) bool // Keeps the highlight on a choice it holds for, when there is one.
	computePage         func(count int) int
	height              int                            // Measured rows of a list with a scrollbar.
	onSelect            func(row int, moved bool) bool // As in [rowWindowOpts].
}

type choiceWindow[T comparable] struct {
	*rowWindow // The selected row is the highlighted one.
	options    []Choice[T]
	filtered   []rankedMatch
	rows       []choiceDisplayRow
	hover      int // The row under the pointer, or -1.
	setHover   func(row int)
	openAt     func(origIdx int) bool
	option     func(row int) (Choice[T], bool)
	isCustom   func(row int) bool
	navKey     func(ev *KeyEvent, letters bool) bool
}

// useChoiceWindow adds fuzzy filtering, group headings, the custom entry row, and skipping of disabled
// choices to [useRowWindow] for [RadioGroup], [Select], and [MultiSelect].
func useChoiceWindow[T comparable](c *Ctx, opts choiceWindowOpts[T]) choiceWindow[T] {
	hover, setHover := UseState(c, -1)
	pos := UseRef(c, startPos(false, 0, opts.query))

	query := opts.query
	if opts.disableClientFilter {
		query = ""
	}
	filtered := UseMemo(c, func() []rankedMatch {
		return rankMatches(len(opts.options), query, func(i int) rankedText {
			o := &opts.options[i]
			return rankedText{o.Label, o.Group, o.Description, o.Keywords}
		})
	}, opts.options, query)
	rows := UseMemo(c, func() []choiceDisplayRow {
		return buildChoiceRows(opts.options, filtered, opts.customQuery)
	}, opts.options, filtered, opts.customQuery)

	count := len(rows)
	page := max(1, opts.computePage(count))

	// option returns the choice in a row, if the row has one that can be chosen.
	option := func(row int) (o Choice[T], ok bool) {
		if row < 0 || row >= count || rows[row].kind != choiceRowOption {
			return o, false
		}
		o = opts.options[filtered[rows[row].filteredAt].index]
		return o, !o.Disabled
	}
	isCustom := func(row int) bool { return row >= 0 && row < count && rows[row].kind == choiceRowCustom }
	disabled := func(row int) bool {
		_, ok := option(row)
		return !ok && !isCustom(row)
	}
	// reveal scrolls from top to show the heading above a row as well, where there is room for both.
	reveal := func(top, row int) int {
		if page > 1 && top == row && row > 0 && rows[row-1].kind == choiceRowGroup {
			top--
		}
		return top
	}
	var followed *int
	if opts.follow != nil {
		holds := func(row choiceDisplayRow) bool {
			return row.kind == choiceRowOption && opts.follow(opts.options[filtered[row.filteredAt].index])
		}
		if at := pos.Current.selected; at < 0 || at >= count || !holds(rows[at]) {
			if i := slices.IndexFunc(rows, holds); i >= 0 {
				followed = &filtered[rows[i].filteredAt].index
			}
		}
	}
	rowOf := func(origIdx int) int {
		return slices.IndexFunc(rows, func(row choiceDisplayRow) bool {
			return row.kind == choiceRowOption && filtered[row.filteredAt].index == origIdx
		})
	}
	w := choiceWindow[T]{
		rowWindow: useRowWindow(c, rowWindowOpts{
			scrollerOpts: scrollerOpts{pos: pos, at: pos.Current, total: count, page: page, height: opts.height},
			key:          opts.query, ranked: true,
			item: func(row int) int {
				if rows[row].kind != choiceRowOption {
					return -1
				}
				return filtered[rows[row].filteredAt].index
			},
			row: func(origIdx int) int {
				if opts.disableClientFilter {
					return -1 // Other options come with another query.
				}
				return rowOf(origIdx)
			},
			selected: followed, accepts: true, wrap: opts.wrap,
			disabled: disabled, reveal: reveal, onSelect: opts.onSelect,
		}),
		options: opts.options, filtered: filtered, rows: rows,
		hover: hover, setHover: setHover,
		option: option, isCustom: isCustom,
	}
	if opts.hoverMoves {
		w.setHover = func(row int) {
			if row >= 0 {
				w.point(row)
			}
		}
	}
	// openAt highlights a choice given by its index in the options, or the next enabled row. It reports
	// whether there is any.
	w.openAt = func(origIdx int) bool {
		row := nearestEnabled(count, max(0, rowOf(origIdx)), 1, -1, disabled)
		if row >= 0 {
			w.set(startPos(false, row, opts.query))
			w.move(row)
		}
		return row >= 0
	}
	w.navKey = func(ev *KeyEvent, letters bool) bool {
		delta := navKey(ev, count, page, letters)
		switch {
		case ev.Mod != ModNone:
		case ev.Key == KeyLeft:
			delta = -1
		case ev.Key == KeyRight:
			delta = 1
		}
		return w.nav(ev, delta)
	}
	return w
}

var confirmComp = Component(func(c *Ctx, p ConfirmProps) Node {
	th := UseTheme(c)
	words := UseWords(c)
	app := c.app()
	ctl := useControl(c, pushControl, p.ID, p.AutoFocus, p.Disabled)

	val, setVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)

	affirm := p.Affirmative
	if affirm == "" {
		affirm = words.Yes
	}
	neg := p.Negative
	if neg == "" {
		neg = words.No
	}

	choose := func(next bool, submit bool) {
		if p.Disabled {
			return
		}
		if next != val {
			setVal(next)
		}
		if submit && p.OnSubmit != nil {
			p.OnSubmit(next)
		}
	}

	yesRole := p.Role
	if yesRole == RoleDefault {
		yesRole = RolePrimary
	}
	noRole := RolePrimary
	if p.Role != RoleDefault && p.Role != RoleDanger {
		noRole = p.Role
	}

	choiceBtn := func(label string, target bool, activeRole ColorRole) Node {
		active := val == target
		variant := ButtonFlat
		role := RoleDefault
		if active {
			variant = ButtonSolid
			role = activeRole
		}
		return unfocusableButtonComp(unfocusableButtonProps{
			props: ButtonProps{
				Label:    label,
				Variant:  variant,
				Compact:  true,
				Rounded:  RadiusPill,
				Role:     role,
				Disabled: p.Disabled,
				Style:    NewStyle().Pad(XY(2, 0)).Shrink(0),
				OnClick: func() {
					ctl.focus.Focus()
					choose(target, true)
				},
			},
			focus: ctl.focus,
			ring:  active && ctl.ring,
		})
	}

	ctl.props.OnKeyDown = func(ev *KeyEvent) {
		if p.Disabled || ev.Mod.Has(ModAlt) {
			return
		}
		switch {
		case ev.Matches("y") || ev.Matches("Y"):
			choose(true, true)
		case ev.Matches("n") || ev.Matches("N"):
			choose(false, true)
		case (ev.Key == KeyLeft || ev.Key == KeyRight) && ev.Mod == ModNone || ev.Matches("h") || ev.Matches("l"):
			choose(!val, false)
		case ev.Key == KeyTab && ev.Mod == ModNone:
			if app.hasOtherFocusable(ctl.focus.ID) {
				return
			}
			choose(!val, false)
		case pressesControl(ev):
			choose(val, true)
		default:
			return
		}
		ev.consume()
	}

	title, desc := Style{FG: th.FG, Attrs: AttrBold}, Style{FG: th.FGSecondary}
	if p.Disabled {
		title.FG, desc.FG = th.disabledInk(), th.disabledInk()
	}
	st, gap, buttonGap := p.Style, 1, 2
	if p.Inline {
		title.TextWrap, title.FlexShrink, desc.TextWrap = WrapNone, -1, WrapTruncate
		st.FlexDirection, st.AlignItems, st.FlexShrink = FlexRow, AlignCenter, -1
		gap, buttonGap = 2, 1
	} else {
		desc.MinHeight = Cells(0)
		st.FlexDirection = FlexColumn
		if st.Padding == (Edges{}) {
			st.Padding = XY(2, 1)
		}
	}
	if st.Gap == 0 {
		st.Gap = gap
	}

	var parts []Node
	if p.Title != "" {
		parts = append(parts, Text(p.Title, title))
	}
	if p.Description != "" {
		var node Node = Text(p.Description, desc)
		if !p.Inline {
			// A long description gives way before the title and the buttons do.
			node = Col(Props{Style: NewStyle().Clip()}, node)
		}
		parts = append(parts, node)
	}
	parts = append(parts, Row(Props{Style: NewStyle().GapAll(buttonGap).Align(AlignCenter).Shrink(0)},
		choiceBtn(affirm, true, yesRole), choiceBtn(neg, false, noRole)))
	if p.Inline {
		ctl.props.Style = st
		return Box(ctl.props, parts...)
	}
	return Surface(SurfaceProps{
		host:      &ctl.props,
		Elevation: 1,
		Rounded:   RadiusLG,
		Role:      p.Role,
		Focused:   ctl.ring,
		Style:     st,
	}, parts...)
})
