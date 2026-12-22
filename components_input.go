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

	"github.com/rivo/uniseg"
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
	VectorIcon IconName      // Built-in vector icon; renders a standalone icon button when Label, Icon, and children are empty.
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
	Compact        bool   // Renders a 1-row capsule instead of a 3-row button (always active for [ButtonText]).
	ID             string // Focus and element identifier (auto-generated when empty).
	AutoFocus      bool   // Requests focus automatically when mounted.
	Style          Style  // Layout and visual style overrides.

	OnClick  func()     // Called when the button is clicked or activated with Enter or Space.
	OnChange func(bool) // Called with the next checked state when a Toggle button changes.
}

// Button renders an interactive Neo morphonic button (including circular/rounded
// vector icon buttons when VectorIcon is set without a Label or children).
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
		st.Padding = PadXY(1, 0)
	}
	if props.Gap > 0 {
		st.Gap = props.Gap
	} else if st.Gap == 0 {
		st.Gap = 1
	}
	st.NoShrink = true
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
	Password     bool               // Masks each grapheme cluster with MaskRune.
	EchoNone     bool               // Password mode with zero visible mask characters so length is not leaked.
	MaskRune     rune               // Replacement rune used in Password mode (0 defaults to '•').
	CharLimit    int                // Maximum grapheme cluster count (<= 0 means unlimited).
	Suggestions  []string           // Inline autocomplete suggestions matched case-insensitively by prefix.
	Validate     func(string) error // Validates the current value and supplies an error message below the input.
	Error        string             // External validation error override; takes precedence over Validate.
	Disabled     bool               // Disables focus, editing, and submission.
	ReadOnly     bool               // Allows focus and cursor movement while blocking text edits.
	Framed       bool               // Renders a 3-row carved morphonic frame instead of a 1-row capsule well.
	Role         ColorRole          // Semantic accent color role (overridden by [RoleDanger] on validation error).
	Rounded      Radius             // Corner rounding preset ([RadiusAuto] defaults to [RadiusPill] when not Framed).
	ID           string             // Focus and element identifier (auto-generated when empty).
	AutoFocus    bool               // Requests focus automatically when mounted.
	Style        Style              // Layout and visual style overrides.
	OnChange     func(string)       // Called whenever the text value changes.
	OnSubmit     func(string)       // Called with the current value when Enter is pressed.
	OnValidate   func(error)        // Called when validation runs or its error changes.
	OnKeyDown    func(*KeyEvent)    // Called before built-in key handling; call PreventDefault or StopPropagation to skip it.
	OnPaste      func(*PasteEvent)  // Called before built-in paste insertion; call PreventDefault or StopPropagation to skip it.
}

// Input renders a grapheme-aware single-line Neo morphonic text input.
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
	Value           *string                                  // When set, the parent owns the value.
	DefaultValue    string                                   // Initial text value when Value is nil.
	Placeholder     string                                   // Muted hint text shown on the first line when the editor is empty.
	Rows            int                                      // Minimum visible text rows (<= 0 defaults to 3).
	MinRows         int                                      // Minimum visible text rows when auto-growing with MaxRows (<= 0 defaults to max(1, Rows)).
	MaxRows         int                                      // Maximum auto-grown visible text rows when Style.Height is auto (<= 0 disables auto-grow).
	SubmitOnEnter   bool                                     // Submits on bare Enter and inserts newlines on Shift+Enter, Alt+Enter, Ctrl+Enter, and Ctrl+J.
	ShowLineNumbers bool                                     // Renders a 1-based line-number gutter on the left.
	SoftWrap        bool                                     // Visually wrap long lines at available width while preserving logical '\n' lines.
	CharLimit       int                                      // Maximum total grapheme cluster count including newlines (<= 0 means unlimited).
	MaxLines        int                                      // Maximum logical line count (<= 0 means unlimited).
	ExternalEditor  bool                                     // Enable Ctrl+G (and Ctrl+X without selection) to edit in $VISUAL/$EDITOR.
	Disabled        bool                                     // Disables focus, editing, selection, and submission.
	ReadOnly        bool                                     // Allows focus, scrolling, and copying while blocking edits.
	Role            ColorRole                                // Semantic accent color role for the editor surface.
	ID              string                                   // Focus and element identifier (auto-generated when empty).
	AutoFocus       bool                                     // Requests focus automatically when mounted.
	Style           Style                                    // Layout and visual style overrides.
	Highlights      func(line int, text string) []StyleRange // Optional byte-range highlights per logical line, painted beneath selection.
	HandleRef       *Ref[*TextAreaHandle]                    // Populated with live imperative editing methods while mounted.
	OnChange        func(string)                             // Called whenever the text content changes.
	OnSubmit        func(string)                             // Called with the current text on submission (Ctrl+Enter or Alt+Enter by default, or Enter when SubmitOnEnter is true).
	OnKeyDown       func(*KeyEvent)                          // Called before built-in key handling; call PreventDefault or StopPropagation to skip it.
	OnPaste         func(*PasteEvent)                        // Called before built-in paste insertion; call PreventDefault or StopPropagation to skip it.
	OnCaretChange   func(TextCaret)                          // Called whenever the caret logical or screen position changes.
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
	Keywords    []string // Extra search terms matched during client-side filtering.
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

// RadioGroup renders an interactive Neo morphonic radio group with arrow-key & click selection.
func RadioGroup[T comparable](props RadioGroupProps[T]) *Element {
	return genericComponent("RadioGroup", props, func(c *Ctx, p RadioGroupProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})

		curVal, setCurVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)

		selectVal := func(v T) {
			if p.Disabled {
				return
			}
			setCurVal(v)
		}

		move := func(delta int) {
			if p.Disabled || len(p.Options) == 0 {
				return
			}
			curIdx := -1
			if delta < 0 {
				curIdx = 0
			}
			for i, o := range p.Options {
				if o.Value == curVal {
					curIdx = i
					break
				}
			}
			for step := 1; step <= len(p.Options); step++ {
				idx := ((curIdx+delta*step)%len(p.Options) + len(p.Options)) % len(p.Options)
				if !p.Options[idx].Disabled {
					selectVal(p.Options[idx].Value)
					return
				}
			}
		}

		hover, setHover := UseState(c, -1)
		accent := th.accentOr(p.Role, th.Primary)
		items := make([]Node, 0, len(p.Options))
		labelWidth := 0
		if p.Horizontal {
			for _, o := range p.Options {
				labelWidth = max(labelWidth, StringWidth(o.Label))
			}
		}
		for i, o := range p.Options {
			selected, disabled := o.Value == curVal, p.Disabled || o.Disabled
			focused := selected && focus.Visible && !disabled
			fg, bg := th.FGSecondary, th.BGInset
			var attrs TextAttr
			if hover == i && !disabled {
				bg, fg = th.BGTinted, th.FG
			}
			if selected {
				attrs = AttrBold
				fg, bg = accent, Mix(th.BGSecondary, accent, .16)
				if focused && p.Horizontal {
					fg, bg = contrastInk(accent), accent
				}
			}
			if disabled {
				fg, bg = th.FGDisabled, th.BGInset
			}
			label := Text(o.Label, Style{FG: fg, Attrs: attrs, TextWrap: WrapTruncate})
			st := NewStyle().Row().H(1).Align(AlignCenter).Clip()
			if !disabled {
				st.MouseShape = MouseShapePointer
			}
			item := SurfaceProps{Style: st, Borderless: true,
				OnMouseEnter: func(*MouseEvent) {
					if !disabled {
						setHover(i)
					}
				},
				OnMouseLeave: func(*MouseEvent) { setHover(-1) },
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					if !disabled {
						focus.Focus()
						selectVal(o.Value)
					}
				},
			}
			var orb Node
			if p.Horizontal {
				item.Style = st.Grow(1).Basis(Cells(labelWidth+6)).Justify(JustifyCenter).PadXY(2, 0).BGColor(bg)
				item.Rounded = RadiusPill
			} else {
				// The orb's raster is wider than one cell, so it takes the gap
				// before the label as well.
				item.Style = st
				orb = graphic(radioGraphic{Checked: selected, Focused: focused, Disabled: disabled, Role: p.Role}, Props{Style: NewStyle().W(2).H(1).Fixed()})
			}
			items = append(items, Surface(item, orb, label).Key(strconv.Itoa(i)))
		}

		st := p.Style
		if p.Horizontal {
			st.FlexDirection = FlexRow
			st.FlexWrap = Wrap
			if st.Gap == 0 && st.ColGap == 0 {
				st.ColGap = 1
			}
		} else {
			st.FlexDirection = FlexColumn
			if st.Gap == 0 {
				st.Gap = 1
			}
		}
		st.NoShrink = true

		return Box(Props{
			ID:        focus.ID,
			Focusable: !p.Disabled,
			AutoFocus: !p.Disabled && p.AutoFocus,
			Style:     st,
			OnKeyDown: func(ev *KeyEvent) {
				if ev.Mod != ModNone {
					return
				}
				switch ev.Key {
				case KeyUp, KeyLeft:
					ev.StopPropagation()
					ev.PreventDefault()
					move(-1)
				case KeyDown, KeyRight:
					ev.StopPropagation()
					ev.PreventDefault()
					move(+1)
				}
			},
		}, items...)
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
	AllowCustom         bool                              // Shows a selectable custom entry row when the filter query does not match any option label exactly.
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
	OnChange            func(T)                           // Called with the selected value when an option is chosen.
}

// Select renders a tactile Neo dropdown trigger and floating [Portal] menu.
func Select[T comparable](props SelectProps[T]) *Element {
	return genericComponent("Select", props, func(c *Ctx, p SelectProps[T]) Node {
		th := UseTheme(c)
		win := UseWindowSize(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})
		measureRef, trigRect := UseMeasure(c)

		open, setOpen := UseState(c, false)
		hovered, setHovered := UseState(c, false)
		allowEmptyMenu := p.Loading || p.AllowCustom || p.OnFilterChange != nil
		filterEnabled := p.Filterable || p.FilterQuery != nil
		fb := useFilterBar(c, filterBarOpts{
			Enabled:     filterEnabled,
			Interactive: p.Filterable,
			ParentID:    focus.ID,
			ParentFocus: focus.Focused,
			FocusParent: focus.Focus,
			Query:       p.FilterQuery,
			OnChange:    p.OnFilterChange,
		})
		if open && (!fb.hasFocus || p.Disabled || (len(p.Options) == 0 && !allowEmptyMenu)) {
			open = false
			setOpen(false)
			fb.close(p.FilterQuery == nil, false)
		}
		curVal, setCurVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
		spinTick := usePhase(c, open && p.Loading && th.Animations, 80*time.Millisecond, len(spinnerFrames))

		customQuery := customChoiceQuery(p.Options, fb.query, p.AllowCustom, p.Filterable, p.Disabled)
		customLabel := ""
		if customQuery != "" {
			customLabel = "+ Use \"" + customQuery + "\""
		}

		activeLabel := p.Placeholder
		if activeLabel == "" {
			activeLabel = "Select…"
		}
		hasMatch := false
		matchIdx := 0
		maxOptW := 0
		for i, o := range p.Options {
			w := StringWidth(o.Label)
			if o.Description != "" {
				w += 1 + StringWidth(o.Description)
			}
			if o.Badge != "" {
				w += 1 + StringWidth(o.Badge)
			}
			if w > maxOptW {
				maxOptW = w
			}
			if o.Group != "" {
				if gw := StringWidth(o.Group); gw > maxOptW {
					maxOptW = gw
				}
			}
			if o.Value == curVal {
				activeLabel = o.Label
				hasMatch = true
				matchIdx = i
			}
		}
		if customLabel != "" {
			if w := StringWidth(customLabel); w > maxOptW {
				maxOptW = w
			}
		}

		filterRows := 0
		if p.Filterable {
			filterRows = 1
		}
		var menu Rect
		cw := useChoiceWindow(c, choiceWindowOpts[T]{
			options:             p.Options,
			query:               fb.query,
			filterable:          filterEnabled,
			disableClientFilter: p.DisableClientFilter,
			customQuery:         customQuery,
			active:              open,
			revealOnClamp:       true,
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
		show := func() {
			if len(p.Options) == 0 && !allowEmptyMenu {
				return
			}
			openFiltered := cw.filtered
			openRows := cw.rows
			if p.FilterQuery == nil && fb.query != "" {
				fb.setQuery("")
				openFiltered = filterChoices(p.Options, "", filterEnabled, p.DisableClientFilter)
				openRows = buildChoiceRows(p.Options, openFiltered, "")
			}
			targetRow := 0
			if hasMatch {
				for idx, row := range openRows {
					if row.kind == choiceRowOption && openFiltered[row.filteredAt].origIdx == matchIdx {
						targetRow = idx
						break
					}
				}
			}
			rowDisabled := func(i int) bool {
				row := openRows[i]
				switch row.kind {
				case choiceRowGroup:
					return true
				case choiceRowCustom:
					return false
				default:
					return p.Options[openFiltered[row.filteredAt].origIdx].Disabled
				}
			}
			i := nearestEnabled(len(openRows), targetRow, 1, -1, rowDisabled)
			if i < 0 {
				if !allowEmptyMenu {
					return
				}
				cw.setHiIdx(0)
				cw.setTop(0)
			} else {
				nextTop := windowReveal(0, i, cw.page, len(openRows))
				if cw.page > 1 && nextTop == i && i > 0 && openRows[i-1].kind == choiceRowGroup {
					nextTop = i - 1
				}
				cw.setHiIdx(i)
				cw.setTop(nextTop)
			}
			setOpen(true)
			if p.Filterable {
				fb.open()
			}
		}

		commitRow := func(visIdx int) {
			if visIdx < 0 || visIdx >= len(cw.rows) {
				return
			}
			row := cw.rows[visIdx]
			switch row.kind {
			case choiceRowCustom:
				q := customQuery
				if q == "" {
					return
				}
				closeMenu()
				if p.OnCustom != nil {
					p.OnCustom(q)
				}
			case choiceRowOption:
				origIdx := cw.filtered[row.filteredAt].origIdx
				if p.Options[origIdx].Disabled {
					return
				}
				closeMenu()
				setCurVal(p.Options[origIdx].Value)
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
				st.Padding = PadXY(2, 0)
			} else {
				st.Padding = PadXY(1, 0)
			}
		}
		if compact && !st.BG.IsSet() {
			st.BG = Mix(th.BGInset, th.BGSecondary, .42)
			if hovered && !p.Disabled {
				st.BG = Mix(th.BGInset, th.BGSecondary, .72)
			}
		}
		st.FlexDirection = FlexRow
		st.JustifyContent = JustifySpaceBetween
		st.AlignItems = AlignCenter
		st.Gap = 1
		st.Overflow = OverflowHidden

		lblFG := th.FG
		if !hasMatch {
			lblFG = th.FGSecondary
		}
		if p.Disabled {
			lblFG = th.FGDisabled
		} else {
			st.MouseShape = MouseShapePointer
		}
		arrowFG := th.accentOr(p.Role, th.Primary)
		if p.Disabled {
			arrowFG = th.FGDisabled
		}
		arrow := "▾"
		if open {
			arrow = "▴"
		}

		var popup Node
		if open && (len(p.Options) > 0 || allowEmptyMenu) {
			end := min(cw.count, cw.top+cw.page)
			optNodes := make([]Node, 0, filterRows+1+max(1, end-cw.top))
			if p.Filterable {
				ph := p.FilterPlaceholder
				if ph == "" {
					ph = "Filter…"
				}
				optNodes = append(optNodes, fb.render(th, filterBarView{
					Key:         "sel-filter",
					Prefix:      "/",
					Placeholder: ph,
					AlwaysShow:  true,
					OnNavKey:    func(ev *KeyEvent) { cw.handleNavKey(ev, false) },
					OnSubmit:    func(string) { commitRow(cw.hiIdx) },
					OnEscape: func() {
						if fb.query != "" {
							fb.setQuery("")
							cw.reset()
						} else {
							closeMenu()
						}
					},
					OnTab: func(ev *KeyEvent) {
						ev.StopPropagation()
						ev.PreventDefault()
						closeMenu()
					},
				}))
			}
			if p.Loading {
				optNodes = append(optNodes, Text(spinnerFrames[spinTick]+" Loading…", NewStyle().FGColor(th.FGSecondary).PadXY(1, 0).H(1).WPct(100).Truncate().Fixed()).Key("sel-loading"))
			}
			if cw.count == 0 {
				if !p.Loading {
					optNodes = append(optNodes, Text("No matches", NewStyle().FGColor(th.FGSecondary).PadXY(1, 0).H(1).Fixed()).Key("sel-empty"))
				}
			} else {
				for idx := cw.top; idx < end; idx++ {
					row := cw.rows[idx]
					rowIdx := idx
					switch row.kind {
					case choiceRowGroup:
						optNodes = append(optNodes, Text(row.group, NewStyle().FGColor(th.FGSecondary).Bold().PadXY(1, 0).H(1).WPct(100).Truncate().Fixed()).Key(fmt.Sprintf("sel-grp-%d", idx)))
					case choiceRowCustom:
						isHi := idx == cw.hiIdx
						fg := th.Primary
						bg := NoColor
						var attrs TextAttr
						if isHi {
							bg = th.FGHighlightBG
							attrs |= AttrBold
						}
						optNodes = append(optNodes, Row(Props{
							Style: Style{
								Width:      Pct(100),
								Height:     Cells(1),
								Padding:    PadXY(1, 0),
								BG:         bg,
								AlignItems: AlignCenter,
								Overflow:   OverflowHidden,
								MouseShape: MouseShapePointer,
								NoShrink:   true,
							},
							OnMouseEnter: func(*MouseEvent) {
								cw.setHiIdx(rowIdx)
							},
							OnClick: func(ev *MouseEvent) {
								ev.StopPropagation()
								commitRow(rowIdx)
							},
						}, Text(customLabel, Style{FG: fg, Attrs: attrs, TextWrap: WrapTruncate})).Key("sel-custom"))
					case choiceRowOption:
						fc := cw.filtered[row.filteredAt]
						o := p.Options[fc.origIdx]
						isHi := idx == cw.hiIdx
						isSel := hasMatch && o.Value == curVal
						fg := th.FG
						bg := NoColor
						var attrs TextAttr
						if o.Disabled {
							fg = th.disabledInk()
							attrs |= AttrDim
						} else if isHi {
							fg = th.Primary
							bg = th.FGHighlightBG
							attrs |= AttrBold
						} else if isSel {
							attrs |= AttrBold
						}
						var rowChildren []Node
						if p.RenderOption != nil {
							rowChildren = []Node{p.RenderOption(o, OptionState{
								Selected:    isSel,
								Highlighted: isHi,
								Disabled:    o.Disabled,
							})}
						} else {
							prefix := "  "
							if isSel {
								prefix = "✓ "
							}
							rowChildren = choiceLabelParts(&th, prefix, o, fc.positions, fg, attrs, o.Disabled, isHi, false)
						}
						rowGap := 0
						if len(rowChildren) > 1 {
							rowGap = 1
						}
						optNodes = append(optNodes, Row(Props{
							Style: Style{
								Width:      Pct(100),
								Height:     Cells(1),
								Padding:    PadXY(1, 0),
								Gap:        rowGap,
								BG:         bg,
								AlignItems: AlignCenter,
								Overflow:   OverflowHidden,
								NoShrink:   true,
							},
							OnMouseEnter: func(*MouseEvent) {
								if !o.Disabled {
									cw.setHiIdx(rowIdx)
								}
							},
							OnClick: func(ev *MouseEvent) {
								ev.StopPropagation()
								commitRow(rowIdx)
							},
						}, rowChildren...).Key(fmt.Sprintf("sel-%d", fc.origIdx)))
					}
				}
			}

			level := overlayLevel(c, zLayerSelect)
			popup = PortalWith(PortalProps{
				ZIndex:    level,
				FocusTrap: p.Filterable && level > zLayerSelect,
			},
				Box(Props{
					Style: NewStyle().WPct(100).HPct(100),
					OnWheel: wheelRows(func(delta int) {
						if cw.count == 0 {
							return
						}
						i := max(0, min(cw.count-1, cw.hiIdx+delta))
						dir := 1
						if delta < 0 {
							dir = -1
						}
						cw.reveal(cw.next(i, dir))
					}),
					OnClick: func(ev *MouseEvent) {
						ev.StopPropagation()
						closeMenu()
					},
				},
					Surface(SurfaceProps{
						Elevation: 3,
						Opaque:    true,
						Rounded:   RadiusLG,
						Style:     anchoredStyle(menu).Col().Clip(),
						OnClick:   stopClick,
					}, optNodes...),
				),
			)
		}

		return Surface(SurfaceProps{
			ID:        focus.ID,
			Ref:       measureRef,
			Focusable: !p.Disabled,
			AutoFocus: !p.Disabled && p.AutoFocus,
			Elevation: -2,
			Pressed:   open,
			Active:    -2,
			IsActive:  open,
			Hovered:   hovered && !p.Disabled,
			Focused:   focus.Visible && !p.Disabled,
			Role:      p.Role,
			Style:     st,
			OnMouseEnter: func(*MouseEvent) {
				setHovered(true)
			},
			OnMouseLeave: func(*MouseEvent) {
				setHovered(false)
			},
			OnClick: func(ev *MouseEvent) {
				if p.Disabled {
					return
				}
				ev.StopPropagation()
				focus.Focus()
				if open {
					closeMenu()
				} else {
					show()
				}
			},
			OnKeyDown: func(ev *KeyEvent) {
				if p.Disabled || ev.Mod.Has(ModAlt) {
					return
				}
				if !open {
					if ev.Mod == ModNone && (ev.Key == KeyEnter || ev.Key == KeySpace || ev.Key == KeyDown) {
						ev.StopPropagation()
						ev.PreventDefault()
						show()
					}
					return
				}
				if cw.handleNavKey(ev, false) {
					return
				}
				switch {
				case ev.Key == KeyEscape && ev.Mod == ModNone:
					closeMenu()
				case ev.Key == KeyTab || ev.Key == KeyBackTab:
					closeMenu()
					if !p.Filterable {
						return
					}
				case ev.Key == KeyEnter && ev.Mod == ModNone:
					commitRow(cw.hiIdx)
				case ev.Key == KeySpace && ev.Mod == ModNone && !p.Filterable:
					commitRow(cw.hiIdx)
				default:
					return
				}
				ev.StopPropagation()
				ev.PreventDefault()
			},
		},
			Text(activeLabel, Style{FG: lblFG, TextWrap: WrapTruncate, FlexGrow: 1}),
			Text(arrow, NewStyle().FGColor(arrowFG).NoWrapText().Fixed()),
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
	AllowCustom         bool                              // Shows a selectable custom entry row when the filter query does not match any option label exactly.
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
// keyboard navigation, mouse click/wheel scrolling, and selection limits.
func MultiSelect[T comparable](props MultiSelectProps[T]) *Element {
	return genericComponent("MultiSelect", props, func(c *Ctx, p MultiSelectProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})
		measureRef, bodyRect := UseMeasure(c)

		selected, setSelected := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
		hover, setHover := UseState(c, -1)
		filterActive := p.Filterable && !p.Disabled
		filterEnabled := filterActive || (p.FilterQuery != nil && !p.Disabled)
		fb := useFilterBar(c, filterBarOpts{
			Enabled:     filterEnabled,
			Interactive: filterActive,
			ParentID:    focus.ID,
			ParentFocus: focus.Focused,
			FocusParent: focus.Focus,
			Query:       p.FilterQuery,
			OnChange:    p.OnFilterChange,
		})
		spinTick := usePhase(c, p.Loading && th.Animations, 80*time.Millisecond, len(spinnerFrames))

		customQuery := customChoiceQuery(p.Options, fb.query, p.AllowCustom, p.Filterable, p.Disabled)
		customLabel := ""
		if customQuery != "" {
			customLabel = "+ Use \"" + customQuery + "\""
		}

		cw := useChoiceWindow(c, choiceWindowOpts[T]{
			options:             p.Options,
			query:               fb.query,
			filterable:          filterEnabled,
			disableClientFilter: p.DisableClientFilter,
			customQuery:         customQuery,
			active:              true,
			revealOnClamp:       false,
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
			visRows = min(8, max(1, cw.count))
		}

		toggleValue := func(v T) {
			if p.Disabled {
				return
			}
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
				o := p.Options[fc.origIdx]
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
						o := p.Options[fc.origIdx]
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
				o := p.Options[fc.origIdx]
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

		commitCustom := func() {
			if p.Disabled || customQuery == "" {
				return
			}
			q := customQuery
			fb.close(p.FilterQuery == nil, true)
			if p.OnCustom != nil {
				p.OnCustom(q)
			}
		}

		var filterBar Node
		filterRows := 0
		if filterActive {
			filterRows = 1
			countText := ""
			countFG := th.FGSecondary
			switch {
			case p.Limit > 0:
				countText = fmt.Sprintf("%d/%d", len(selected), p.Limit)
			case p.MinSelect > 0 && len(selected) < p.MinSelect:
				countText = fmt.Sprintf("%d/%d min", len(selected), p.MinSelect)
				countFG = th.Warning
			case len(selected) > 0:
				countText = fmt.Sprintf("%d selected", len(selected))
			}
			var countNode Node
			if countText != "" {
				countNode = Text(countText, NewStyle().FGColor(countFG).NoWrapText().Fixed())
			}
			filterBar = fb.render(th, filterBarView{
				Key:         "ms-filter",
				Prefix:      "/",
				Placeholder: "Filter…",
				IdleHint:    "Type or / to filter…",
				AlwaysShow:  true,
				Trailing:    countNode,
				OnNavKey:    func(ev *KeyEvent) { cw.handleNavKey(ev, false) },
				OnSubmit: func(string) {
					if cw.isCustom(cw.hiIdx) {
						commitCustom()
						return
					}
					fb.close(false, true)
				},
			})
		}

		var loadingBar Node
		loadingRows := 0
		if p.Loading && cw.count > 0 {
			loadingRows = 1
			loadingBar = Text(spinnerFrames[spinTick]+" Loading…", NewStyle().FGColor(th.FGSecondary).PadXY(1, 0).H(1).WPct(100).Truncate().Fixed()).Key("ms-loading")
		}

		end := min(cw.count, cw.top+cw.page)
		rowNodes := make([]Node, 0, max(1, end-cw.top))
		if cw.count == 0 {
			if p.Loading {
				rowNodes = append(rowNodes, Text(spinnerFrames[spinTick]+" Loading…", NewStyle().FGColor(th.FGSecondary).PadXY(1, 0).H(1).WPct(100).Truncate().Fixed()).Key("ms-loading"))
			} else {
				rowNodes = append(rowNodes, Text("No matches", NewStyle().FGColor(th.FGSecondary).PadXY(1, 0).H(1).Fixed()).Key("ms-empty"))
			}
		} else {
			for idx := cw.top; idx < end; idx++ {
				row := cw.rows[idx]
				rowIdx := idx
				switch row.kind {
				case choiceRowGroup:
					rowNodes = append(rowNodes, Text(row.group, NewStyle().FGColor(th.FGSecondary).Bold().PadXY(1, 0).H(1).WPct(100).Truncate().Fixed()).Key(fmt.Sprintf("ms-grp-%d", idx)))
				case choiceRowCustom:
					isHi := idx == cw.hiIdx
					fg := th.Primary
					bg := NoColor
					var attrs TextAttr
					if isHi && fb.hasFocus {
						bg = th.FGHighlightBG
						attrs |= AttrBold
					} else if isHi {
						bg = th.BGTinted
					} else if idx == hover {
						bg = th.BGSecondaryHover
					}
					rowNodes = append(rowNodes, Row(Props{
						Style: Style{
							Width:      Pct(100),
							Height:     Cells(1),
							Padding:    PadXY(1, 0),
							Gap:        1,
							BG:         bg,
							AlignItems: AlignCenter,
							Overflow:   OverflowHidden,
							MouseShape: MouseShapePointer,
							NoShrink:   true,
						},
						OnMouseEnter: func(*MouseEvent) {
							setHover(rowIdx)
						},
						OnMouseLeave: func(*MouseEvent) {
							setHover(-1)
						},
						OnClick: func(ev *MouseEvent) {
							ev.StopPropagation()
							focus.Focus()
							cw.setHiIdx(rowIdx)
							commitCustom()
						},
					}, Text(customLabel, Style{FG: fg, Attrs: attrs, TextWrap: WrapTruncate, FlexGrow: 1})).Key("ms-custom"))
				case choiceRowOption:
					fc := cw.filtered[row.filteredAt]
					o := p.Options[fc.origIdx]
					checked := slices.Contains(selected, o.Value)
					isHi := idx == cw.hiIdx
					rowDisabled := p.Disabled || o.Disabled
					atLimit := !checked && p.Limit > 0 && len(selected) >= p.Limit

					fg := th.FG
					bg := NoColor
					var attrs TextAttr
					if rowDisabled {
						fg = th.disabledInk()
						attrs |= AttrDim
					} else if isHi && fb.hasFocus {
						fg = th.Primary
						bg = th.FGHighlightBG
						attrs |= AttrBold
					} else if isHi {
						bg = th.BGTinted
					} else if idx == hover {
						bg = th.BGSecondaryHover
					} else if checked {
						attrs |= AttrBold
					}
					if atLimit && !rowDisabled {
						attrs |= AttrDim
					}

					var rowChildren []Node
					if p.RenderOption != nil {
						rowChildren = []Node{p.RenderOption(o, OptionState{
							Selected:    checked,
							Highlighted: isHi || idx == hover,
							Disabled:    rowDisabled || atLimit,
						})}
					} else {
						boxNode := graphic(checkboxGraphic{
							Checked:  checked,
							Focused:  isHi && focus.Visible && !rowDisabled,
							Disabled: rowDisabled || atLimit,
							Role:     p.Role,
						}, Props{Style: NewStyle().W(3).H(1).Fixed()})
						rowChildren = append([]Node{boxNode}, choiceLabelParts(&th, "", o, fc.positions, fg, attrs, rowDisabled || atLimit, isHi && fb.hasFocus, true)...)
					}

					cursor := MouseShapePointer
					if rowDisabled || atLimit {
						cursor = MouseShapeAuto
					}
					rowNodes = append(rowNodes, Row(Props{
						Style: Style{
							Width:      Pct(100),
							Height:     Cells(1),
							Padding:    PadXY(1, 0),
							Gap:        1,
							BG:         bg,
							AlignItems: AlignCenter,
							Overflow:   OverflowHidden,
							MouseShape: cursor,
							NoShrink:   true,
						},
						OnMouseEnter: func(*MouseEvent) {
							if !rowDisabled {
								setHover(rowIdx)
							}
						},
						OnMouseLeave: func(*MouseEvent) {
							setHover(-1)
						},
						OnClick: func(ev *MouseEvent) {
							if rowDisabled {
								return
							}
							ev.StopPropagation()
							focus.Focus()
							cw.setHiIdx(rowIdx)
							toggleValue(o.Value)
						},
					}, rowChildren...).Key(fmt.Sprintf("ms-%d", fc.origIdx)))
				}
			}
		}

		bar := useScrollbar(c, bodyRect.H, cw.page, cw.count, cw.top, func(nextTop int) {
			cw.setTop(max(0, min(max(0, cw.count-cw.page), nextTop)))
		})

		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Pct(100)
		}
		if st.Height.IsAuto() {
			st.Height = Cells(visRows + filterRows + loadingRows + 2 + st.Padding.Vertical())
		}
		st.FlexDirection = FlexColumn

		return Surface(SurfaceProps{
			ID:        focus.ID,
			Focusable: !p.Disabled,
			AutoFocus: !p.Disabled && p.AutoFocus,
			Elevation: -2,
			Role:      p.Role,
			Focused:   fb.hasFocus && !p.Disabled,
			Style:     st,
			OnKeyDown: func(ev *KeyEvent) {
				if p.Disabled || fb.editing {
					return
				}
				if cw.handleNavKey(ev, !p.Filterable) {
					return
				}
				switch {
				case ev.Key == KeySpace && ev.Mod == ModNone:
					if cw.isCustom(cw.hiIdx) {
						commitCustom()
					} else if cw.hiIdx >= 0 && cw.hiIdx < len(cw.rows) && cw.rows[cw.hiIdx].kind == choiceRowOption {
						o := p.Options[cw.filtered[cw.rows[cw.hiIdx].filteredAt].origIdx]
						if !o.Disabled {
							toggleValue(o.Value)
						}
					}
				case ev.Key == KeyEnter && ev.Mod == ModNone:
					if cw.isCustom(cw.hiIdx) {
						commitCustom()
					} else {
						submit()
					}
				case ev.Matches("alt+a"):
					toggleAll()
				case p.Filterable && fb.handleKey(ev):
					return
				case p.Filterable && ev.Key == KeyBackspace && ev.Mod == ModNone && fb.query != "":
					cl := splitGraphemes(fb.query)
					fb.openWith(strings.Join(cl[:max(0, len(cl)-1)], ""))
				case p.Filterable && ev.Key == KeyRune && ev.Mod&^ModShift == 0 && ev.Rune != 0 && !unicode.IsControl(ev.Rune):
					fb.openWith(fb.query + string(ev.Rune))
				default:
					return
				}
				ev.StopPropagation()
				ev.PreventDefault()
			},
		},
			filterBar,
			loadingBar,
			Row(Props{
				Ref:   measureRef,
				Style: NewStyle().WPct(100).Grow(1).Clip(),
				OnWheel: wheelRows(func(delta int) {
					cw.setTop(max(0, min(max(0, cw.count-cw.page), cw.top+delta)))
				}),
			},
				Col(Props{Style: NewStyle().Grow(1).HPct(100).Clip()}, rowNodes...),
				bar,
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

func usePressFlash(c *Ctx, animated bool) (bool, func()) {
	app := UseApp(c)
	pressedFlash, setPressedFlash := UseState(c, false)
	flashStop := UseRef(c, (Cleanup)(nil))
	UseEffect(c, func() Cleanup {
		return func() {
			if flashStop.Current != nil {
				flashStop.Current()
			}
		}
	}, OnMount)
	flash := func() {
		if flashStop.Current != nil {
			flashStop.Current()
		}
		setPressedFlash(true)
		if clk := app.Clock(); clk != nil && animated {
			flashStop.Current = clk.AfterFunc(120*time.Millisecond, func() {
				setPressedFlash(false)
			})
		} else {
			setPressedFlash(false)
		}
	}
	return pressedFlash, flash
}

type unfocusableButtonProps struct {
	props   ButtonProps
	focused bool
}

var buttonComp = Component(func(c *Ctx, p ButtonProps) Node {
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})
	return renderButton(c, p, focus.ID, focus.Visible, !p.Disabled)
})

var unfocusableButtonComp = Component(func(c *Ctx, cfg unfocusableButtonProps) Node {
	return renderButton(c, cfg.props, "", cfg.focused, false)
})

func renderButton(c *Ctx, p ButtonProps, focusID string, focusVisible, focusable bool) Node {
	th := UseTheme(c)
	hovered, setHovered := UseState(c, false)
	mouseDown, setMouseDown := UseState(c, false)
	pressedFlash, triggerFlash := usePressFlash(c, th.Animations)
	checkedState, setCheckedState := useControlValue(c, p.Checked, p.DefaultChecked, p.OnChange)

	vectorOnly := p.VectorIcon != IconNone && p.Icon == "" && p.Label == "" && len(c.Children()) == 0 && !p.Loading && !p.Toggle
	wantWave := !vectorOnly && (p.Pulse || p.Coalesce) && !p.Disabled && th.Animations
	waveStep := usePhase(c, wantWave, buttonWaveTick, buttonWaveSteps)
	spinTick := usePhase(c, p.Loading && th.Animations, 80*time.Millisecond, len(spinnerFrames))

	trigger := func() {
		if p.Disabled || p.Loading {
			return
		}
		triggerFlash()
		if p.Toggle {
			setCheckedState(!checkedState)
		}
		if p.OnClick != nil {
			p.OnClick()
		}
	}

	tabIndex := 0
	if !focusable {
		tabIndex = -1
	}

	if vectorOnly {
		st := p.Style
		if st.Width.IsAuto() {
			if p.Variant == ButtonText {
				st.Width = Cells(2)
			} else {
				st.Width = Cells(3)
			}
		}
		if st.Height.IsAuto() {
			if p.Variant == ButtonText {
				st.Height = Cells(1)
			} else {
				st.Height = Cells(2)
			}
		}
		st.NoShrink = true
		if !p.Disabled {
			st.MouseShape = MouseShapePointer
		}
		rad := p.Rounded
		if rad == RadiusAuto {
			rad = RadiusPill
		}
		role := p.Role
		if p.Variant == ButtonSolid && role == RoleDefault {
			role = RolePrimary
		}
		customBG := st.BG
		hostStyle := st
		hostStyle.BG = NoColor
		return graphic(iconButtonGraphic{
			Icon:       p.VectorIcon,
			Variant:    p.Variant,
			Rounded:    rad,
			Role:       role,
			HoverRole:  p.HoverRole,
			Borderless: p.Borderless || p.Variant == ButtonText,
			Shadow:     p.Shadow,
			Disabled:   p.Disabled,
			Hovered:    hovered && !p.Disabled,
			Focused:    focusVisible && !p.Disabled,
			Pressed:    !p.Disabled && (mouseDown || pressedFlash),
			CustomFG:   st.FG,
			CustomBG:   customBG,
		}, Props{
			ID:        focusID,
			Focusable: focusable,
			AutoFocus: focusable && p.AutoFocus,
			TabIndex:  tabIndex,
			Style:     hostStyle,
			OnMouseEnter: func(*MouseEvent) {
				if !p.Disabled {
					setHovered(true)
				}
			},
			OnMouseLeave: func(*MouseEvent) {
				setHovered(false)
				setMouseDown(false)
			},
			OnMouseDown: func(ev *MouseEvent) {
				if ev.Button == MouseLeft && !p.Disabled {
					ev.StopPropagation()
					setMouseDown(true)
				}
			},
			OnMouseUp: func(ev *MouseEvent) {
				if ev.Button == MouseLeft {
					setMouseDown(false)
				}
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				trigger()
			},
			OnKeyDown: func(ev *KeyEvent) {
				if (ev.Key == KeyEnter || ev.Key == KeySpace) && ev.Mod == ModNone {
					ev.StopPropagation()
					ev.PreventDefault()
					trigger()
				}
			},
		})
	}

	variant := p.Variant
	solid := variant == ButtonSolid
	filled := variant == ButtonFilled
	baseElev, hoverDelta, activeElev := p.Elevation, p.Hover, p.Active
	borderless := p.Borderless || variant == ButtonText
	switch variant {
	case ButtonText, ButtonFlat:
		baseElev = 0
	case ButtonRaised:
		if baseElev == 0 {
			baseElev = 2
		}
		if hoverDelta == 0 {
			hoverDelta = 1
		}
		if activeElev == 0 {
			activeElev = -1
		}
	default:
		if baseElev == 0 {
			baseElev = 2
		}
	}
	if activeElev == 0 {
		activeElev = -2
	}

	isToggled := p.Toggle && checkedState
	isPressed := !p.Disabled && (pressedFlash || isToggled)
	lifted := !p.Disabled && (hovered || focusVisible)

	if isToggled && baseElev >= 0 {
		baseElev = -2
		hoverDelta = 0
	}

	st := p.Style
	if !p.Disabled && !p.Loading {
		st.MouseShape = MouseShapePointer
	}
	if variant == ButtonText && st.AlignSelf == AlignAuto {
		st.AlignSelf = AlignCenter
	}
	if solid && p.Role == RoleDefault {
		p.Role = RolePrimary
	}
	if variant == ButtonText && !st.BG.IsSet() {
		accent := th.accentOr(p.Role, th.Primary)
		if isPressed {
			st.BG = Mix(th.BGSecondary, accent, .22)
		} else if (hovered || focusVisible) && !p.Disabled {
			st.BG = Mix(th.BGSecondary, accent, .12)
		}
	}
	if p.Disabled {
		st.FG = th.FGDisabled.BlendOver(th.BGSecondary)
		if !borderless {
			st.BG = th.BGSecondary
		}
	} else if p.HoverRole != RoleDefault && (lifted || isPressed) {
		st.FG = th.RoleColor(p.HoverRole)
	} else if variant == ButtonText && focusVisible && !isPressed {
		st.FG = th.accentOr(p.Role, th.FGHighlight)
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
			if p.Role == RoleDefault && (lifted || isPressed) {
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
			if isPressed {
				amount += .09
			}
			st.BG = Mix(th.BGSecondary, accent, amount)
		}
	}
	var attrs TextAttr
	if solid || isToggled || focusVisible {
		attrs = AttrBold
	}

	icon := p.Icon
	if p.Loading {
		icon = spinnerFrames[spinTick]
	}
	var parts []Node
	if icon != "" {
		parts = append(parts, Text(icon, Style{Attrs: attrs, TextWrap: WrapNone, NoShrink: true}))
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
		}, Props{Style: NewStyle().W(2).H(1).Fixed()}))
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
	compact := p.Compact || variant == ButtonText || th.Density == DensityCompact
	if st.Height.IsAuto() {
		if compact {
			st.Height = Cells(1)
		} else {
			st.Height = Cells(3)
		}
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
		st.Padding = PadXY(pad, 0)
	}

	wave := 0.0
	if wantWave {
		wave = float64(waveStep+1) / float64(buttonWaveSteps)
	}

	return Surface(SurfaceProps{
		ID:           focusID,
		Focusable:    focusable,
		AutoFocus:    focusable && p.AutoFocus,
		TabIndex:     tabIndex,
		Elevation:    baseElev,
		Hover:        hoverDelta,
		Active:       activeElev,
		Pressed:      isPressed,
		Convex:       p.Convex,
		Glass:        p.Glass,
		Filled:       solid,
		Opaque:       filled && !solid,
		Tinted:       p.Tinted,
		Borderless:   borderless,
		Shadow:       p.Shadow,
		Rounded:      p.Rounded,
		Role:         p.Role,
		Hovered:      lifted,
		Focused:      focusVisible && !p.Disabled,
		IsActive:     isPressed,
		Wave:         wave,
		WaveCoalesce: p.Coalesce,
		Style:        st,
		OnClick: func(ev *MouseEvent) {
			ev.StopPropagation()
			trigger()
		},
		OnMouseEnter: func(*MouseEvent) {
			if !p.Disabled {
				setHovered(true)
			}
		},
		OnMouseLeave: func(*MouseEvent) {
			setHovered(false)
		},
		OnKeyDown: func(ev *KeyEvent) {
			if (ev.Key == KeyEnter || ev.Key == KeySpace) && ev.Mod == ModNone {
				ev.StopPropagation()
				ev.PreventDefault()
				trigger()
			}
		},
	}, parts...)
}

func splitGraphemes(s string) []string {
	if s == "" {
		return nil
	}
	if w, ok := narrowWidth(s); ok && w == len(s) {
		out := make([]string, w)
		for i := range out {
			out[i] = s[i : i+1]
		}
		return out
	}
	out := make([]string, 0, min(len(s), 4096))
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		out = append(out, g.Str())
	}
	return out
}

func clusterCellWidth(cluster string, col int) int {
	if cluster == "\t" {
		return textTabWidth - col%textTabWidth
	}
	return max(1, StringWidth(cluster))
}

// Scan backwards only as far as the visible prefix, leaving one cell for the cursor.
func cursorWindow(line []string, cursor, width int) (start, x int) {
	if width <= 1 || cursor <= 0 {
		return cursor, 0
	}
	start = cursor
	hasTab := false
	for start > 0 {
		g := line[start-1]
		if g == "\t" {
			hasTab = true
			break
		}
		w := max(1, StringWidth(g))
		if x+w >= width {
			break
		}
		start--
		x += w
	}
	if !hasTab {
		return start, x
	}
	// Tab widths depend on column offset from the visible window's left edge.
	lo := max(0, cursor-width)
	hi := cursor
	for lo < hi {
		mid := lo + (hi-lo)/2
		if lineCells(line[mid:cursor], cursor-mid) < width {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return lo, lineCells(line[lo:cursor], cursor-lo)
}

// graphemesFitting also maps a mouse cell offset to a grapheme boundary.
func graphemesFitting(line []string, width int) int {
	col := 0
	for i, g := range line {
		cw := clusterCellWidth(g, col)
		if col+cw > width {
			return i
		}
		col += cw
	}
	return len(line)
}

// hasControlByte reports whether s may hold a control character: a C0 byte,
// DEL, a raw 8-bit C1 byte (0x80-0x9f), or the UTF-8 lead byte shared by C1 controls.
func hasControlByte(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || (c >= 0x7f && c <= 0x9f) || c == 0xc2 {
			return true
		}
	}
	return false
}

func sanitizePaste(s string, multiline bool) string {
	if !hasControlByte(s) {
		return s
	}
	if multiline {
		s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	} else {
		s = strings.ReplaceAll(s, "\r\n", "\n")
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			if multiline {
				return r
			}
			return ' '
		case r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

func spliceGraphemes(s []string, from, to int, ins ...string) []string {
	next := make([]string, 0, len(s)-(to-from)+len(ins))
	next = append(next, s[:from]...)
	next = append(next, ins...)
	next = append(next, s[to:]...)
	return next
}

func isPrintableKey(ev *KeyEvent) bool {
	return (ev.Key == KeySpace || (ev.Key == KeyRune && ev.Rune != 0 && !unicode.IsControl(ev.Rune))) && ev.Mod&^ModShift == 0
}

func printableRune(ev *KeyEvent) rune {
	if ev.Key == KeySpace && ev.Rune == 0 {
		return ' '
	}
	return ev.Rune
}

// graphemeCursor maps a byte offset in s to a cursor index. An edit can merge
// with the clusters around it, so the cursor goes behind the cluster holding
// the offset.
func graphemeCursor(s string, off int) int {
	if off <= 0 {
		return 0
	}
	// One byte per cluster: the offset is the index.
	if w, ok := narrowWidth(s); ok && w == len(s) {
		return min(off, len(s))
	}
	n, pos, state := 0, 0, -1
	for rest := s; rest != "" && pos < off; n++ {
		var cluster string
		cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		pos += len(cluster)
	}
	return n
}

// lineCells is the width in cells of the first n clusters of line.
func lineCells(line []string, n int) int {
	w := 0
	for _, g := range line[:n] {
		w += clusterCellWidth(g, w)
	}
	return w
}

func expandSegmentTabsMapped(seg []string) (expanded string, byteMap []int) {
	rawLen := 0
	for _, g := range seg {
		rawLen += len(g)
	}
	byteMap = make([]int, rawLen+1)
	var sb strings.Builder
	sb.Grow(rawLen + 8)
	col := 0
	rawPos := 0
	for _, g := range seg {
		if g == "\t" {
			byteMap[rawPos] = sb.Len()
			cw := clusterCellWidth(g, col)
			for range cw {
				sb.WriteByte(' ')
			}
			col += cw
			rawPos++
		} else {
			startExp := sb.Len()
			sb.WriteString(g)
			for k := range len(g) {
				byteMap[rawPos+k] = startExp + k
			}
			col += clusterCellWidth(g, col)
			rawPos += len(g)
		}
	}
	byteMap[rawPos] = sb.Len()
	return sb.String(), byteMap
}

// graphemeByteOffset returns the UTF-8 byte offset of the nth grapheme cluster in clusters.
func graphemeByteOffset(clusters []string, n int) int {
	off := 0
	for _, g := range clusters[:n] {
		off += len(g)
	}
	return off
}

func textAreaByteOffset(val string, lines [][]string, row, col int) int {
	row = clampInt(row, 0, len(lines)-1)
	col = clampInt(col, 0, len(lines[row]))
	if !strings.ContainsRune(val, '\r') {
		off := 0
		for r := range row {
			for _, g := range lines[r] {
				off += len(g)
			}
			off++
		}
		return off + graphemeByteOffset(lines[row], col)
	}
	i := 0
	for r := 0; r < row && i < len(val); r++ {
		for i < len(val) && val[i] != '\n' && val[i] != '\r' {
			i++
		}
		if i < len(val) {
			if val[i] == '\r' && i+1 < len(val) && val[i+1] == '\n' {
				i += 2
			} else {
				i++
			}
		}
	}
	return min(len(val), i+graphemeByteOffset(lines[row], col))
}

func byteOffsetToTextPos(val string, lines [][]string, byteOffset int) (row, col int) {
	if byteOffset <= 0 {
		return 0, 0
	}
	if byteOffset >= len(val) {
		last := len(lines) - 1
		return last, len(lines[last])
	}
	if !strings.ContainsRune(val, '\r') {
		rem := byteOffset
		for r, line := range lines {
			lineBytes := graphemeByteOffset(line, len(line))
			if rem <= lineBytes || r == len(lines)-1 {
				return r, graphemeCursor(strings.Join(line, ""), rem)
			}
			rem -= lineBytes + 1
		}
		last := len(lines) - 1
		return last, len(lines[last])
	}
	i := 0
	for r := range lines {
		lineEnd := i
		for lineEnd < len(val) && val[lineEnd] != '\n' && val[lineEnd] != '\r' {
			lineEnd++
		}
		if byteOffset <= lineEnd || r == len(lines)-1 {
			return r, graphemeCursor(val[i:lineEnd], byteOffset-i)
		}
		nextStart := lineEnd + 1
		if val[lineEnd] == '\r' && lineEnd+1 < len(val) && val[lineEnd+1] == '\n' {
			nextStart = lineEnd + 2
		}
		if byteOffset < nextStart {
			return r, len(lines[r])
		}
		i = nextStart
	}
	last := len(lines) - 1
	return last, len(lines[last])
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

const textAreaUndoLimit = 128

type textPos struct {
	row, col int
}

func textPosLess(a, b textPos) bool {
	return a.row < b.row || (a.row == b.row && a.col < b.col)
}

type textAreaSnapshot struct {
	val      string
	row, col int
}

type textAreaHistOp uint8

const (
	histOpNone textAreaHistOp = iota
	histOpEdit
	histOpUndo
	histOpRedo
)

type textAreaPendingHist struct {
	op   textAreaHistOp
	base textAreaSnapshot
	want string
}

type textAreaHistory struct {
	undo    []textAreaSnapshot
	redo    []textAreaSnapshot
	pending textAreaPendingHist
}

func pushBoundedSnapshot(s []textAreaSnapshot, snap textAreaSnapshot) []textAreaSnapshot {
	if len(s) >= textAreaUndoLimit {
		copy(s, s[1:])
		s[len(s)-1] = snap
		return s
	}
	return append(s, snap)
}

func (h *textAreaHistory) pushUndo(snap textAreaSnapshot) {
	h.undo = pushBoundedSnapshot(h.undo, snap)
	h.redo = h.redo[:0]
}

func (h *textAreaHistory) peekUndo() (textAreaSnapshot, bool) {
	if len(h.undo) == 0 {
		return textAreaSnapshot{}, false
	}
	return h.undo[len(h.undo)-1], true
}

func (h *textAreaHistory) peekRedo() (textAreaSnapshot, bool) {
	if len(h.redo) == 0 {
		return textAreaSnapshot{}, false
	}
	return h.redo[len(h.redo)-1], true
}

func (h *textAreaHistory) popUndo(cur textAreaSnapshot) (textAreaSnapshot, bool) {
	if len(h.undo) == 0 {
		return textAreaSnapshot{}, false
	}
	snap := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	h.redo = pushBoundedSnapshot(h.redo, cur)
	return snap, true
}

func (h *textAreaHistory) popRedo(cur textAreaSnapshot) (textAreaSnapshot, bool) {
	if len(h.redo) == 0 {
		return textAreaSnapshot{}, false
	}
	snap := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	h.undo = pushBoundedSnapshot(h.undo, cur)
	return snap, true
}

// resolvePending commits a pending controlled history transition once the parent commits
// a changed Value, keeping pending intact across intermediate renders where Value == base.
func (h *textAreaHistory) resolvePending(val string) {
	p := h.pending
	if p.op == histOpNone || val == p.base.val {
		return
	}
	h.pending = textAreaPendingHist{}
	switch p.op {
	case histOpEdit:
		h.pushUndo(p.base)
	case histOpUndo:
		if val == p.want {
			_, _ = h.popUndo(p.base)
		} else {
			h.pushUndo(p.base)
		}
	case histOpRedo:
		if val == p.want {
			_, _ = h.popRedo(p.base)
		} else {
			h.pushUndo(p.base)
		}
	}
}

func mergeTextLines(lines [][]string, row int) [][]string {
	merged := append(append([]string(nil), lines[row]...), lines[row+1]...)
	next := make([][]string, 0, len(lines)-1)
	next = append(next, lines[:row]...)
	next = append(next, merged)
	next = append(next, lines[row+2:]...)
	return next
}

func splitTextAreaLines(val string) [][]string {
	if strings.ContainsRune(val, '\r') {
		val = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(val)
	}
	raw := strings.Split(val, "\n")
	lines := make([][]string, len(raw))
	for i, line := range raw {
		lines[i] = splitGraphemes(line)
	}
	return lines
}

func textAreaGraphemeCount(lines [][]string) int {
	n := max(0, len(lines)-1)
	for _, line := range lines {
		n += len(line)
	}
	return n
}

func clampTextAreaValue(s string, charLimit, maxLines int) string {
	if maxLines > 0 {
		raw := strings.Split(s, "\n")
		if len(raw) > maxLines {
			s = strings.Join(raw[:maxLines], "\n")
		}
	}
	if charLimit > 0 {
		cl := splitGraphemes(s)
		if len(cl) > charLimit {
			s = strings.Join(cl[:charLimit], "")
		}
	}
	return s
}

func selectedRangeText(lines [][]string, start, end textPos) string {
	if start.row == end.row {
		return strings.Join(lines[start.row][start.col:end.col], "")
	}
	parts := make([]string, 0, end.row-start.row+1)
	parts = append(parts, strings.Join(lines[start.row][start.col:], ""))
	for r := start.row + 1; r < end.row; r++ {
		parts = append(parts, strings.Join(lines[r], ""))
	}
	parts = append(parts, strings.Join(lines[end.row][:end.col], ""))
	return strings.Join(parts, "\n")
}

func selectionGraphemeCount(lines [][]string, start, end textPos) int {
	if start.row == end.row {
		return max(0, end.col-start.col)
	}
	n := len(lines[start.row]) - start.col + 1 // remainder of start line + '\n'
	for r := start.row + 1; r < end.row; r++ {
		n += len(lines[r]) + 1
	}
	n += end.col
	return n
}

func deleteSelectedRange(lines [][]string, start, end textPos) ([][]string, int, int) {
	merged := make([]string, 0, start.col+len(lines[end.row])-end.col)
	merged = append(merged, lines[start.row][:start.col]...)
	merged = append(merged, lines[end.row][end.col:]...)
	next := make([][]string, 0, len(lines)-(end.row-start.row))
	next = append(next, lines[:start.row]...)
	next = append(next, merged)
	next = append(next, lines[end.row+1:]...)
	return next, start.row, start.col
}

type textVisualLine struct {
	row        int
	start, end int
	first      bool
}

func buildVisualLines(lines [][]string, availW int) []textVisualLine {
	if availW < 1 {
		availW = 1
	}
	out := make([]textVisualLine, 0, len(lines))
	for r, line := range lines {
		if len(line) == 0 {
			out = append(out, textVisualLine{row: r, start: 0, end: 0, first: true})
			continue
		}
		start := 0
		first := true
		for start < len(line) {
			w := 0
			end := start
			lastSpaceEnd := -1
			seenNonSpace := false
			for end < len(line) {
				cw := clusterCellWidth(line[end], w)
				if end > start && w+cw > availW {
					break
				}
				w += cw
				isSp := classifyWordCluster(line[end]) == wordSpace
				end++
				if isSp {
					if seenNonSpace {
						lastSpaceEnd = end
					}
				} else {
					seenNonSpace = true
				}
			}
			if end < len(line) && classifyWordCluster(line[end]) != wordSpace && lastSpaceEnd > start {
				end = lastSpaceEnd
			}
			out = append(out, textVisualLine{row: r, start: start, end: end, first: first})
			start = end
			first = false
		}
	}
	return out
}

func logicalToVisual(vlines []textVisualLine, lines [][]string, row, col int) (vIdx, vx int) {
	for i, vl := range vlines {
		if vl.row != row {
			continue
		}
		isLast := i+1 == len(vlines) || vlines[i+1].row != row
		if col < vl.end || (isLast && col <= vl.end) {
			return i, lineCells(lines[row][vl.start:], col-vl.start)
		}
	}
	if len(vlines) == 0 {
		return 0, 0
	}
	last := vlines[len(vlines)-1]
	return len(vlines) - 1, lineCells(lines[last.row][last.start:], last.end-last.start)
}

// textAreaCaret is the cursor (and optional selection anchor) of a [TextArea],
// with the position an edit started from in the same way as [inputCaret].
type textAreaCaret struct {
	row, col, prevRow, prevCol int
	hasSel                     bool
	anchorRow, anchorCol       int
	base, want                 string
}

// inputCaret is a cursor index. An edit also keeps the index it started from,
// which stays in force while a controlling parent keeps the previous value.
type inputCaret struct {
	idx, prev  int
	base, want string
}

var inputComp = Component(func(c *Ctx, p InputProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})
	hovered, setHovered := UseState(c, false)
	measureRef, fieldRect := UseMeasure(c)

	internalVal, setInternalVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
	clusters := UseMemo(c, func() []string { return splitGraphemes(internalVal) }, internalVal)
	caret, setCaret := UseState(c, inputCaret{idx: len(clusters), prev: len(clusters), base: internalVal, want: internalVal})
	committedVal := UseRef(c, internalVal)
	sugCycle, setSugCycle := UseState(c, inputSugCycle{})
	everValidated := UseRef(c, false)

	isRejection := caret.base != caret.want && internalVal == caret.base && committedVal.Current == caret.base
	cursorIdx := caret.idx
	switch {
	case isRejection:
		cursorIdx = caret.prev
	case p.Value != nil && caret.base == caret.want && internalVal != caret.want:
		cursorIdx = len(clusters)
	}
	if cursorIdx > len(clusters) {
		cursorIdx = len(clusters)
	}
	if cursorIdx < 0 {
		cursorIdx = 0
	}

	UseLayoutEffect(c, func() Cleanup {
		committedVal.Current = internalVal
		if p.Value != nil && (caret.base != internalVal || caret.want != internalVal) {
			setCaret(inputCaret{idx: cursorIdx, prev: cursorIdx, base: internalVal, want: internalVal})
		}
		return nil
	}, internalVal, p.Value != nil, caret.base, caret.want)
	setCursorIdx := func(i int) {
		setCaret(inputCaret{idx: i, prev: i, base: internalVal, want: internalVal})
	}
	// Place the cursor at byte offset off of the proposed value.
	propose := func(next string, off int) {
		setCaret(inputCaret{idx: graphemeCursor(next, off), prev: cursorIdx, base: internalVal, want: next})
		setInternalVal(next)
	}

	commitValue := func(nextClusters []string, nextCursor int) {
		if p.Disabled || p.ReadOnly {
			return
		}
		nextCursor = max(0, min(len(nextClusters), nextCursor))
		head := strings.Join(nextClusters[:nextCursor], "")
		propose(head+strings.Join(nextClusters[nextCursor:], ""), len(head))
	}

	// Validation: Error overrides Validate; notify parent via OnValidate when changed.
	var valErr error
	if p.Validate != nil {
		valErr = p.Validate(internalVal)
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
	}, internalVal, errMsg, hasValidator)

	// Inline autocomplete suggestions (disabled in read-only, password, echo-none, mid-line cursor, or at CharLimit).
	var sugMatches []inputSuggestion
	if len(p.Suggestions) > 0 && internalVal != "" && !p.Disabled && !p.ReadOnly && !p.Password && !p.EchoNone &&
		cursorIdx == len(clusters) && (p.CharLimit <= 0 || len(clusters) < p.CharLimit) {
		for _, cand := range p.Suggestions {
			if suffix, ok := matchPrefixSuffix(internalVal, cand); ok {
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
	if len(sugMatches) > 0 && sugCycle.val == internalVal {
		sugIdx = ((sugCycle.idx % len(sugMatches)) + len(sugMatches)) % len(sugMatches)
	}
	var activeSug inputSuggestion
	var activeSugClusters []string
	var activeSugTarget string
	if len(sugMatches) > 0 && focus.Focused {
		cand := sugMatches[sugIdx]
		sugCl := splitGraphemes(cand.full)
		if p.CharLimit > 0 && len(sugCl) > p.CharLimit {
			sugCl = sugCl[:p.CharLimit]
		}
		target := strings.Join(sugCl, "")
		if cand.suffix != "" && target != internalVal {
			activeSug = cand
			activeSugClusters = sugCl
			activeSugTarget = target
		}
	}

	mask := p.MaskRune
	if mask == 0 {
		mask = '•'
	}
	displayClusters := clusters
	displayCursor := cursorIdx
	if p.EchoNone {
		displayClusters = nil
		displayCursor = 0
	} else if p.Password && len(clusters) > 0 {
		mStr := string(mask)
		displayClusters = make([]string, len(clusters))
		for i := range displayClusters {
			displayClusters[i] = mStr
		}
	}

	availW := max(1, fieldRect.W)
	curScroll, cursorCellX := cursorWindow(displayClusters, displayCursor, availW)
	visible := displayClusters[curScroll:]
	fg := th.FG
	shown := strings.Join(visible[:graphemesFitting(visible, availW)], "")
	if len(clusters) == 0 && p.Placeholder != "" {
		shown = Truncate(p.Placeholder, availW, "…")
		fg = th.FGSecondary
	}
	if p.Disabled {
		fg = th.disabledInk()
	}

	var hwCursor Cursor
	if focus.Focused && !p.Disabled {
		hwCursor = Cursor{
			Active: true,
			X:      min(max(0, availW-1), cursorCellX),
			Y:      0,
			Shape:  CursorBar,
			Blink:  true,
			Color:  th.Primary,
		}
	}

	var textContent Node
	if activeSug.suffix != "" {
		remW := availW - StringWidth(shown)
		if remW > 0 {
			ghostCl := splitGraphemes(activeSug.suffix)
			ghostShown := strings.Join(ghostCl[:graphemesFitting(ghostCl, remW)], "")
			if ghostShown != "" {
				textContent = RichText(Props{Style: NewStyle().NoWrapText()},
					S(shown, NewStyle().FGColor(fg)),
					S(ghostShown, NewStyle().FGColor(th.FGSecondary).Dim()),
				)
			}
		}
	}
	if textContent == nil {
		textContent = Text(shown, Style{FG: fg, TextWrap: WrapNone})
	}

	textCell := Box(Props{
		Ref:    measureRef,
		Cursor: hwCursor,
		Style:  NewStyle().Grow(1).H(1).Clip(),
		OnClick: func(ev *MouseEvent) {
			if p.Disabled {
				return
			}
			focus.Focus()
			if !p.EchoNone {
				setCursorIdx(curScroll + graphemesFitting(visible, ev.LocalX))
			}
		},
	}, textContent)

	var children []Node
	if p.Prefix != "" {
		preFG := th.Primary
		if p.Disabled {
			preFG = th.disabledInk()
		}
		children = append(children, Text(p.Prefix, NewStyle().FGColor(preFG).NoWrapText().Fixed()))
	}
	children = append(children, textCell)
	if p.Suffix != "" {
		children = append(children, Text(p.Suffix, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()))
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
	if st.Padding == (Edges{}) {
		if !p.Framed && p.Prefix != "" {
			st.Padding = PadXY(2, 0)
		} else {
			st.Padding = PadXY(1, 0)
		}
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.MouseShape = MouseShapeText
	if !st.BG.IsSet() && !p.Framed {
		st.BG = th.BGInset
		if focus.Focused && !p.Disabled {
			st.BG = th.FGHighlightBG
		} else if hovered && !p.Disabled {
			st.BG = Mix(th.BGInset, th.BGSecondary, .45)
		}
		if errMsg != "" && !p.Disabled {
			st.BG = Mix(st.BG, th.Error, .18)
		}
	}

	outerSt := Style{
		Width:         st.Width,
		MinWidth:      st.MinWidth,
		MaxWidth:      st.MaxWidth,
		MinHeight:     st.MinHeight,
		MaxHeight:     st.MaxHeight,
		FlexGrow:      st.FlexGrow,
		FlexShrink:    st.FlexShrink,
		FlexBasis:     st.FlexBasis,
		NoShrink:      st.NoShrink,
		AlignSelf:     st.AlignSelf,
		GridColumn:    st.GridColumn,
		GridRow:       st.GridRow,
		ColSpan:       st.ColSpan,
		RowSpan:       st.RowSpan,
		JustifySelf:   st.JustifySelf,
		Margin:        st.Margin,
		Position:      st.Position,
		Top:           st.Top,
		Right:         st.Right,
		Bottom:        st.Bottom,
		Left:          st.Left,
		ZIndex:        st.ZIndex,
		TranslateX:    st.TranslateX,
		TranslateY:    st.TranslateY,
		FlexDirection: FlexColumn,
	}
	st.Width = Pct(100)
	st.Height = surfH
	st.MinWidth, st.MaxWidth = Auto(), Auto()
	st.MinHeight, st.MaxHeight = Auto(), Auto()
	st.FlexGrow, st.FlexShrink = 0, 0
	st.FlexBasis = Dimension{}
	st.NoShrink = true
	st.AlignSelf = AlignAuto
	st.GridColumn, st.GridRow = 0, 0
	st.ColSpan, st.RowSpan = 0, 0
	st.JustifySelf = AlignAuto
	st.Margin = Edges{}
	st.Position = PositionRelative
	st.Top, st.Right, st.Bottom, st.Left = OptInt{}, OptInt{}, OptInt{}, OptInt{}
	st.ZIndex = 0
	st.TranslateX, st.TranslateY = 0, 0

	rad := p.Rounded
	if rad == RadiusAuto && !p.Framed {
		rad = RadiusPill
	}

	acceptSuggestion := func() {
		if activeSugTarget == "" || p.Disabled || p.ReadOnly {
			return
		}
		commitValue(activeSugClusters, len(activeSugClusters))
	}

	surf := Surface(SurfaceProps{
		ID:         focus.ID,
		Focusable:  !p.Disabled,
		AutoFocus:  !p.Disabled && p.AutoFocus,
		Elevation:  -2,
		Borderless: !p.Framed,
		Rounded:    rad,
		Role:       role,
		Hovered:    hovered && !p.Disabled,
		Focused:    focus.Focused && !p.Disabled,
		Style:      st,
		OnMouseEnter: func(*MouseEvent) {
			setHovered(true)
		},
		OnMouseLeave: func(*MouseEvent) {
			setHovered(false)
		},
		OnPaste: func(ev *PasteEvent) {
			if p.Disabled || p.ReadOnly {
				return
			}
			if p.OnPaste != nil {
				p.OnPaste(ev)
				if ev.DefaultPrevented() || ev.PropagationStopped() {
					return
				}
			}
			ev.StopPropagation()
			// A single-line value holds no line breaks, tabs or other controls.
			clean := sanitizePaste(ev.Text, false)
			if clean == "" {
				return
			}
			if p.CharLimit > 0 {
				rem := p.CharLimit - len(clusters)
				if rem <= 0 {
					return
				}
				ins := splitGraphemes(clean)
				if len(ins) > rem {
					clean = strings.Join(ins[:rem], "")
				}
			}
			head := strings.Join(clusters[:cursorIdx], "") + clean
			propose(head+strings.Join(clusters[cursorIdx:], ""), len(head))
		},
		OnKeyDown: func(ev *KeyEvent) {
			if p.Disabled {
				return
			}
			if p.OnKeyDown != nil {
				p.OnKeyDown(ev)
				if ev.DefaultPrevented() || ev.PropagationStopped() {
					return
				}
			}
			switch {
			case ev.Key == KeyEnter && ev.Mod == ModNone:
				if p.OnSubmit != nil {
					ev.StopPropagation()
					ev.PreventDefault()
					p.OnSubmit(internalVal)
				}
			case ev.Matches("ctrl+left") || ev.Matches("alt+b"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(prevWordBoundary(clusters, cursorIdx))
			case ev.Matches("ctrl+right") || ev.Matches("alt+f"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(nextWordBoundary(clusters, cursorIdx))
			case ev.Matches("ctrl+w") || ev.Matches("alt+backspace"):
				ev.StopPropagation()
				ev.PreventDefault()
				i := prevWordBoundary(clusters, cursorIdx)
				if i < cursorIdx {
					commitValue(spliceGraphemes(clusters, i, cursorIdx), i)
				}
			case ev.Matches("alt+d"):
				ev.StopPropagation()
				ev.PreventDefault()
				i := nextWordBoundary(clusters, cursorIdx)
				if i > cursorIdx {
					commitValue(spliceGraphemes(clusters, cursorIdx, i), cursorIdx)
				}
			case ev.Matches("ctrl+n") && len(sugMatches) > 0:
				ev.StopPropagation()
				ev.PreventDefault()
				setSugCycle(inputSugCycle{val: internalVal, idx: (sugIdx + 1) % len(sugMatches)})
			case ev.Matches("ctrl+p") && len(sugMatches) > 0:
				ev.StopPropagation()
				ev.PreventDefault()
				setSugCycle(inputSugCycle{val: internalVal, idx: (sugIdx - 1 + len(sugMatches)) % len(sugMatches)})
			case ev.Key == KeyTab && ev.Mod == ModNone && activeSugTarget != "":
				ev.StopPropagation()
				ev.PreventDefault()
				acceptSuggestion()
			case ev.Key == KeyRight && ev.Mod == ModNone && activeSugTarget != "":
				ev.StopPropagation()
				ev.PreventDefault()
				acceptSuggestion()
			case (ev.Key == KeyLeft && ev.Mod == ModNone) || ev.Matches("ctrl+b"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(max(0, cursorIdx-1))
			case (ev.Key == KeyRight && ev.Mod == ModNone) || ev.Matches("ctrl+f"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(min(len(clusters), cursorIdx+1))
			case (ev.Key == KeyHome && ev.Mod == ModNone) || ev.Matches("ctrl+a"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(0)
			case (ev.Key == KeyEnd && ev.Mod == ModNone) || ev.Matches("ctrl+e"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(len(clusters))
			case ev.Key == KeyBackspace && ev.Mod == ModNone:
				ev.StopPropagation()
				ev.PreventDefault()
				if cursorIdx > 0 {
					commitValue(spliceGraphemes(clusters, cursorIdx-1, cursorIdx), cursorIdx-1)
				}
			case (ev.Key == KeyDelete && ev.Mod == ModNone) || ev.Matches("ctrl+d"):
				ev.StopPropagation()
				ev.PreventDefault()
				if cursorIdx < len(clusters) {
					commitValue(spliceGraphemes(clusters, cursorIdx, cursorIdx+1), cursorIdx)
				}
			case ev.Matches("ctrl+u"):
				ev.StopPropagation()
				ev.PreventDefault()
				if cursorIdx > 0 {
					commitValue(clusters[cursorIdx:], 0)
				}
			case ev.Matches("ctrl+k"):
				ev.StopPropagation()
				ev.PreventDefault()
				if cursorIdx < len(clusters) {
					commitValue(clusters[:cursorIdx], cursorIdx)
				}
			case isPrintableKey(ev):
				ev.StopPropagation()
				ev.PreventDefault()
				if p.CharLimit > 0 && len(clusters) >= p.CharLimit {
					return
				}
				commitValue(spliceGraphemes(clusters, cursorIdx, cursorIdx, string(printableRune(ev))), cursorIdx+1)
			}
		},
	}, children...).Key("input-surf")

	var errNode Node
	if errMsg != "" {
		errNode = Text(errMsg, NewStyle().FGColor(th.Error).H(1).Fixed().Truncate().PadXY(1, 0)).Key("input-err")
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

type textAreaLiveOps struct {
	insert       func(text string)
	replaceRange func(startByte, endByte int, text string)
	setCaret     func(byteOffset int)
	caret        func() TextCaret
}

var textAreaComp = Component(func(c *Ctx, p TextAreaProps) Node {
	th := UseTheme(c)
	app := UseApp(c)
	clipboard := UseClipboard(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})
	measureRef, vpRect := UseMeasure(c)

	val, setVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
	lines := UseMemo(c, func() [][]string { return splitTextAreaLines(val) }, val)

	caret, setCaret := UseState(c, textAreaCaret{row: len(lines) - 1, col: len(lines[len(lines)-1])})
	hist := useOnce(c, func() *textAreaHistory { return &textAreaHistory{} })
	UseEffect(c, func() Cleanup {
		if p.Value != nil {
			hist.resolvePending(val)
		} else {
			hist.pending = textAreaPendingHist{}
		}
		return nil
	}, p.Value != nil, val)
	dragging := UseRef(c, false)
	dragAnchor := UseRef(c, textPos{})
	liveOps := UseRef(c, textAreaLiveOps{})
	handle := useOnce(c, func() *TextAreaHandle {
		return &TextAreaHandle{
			Insert: func(text string) {
				if fn := liveOps.Current.insert; fn != nil {
					fn(text)
				}
			},
			ReplaceRange: func(startByte, endByte int, text string) {
				if fn := liveOps.Current.replaceRange; fn != nil {
					fn(startByte, endByte, text)
				}
			},
			SetCaret: func(byteOffset int) {
				if fn := liveOps.Current.setCaret; fn != nil {
					fn(byteOffset)
				}
			},
			Caret: func() TextCaret {
				if fn := liveOps.Current.caret; fn != nil {
					return fn()
				}
				return TextCaret{}
			},
		}
	})

	curRow, curCol := caret.row, caret.col
	hasSel := caret.hasSel
	anchorRow, anchorCol := caret.anchorRow, caret.anchorCol
	if caret.base != caret.want && val == caret.base {
		curRow, curCol = caret.prevRow, caret.prevCol
		hasSel = false
	}
	topRow, setTopRow := UseState(c, 0)
	manual, setManual := UseState(c, false)

	curRow = max(0, min(len(lines)-1, curRow))
	curCol = max(0, min(len(lines[curRow]), curCol))
	anchorRow = max(0, min(len(lines)-1, anchorRow))
	anchorCol = max(0, min(len(lines[anchorRow]), anchorCol))
	hasSel = hasSel && (curRow != anchorRow || curCol != anchorCol)

	selStart, selEnd := textPos{anchorRow, anchorCol}, textPos{curRow, curCol}
	if textPosLess(selEnd, selStart) {
		selStart, selEnd = selEnd, selStart
	}

	moveCaret := func(r, col int) {
		if manual {
			setManual(false)
		}
		setCaret(textAreaCaret{row: r, col: col})
	}
	moveOrExtend := func(r, col int, extend bool) {
		if manual {
			setManual(false)
		}
		if !extend {
			setCaret(textAreaCaret{row: r, col: col})
			return
		}
		aRow, aCol := curRow, curCol
		if hasSel {
			aRow, aCol = anchorRow, anchorCol
		}
		setCaret(textAreaCaret{
			row:       r,
			col:       col,
			hasSel:    r != aRow || col != aCol,
			anchorRow: aRow,
			anchorCol: aCol,
		})
	}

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
		if minRows > maxRows {
			minRows = maxRows
		}
	}

	gutterW := 0
	if p.ShowLineNumbers {
		gutterW = len(strconv.Itoa(len(lines))) + 2
		if vpRect.W <= gutterW {
			gutterW = 0
		}
	}
	availW := max(1, vpRect.W-gutterW)

	vlines := UseMemo(c, func() []textVisualLine {
		if !p.SoftWrap {
			return nil
		}
		return buildVisualLines(lines, availW)
	}, p.SoftWrap, lines, availW)

	var curVisRow, curVisX int
	var left, cursorX, leftCells int
	var totalDisplayRows, curDisplayRow, curDisplayX int
	if p.SoftWrap {
		curVisRow, curVisX = logicalToVisual(vlines, lines, curRow, curCol)
		totalDisplayRows = len(vlines)
		curDisplayRow = curVisRow
		curDisplayX = curVisX
	} else {
		left, cursorX = cursorWindow(lines[curRow], curCol, availW)
		leftCells = lineCells(lines[curRow], left)
		totalDisplayRows = len(lines)
		curDisplayRow = curRow
		curDisplayX = cursorX
	}

	desiredRows := rows
	if autoGrow {
		displayForGrow := totalDisplayRows
		if p.SoftWrap && vpRect.W <= 0 {
			displayForGrow = len(lines)
		}
		desiredRows = clampInt(displayForGrow, minRows, maxRows)
	}
	visRows := desiredRows
	if vpRect.H > 0 {
		visRows = vpRect.H
	}

	scrolled := func(r int) int {
		if r == curRow {
			return left
		}
		return graphemesFitting(lines[r], leftCells)
	}
	visibleLine := func(r int) []string {
		return lines[r][scrolled(r):]
	}

	clampedTop := max(0, min(totalDisplayRows-visRows, topRow))
	if clampedTop != topRow {
		topRow = clampedTop
		setTopRow(clampedTop)
	}
	if !manual {
		if y := windowReveal(topRow, curDisplayRow, visRows, totalDisplayRows); y != topRow {
			topRow = y
			setTopRow(y)
		}
	}

	var caretScreenRect Rect
	if !vpRect.Empty() && curDisplayRow >= topRow && curDisplayRow < topRow+visRows {
		caretDisplayX := min(max(0, availW-1), curDisplayX)
		caretScreenRect = Rect{
			X: vpRect.X + min(max(0, vpRect.W-1), gutterW+caretDisplayX),
			Y: vpRect.Y + (curDisplayRow - topRow),
			W: 1,
			H: 1,
		}
	}
	curTextCaret := TextCaret{
		Row:        curRow,
		Col:        curCol,
		ByteOffset: textAreaByteOffset(val, lines, curRow, curCol),
		ScreenRect: caretScreenRect,
	}

	onCaretChange := UseEffectEvent(c, func(tc TextCaret) {
		if p.OnCaretChange != nil {
			p.OnCaretChange(tc)
		}
	})
	hasCaretCb := p.OnCaretChange != nil
	UseLayoutEffect(c, func() Cleanup {
		if hasCaretCb {
			onCaretChange(curTextCaret)
		}
		return nil
	}, hasCaretCb, curTextCaret)

	applySnapshot := func(snap textAreaSnapshot) {
		if p.Disabled || p.ReadOnly {
			return
		}
		if manual {
			setManual(false)
		}
		setCaret(textAreaCaret{
			row: snap.row, col: snap.col,
			prevRow: curRow, prevCol: curCol,
			base: val, want: snap.val,
		})
		setVal(snap.val)
	}

	recordEdit := func(base textAreaSnapshot, nextVal string) {
		if nextVal == base.val {
			return
		}
		if p.Value == nil {
			hist.pushUndo(base)
		} else {
			hist.pending = textAreaPendingHist{op: histOpEdit, base: base, want: nextVal}
		}
	}

	commitLines := func(next [][]string, r, col int) {
		if p.Disabled || p.ReadOnly {
			return
		}
		if manual {
			setManual(false)
		}
		strs := make([]string, len(next))
		for i, cl := range next {
			strs[i] = strings.Join(cl, "")
		}
		r = max(0, min(len(next)-1, r))
		col = max(0, min(len(next[r]), col))
		col = graphemeCursor(strs[r], len(strings.Join(next[r][:col], "")))
		joined := strings.Join(strs, "\n")
		recordEdit(textAreaSnapshot{val: val, row: curRow, col: curCol}, joined)
		setCaret(textAreaCaret{row: r, col: col, prevRow: curRow, prevCol: curCol, base: val, want: joined})
		setVal(joined)
	}

	insertAt := func(baseLines [][]string, baseRow, baseCol int, text string, deletedRange, moveIfNoOp bool) {
		if p.Disabled || p.ReadOnly {
			return
		}
		if strings.ContainsRune(text, '\r') {
			text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
		}
		if text == "" {
			if deletedRange {
				commitLines(baseLines, baseRow, baseCol)
			} else if moveIfNoOp {
				moveCaret(baseRow, baseCol)
			}
			return
		}
		parts := strings.Split(text, "\n")
		if p.MaxLines > 0 {
			maxNew := max(0, p.MaxLines-len(baseLines))
			if len(parts)-1 > maxNew {
				parts = parts[:maxNew+1]
			}
		}
		partGr := make([][]string, len(parts))
		for i, line := range parts {
			partGr[i] = splitGraphemes(line)
		}
		if p.CharLimit > 0 {
			rem := p.CharLimit - textAreaGraphemeCount(baseLines)
			if rem <= 0 {
				if deletedRange {
					commitLines(baseLines, baseRow, baseCol)
				} else if moveIfNoOp {
					moveCaret(baseRow, baseCol)
				}
				return
			}
			trimmed := make([][]string, 0, len(partGr))
			for i, cl := range partGr {
				if i > 0 {
					if rem <= 0 {
						break
					}
					rem-- // account for '\n'
				}
				if len(cl) > rem {
					trimmed = append(trimmed, cl[:rem])
					break
				}
				trimmed = append(trimmed, cl)
				rem -= len(cl)
			}
			partGr = trimmed
			if len(partGr) == 0 {
				if deletedRange {
					commitLines(baseLines, baseRow, baseCol)
				} else if moveIfNoOp {
					moveCaret(baseRow, baseCol)
				}
				return
			}
		}
		if len(partGr) == 1 && len(partGr[0]) == 0 && !deletedRange {
			if moveIfNoOp {
				moveCaret(baseRow, baseCol)
			}
			return
		}
		before := append([]string(nil), baseLines[baseRow][:baseCol]...)
		after := append([]string(nil), baseLines[baseRow][baseCol:]...)
		next := make([][]string, 0, len(baseLines)+len(partGr)-1)
		next = append(next, baseLines[:baseRow]...)
		if len(partGr) == 1 {
			ins := partGr[0]
			merged := append(before, ins...)
			merged = append(merged, after...)
			next = append(next, merged)
			next = append(next, baseLines[baseRow+1:]...)
			commitLines(next, baseRow, len(before)+len(ins))
			return
		}
		first := append(before, partGr[0]...)
		next = append(next, first)
		next = append(next, partGr[1:len(partGr)-1]...)
		lastIns := partGr[len(partGr)-1]
		last := append(append([]string(nil), lastIns...), after...)
		next = append(next, last)
		next = append(next, baseLines[baseRow+1:]...)
		commitLines(next, baseRow+len(partGr)-1, len(lastIns))
	}

	insertNewline := func() {
		baseLines := lines
		baseRow, baseCol := curRow, curCol
		if hasSel {
			baseLines, baseRow, baseCol = deleteSelectedRange(lines, selStart, selEnd)
		}
		if p.MaxLines > 0 && len(baseLines) >= p.MaxLines {
			return
		}
		if p.CharLimit > 0 && textAreaGraphemeCount(baseLines)+1 > p.CharLimit {
			return
		}
		before := append([]string(nil), baseLines[baseRow][:baseCol]...)
		after := append([]string(nil), baseLines[baseRow][baseCol:]...)
		next := make([][]string, 0, len(baseLines)+1)
		next = append(next, baseLines[:baseRow]...)
		next = append(next, before, after)
		next = append(next, baseLines[baseRow+1:]...)
		commitLines(next, baseRow+1, 0)
	}

	handleInsert := func(text string) {
		if p.Disabled || p.ReadOnly {
			return
		}
		baseLines := lines
		baseRow, baseCol := curRow, curCol
		if hasSel {
			baseLines, baseRow, baseCol = deleteSelectedRange(lines, selStart, selEnd)
		}
		insertAt(baseLines, baseRow, baseCol, text, hasSel, false)
	}

	handleReplaceRange := func(startByte, endByte int, text string) {
		if p.Disabled || p.ReadOnly {
			return
		}
		s := clampInt(startByte, 0, len(val))
		e := clampInt(endByte, s, len(val))
		for s > 0 && s < len(val) && !utf8.RuneStart(val[s]) {
			s--
		}
		for e > 0 && e < len(val) && !utf8.RuneStart(val[e]) {
			e++
		}
		sRow, sCol := byteOffsetToTextPos(val, lines, s)
		eRow, eCol := byteOffsetToTextPos(val, lines, e)
		baseLines := lines
		baseRow, baseCol := sRow, sCol
		deleted := sRow != eRow || sCol != eCol
		if deleted {
			baseLines, baseRow, baseCol = deleteSelectedRange(lines, textPos{sRow, sCol}, textPos{eRow, eCol})
		}
		insertAt(baseLines, baseRow, baseCol, text, deleted, true)
	}

	handleSetCaret := func(byteOffset int) {
		if p.Disabled {
			return
		}
		r, col := byteOffsetToTextPos(val, lines, byteOffset)
		moveCaret(r, col)
	}

	UseLayoutEffect(c, func() Cleanup {
		liveOps.Current = textAreaLiveOps{
			insert:       handleInsert,
			replaceRange: handleReplaceRange,
			setCaret:     handleSetCaret,
			caret:        func() TextCaret { return curTextCaret },
		}
		return nil
	})
	UseLayoutEffect(c, func() Cleanup {
		return func() {
			liveOps.Current = textAreaLiveOps{}
		}
	}, OnMount)
	UseLayoutEffect(c, func() Cleanup {
		if p.HandleRef == nil {
			return nil
		}
		ref := p.HandleRef
		ref.Current = handle
		return func() {
			if ref.Current == handle {
				ref.Current = nil
			}
		}
	}, p.HandleRef)

	launchEditor := func() {
		if p.Disabled || p.ReadOnly || !p.ExternalEditor {
			return
		}
		f, err := os.CreateTemp("", "matrix-edit-*.txt")
		if err != nil {
			return
		}
		tmpPath := f.Name()
		defer func() { _ = os.Remove(tmpPath) }()
		if _, err := f.WriteString(val); err != nil {
			_ = f.Close()
			return
		}
		if err := f.Close(); err != nil {
			return
		}
		cmd, err := resolveEditorCmd(tmpPath)
		if err != nil {
			return
		}
		if err := app.Exec(cmd); err != nil {
			return
		}
		data, readErr := os.ReadFile(tmpPath)
		if readErr != nil {
			return
		}
		edited := clampTextAreaValue(sanitizePaste(string(data), true), p.CharLimit, p.MaxLines)
		if edited == val {
			return
		}
		recordEdit(textAreaSnapshot{val: val, row: curRow, col: curCol}, edited)
		edLines := splitTextAreaLines(edited)
		endRow := len(edLines) - 1
		endCol := len(edLines[endRow])
		if manual {
			setManual(false)
		}
		setCaret(textAreaCaret{row: endRow, col: endCol, prevRow: curRow, prevCol: curCol, base: val, want: edited})
		setVal(edited)
	}

	hitPos := func(localX, localY int) textPos {
		x := max(0, localX-gutterW)
		if p.SoftWrap {
			visIdx := clampInt(topRow+max(0, localY), 0, len(vlines)-1)
			vl := vlines[visIdx]
			seg := lines[vl.row][vl.start:vl.end]
			rel := graphemesFitting(seg, x)
			isLast := visIdx+1 == len(vlines) || vlines[visIdx+1].row != vl.row
			if !isLast && rel >= len(seg) && len(seg) > 0 {
				rel = len(seg) - 1
			}
			return textPos{row: vl.row, col: vl.start + rel}
		}
		r := max(0, min(len(lines)-1, topRow+max(0, localY)))
		col := graphemesFitting(visibleLine(r), x) + scrolled(r)
		return textPos{row: r, col: col}
	}

	cachedHiRow := -1
	var cachedHiRanges []StyleRange
	getLineHighlights := func(logRow int) []StyleRange {
		if p.Highlights == nil || val == "" {
			return nil
		}
		if logRow == cachedHiRow {
			return cachedHiRanges
		}
		cachedHiRow = logRow
		cachedHiRanges = p.Highlights(logRow, strings.Join(lines[logRow], ""))
		return cachedHiRanges
	}

	buildRowNode := func(key string, logRow, segStart, segEnd int, showLineNum bool) Node {
		seg := lines[logRow][segStart:segEnd]
		lineStr := strings.Join(seg, "")
		fg, numFG := th.FG, th.FGSecondary
		style := NewStyle().WPct(100).H(1).Fixed().NoWrapText()
		if logRow == curRow && focus.Focused && !p.Disabled {
			numFG = th.Primary
			style.BG = th.Primary.Alpha(.08)
		}
		if val == "" && logRow == 0 && segStart == 0 {
			lineStr, fg = Truncate(p.Placeholder, availW, "…"), th.FGSecondary
		}
		if p.Disabled {
			fg = th.FGDisabled
		}

		// Project logical line highlights onto this visual segment, beneath any selection.
		var segRanges []StyleRange
		if lineRanges := getLineHighlights(logRow); len(lineRanges) > 0 && len(seg) > 0 {
			segByteStart := graphemeByteOffset(lines[logRow], segStart)
			segByteEnd := segByteStart + len(lineStr)
			for _, r := range lineRanges {
				if r.Start >= r.End || r.End <= segByteStart || r.Start >= segByteEnd {
					continue
				}
				segRanges = append(segRanges, StyleRange{
					Start: max(0, r.Start-segByteStart),
					End:   min(len(lineStr), r.End-segByteStart),
					Style: r.Style,
				})
			}
		}

		hasSegSel := false
		var selLo, selHi int
		emptySelLine := false
		selSt := NewStyle().FGColor(th.FGHighlight).BGColor(th.FGHighlightBG)
		if hasSel && val != "" && logRow >= selStart.row && logRow <= selEnd.row {
			sCol := 0
			if logRow == selStart.row {
				sCol = selStart.col
			}
			eCol := len(lines[logRow])
			if logRow == selEnd.row {
				eCol = selEnd.col
			}
			lo := max(segStart, sCol)
			hi := min(segEnd, eCol)
			if lo < hi {
				hasSegSel = true
				selLo, selHi = lo-segStart, hi-segStart
			} else if len(seg) == 0 && logRow < selEnd.row {
				emptySelLine = true
			}
		}

		var textSpans []Span
		if emptySelLine {
			textSpans = []Span{S(" ", selSt)}
		} else if len(segRanges) > 0 || hasSegSel {
			renderText := lineStr
			ranges := segRanges
			if strings.IndexByte(lineStr, '\t') >= 0 {
				var byteMap []int
				renderText, byteMap = expandSegmentTabsMapped(seg)
				for i := range ranges {
					ranges[i].Start = byteMap[ranges[i].Start]
					ranges[i].End = byteMap[ranges[i].End]
				}
				if hasSegSel {
					bStart := byteMap[graphemeByteOffset(seg, selLo)]
					bEnd := byteMap[graphemeByteOffset(seg, selHi)]
					ranges = append(ranges, StyleRange{Start: bStart, End: bEnd, Style: selSt})
				}
			} else if hasSegSel {
				bStart := graphemeByteOffset(seg, selLo)
				bEnd := graphemeByteOffset(seg, selHi)
				ranges = append(ranges, StyleRange{Start: bStart, End: bEnd, Style: selSt})
			}
			textSpans = StyleRanges(renderText, NewStyle().FGColor(fg), ranges...)
		}

		if len(textSpans) == 0 && strings.IndexByte(lineStr, '\t') >= 0 {
			if val != "" && len(seg) > 0 {
				lineStr, _ = expandSegmentTabsMapped(seg)
			} else {
				lineStr = ExpandTabs(lineStr, textTabWidth)
			}
		}

		var row *Element
		if gutterW > 0 {
			gutterStr := strings.Repeat(" ", gutterW)
			if showLineNum {
				gutterStr = fmt.Sprintf("%*d  ", gutterW-2, logRow+1)
			}
			if len(textSpans) > 0 {
				spans := make([]Span, 0, 1+len(textSpans))
				spans = append(spans, S(gutterStr, NewStyle().FGColor(numFG)))
				spans = append(spans, textSpans...)
				row = RichText(Props{Style: style}, spans...)
			} else {
				row = RichText(Props{Style: style},
					S(gutterStr, NewStyle().FGColor(numFG)),
					S(lineStr, NewStyle().FGColor(fg)))
			}
		} else if len(textSpans) > 0 {
			row = RichText(Props{Style: style}, textSpans...)
		} else {
			row = Text(lineStr, style.FGColor(fg))
		}
		return row.Key(key)
	}

	rowNodes := make([]Node, 0, min(visRows, totalDisplayRows))
	if p.SoftWrap {
		for vi := topRow; vi < min(len(vlines), topRow+visRows); vi++ {
			vl := vlines[vi]
			rowNodes = append(rowNodes, buildRowNode(strconv.Itoa(vi), vl.row, vl.start, vl.end, vl.first))
		}
	} else {
		for r := topRow; r < min(len(lines), topRow+visRows); r++ {
			sc := scrolled(r)
			vis := lines[r][sc:]
			fit := graphemesFitting(vis, availW)
			rowNodes = append(rowNodes, buildRowNode(strconv.Itoa(r), r, sc, sc+fit, true))
		}
	}

	var hwCursor Cursor
	if focus.Focused && !p.Disabled && curDisplayRow >= topRow && curDisplayRow < topRow+visRows {
		cx := gutterW + min(availW-1, curDisplayX)
		hwCursor = Cursor{
			Active: true,
			X:      min(max(0, vpRect.W-1), cx),
			Y:      curDisplayRow - topRow,
			Shape:  CursorBar,
			Blink:  true,
			Color:  th.Primary,
		}
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Padding == (Edges{}) {
		st.Padding = PadXY(1, 0)
	}
	if st.Height.IsAuto() {
		targetH := Cells(desiredRows + 2 + st.Padding.Vertical())
		if autoGrow {
			if st.FlexGrow > 0 || !st.FlexBasis.IsAuto() {
				if st.MinHeight.IsAuto() {
					st.MinHeight = Cells(minRows + 2 + st.Padding.Vertical())
				}
				if st.MaxHeight.IsAuto() {
					st.MaxHeight = Cells(maxRows + 2 + st.Padding.Vertical())
				}
			} else {
				st.Height = targetH
			}
		} else {
			if st.FlexGrow > 0 || !st.FlexBasis.IsAuto() {
				if st.MinHeight.IsAuto() {
					st.MinHeight = targetH
				}
			} else {
				st.Height = targetH
			}
		}
	}
	st.MouseShape = MouseShapeText

	return Surface(SurfaceProps{
		ID:        focus.ID,
		Focusable: !p.Disabled,
		AutoFocus: !p.Disabled && p.AutoFocus,
		Elevation: -2,
		Role:      p.Role,
		Focused:   focus.Focused && !p.Disabled,
		Style:     st,
		OnPaste: func(ev *PasteEvent) {
			if p.Disabled || p.ReadOnly {
				return
			}
			if p.OnPaste != nil {
				p.OnPaste(ev)
				if ev.DefaultPrevented() || ev.PropagationStopped() {
					return
				}
			}
			ev.StopPropagation()
			// Line breaks split lines; a tab becomes a space and other controls are dropped.
			clean := sanitizePaste(ev.Text, true)
			if clean == "" {
				return
			}
			baseLines := lines
			baseRow, baseCol := curRow, curCol
			if hasSel {
				baseLines, baseRow, baseCol = deleteSelectedRange(lines, selStart, selEnd)
			}
			insertAt(baseLines, baseRow, baseCol, clean, hasSel, false)
		},
		OnKeyDown: func(ev *KeyEvent) {
			if p.Disabled {
				return
			}
			if p.OnKeyDown != nil {
				p.OnKeyDown(ev)
				if ev.DefaultPrevented() || ev.PropagationStopped() {
					return
				}
			}
			extend := ev.Mod.Has(ModShift)
			switch {
			case p.SubmitOnEnter && ev.Key == KeyEnter && ev.Mod == ModNone:
				ev.StopPropagation()
				ev.PreventDefault()
				if p.OnSubmit != nil {
					p.OnSubmit(val)
				}
			case p.SubmitOnEnter && ((ev.Key == KeyEnter && (ev.Mod.Has(ModShift) || ev.Mod.Has(ModAlt) || ev.Mod.Has(ModCtrl))) || ev.Matches("ctrl+j")):
				ev.StopPropagation()
				ev.PreventDefault()
				insertNewline()
			case !p.SubmitOnEnter && ev.Key == KeyEnter && (ev.Mod.Has(ModCtrl) || ev.Mod.Has(ModAlt)):
				ev.StopPropagation()
				ev.PreventDefault()
				if p.OnSubmit != nil {
					p.OnSubmit(val)
				}
			case ev.Matches("ctrl+shift+z") || ev.Matches("ctrl+y"):
				if p.ReadOnly {
					return
				}
				ev.StopPropagation()
				ev.PreventDefault()
				cur := textAreaSnapshot{val: val, row: curRow, col: curCol}
				if p.Value == nil {
					if snap, ok := hist.popRedo(cur); ok {
						applySnapshot(snap)
					}
				} else if snap, ok := hist.peekRedo(); ok {
					hist.pending = textAreaPendingHist{op: histOpRedo, base: cur, want: snap.val}
					applySnapshot(snap)
				}
			case ev.Matches("ctrl+z"):
				if p.ReadOnly {
					return
				}
				ev.StopPropagation()
				ev.PreventDefault()
				cur := textAreaSnapshot{val: val, row: curRow, col: curCol}
				if p.Value == nil {
					if snap, ok := hist.popUndo(cur); ok {
						applySnapshot(snap)
					}
				} else if snap, ok := hist.peekUndo(); ok {
					hist.pending = textAreaPendingHist{op: histOpUndo, base: cur, want: snap.val}
					applySnapshot(snap)
				}
			case ev.Matches("alt+a"):
				ev.StopPropagation()
				ev.PreventDefault()
				lastR := len(lines) - 1
				lastC := len(lines[lastR])
				setCaret(textAreaCaret{
					row:       lastR,
					col:       lastC,
					hasSel:    lastR > 0 || lastC > 0,
					anchorRow: 0,
					anchorCol: 0,
				})
			case ev.Matches("ctrl+c"):
				if hasSel {
					ev.StopPropagation()
					ev.PreventDefault()
					clipboard.Copy(selectedRangeText(lines, selStart, selEnd))
				}
			case ev.Matches("ctrl+x"):
				if hasSel {
					ev.StopPropagation()
					ev.PreventDefault()
					clipboard.Copy(selectedRangeText(lines, selStart, selEnd))
					if !p.ReadOnly {
						next, r, col := deleteSelectedRange(lines, selStart, selEnd)
						commitLines(next, r, col)
					}
				} else if p.ExternalEditor && !p.ReadOnly {
					ev.StopPropagation()
					ev.PreventDefault()
					launchEditor()
				}
			case ev.Matches("ctrl+g"):
				if p.ExternalEditor && !p.ReadOnly {
					ev.StopPropagation()
					ev.PreventDefault()
					launchEditor()
				}
			case ev.Matches("ctrl+left") || ev.Matches("ctrl+shift+left") || ev.Matches("alt+b"):
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol > 0 {
					moveOrExtend(curRow, prevWordBoundary(lines[curRow], curCol), extend)
				} else if curRow > 0 {
					nr := curRow - 1
					moveOrExtend(nr, prevWordBoundary(lines[nr], len(lines[nr])), extend)
				}
			case ev.Matches("ctrl+right") || ev.Matches("ctrl+shift+right") || ev.Matches("alt+f"):
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol < len(lines[curRow]) {
					moveOrExtend(curRow, nextWordBoundary(lines[curRow], curCol), extend)
				} else if curRow < len(lines)-1 {
					nr := curRow + 1
					moveOrExtend(nr, nextWordBoundary(lines[nr], 0), extend)
				}
			case ev.Matches("ctrl+w") || ev.Matches("alt+backspace"):
				ev.StopPropagation()
				ev.PreventDefault()
				if hasSel {
					next, r, col := deleteSelectedRange(lines, selStart, selEnd)
					commitLines(next, r, col)
				} else if curCol > 0 {
					i := prevWordBoundary(lines[curRow], curCol)
					next := append([][]string(nil), lines...)
					next[curRow] = spliceGraphemes(lines[curRow], i, curCol)
					commitLines(next, curRow, i)
				} else if curRow > 0 {
					commitLines(mergeTextLines(lines, curRow-1), curRow-1, len(lines[curRow-1]))
				}
			case ev.Matches("alt+d"):
				ev.StopPropagation()
				ev.PreventDefault()
				if hasSel {
					next, r, col := deleteSelectedRange(lines, selStart, selEnd)
					commitLines(next, r, col)
				} else if curCol < len(lines[curRow]) {
					i := nextWordBoundary(lines[curRow], curCol)
					next := append([][]string(nil), lines...)
					next[curRow] = spliceGraphemes(lines[curRow], curCol, i)
					commitLines(next, curRow, curCol)
				} else if curRow < len(lines)-1 {
					commitLines(mergeTextLines(lines, curRow), curRow, curCol)
				}
			case ev.Matches("ctrl+k"):
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol < len(lines[curRow]) {
					next := append([][]string(nil), lines...)
					next[curRow] = append([]string(nil), lines[curRow][:curCol]...)
					commitLines(next, curRow, curCol)
				} else if curRow < len(lines)-1 {
					commitLines(mergeTextLines(lines, curRow), curRow, curCol)
				}
			case ev.Matches("ctrl+u"):
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol > 0 {
					next := append([][]string(nil), lines...)
					next[curRow] = append([]string(nil), lines[curRow][curCol:]...)
					commitLines(next, curRow, 0)
				}
			case !p.SubmitOnEnter && ev.Key == KeyEnter && (ev.Mod == ModNone || ev.Mod == ModShift):
				ev.StopPropagation()
				ev.PreventDefault()
				insertNewline()
			case (ev.Key == KeyUp || ev.Key == KeyDown) && ev.Mod&^ModShift == 0:
				ev.StopPropagation()
				ev.PreventDefault()
				delta := 1
				if ev.Key == KeyUp {
					delta = -1
				}
				if p.SoftWrap {
					tIdx := curVisRow + delta
					if tIdx >= 0 && tIdx < len(vlines) {
						tv := vlines[tIdx]
						seg := lines[tv.row][tv.start:tv.end]
						rel := graphemesFitting(seg, curVisX)
						isLast := tIdx+1 == len(vlines) || vlines[tIdx+1].row != tv.row
						if !isLast && rel >= len(seg) && len(seg) > 0 {
							rel = len(seg) - 1
						}
						moveOrExtend(tv.row, tv.start+rel, extend)
					} else if !extend && hasSel {
						moveCaret(curRow, curCol)
					}
				} else if nr := curRow + delta; nr >= 0 && nr < len(lines) {
					moveOrExtend(nr, graphemesFitting(lines[nr], lineCells(lines[curRow], curCol)), extend)
				} else if !extend && hasSel {
					moveCaret(curRow, curCol)
				}
			case ev.Key == KeyLeft && ev.Mod&^ModShift == 0:
				ev.StopPropagation()
				ev.PreventDefault()
				if !extend && hasSel {
					moveCaret(selStart.row, selStart.col)
				} else if curCol > 0 {
					moveOrExtend(curRow, curCol-1, extend)
				} else if curRow > 0 {
					moveOrExtend(curRow-1, len(lines[curRow-1]), extend)
				}
			case ev.Key == KeyRight && ev.Mod&^ModShift == 0:
				ev.StopPropagation()
				ev.PreventDefault()
				if !extend && hasSel {
					moveCaret(selEnd.row, selEnd.col)
				} else if curCol < len(lines[curRow]) {
					moveOrExtend(curRow, curCol+1, extend)
				} else if curRow < len(lines)-1 {
					moveOrExtend(curRow+1, 0, extend)
				}
			case (ev.Key == KeyHome && ev.Mod&^ModShift == 0) || ev.Matches("ctrl+a"):
				ev.StopPropagation()
				ev.PreventDefault()
				moveOrExtend(curRow, 0, extend)
			case (ev.Key == KeyEnd && ev.Mod&^ModShift == 0) || ev.Matches("ctrl+e"):
				ev.StopPropagation()
				ev.PreventDefault()
				moveOrExtend(curRow, len(lines[curRow]), extend)
			case ev.Key == KeyBackspace && ev.Mod == ModNone:
				ev.StopPropagation()
				ev.PreventDefault()
				if hasSel {
					next, r, col := deleteSelectedRange(lines, selStart, selEnd)
					commitLines(next, r, col)
				} else if curCol > 0 {
					next := append([][]string(nil), lines...)
					next[curRow] = spliceGraphemes(lines[curRow], curCol-1, curCol)
					commitLines(next, curRow, curCol-1)
				} else if curRow > 0 {
					commitLines(mergeTextLines(lines, curRow-1), curRow-1, len(lines[curRow-1]))
				}
			case ev.Key == KeyDelete && ev.Mod == ModNone:
				ev.StopPropagation()
				ev.PreventDefault()
				if hasSel {
					next, r, col := deleteSelectedRange(lines, selStart, selEnd)
					commitLines(next, r, col)
				} else if curCol < len(lines[curRow]) {
					next := append([][]string(nil), lines...)
					next[curRow] = spliceGraphemes(lines[curRow], curCol, curCol+1)
					commitLines(next, curRow, curCol)
				} else if curRow < len(lines)-1 {
					commitLines(mergeTextLines(lines, curRow), curRow, curCol)
				}
			case isPrintableKey(ev):
				ev.StopPropagation()
				ev.PreventDefault()
				if p.CharLimit > 0 {
					selN := 0
					if hasSel {
						selN = selectionGraphemeCount(lines, selStart, selEnd)
					}
					if textAreaGraphemeCount(lines)-selN+1 > p.CharLimit {
						return
					}
				}
				baseLines := lines
				baseRow, baseCol := curRow, curCol
				if hasSel {
					baseLines, baseRow, baseCol = deleteSelectedRange(lines, selStart, selEnd)
				}
				next := append([][]string(nil), baseLines...)
				next[baseRow] = spliceGraphemes(baseLines[baseRow], baseCol, baseCol, string(printableRune(ev)))
				commitLines(next, baseRow, baseCol+1)
			}
		},
	}, Col(Props{
		Ref:    measureRef,
		Cursor: hwCursor,
		Style:  NewStyle().WPct(100).Grow(1).Clip(),
		OnWheel: wheelRows(func(delta int) {
			setManual(true)
			setTopRow(max(0, min(totalDisplayRows-visRows, topRow+delta)))
		}),
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button != MouseLeft || p.Disabled {
				return
			}
			ev.StopPropagation()
			focus.Focus()
			pos := hitPos(ev.LocalX, ev.LocalY)
			dragging.Current = true
			if ev.Mod.Has(ModShift) {
				anchor := textPos{row: curRow, col: curCol}
				if hasSel {
					anchor = textPos{row: anchorRow, col: anchorCol}
				}
				dragAnchor.Current = anchor
				moveOrExtend(pos.row, pos.col, true)
			} else {
				dragAnchor.Current = pos
				moveCaret(pos.row, pos.col)
			}
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action != MouseDrag || !dragging.Current || p.Disabled {
				return
			}
			ev.StopPropagation()
			pos := hitPos(ev.LocalX, ev.LocalY)
			anchor := dragAnchor.Current
			if manual {
				setManual(false)
			}
			setCaret(textAreaCaret{
				row:       pos.row,
				col:       pos.col,
				hasSel:    pos != anchor,
				anchorRow: anchor.row,
				anchorCol: anchor.col,
			})
		},
		OnMouseUp: func(ev *MouseEvent) {
			if ev.Button == MouseLeft {
				dragging.Current = false
			}
		},
	}, rowNodes...))
})

type switchGraphic struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Tinted   bool
	Depth    int
	Role     ColorRole
}

func (d switchGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	accentOK := th.accentOr(d.Role, th.Primary)
	material := th.BG
	if d.Tinted {
		material = Mix(th.BG, th.RoleColor(d.Role), 0.02)
	}
	ml := controlWell(material, 0.25, -2, d.Depth, switchDefaultDepth, th, th.Light)
	railOK := ml.bodyOK
	if d.Checked {
		railOK = accentOK
	}
	knobOK := NeoWhite
	if d.Disabled {
		railOK = material
		if d.Checked {
			railOK = Mix(th.BG, th.FG, 0.10)
		}
		knobOK = th.disabledInk()
	}

	canvas := okRGB(th.BG)
	rail := okRGB(railOK)
	lit := okRGB(ml.lightPeak)
	dark := okRGB(ml.darkPeak)
	knob := okRGB(knobOK)
	focusRing := okRGB(th.Primary)
	if d.Checked && (d.Role == RoleDefault || d.Role == RolePrimary) {
		focusRing = okRGB(th.FGHighlight)
	}
	border := okRGB(th.Border.BlendOver(th.BG))

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	cx, cy := physW*0.5, physH*0.5
	hy := max(3.0, physH*0.5*switchRailPx*controlScale)
	hx := min(physW*0.5-0.5, hy*switchRailAspc)
	rad := hy
	sigma := max(1.0, hy*0.36)
	offX := ml.lx * max(0.8, hy*0.24)
	offY := ml.ly * max(0.8, hy*0.24)
	knobR := max(2.0, hy*switchKnobPx/switchRailPx)
	knobCX := (cx - hx) + hy
	if d.Checked {
		knobCX = (cx + hx) - hy
	}

	shadeFramebuffer(fb, func(fx, fy float64) (float64, float64, float64) {
		dist := sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)
		cov := clamp01(0.5 - dist)
		if cov <= 0 {
			return canvas[0], canvas[1], canvas[2]
		}
		var in rgbF
		if d.Disabled {
			in = rail
			if dist > -1.0 {
				in = mixRGB(in, border, clamp01(dist+1.0))
			}
		} else {
			in = insetWell(sdRoundedBox(fx+offX, fy+offY, cx, cy, hx, hy, rad), sdRoundedBox(fx-offX, fy-offY, cx, cy, hx, hy, rad), sigma, rail, dark, lit, 0.70, 0.64)
			if d.Focused && dist > -1.6 {
				in = mixRGB(in, focusRing, clamp01(1.0-(-dist)/1.6)*0.88)
			}
			dShd := math.Hypot(fx-(knobCX-ml.lx*1.2), fy-(cy-ml.ly*1.2)) - knobR
			in = mixRGB(in, dark, gaussianShadowWeight(dShd, max(1.0, knobR*0.40))*0.60)
		}
		dk := math.Hypot(fx-knobCX, fy-cy) - knobR
		if kc := clamp01(0.5 - dk); kc > 0 {
			kcol := knob
			if !d.Disabled {
				kcol = raisedKnob((fx-knobCX)/max(1, knobR), (fy-cy)/max(1, knobR), ml, knob, dark, lit)
			}
			in = mixRGB(in, kcol, kc)
		}
		out := mixRGB(canvas, in, cov)
		return out[0], out[1], out[2]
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
	}
	if d.Disabled {
		rail = Mix(rail, th.BGSecondary, .62)
	}

	if buf.Caps.RoundedCaps && r.W >= 4 {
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

func useToggle(c *Ctx, value *bool, initial, disabled bool, onChange func(bool)) (bool, func()) {
	checked, set := useControlValue(c, value, initial, onChange)
	return checked, func() {
		if !disabled {
			set(!checked)
		}
	}
}

func toggleRow(th *Theme, focus FocusHandle, autoFocus, disabled bool, st Style, label string, indicator Node, toggle func()) Node {
	var lblNode Node
	if label != "" {
		lblFG := th.FG
		var attrs TextAttr
		if focus.Visible && !disabled {
			lblFG = th.Primary
			attrs |= AttrBold
		}
		if disabled {
			lblFG = th.disabledInk()
			attrs |= AttrDim
		}
		lblNode = Text(label, Style{FG: lblFG, Attrs: attrs, TextWrap: WrapNone, NoShrink: true})
	}

	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	if !disabled {
		st.MouseShape = MouseShapePointer
	}

	return Row(Props{
		ID:        focus.ID,
		Focusable: !disabled,
		AutoFocus: !disabled && autoFocus,
		Style:     st,
		OnClick: func(ev *MouseEvent) {
			ev.StopPropagation()
			toggle()
		},
		OnKeyDown: func(ev *KeyEvent) {
			if (ev.Key == KeySpace || ev.Key == KeyEnter) && ev.Mod == ModNone {
				ev.StopPropagation()
				ev.PreventDefault()
				toggle()
			}
		},
	}, indicator, lblNode)
}

var switchComp = Component(func(c *Ctx, p SwitchProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})

	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, p.Disabled, p.OnChange)

	depth := controlDepth(p.Elevation, switchDefaultDepth)
	pillNode := graphic(switchGraphic{Checked: checked, Focused: focus.Visible && !p.Disabled, Disabled: p.Disabled,
		Tinted: p.Tinted, Depth: depth, Role: p.Role}, Props{Style: NewStyle().W(4).H(1).Fixed()})

	return toggleRow(&th, focus, p.AutoFocus, p.Disabled, p.Style, p.Label, pillNode, toggle)
})

type checkboxGraphic struct {
	Checked       bool
	Indeterminate bool
	Focused       bool
	Disabled      bool
	Role          ColorRole
}

func (d checkboxGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	accentOK := th.accentOr(d.Role, th.Primary)
	if d.Disabled {
		accentOK = th.disabledInk()
	}
	ml := resolveMorphLighting(-2, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light)
	tileOK := ml.bodyOK
	selected := d.Checked || d.Indeterminate
	if d.Disabled {
		tileOK = th.BG
	} else if selected {
		tileOK = accentOK
		accentOK = contrastInk(tileOK)
	}

	canvas := okRGB(th.BG)
	tile := okRGB(tileOK)
	lit := okRGB(ml.lightPeak)
	dark := okRGB(ml.darkPeak)
	acc := okRGB(accentOK)
	prim := okRGB(th.Primary)
	border := okRGB(th.Border.BlendOver(th.BG))

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	cx, cy := physW*0.5, physH*0.5
	h := max(3.0, physH*0.5*checkboxSidePx*controlScale)
	rad := h * checkboxRadiusPx / (checkboxSidePx / 2)
	sigma := max(1.0, h*0.28)
	offX := ml.lx * h * 0.22
	offY := ml.ly * h * 0.22
	u := h * checkboxUnit
	checkHW := max(0.8, u)
	barHW := max(0.7, u*0.625)

	shadeFramebuffer(fb, func(fx, fy float64) (float64, float64, float64) {
		dist := sdRoundedBox(fx, fy, cx, cy, h, h, rad)
		cov := clamp01(0.5 - dist)
		if cov <= 0 {
			return canvas[0], canvas[1], canvas[2]
		}
		in := tile
		if !selected && !d.Disabled {
			in = insetWell(sdRoundedBox(fx+offX, fy+offY, cx, cy, h, h, rad), sdRoundedBox(fx-offX, fy-offY, cx, cy, h, h, rad), sigma, tile, dark, lit, .48, .42)
		}
		if d.Focused {
			ring := prim
			if selected && (d.Role == RoleDefault || d.Role == RolePrimary) {
				ring = okRGB(th.FGHighlight)
			}
			in = mixRGB(in, ring, clamp01(dist+2))
		} else if !selected {
			in = mixRGB(in, border, clamp01(dist+1.5))
		}
		switch {
		case d.Indeterminate:
			dm := sdSegment(fx, fy, cx-5*u, cy, cx+5*u, cy) - barHW
			in = mixRGB(in, acc, clamp01(0.5-dm))
		case d.Checked:
			d1 := sdSegment(fx, fy, cx-4*u, cy-0.25*u, cx-1*u, cy+2.5*u)
			d2 := sdSegment(fx, fy, cx-1*u, cy+2.5*u, cx+4*u, cy-2.5*u)
			dc := min(d1, d2) - checkHW
			in = mixRGB(in, acc, clamp01(0.5-dc))
		}
		out := mixRGB(canvas, in, cov)
		return out[0], out[1], out[2]
	})
}

func (d checkboxGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	accent := th.accentOr(d.Role, th.Primary)
	selected := d.Checked || d.Indeterminate
	if !selected {
		fg := th.FGSecondary
		if d.Focused {
			fg = accent
		}
		if d.Disabled {
			fg = th.disabledInk()
		}
		cx := r.X + r.W/2
		buf.setRune(cx, r.Y, '□', fg, NoColor)
		return
	}

	tile := accent
	if d.Disabled {
		tile = Mix(tile, th.BGSecondary, .55)
	}
	glyph := '✓'
	if d.Indeterminate {
		glyph = '−'
	}
	ink := contrastInk(tile)
	if d.Disabled {
		ink = th.disabledInk()
	}
	if d.Focused && !d.Disabled {
		tile = Mix(tile, th.ShadowLight, .18)
	}
	attrs := AttrBold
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
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})

	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, p.Disabled, p.OnChange)

	boxNode := graphic(checkboxGraphic{Checked: checked, Indeterminate: p.Indeterminate, Focused: focus.Visible && !p.Disabled,
		Disabled: p.Disabled, Role: p.Role}, Props{Style: NewStyle().W(3).H(1).Fixed()})

	return toggleRow(&th, focus, p.AutoFocus, p.Disabled, p.Style, p.Label, boxNode, toggle)
})

type radioGraphic struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Role     ColorRole
}

func (d radioGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	accentOK := th.accentOr(d.Role, th.Primary)
	if d.Disabled {
		accentOK = th.disabledInk()
	}
	ml := resolveMorphLighting(-2, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light)
	canvas := okRGB(th.BG)
	well := okRGB(ml.bodyOK)
	lit := okRGB(ml.lightPeak)
	dark := okRGB(ml.darkPeak)
	acc := okRGB(accentOK)
	accLit := okRGB(accentOK.DeltaL(0.12))
	prim := okRGB(th.Primary)
	border := okRGB(th.Border.BlendOver(th.BG))

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	cx, cy := physW*0.5, physH*0.5
	outerR := max(3.0, physH*0.5*radioSidePx*controlScale)
	orbR := outerR * radioDotFrac
	sigma := max(1.0, outerR*0.35)
	offX := ml.lx * outerR * 0.25
	offY := ml.ly * outerR * 0.25

	shadeFramebuffer(fb, func(fx, fy float64) (float64, float64, float64) {
		dOuter := math.Hypot(fx-cx, fy-cy) - outerR
		cov := clamp01(0.5 - dOuter)
		if cov <= 0 {
			return canvas[0], canvas[1], canvas[2]
		}
		var in rgbF
		if d.Disabled {
			in = canvas
			if dOuter > -1.0 {
				in = mixRGB(in, border, clamp01(dOuter+1.0))
			}
		} else {
			in = insetWell(math.Hypot(fx-(cx-offX), fy-(cy-offY))-outerR, math.Hypot(fx-(cx+offX), fy-(cy+offY))-outerR, sigma, well, dark, lit, 0.78, 0.74)
			edge := border
			if d.Checked {
				edge = acc
			}
			if d.Focused {
				edge = prim
			}
			in = mixRGB(in, edge, clamp01(dOuter+1.8))
		}
		if d.Checked {
			if oc := clamp01(0.5 - (math.Hypot(fx-cx, fy-cy) - orbR)); oc > 0 {
				spec := lightSpec((fx-cx)/max(1, orbR), (fy-cy)/max(1, orbR), ml)
				in = mixRGB(in, mixRGB(acc, accLit, spec*0.5), oc)
			}
		}
		out := mixRGB(canvas, in, cov)
		return out[0], out[1], out[2]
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
		fg = th.FGDisabled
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
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})
	hovered, setHovered := UseState(c, false)
	dragging, setDragging := UseState(c, false)
	draggingRef := UseRef(c, false)
	UseEffect(c, func() Cleanup {
		if p.Disabled {
			draggingRef.Current = false
			if dragging {
				setDragging(false)
			}
		}
		return nil
	}, p.Disabled)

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

	val, setVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
	val = min(maxV, max(minV, val))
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
		next = min(maxV, max(minV, next))
		setVal(next)
	}

	scrubAt := func(ev *MouseEvent) {
		localX := ev.LocalX
		w := max(2, ev.CurrentTarget.ContentRect().W)
		r := clamp01(float64(localX) / float64(w-1))
		commitVal(minV + r*(maxV-minV))
	}

	accent := th.accentOr(p.Role, th.Primary)
	if p.Disabled {
		accent = th.disabledInk()
	}
	depth := controlDepth(p.Elevation, rangeDefaultDepth)

	trackStyle := NewStyle().Grow(1).H(1)
	if !p.Style.Height.IsAuto() {
		trackStyle = NewStyle().Grow(1).HPct(100)
	}
	trackBox := graphic(sliderGraphic{
		Ratio:   ratio,
		Hovered: hovered && !p.Disabled,
		Focused: focus.Visible && !p.Disabled,
		Active:  dragging && !p.Disabled,
		Depth:   depth,
		Ticks:   p.Ticks,
		Accent:  accent,
	}, Props{
		Style: trackStyle,
		OnMouseEnter: func(*MouseEvent) {
			if !p.Disabled {
				setHovered(true)
			}
		},
		OnMouseLeave: func(*MouseEvent) {
			setHovered(false)
		},
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button == MouseLeft && !p.Disabled {
				ev.StopPropagation()
				draggingRef.Current = true
				setDragging(true)
				scrubAt(ev)
			}
		},
		OnMouseUp: func(ev *MouseEvent) {
			if ev.Button == MouseLeft || ev.Button == MouseNone {
				draggingRef.Current = false
				setDragging(false)
			}
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag && ev.Button == MouseLeft && draggingRef.Current && !p.Disabled {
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
		} else if focus.Visible {
			lblFG = accent
			lblAttrs |= AttrBold
		}
		beforeNode = Text(p.Label, Style{FG: lblFG, Attrs: lblAttrs, TextWrap: WrapTruncate})
	}
	if p.ShowValue {
		format := func(x float64) string { return fmt.Sprintf("%g", math.Round(x*100)/100) }
		valStr := format(val)
		width := max(len(valStr), len(format(minV)), len(format(maxV)))
		if step != math.Trunc(step) && width < 4 {
			width = 4
		}
		afterNode = Text(valStr, NewStyle().W(width).AlignText(TextRight).FGColor(accent).Bold().NoWrapText().Fixed())
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	if !p.Disabled {
		st.MouseShape = MouseShapePointer
	}

	return Row(Props{
		ID:        focus.ID,
		Focusable: !p.Disabled,
		AutoFocus: !p.Disabled && p.AutoFocus,
		Style:     st,
		OnKeyDown: func(ev *KeyEvent) {
			if ev.Mod != ModNone {
				return
			}
			switch ev.Key {
			case KeyLeft, KeyDown:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(minV + (math.Ceil((val-minV)/step-1e-9)-1)*step)
			case KeyRight, KeyUp:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(minV + (math.Floor((val-minV)/step+1e-9)+1)*step)
			case KeyHome:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(minV)
			case KeyEnd:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(maxV)
			case KeyPageDown:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(val - step*4)
			case KeyPageUp:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(val + step*4)
			}
		},
	}, beforeNode, trackBox, afterNode)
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

// filteredChoice maps a filtered option row back to its index in Options.
type filteredChoice struct {
	origIdx   int
	score     int
	positions []int
}

func filterChoices[T comparable](options []Choice[T], query string, filterable, disableClientFilter bool) []filteredChoice {
	out := make([]filteredChoice, 0, len(options))
	q := ""
	if filterable && !disableClientFilter {
		q = strings.TrimSpace(query)
	}
	for i, o := range options {
		if q == "" {
			out = append(out, filteredChoice{origIdx: i})
			continue
		}
		if sc, pos, ok := FuzzyMatch(q, o.Label); ok {
			out = append(out, filteredChoice{origIdx: i, score: sc + 1000, positions: pos})
			continue
		}
		best := -1
		if o.Description != "" {
			if sc, _, ok := FuzzyMatch(q, o.Description); ok && sc > best {
				best = sc
			}
		}
		if o.Group != "" {
			if sc, _, ok := FuzzyMatch(q, o.Group); ok && sc > best {
				best = sc
			}
		}
		for _, kw := range o.Keywords {
			if kw == "" {
				continue
			}
			if sc, _, ok := FuzzyMatch(q, kw); ok && sc > best {
				best = sc
			}
		}
		if best >= 0 {
			out = append(out, filteredChoice{origIdx: i, score: best})
		}
	}
	if q != "" {
		slices.SortStableFunc(out, func(a, b filteredChoice) int {
			return cmp.Compare(b.score, a.score)
		})
	}
	return out
}

func customChoiceQuery[T comparable](options []Choice[T], query string, allowCustom, filterable, disabled bool) string {
	if !allowCustom || !filterable || disabled {
		return ""
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return ""
	}
	for _, o := range options {
		if o.Label == q {
			return ""
		}
	}
	return q
}

func buildChoiceRows[T comparable](options []Choice[T], filtered []filteredChoice, customQuery string) []choiceDisplayRow {
	rows := make([]choiceDisplayRow, 0, len(filtered)+1)
	lastGroup := ""
	for i, fc := range filtered {
		g := options[fc.origIdx].Group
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

func choiceLabelParts[T comparable](th *Theme, prefix string, o Choice[T], positions []int, fg Color, attrs TextAttr, disabled, highlighted, growLabel bool) []Node {
	if o.Description == "" && o.Badge == "" {
		return []Node{highlightedChoiceLabel(th, prefix, o.Label, positions, fg, attrs, growLabel)}
	}
	labelGrow := o.Description == "" && o.Badge != ""
	nodes := make([]Node, 0, 3)
	nodes = append(nodes, highlightedChoiceLabel(th, prefix, o.Label, positions, fg, attrs, labelGrow))
	if o.Description != "" {
		descFG := th.FGSecondary
		var descAttrs TextAttr
		if disabled {
			descFG = th.disabledInk()
			descAttrs |= AttrDim
		} else if !highlighted {
			descAttrs |= AttrDim
		}
		nodes = append(nodes, Text(o.Description, Style{FG: descFG, Attrs: descAttrs, TextWrap: WrapTruncate, FlexGrow: 1}))
	}
	if o.Badge != "" {
		badgeFG := th.FGSecondary
		var badgeAttrs TextAttr
		if disabled {
			badgeFG = th.disabledInk()
			badgeAttrs |= AttrDim
		} else if highlighted {
			badgeFG = th.Primary
			badgeAttrs |= AttrBold
		}
		nodes = append(nodes, Text(o.Badge, Style{FG: badgeFG, Attrs: badgeAttrs, TextWrap: WrapNone, NoShrink: true}))
	}
	return nodes
}

func highlightedChoiceLabel(th *Theme, prefix, label string, positions []int, fg Color, attrs TextAttr, grow bool) Node {
	if len(positions) == 0 {
		st := Style{FG: fg, Attrs: attrs, TextWrap: WrapTruncate}
		if grow {
			st.FlexGrow = 1
		}
		return Text(prefix+label, st)
	}
	baseSt := Style{FG: fg, Attrs: attrs}
	matchSt := Style{FG: th.Primary, Attrs: attrs | AttrBold | AttrUnderline}
	spans := styleRuneIndices(label, positions, matchSt, baseSt)
	if prefix != "" {
		spans = append([]Span{S(prefix, baseSt)}, spans...)
	}
	st := NewStyle().Truncate()
	if grow {
		st = st.Grow(1)
	}
	return RichText(Props{Style: st}, spans...)
}

type choiceWindowOpts[T comparable] struct {
	options             []Choice[T]
	query               string
	filterable          bool
	disableClientFilter bool
	customQuery         string
	active              bool
	computePage         func(count int) int
	revealOnClamp       bool
}

type choiceWindow[T comparable] struct {
	filtered     []filteredChoice
	rows         []choiceDisplayRow
	count        int
	page         int
	hiIdx        int
	top          int
	setHiIdx     func(int)
	setTop       func(int)
	next         func(i, delta int) int
	reveal       func(i int)
	reset        func()
	isCustom     func(i int) bool
	handleNavKey func(ev *KeyEvent, allowVimJK bool) bool
}

// useChoiceWindow shares fuzzy filtering, group headers, custom entry rows, disabled-item skipping,
// highlight clamping, scroll windowing, and keyboard navigation between [Select] and [MultiSelect].
func useChoiceWindow[T comparable](c *Ctx, opts choiceWindowOpts[T]) choiceWindow[T] {
	hiIdx, setHiIdx := UseState(c, 0)
	top, setTop := UseState(c, 0)
	prevQuery := UseRef(c, opts.query)

	filtered := UseMemo(c, func() []filteredChoice {
		return filterChoices(opts.options, opts.query, opts.filterable, opts.disableClientFilter)
	}, opts.options, opts.query, opts.filterable, opts.disableClientFilter)
	rows := UseMemo(c, func() []choiceDisplayRow {
		return buildChoiceRows(opts.options, filtered, opts.customQuery)
	}, opts.options, filtered, opts.customQuery)

	count := len(rows)
	page := max(1, opts.computePage(count))

	if opts.filterable && opts.query != prevQuery.Current {
		prevQuery.Current = opts.query
		hiIdx, top = 0, 0
		setHiIdx(0)
		setTop(0)
	}

	disabled := func(i int) bool {
		row := rows[i]
		switch row.kind {
		case choiceRowGroup:
			return true
		case choiceRowCustom:
			return false
		default:
			return opts.options[filtered[row.filteredAt].origIdx].Disabled
		}
	}
	if opts.active {
		if count == 0 {
			hiIdx, top = 0, 0
		} else {
			hiIdx = max(0, min(hiIdx, count-1))
			if disabled(hiIdx) {
				hiIdx = nearestEnabled(count, hiIdx, 1, hiIdx, disabled)
			}
			if opts.revealOnClamp {
				top = windowReveal(top, hiIdx, page, count)
				if page > 1 && top == hiIdx && hiIdx > 0 && rows[hiIdx-1].kind == choiceRowGroup {
					top = hiIdx - 1
				}
			} else {
				top = max(0, min(max(0, count-page), top))
			}
		}
	}

	next := func(i, delta int) int {
		if count == 0 {
			return 0
		}
		return enabledItem(count, i, delta, hiIdx, disabled)
	}
	reveal := func(i int) {
		if count == 0 {
			setHiIdx(0)
			setTop(0)
			return
		}
		nextTop := windowReveal(top, i, page, count)
		if page > 1 && nextTop == i && i > 0 && rows[i-1].kind == choiceRowGroup {
			nextTop = i - 1
		}
		setHiIdx(i)
		setTop(nextTop)
	}
	reset := func() {
		setHiIdx(0)
		setTop(0)
	}
	isCustom := func(i int) bool {
		return i >= 0 && i < len(rows) && rows[i].kind == choiceRowCustom
	}
	handleNavKey := func(ev *KeyEvent, allowVimJK bool) bool {
		if ev.Mod.Has(ModAlt) {
			return false
		}
		switch {
		case (ev.Key == KeyUp && ev.Mod == ModNone) || (allowVimJK && ev.Matches("k")):
			reveal(next(hiIdx-1, -1))
		case (ev.Key == KeyDown && ev.Mod == ModNone) || (allowVimJK && ev.Matches("j")):
			reveal(next(hiIdx+1, 1))
		case ev.Key == KeyHome && ev.Mod == ModNone:
			reveal(next(0, 1))
		case ev.Key == KeyEnd && ev.Mod == ModNone:
			reveal(next(count-1, -1))
		case ev.Key == KeyPageUp && ev.Mod == ModNone:
			reveal(next(max(0, hiIdx-page), -1))
		case ev.Key == KeyPageDown && ev.Mod == ModNone:
			reveal(next(min(count-1, hiIdx+page), 1))
		default:
			return false
		}
		ev.StopPropagation()
		ev.PreventDefault()
		return true
	}

	return choiceWindow[T]{
		filtered:     filtered,
		rows:         rows,
		count:        count,
		page:         page,
		hiIdx:        hiIdx,
		top:          top,
		setHiIdx:     setHiIdx,
		setTop:       setTop,
		next:         next,
		reveal:       reveal,
		reset:        reset,
		isCustom:     isCustom,
		handleNavKey: handleNavKey,
	}
}

var confirmComp = Component(func(c *Ctx, p ConfirmProps) Node {
	th := UseTheme(c)
	services := c.services()
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: p.Disabled})

	val, setVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)

	affirm := p.Affirmative
	if affirm == "" {
		affirm = "Yes"
	}
	neg := p.Negative
	if neg == "" {
		neg = "No"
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
				Style:    NewStyle().PadXY(2, 0).Fixed(),
				OnClick: func() {
					focus.Focus()
					choose(target, true)
				},
			},
			focused: active && focus.Visible && !p.Disabled,
		})
	}

	yesBtn := choiceBtn(affirm, true, yesRole)
	noBtn := choiceBtn(neg, false, noRole)

	onKeyDown := func(ev *KeyEvent) {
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
			if services != nil && services.hasOtherFocusable(focus.ID) {
				return
			}
			choose(!val, false)
		case (ev.Key == KeyEnter || ev.Key == KeySpace) && ev.Mod == ModNone:
			choose(val, true)
		default:
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
	}

	titleFG := th.FG
	if p.Disabled {
		titleFG = th.disabledInk()
	}

	if p.Inline {
		st := p.Style
		st.FlexDirection = FlexRow
		st.AlignItems = AlignCenter
		if st.Gap == 0 {
			st.Gap = 2
		}
		st.NoShrink = true
		var parts []Node
		if p.Title != "" {
			parts = append(parts, Text(p.Title, Style{FG: titleFG, Attrs: AttrBold, TextWrap: WrapNone, NoShrink: true}))
		}
		if p.Description != "" {
			parts = append(parts, Text(p.Description, Style{FG: th.FGSecondary, TextWrap: WrapTruncate}))
		}
		parts = append(parts, Row(Props{Style: NewStyle().GapAll(1).Align(AlignCenter).Fixed()}, yesBtn, noBtn))
		return Row(Props{
			ID:        focus.ID,
			Focusable: !p.Disabled,
			AutoFocus: !p.Disabled && p.AutoFocus,
			Style:     st,
			OnKeyDown: onKeyDown,
		}, parts...)
	}

	st := p.Style
	st.FlexDirection = FlexColumn
	if st.Padding == (Edges{}) {
		st.Padding = PadXY(2, 1)
	}
	if st.Gap == 0 {
		st.Gap = 1
	}
	st.NoShrink = true

	var body []Node
	if p.Title != "" {
		body = append(body, Text(p.Title, Style{FG: titleFG, Attrs: AttrBold}))
	}
	if p.Description != "" {
		descFG := th.FGSecondary
		if p.Disabled {
			descFG = th.disabledInk()
		}
		body = append(body, Text(p.Description, Style{FG: descFG}))
	}
	body = append(body, Row(Props{Style: NewStyle().GapAll(2).Align(AlignCenter).Fixed()}, yesBtn, noBtn))

	return Surface(SurfaceProps{
		ID:        focus.ID,
		Focusable: !p.Disabled,
		AutoFocus: !p.Disabled && p.AutoFocus,
		Elevation: 1,
		Rounded:   RadiusLG,
		Role:      p.Role,
		Focused:   focus.Visible && !p.Disabled,
		Style:     st,
		OnKeyDown: onKeyDown,
	}, body...)
})
