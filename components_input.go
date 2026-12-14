package matrix

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
)

// A supplied value belongs to the parent, including zero values. Without
// one, the default seeds local state once and changes still notify the parent.
func useControlValue[T any](c *Ctx, value *T, initial T, onChange func(T)) (T, func(T)) {
	local, set := UseState(c, initial)
	if value != nil {
		local = *value
	}
	return local, func(next T) {
		if value == nil {
			set(next)
		}
		if onChange != nil {
			onChange(next)
		}
	}
}

// ButtonVariant selects one appearance for a button.
type ButtonVariant uint8

// ButtonDefault uses the theme's standard raised surface.
const (
	ButtonDefault ButtonVariant = iota
	ButtonText
	ButtonFlat
	ButtonRaised
	ButtonSolid
	ButtonFilled
)

// ButtonProps configures a tactile Neo morphonic [Button].
type ButtonProps struct {
	Variant    ButtonVariant
	Label      string
	Icon       string
	Glass      bool
	Tinted     bool
	Convex     bool
	Borderless bool
	Shadow     bool
	Elevation  int
	Hover      int
	Active     int
	Rounded    Radius
	Role       ColorRole

	Toggle         bool
	Checked        *bool // When set, the parent owns the value.
	DefaultChecked bool
	Loading        bool
	Disabled       bool
	Pulse          bool
	Coalesce       bool
	Compact        bool // 1-row capsule button (default is 3-row tactile Neo button unless Variant is ButtonText)
	ID             string
	AutoFocus      bool
	Style          Style

	OnClick  func()
	OnChange func(bool)

	hoverRole ColorRole
}

const (
	buttonWaveCycle = 6 * time.Second
	buttonWaveSteps = 48
	buttonWaveTick  = buttonWaveCycle / buttonWaveSteps
)

var buttonComp = Component(func(c *Ctx, p ButtonProps) Node {
	th := UseTheme(c)
	app := UseApp(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	hovered, setHovered := UseState(c, false)
	pressedFlash, setPressedFlash := UseState(c, false)
	flashStop := UseRef(c, (Cleanup)(nil))
	UseEffect(c, func() Cleanup {
		return func() {
			if flashStop.Current != nil {
				flashStop.Current()
			}
		}
	}, OnMount)

	checkedState, setCheckedState := useControlValue(c, p.Checked, p.DefaultChecked, p.OnChange)

	wantWave := (p.Pulse || p.Coalesce) && !p.Disabled && th.Animations
	waveStep := usePhase(c, wantWave, buttonWaveTick, buttonWaveSteps)
	spinTick := usePhase(c, p.Loading && th.Animations, 80*time.Millisecond, len(spinnerFrames))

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
	lifted := !p.Disabled && (hovered || focus.Visible)

	if isToggled && baseElev >= 0 {
		baseElev = -2
		hoverDelta = 0
	}

	trigger := func() {
		if p.Disabled || p.Loading {
			return
		}
		if flashStop.Current != nil {
			flashStop.Current()
		}
		setPressedFlash(true)
		if clk := app.Clock(); clk != nil && th.Animations {
			flashStop.Current = clk.AfterFunc(120*time.Millisecond, func() {
				setPressedFlash(false)
			})
		} else {
			setPressedFlash(false)
		}
		if p.Toggle {
			setCheckedState(!checkedState)
		}
		if p.OnClick != nil {
			p.OnClick()
		}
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
		accent := th.Primary
		if p.Role != RoleDefault {
			accent = th.RoleColor(p.Role)
		}
		if isPressed {
			st.BG = Mix(th.BGSecondary, accent, .22)
		} else if (hovered || focus.Visible) && !p.Disabled {
			st.BG = Mix(th.BGSecondary, accent, .12)
		}
	}
	if p.Disabled {
		st.FG = th.FGDisabled.BlendOver(th.BGSecondary)
		if !borderless {
			st.BG = th.BGSecondary
		}
	} else if p.hoverRole != RoleDefault && (lifted || isPressed) {
		st.FG = th.RoleColor(p.hoverRole)
	} else if variant == ButtonText && focus.Visible && !isPressed {
		if p.Role != RoleDefault {
			st.FG = th.RoleColor(p.Role)
		} else {
			st.FG = th.FGHighlight
		}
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
	if solid || isToggled || focus.Visible {
		attrs = AttrBold
	}

	icon := p.Icon
	if p.Loading {
		icon = spinnerFrames[spinTick]
	}
	var parts []Node
	if icon != "" {
		parts = append(parts, Text(icon, Style{Attrs: attrs, TextWrap: WrapNone, NoShrink: true}))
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
		singleGlyph := compact && !borderless && len(c.Children()) == 0 &&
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
		ID:           focus.ID,
		Focusable:    !p.Disabled,
		AutoFocus:    p.AutoFocus,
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
		Focused:      focus.Visible && !p.Disabled,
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
			if ev.Key == KeyEnter || ev.Key == KeySpace {
				ev.StopPropagation()
				ev.PreventDefault()
				trigger()
			}
		},
	}, parts...)
})

// Button renders an interactive Neo morphonic button.
func Button(props ButtonProps, children ...Node) *Element {
	return buttonComp(props, children...)
}

// CloseButtonProps configures a compact Neo [CloseButton].
type CloseButtonProps struct {
	ID       string
	Disabled bool
	OnClick  func()
}

// CloseButton renders a compact `✕` close button that highlights in the danger role when hovered or focused.
func CloseButton(props CloseButtonProps) *Element {
	return Button(ButtonProps{
		ID:        props.ID,
		Icon:      "✕",
		Variant:   ButtonText,
		Rounded:   RadiusPill,
		Disabled:  props.Disabled,
		OnClick:   props.OnClick,
		hoverRole: RoleDanger,
	})
}

// ButtonGroupProps configures a shared Neo morphonic [ButtonGroup] container.
type ButtonGroupProps struct {
	Elevation int
	Vertical  bool
	Glass     bool
	Tinted    bool
	Rounded   Radius
	Gap       int
	Style     Style
	ID        string
}

// ButtonGroup arranges buttons inside a shared raised morphonic bar.
func ButtonGroup(props ButtonGroupProps, children ...Node) *Element {
	elev := props.Elevation
	if elev == 0 {
		elev = 2
	}
	rad := props.Rounded
	if rad == RadiusMD {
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

// Scan backwards only as far as the visible prefix, leaving one cell for the cursor.
func cursorWindow(line []string, cursor, width int) (start, x int) {
	start = cursor
	for start > 0 {
		w := max(1, StringWidth(line[start-1]))
		if x+w >= width {
			break
		}
		start--
		x += w
	}
	return start, x
}

// graphemesFitting also maps a mouse cell offset to a grapheme boundary.
func graphemesFitting(line []string, width int) int {
	for i, g := range line {
		width -= max(1, StringWidth(g))
		if width < 0 {
			return i
		}
	}
	return len(line)
}

// graphemeCursor maps a byte offset in s to a cursor index. An edit can merge
// with the clusters around it, so the cursor goes behind the cluster holding
// the offset.
// hasControlByte reports whether s may hold a control character: a C0 byte,
// DEL, or the lead byte shared by the C1 controls.
func hasControlByte(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c == 0x7f || c == 0xc2 {
			return true
		}
	}
	return false
}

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
		w += max(1, StringWidth(g))
	}
	return w
}

// textAreaCaret is the cursor of a [TextArea], with the position an edit
// started from in the same way as [inputCaret].
type textAreaCaret struct {
	row, col, prevRow, prevCol int
	base, want                 string
}

// inputCaret is a cursor index. An edit also keeps the index it started from,
// which stays in force while a controlling parent keeps the previous value.
type inputCaret struct {
	idx, prev  int
	base, want string
}

// InputProps configures a grapheme-aware single-line Neo [Input].
type InputProps struct {
	Value        *string // When set, the parent owns the value.
	DefaultValue string
	Placeholder  string
	Prefix       string
	Suffix       string
	Password     bool
	MaskRune     rune
	Disabled     bool
	ReadOnly     bool
	Framed       bool // 3-row carved morphonic frame instead of compact 1-row capsule well
	Role         ColorRole
	Rounded      Radius
	ID           string
	AutoFocus    bool
	Style        Style
	OnChange     func(string)
	OnSubmit     func(string)
}

var inputComp = Component(func(c *Ctx, p InputProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	hovered, setHovered := UseState(c, false)
	measureRef, fieldRect := UseMeasure(c)

	internalVal, setInternalVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
	clusters := UseMemo(c, func() []string { return splitGraphemes(internalVal) }, internalVal)
	caret, setCaret := UseState(c, inputCaret{idx: len(clusters)})
	cursorIdx := caret.idx
	if caret.base != caret.want && internalVal == caret.base {
		cursorIdx = caret.prev
	}
	if cursorIdx > len(clusters) {
		cursorIdx = len(clusters)
	}
	if cursorIdx < 0 {
		cursorIdx = 0
	}
	setCursorIdx := func(i int) { setCaret(inputCaret{idx: i}) }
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

	mask := p.MaskRune
	if mask == 0 {
		mask = '•'
	}
	displayClusters := clusters
	if p.Password && len(clusters) > 0 {
		mStr := string(mask)
		displayClusters = make([]string, len(clusters))
		for i := range displayClusters {
			displayClusters[i] = mStr
		}
	}

	availW := max(1, fieldRect.W)
	curScroll, cursorCellX := cursorWindow(displayClusters, cursorIdx, availW)
	visible := displayClusters[curScroll:]
	fg := th.FG
	shown := strings.Join(visible[:graphemesFitting(visible, availW)], "")
	if len(clusters) == 0 && p.Placeholder != "" {
		shown = Truncate(p.Placeholder, availW, "…")
		fg = th.FGSecondary
	}
	if p.Disabled {
		fg = th.FGDisabled.BlendOver(th.BG)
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

	textCell := Box(Props{
		Ref:    measureRef,
		Cursor: hwCursor,
		Style:  NewStyle().Grow(1).H(1).Clip(),
		OnClick: func(ev *MouseEvent) {
			if p.Disabled {
				return
			}
			focus.Focus()
			setCursorIdx(curScroll + graphemesFitting(visible, ev.LocalX))
		},
	}, Text(shown, Style{FG: fg, TextWrap: WrapNone}))

	var children []Node
	if p.Prefix != "" {
		preFG := th.Primary
		if p.Disabled {
			preFG = th.FGDisabled.BlendOver(th.BG)
		}
		children = append(children, Text(p.Prefix, NewStyle().FGColor(preFG).NoWrapText().Fixed()))
	}
	children = append(children, textCell)
	if p.Suffix != "" {
		children = append(children, Text(p.Suffix, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()))
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		if p.Framed {
			st.Height = Cells(3)
		} else {
			st.Height = Cells(1)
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
	}

	rad := p.Rounded
	if rad == RadiusMD && !p.Framed {
		rad = RadiusPill
	}

	return Surface(SurfaceProps{
		ID:         focus.ID,
		Focusable:  !p.Disabled,
		AutoFocus:  p.AutoFocus,
		Elevation:  -2,
		Borderless: !p.Framed,
		Rounded:    rad,
		Role:       p.Role,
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
			ev.StopPropagation()
			// A single-line value holds no line breaks, tabs or other controls.
			clean := ev.Text
			if hasControlByte(clean) {
				clean = strings.Map(func(r rune) rune {
					switch {
					case r == '\n' || r == '\r' || r == '\t':
						return ' '
					case unicode.IsControl(r):
						return -1
					}
					return r
				}, strings.ReplaceAll(clean, "\r\n", "\n"))
			}
			if clean == "" {
				return
			}
			head := strings.Join(clusters[:cursorIdx], "") + clean
			propose(head+strings.Join(clusters[cursorIdx:], ""), len(head))
		},
		OnKeyDown: func(ev *KeyEvent) {
			if p.Disabled {
				return
			}
			switch {
			case ev.Key == KeyEnter:
				if p.OnSubmit != nil {
					ev.StopPropagation()
					ev.PreventDefault()
					p.OnSubmit(internalVal)
				}
			case ev.Key == KeyLeft || ev.Matches("ctrl+b"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(max(0, cursorIdx-1))
			case ev.Key == KeyRight || ev.Matches("ctrl+f"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(min(len(clusters), cursorIdx+1))
			case ev.Key == KeyHome || ev.Matches("ctrl+a"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(0)
			case ev.Key == KeyEnd || ev.Matches("ctrl+e"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCursorIdx(len(clusters))
			case ev.Key == KeyBackspace:
				ev.StopPropagation()
				ev.PreventDefault()
				if cursorIdx > 0 {
					next := make([]string, 0, len(clusters)-1)
					next = append(next, clusters[:cursorIdx-1]...)
					next = append(next, clusters[cursorIdx:]...)
					commitValue(next, cursorIdx-1)
				}
			case ev.Key == KeyDelete || ev.Matches("ctrl+d"):
				ev.StopPropagation()
				ev.PreventDefault()
				if cursorIdx < len(clusters) {
					next := make([]string, 0, len(clusters)-1)
					next = append(next, clusters[:cursorIdx]...)
					next = append(next, clusters[cursorIdx+1:]...)
					commitValue(next, cursorIdx)
				}
			case ev.Matches("ctrl+u"):
				ev.StopPropagation()
				ev.PreventDefault()
				commitValue(clusters[cursorIdx:], 0)
			case ev.Matches("ctrl+k"):
				ev.StopPropagation()
				ev.PreventDefault()
				commitValue(clusters[:cursorIdx], cursorIdx)
			case ev.Matches("ctrl+w"):
				ev.StopPropagation()
				ev.PreventDefault()
				i := cursorIdx
				for i > 0 && clusters[i-1] == " " {
					i--
				}
				for i > 0 && clusters[i-1] != " " {
					i--
				}
				next := make([]string, 0, len(clusters)-(cursorIdx-i))
				next = append(next, clusters[:i]...)
				next = append(next, clusters[cursorIdx:]...)
				commitValue(next, i)
			case (ev.Key == KeyRune || ev.Key == KeySpace) && ev.Mod&^(ModShift) == 0 && ev.Rune != 0:
				ev.StopPropagation()
				ev.PreventDefault()
				ins := string(ev.Rune)
				next := make([]string, 0, len(clusters)+1)
				next = append(next, clusters[:cursorIdx]...)
				next = append(next, ins)
				next = append(next, clusters[cursorIdx:]...)
				commitValue(next, cursorIdx+1)
			}
		},
	}, children...)
})

// Input renders a grapheme-aware single-line Neo morphonic text input.
func Input(props InputProps) *Element {
	return inputComp(props)
}

// TextAreaProps configures a multi-line grapheme-aware Neo [TextArea].
type TextAreaProps struct {
	Value           *string // When set, the parent owns the value.
	DefaultValue    string
	Placeholder     string
	Rows            int
	ShowLineNumbers bool
	Disabled        bool
	ReadOnly        bool
	Role            ColorRole
	ID              string
	AutoFocus       bool
	Style           Style
	OnChange        func(string)
	OnSubmit        func(string) // Invoked on Ctrl+Enter / Alt+Enter
}

var textAreaComp = Component(func(c *Ctx, p TextAreaProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	measureRef, vpRect := UseMeasure(c)

	val, setVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)
	lines := UseMemo(c, func() [][]string {
		raw := strings.Split(strings.ReplaceAll(val, "\r\n", "\n"), "\n")
		lines := make([][]string, len(raw))
		for i, line := range raw {
			lines[i] = splitGraphemes(line)
		}
		return lines
	}, val)

	caret, setCaret := UseState(c, textAreaCaret{row: len(lines) - 1, col: len(lines[len(lines)-1])})
	curRow, curCol := caret.row, caret.col
	if caret.base != caret.want && val == caret.base {
		curRow, curCol = caret.prevRow, caret.prevCol
	}
	moveCaret := func(r, col int) { setCaret(textAreaCaret{row: r, col: col}) }
	topRow, setTopRow := UseState(c, 0)
	manual, setManual := UseState(c, false)

	curRow = max(0, min(len(lines)-1, curRow))
	curCol = max(0, min(len(lines[curRow]), curCol))

	// Keep the intrinsic height independent from the last constrained
	// viewport, so shrinking a form cannot permanently collapse its editor.
	rows := p.Rows
	if rows <= 0 {
		rows = 3
	}
	visRows := rows
	if vpRect.H > 0 {
		visRows = vpRect.H
	}
	topRow = max(0, min(len(lines)-visRows, topRow))
	if !manual {
		if y := max(curRow-visRows+1, min(curRow, topRow)); y != topRow {
			topRow = y
			setTopRow(y)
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
		setCaret(textAreaCaret{row: r, col: col, prevRow: curRow, prevCol: curCol, base: val, want: joined})
		setVal(joined)
	}

	gutterW := 0
	if p.ShowLineNumbers {
		gutterW = len(strconv.Itoa(len(lines))) + 2
		if vpRect.W <= gutterW {
			gutterW = 0
		}
	}
	availW := max(1, vpRect.W-gutterW)
	left, cursorX := cursorWindow(lines[curRow], curCol, availW)
	// Every row scrolls by the cells hidden left of the cursor row.
	leftCells := lineCells(lines[curRow], left)
	scrolled := func(r int) int {
		if r == curRow {
			return left
		}
		return graphemesFitting(lines[r], leftCells)
	}
	visibleLine := func(r int) []string {
		return lines[r][scrolled(r):]
	}

	rowNodes := make([]Node, 0, min(visRows, len(lines)))
	for r := topRow; r < min(len(lines), topRow+visRows); r++ {
		line := visibleLine(r)
		lineStr := strings.Join(line[:graphemesFitting(line, availW)], "")
		fg, numFG := th.FG, th.FGSecondary
		style := NewStyle().WPct(100).H(1).Fixed().NoWrapText()
		if r == curRow && focus.Focused && !p.Disabled {
			numFG = th.Primary
			style.BG = th.Primary.Alpha(.08)
		}
		if val == "" {
			lineStr, fg = Truncate(p.Placeholder, availW, "…"), th.FGSecondary
		}
		if p.Disabled {
			fg = th.FGDisabled
		}
		var row *Element
		if gutterW > 0 {
			row = RichText(Props{Style: style},
				S(fmt.Sprintf("%*d  ", gutterW-2, r+1), NewStyle().FGColor(numFG)),
				S(lineStr, NewStyle().FGColor(fg)))
		} else {
			row = Text(lineStr, style.FGColor(fg))
		}
		rowNodes = append(rowNodes, row.Key(strconv.Itoa(r)))
	}

	var hwCursor Cursor
	if focus.Focused && !p.Disabled && curRow >= topRow && curRow < topRow+visRows {
		cx := gutterW + cursorX
		hwCursor = Cursor{
			Active: true,
			X:      min(max(0, vpRect.W-1), cx),
			Y:      curRow - topRow,
			Shape:  CursorBar,
			Blink:  true,
			Color:  th.Primary,
		}
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		st.Height = Cells(rows + 2 + st.Padding.Vertical())
	}
	if st.Padding == (Edges{}) {
		st.Padding = PadXY(1, 0)
	}
	st.MouseShape = MouseShapeText

	return Surface(SurfaceProps{
		ID:        focus.ID,
		Focusable: !p.Disabled,
		AutoFocus: p.AutoFocus,
		Elevation: -2,
		Role:      p.Role,
		Focused:   focus.Focused && !p.Disabled,
		Style:     st,
		OnPaste: func(ev *PasteEvent) {
			if p.Disabled || p.ReadOnly {
				return
			}
			ev.StopPropagation()
			// Line breaks split lines; a tab becomes a space and other controls are dropped.
			text := strings.Map(func(r rune) rune {
				switch {
				case r == '\n':
					return r
				case r == '\t':
					return ' '
				case unicode.IsControl(r):
					return -1
				}
				return r
			}, strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(ev.Text))
			pasted := strings.Split(text, "\n")
			if len(pasted) == 0 {
				return
			}
			before := append([]string(nil), lines[curRow][:curCol]...)
			after := append([]string(nil), lines[curRow][curCol:]...)
			next := make([][]string, 0, len(lines)+len(pasted)-1)
			next = append(next, lines[:curRow]...)
			if len(pasted) == 1 {
				ins := splitGraphemes(pasted[0])
				merged := append(before, ins...)
				merged = append(merged, after...)
				next = append(next, merged)
				next = append(next, lines[curRow+1:]...)
				commitLines(next, curRow, len(before)+len(ins))
				return
			}
			first := append(before, splitGraphemes(pasted[0])...)
			next = append(next, first)
			for _, mid := range pasted[1 : len(pasted)-1] {
				next = append(next, splitGraphemes(mid))
			}
			lastIns := splitGraphemes(pasted[len(pasted)-1])
			last := append(append([]string(nil), lastIns...), after...)
			next = append(next, last)
			next = append(next, lines[curRow+1:]...)
			commitLines(next, curRow+len(pasted)-1, len(lastIns))
		},
		OnKeyDown: func(ev *KeyEvent) {
			if p.Disabled {
				return
			}
			if manual {
				switch ev.Key {
				case KeyUp, KeyDown, KeyLeft, KeyRight, KeyHome, KeyEnd:
					setManual(false)
				}
			}
			switch {
			case ev.Key == KeyEnter && (ev.Mod.Has(ModCtrl) || ev.Mod.Has(ModAlt)):
				ev.StopPropagation()
				ev.PreventDefault()
				if p.OnSubmit != nil {
					p.OnSubmit(val)
				}
			case ev.Key == KeyEnter:
				ev.StopPropagation()
				ev.PreventDefault()
				before := append([]string(nil), lines[curRow][:curCol]...)
				after := append([]string(nil), lines[curRow][curCol:]...)
				next := make([][]string, 0, len(lines)+1)
				next = append(next, lines[:curRow]...)
				next = append(next, before, after)
				next = append(next, lines[curRow+1:]...)
				commitLines(next, curRow+1, 0)
			case ev.Key == KeyUp:
				ev.StopPropagation()
				ev.PreventDefault()
				if curRow > 0 {
					nr := curRow - 1
					moveCaret(nr, graphemesFitting(lines[nr], lineCells(lines[curRow], curCol)))
				}
			case ev.Key == KeyDown:
				ev.StopPropagation()
				ev.PreventDefault()
				if curRow < len(lines)-1 {
					nr := curRow + 1
					moveCaret(nr, graphemesFitting(lines[nr], lineCells(lines[curRow], curCol)))
				}
			case ev.Key == KeyLeft:
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol > 0 {
					moveCaret(curRow, curCol-1)
				} else if curRow > 0 {
					moveCaret(curRow-1, len(lines[curRow-1]))
				}
			case ev.Key == KeyRight:
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol < len(lines[curRow]) {
					moveCaret(curRow, curCol+1)
				} else if curRow < len(lines)-1 {
					moveCaret(curRow+1, 0)
				}
			case ev.Key == KeyHome || ev.Matches("ctrl+a"):
				ev.StopPropagation()
				ev.PreventDefault()
				moveCaret(curRow, 0)
			case ev.Key == KeyEnd || ev.Matches("ctrl+e"):
				ev.StopPropagation()
				ev.PreventDefault()
				moveCaret(curRow, len(lines[curRow]))
			case ev.Key == KeyBackspace:
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol > 0 {
					row := make([]string, 0, len(lines[curRow])-1)
					row = append(row, lines[curRow][:curCol-1]...)
					row = append(row, lines[curRow][curCol:]...)
					next := append([][]string(nil), lines...)
					next[curRow] = row
					commitLines(next, curRow, curCol-1)
				} else if curRow > 0 {
					prevLen := len(lines[curRow-1])
					merged := append(append([]string(nil), lines[curRow-1]...), lines[curRow]...)
					next := make([][]string, 0, len(lines)-1)
					next = append(next, lines[:curRow-1]...)
					next = append(next, merged)
					next = append(next, lines[curRow+1:]...)
					commitLines(next, curRow-1, prevLen)
				}
			case ev.Key == KeyDelete:
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol < len(lines[curRow]) {
					row := make([]string, 0, len(lines[curRow])-1)
					row = append(row, lines[curRow][:curCol]...)
					row = append(row, lines[curRow][curCol+1:]...)
					next := append([][]string(nil), lines...)
					next[curRow] = row
					commitLines(next, curRow, curCol)
				} else if curRow < len(lines)-1 {
					merged := append(append([]string(nil), lines[curRow]...), lines[curRow+1]...)
					next := make([][]string, 0, len(lines)-1)
					next = append(next, lines[:curRow]...)
					next = append(next, merged)
					next = append(next, lines[curRow+2:]...)
					commitLines(next, curRow, curCol)
				}
			case (ev.Key == KeyRune || ev.Key == KeySpace) && ev.Mod&^(ModShift) == 0 && ev.Rune != 0:
				ev.StopPropagation()
				ev.PreventDefault()
				row := make([]string, 0, len(lines[curRow])+1)
				row = append(row, lines[curRow][:curCol]...)
				row = append(row, string(ev.Rune))
				row = append(row, lines[curRow][curCol:]...)
				next := append([][]string(nil), lines...)
				next[curRow] = row
				commitLines(next, curRow, curCol+1)
			}
		},
	}, Col(Props{
		Ref:    measureRef,
		Cursor: hwCursor,
		Style:  NewStyle().WPct(100).Grow(1).Clip(),
		OnWheel: wheelRows(func(delta int) {
			setManual(true)
			setTopRow(max(0, min(len(lines)-visRows, topRow+delta)))
		}),
		OnClick: func(ev *MouseEvent) {
			if p.Disabled {
				return
			}
			focus.Focus()
			if manual {
				setManual(false)
			}
			r := max(0, min(len(lines)-1, topRow+max(0, ev.LocalY)))
			x := max(0, ev.LocalX-gutterW)
			col := graphemesFitting(visibleLine(r), x) + scrolled(r)
			moveCaret(r, col)
		},
	}, rowNodes...))
})

// TextArea renders a multi-line grapheme-aware Neo morphonic editor.
func TextArea(props TextAreaProps) *Element {
	return textAreaComp(props)
}

// SwitchProps configures a tactile Neo SDF pill toggle [Switch].
type SwitchProps struct {
	Checked        *bool // When set, the parent owns the value.
	DefaultChecked bool
	Label          string
	Disabled       bool
	Tinted         bool
	Elevation      int
	Role           ColorRole
	ID             string
	AutoFocus      bool
	Style          Style
	OnChange       func(bool)
}

type switchGraphic struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Tinted   bool
	Depth    int
	Role     ColorRole
}

func (d switchGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	accentOK := th.Primary
	if d.Role != RoleDefault {
		accentOK = th.RoleColor(d.Role)
	}
	material := th.BG
	if d.Tinted {
		material = Mix(th.BG, controlAccent(d.Role, th), 0.02)
	}
	ml := controlWell(material, 0.25, -2, d.Depth, switchDefaultDepth, th, th.Light)
	railOK := ml.bodyOK
	if d.Checked {
		railOK = accentOK
	}
	knobOK := NeoWhite
	if !d.Checked && th.Mode == ModeLight {
		knobOK = NeoWhite
	}
	if d.Disabled {
		railOK = material
		if d.Checked {
			railOK = Mix(th.BG, th.FG, 0.10)
		}
		knobOK = th.FGDisabled.BlendOver(th.BG)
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

	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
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
			lblFG = th.FGDisabled.BlendOver(th.BG)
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
		AutoFocus: autoFocus,
		Style:     st,
		OnClick: func(ev *MouseEvent) {
			ev.StopPropagation()
			toggle()
		},
		OnKeyDown: func(ev *KeyEvent) {
			if ev.Key == KeySpace || ev.Key == KeyEnter {
				ev.StopPropagation()
				ev.PreventDefault()
				toggle()
			}
		},
	}, indicator, lblNode)
}

var switchComp = Component(func(c *Ctx, p SwitchProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, p.Disabled, p.OnChange)

	depth := controlDepth(p.Elevation, switchDefaultDepth)
	pillNode := graphic(switchGraphic{Checked: checked, Focused: focus.Visible && !p.Disabled, Disabled: p.Disabled,
		Tinted: p.Tinted, Depth: depth, Role: p.Role}, Props{Style: NewStyle().W(4).H(1).Fixed()})

	return toggleRow(&th, focus, p.AutoFocus, p.Disabled, p.Style, p.Label, pillNode, toggle)
})

// Switch renders a tactile Neo morphonic toggle switch with convex knob and optional label.
func Switch(props SwitchProps) *Element {
	return switchComp(props)
}

// CheckboxProps configures a tactile Neo SDF [Checkbox].
type CheckboxProps struct {
	Checked        *bool // When set, the parent owns the value.
	DefaultChecked bool
	Indeterminate  bool
	Label          string
	Disabled       bool
	Role           ColorRole
	ID             string
	AutoFocus      bool
	Style          Style
	OnChange       func(bool)
}

type checkboxGraphic struct {
	Checked       bool
	Indeterminate bool
	Focused       bool
	Disabled      bool
	Role          ColorRole
}

func (d checkboxGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	accentOK := controlAccent(d.Role, th)
	if d.Role == RoleDefault && (d.Checked || d.Indeterminate) {
		accentOK = th.Primary
	}
	if d.Disabled {
		accentOK = th.FGDisabled.BlendOver(th.BG)
	}
	ml := resolveMorphLighting(morphVisual{Elevation: -2}, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light)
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
	sdSeg := func(px, py, ax, ay, bx, by float64) float64 {
		pax, pay := px-ax, py-ay
		bax, bay := bx-ax, by-ay
		t := clamp01((pax*bax + pay*bay) / max(1e-6, bax*bax+bay*bay))
		return math.Hypot(pax-bax*t, pay-bay*t)
	}
	checkHW := max(0.8, u)
	barHW := max(0.7, u*0.625)

	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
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
			dm := sdSeg(fx, fy, cx-5*u, cy, cx+5*u, cy) - barHW
			in = mixRGB(in, acc, clamp01(0.5-dm))
		case d.Checked:
			d1 := sdSeg(fx, fy, cx-4*u, cy-0.25*u, cx-1*u, cy+2.5*u)
			d2 := sdSeg(fx, fy, cx-1*u, cy+2.5*u, cx+4*u, cy-2.5*u)
			dc := min(d1, d2) - checkHW
			in = mixRGB(in, acc, clamp01(0.5-dc))
		}
		out := mixRGB(canvas, in, cov)
		return out[0], out[1], out[2]
	})
}

var checkboxComp = Component(func(c *Ctx, p CheckboxProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

	checked, toggle := useToggle(c, p.Checked, p.DefaultChecked, p.Disabled, p.OnChange)

	boxNode := graphic(checkboxGraphic{Checked: checked, Indeterminate: p.Indeterminate, Focused: focus.Visible && !p.Disabled,
		Disabled: p.Disabled, Role: p.Role}, Props{Style: NewStyle().W(3).H(1).Fixed()})

	return toggleRow(&th, focus, p.AutoFocus, p.Disabled, p.Style, p.Label, boxNode, toggle)
})

// Checkbox renders a tactile Neo morphonic checkbox with vector checkmark or indeterminate bar.
func Checkbox(props CheckboxProps) *Element {
	return checkboxComp(props)
}

// Choice is an option in a [RadioGroup] or [Select].
type Choice[T comparable] struct {
	Label    string
	Value    T
	Disabled bool
}

// RadioGroupProps configures a tactile Neo [RadioGroup].
type RadioGroupProps[T comparable] struct {
	Options      []Choice[T]
	Value        *T // When set, the parent owns the value.
	DefaultValue T
	Horizontal   bool
	Disabled     bool
	Role         ColorRole
	ID           string
	AutoFocus    bool
	Style        Style
	OnChange     func(T)
}

type radioGraphic struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Role     ColorRole
}

func (d radioGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	accentOK := th.Primary
	if d.Role != RoleDefault {
		accentOK = th.RoleColor(d.Role)
	}
	if d.Disabled {
		accentOK = th.FGDisabled.BlendOver(th.BG)
	}
	ml := resolveMorphLighting(morphVisual{Elevation: -2}, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light)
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

	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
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
				nx := (fx - cx) / max(1, orbR)
				ny := (fy - cy) / max(1, orbR)
				spec := clamp01(0.5 - 0.5*(nx*ml.lx+ny*ml.ly))
				in = mixRGB(in, mixRGB(acc, accLit, spec*0.5), oc)
			}
		}
		out := mixRGB(canvas, in, cov)
		return out[0], out[1], out[2]
	})
}

// RadioGroup renders an interactive Neo morphonic radio group with arrow-key & click selection.
func RadioGroup[T comparable](props RadioGroupProps[T]) *Element {
	return genericComponent("RadioGroup", props, func(c *Ctx, p RadioGroupProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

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
		accent := th.Primary
		if p.Role != RoleDefault {
			accent = th.RoleColor(p.Role)
		}
		items := make([]Node, 0, len(p.Options))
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
				item.Style = st.Grow(1).Justify(JustifyCenter).PadXY(2, 0).BGColor(bg)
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
			AutoFocus: p.AutoFocus,
			Style:     st,
			OnKeyDown: func(ev *KeyEvent) {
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
	Value        *float64 // When set, the parent owns the value.
	DefaultValue float64
	Min          float64
	Max          float64
	Step         float64
	Ticks        int
	Elevation    int
	Label        string
	ShowValue    bool
	Disabled     bool
	Role         ColorRole
	ID           string
	AutoFocus    bool
	Style        Style
	OnChange     func(float64)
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

	pix := fb.Pix
	w, h := fb.Width, fb.Height
	for y := range h {
		fy := float64(y) + 0.5
		rowOff := y * w * 4
		for x := range w {
			fx := float64(x) + 0.5
			var pr, pg, pb float64
			pt := 1.0 // transmittance (1 = transparent)
			blend := func(c rgbF, a float64) {
				if a <= 0 {
					return
				}
				a = clamp01(a)
				k := 1.0 - a
				pr = pr*k + c[0]*a
				pg = pg*k + c[1]*a
				pb = pb*k + c[2]*a
				pt *= k
			}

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
				blend(in, cov)
			}

			// Soft drop shadow beneath knob.
			dShd := math.Hypot(fx-knobCX, fy-(cy+1.4)) - knobR
			if sw := gaussianShadowWeight(dShd, max(1.6, knobR*0.38)) * shdAlpha; sw > 0.004 {
				blend(shdCol, sw)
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
					blend(rc, ring*0.92)
				}
			} else if d.Hovered {
				halo := clamp01(0.5 - (dk - 3.2))
				if halo > 0 {
					blend(acc, halo*0.20)
				}
			}

			// Crisp solid circular knob.
			if kc := clamp01(0.5 - dk); kc > 0 {
				k := knob
				if d.Active {
					k = mixRGB(knob, acc, 0.22)
				}
				blend(k, kc)
			}

			off := rowOff + x*4
			pix[off+0], pix[off+1], pix[off+2], pix[off+3] = resolveMorphRGBA(pr, pg, pb, pt, alphaOut, canvas)
		}
	}
}

var sliderComp = Component(func(c *Ctx, p SliderProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	hovered, setHovered := UseState(c, false)
	dragging, setDragging := UseState(c, false)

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

	accent := th.Primary
	if p.Role != RoleDefault {
		accent = th.RoleColor(p.Role)
	}
	if p.Disabled {
		accent = th.FGDisabled.BlendOver(th.BG)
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
			setDragging(false)
		},
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button == MouseLeft && !p.Disabled {
				ev.StopPropagation()
				setDragging(true)
				scrubAt(ev)
			}
		},
		OnMouseUp: func(ev *MouseEvent) {
			if ev.Button == MouseLeft {
				setDragging(false)
			}
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag && !p.Disabled {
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
			lblFG = th.FGDisabled.BlendOver(th.BG)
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
			width = min(4, max(width, len(valStr)))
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
		AutoFocus: p.AutoFocus,
		Style:     st,
		OnKeyDown: func(ev *KeyEvent) {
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

// Slider renders a tactile Neo morphonic range slider supporting keyboard & mouse drag scrubbing.
func Slider(props SliderProps) *Element {
	return sliderComp(props)
}

// SelectProps configures a tactile Neo dropdown [Select].
type SelectProps[T comparable] struct {
	Options      []Choice[T]
	Value        *T // When set, the parent owns the value.
	DefaultValue T
	Placeholder  string
	Disabled     bool
	Compact      bool
	Role         ColorRole
	ID           string
	AutoFocus    bool
	Style        Style
	OnChange     func(T)
}

// Search in the requested direction, staying put at either end.
func enabledItem(count, start, direction, fallback int, disabled func(int) bool) int {
	for i := start; i >= 0 && i < count; i += direction {
		if !disabled(i) {
			return i
		}
	}
	return fallback
}

// Select renders a tactile Neo dropdown trigger and floating Portal menu.
func Select[T comparable](props SelectProps[T]) *Element {
	return genericComponent("Select", props, func(c *Ctx, p SelectProps[T]) Node {
		th := UseTheme(c)
		win := UseWindowSize(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, trigRect := UseMeasure(c)

		open, setOpen := UseState(c, false)
		hovered, setHovered := UseState(c, false)
		hiIdx, setHiIdx := UseState(c, 0)
		top, setTop := UseState(c, 0)
		if open && (!focus.Focused || p.Disabled || len(p.Options) == 0) {
			open = false
			setOpen(false)
		}
		curVal, setCurVal := useControlValue(c, p.Value, p.DefaultValue, p.OnChange)

		activeLabel := p.Placeholder
		if activeLabel == "" {
			activeLabel = "Select…"
		}
		hasMatch := false
		matchIdx := 0
		maxOptW := 0
		for i, o := range p.Options {
			if w := StringWidth(o.Label); w > maxOptW {
				maxOptW = w
			}
			if o.Value == curVal {
				activeLabel = o.Label
				hasMatch = true
				matchIdx = i
			}
		}

		count := len(p.Options)
		disabled := func(i int) bool { return p.Options[i].Disabled }
		next := func(i, delta int) int { return enabledItem(count, i, delta, hiIdx, disabled) }
		menuW := min(max(16, win.W-2), max(16, trigRect.W, maxOptW+6))
		menu := anchorPanel(win, trigRect, menuW, count+2, false, false)
		// If neither side can fit a framed row, float across the trigger.
		if menu.H < 3 {
			menu.H = min(win.H, count+2)
			menu.Y = min(menu.Y, win.H-menu.H)
		}
		page := max(1, menu.H-2)
		reveal := func(i int) {
			setHiIdx(i)
			setTop(max(0, min(count-page, max(i-page+1, min(top, i)))))
		}
		show := func() {
			if count == 0 {
				return
			}
			i := enabledItem(count, matchIdx, 1, -1, disabled)
			if i < 0 {
				i = enabledItem(count, matchIdx, -1, -1, disabled)
			}
			if i < 0 {
				return
			}
			reveal(i)
			setOpen(true)
		}
		if open {
			hiIdx = min(hiIdx, count-1)
			if disabled(hiIdx) {
				hiIdx = next(hiIdx, 1)
				if disabled(hiIdx) {
					hiIdx = next(hiIdx, -1)
				}
			}
			top = max(0, min(count-page, max(hiIdx-page+1, min(top, hiIdx))))
		}

		commitIdx := func(idx int) {
			if idx < 0 || idx >= len(p.Options) || p.Options[idx].Disabled {
				return
			}
			setOpen(false)
			focus.Focus()
			setCurVal(p.Options[idx].Value)
		}

		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Cells(24)
		}
		if st.Height.IsAuto() {
			if p.Compact {
				st.Height = Cells(1)
			} else {
				st.Height = Cells(3)
			}
		}
		if st.Padding == (Edges{}) {
			if p.Compact {
				st.Padding = PadXY(2, 0)
			} else {
				st.Padding = PadXY(1, 0)
			}
		}
		if p.Compact && !st.BG.IsSet() {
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
		arrowFG := th.Primary
		if p.Role != RoleDefault {
			arrowFG = th.RoleColor(p.Role)
		}
		if p.Disabled {
			arrowFG = th.FGDisabled
		}
		arrow := "▾"
		if open {
			arrow = "▴"
		}

		var popup Node
		if open && len(p.Options) > 0 {
			end := min(count, top+page)
			optNodes := make([]Node, 0, end-top)
			for idx := top; idx < end; idx++ {
				o := p.Options[idx]
				isHi := idx == hiIdx
				isSel := hasMatch && o.Value == curVal
				fg := th.FG
				bg := NoColor
				var attrs TextAttr
				if o.Disabled {
					fg = th.FGDisabled.BlendOver(th.BG)
					attrs |= AttrDim
				} else if isHi {
					fg = th.Primary
					bg = th.FGHighlightBG
					attrs |= AttrBold
				} else if isSel {
					attrs |= AttrBold
				}
				prefix := "  "
				if isSel {
					prefix = "✓ "
				}
				optNodes = append(optNodes, Row(Props{
					Style: Style{
						Width:      Pct(100),
						Height:     Cells(1),
						Padding:    PadXY(1, 0),
						BG:         bg,
						AlignItems: AlignCenter,
						NoShrink:   true,
					},
					OnMouseEnter: func(*MouseEvent) {
						if !o.Disabled {
							setHiIdx(idx)
						}
					},
					OnClick: func(ev *MouseEvent) {
						ev.StopPropagation()
						commitIdx(idx)
					},
				}, Text(prefix+o.Label, Style{FG: fg, Attrs: attrs, TextWrap: WrapTruncate})).Key(fmt.Sprintf("sel-%d", idx)))
			}

			popup = PortalWith(PortalProps{ZIndex: overlayLevel(c, 350)},
				Box(Props{
					Style: NewStyle().WPct(100).HPct(100),
					OnWheel: wheelRows(func(delta int) {
						i := max(0, min(count-1, hiIdx+delta))
						dir := 1
						if delta < 0 {
							dir = -1
						}
						reveal(next(i, dir))
					}),
					OnClick: func(ev *MouseEvent) {
						ev.StopPropagation()
						setOpen(false)
					},
				},
					Surface(SurfaceProps{
						Elevation: 3,
						Opaque:    true,
						Rounded:   RadiusLG,
						Style:     anchoredStyle(menu).Col().Clip(),
					}, optNodes...),
				),
			)
		}

		return Surface(SurfaceProps{
			ID:        focus.ID,
			Ref:       measureRef,
			Focusable: !p.Disabled,
			AutoFocus: p.AutoFocus,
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
					setOpen(false)
				} else {
					show()
				}
			},
			OnKeyDown: func(ev *KeyEvent) {
				if p.Disabled {
					return
				}
				if !open {
					if ev.Key == KeyEnter || ev.Key == KeySpace || ev.Key == KeyDown {
						ev.StopPropagation()
						ev.PreventDefault()
						show()
					}
					return
				}
				switch ev.Key {
				case KeyEscape:
					setOpen(false)
				case KeyTab, KeyBackTab:
					setOpen(false)
					return
				case KeyUp:
					reveal(next(hiIdx-1, -1))
				case KeyDown:
					reveal(next(hiIdx+1, 1))
				case KeyHome:
					reveal(next(0, 1))
				case KeyEnd:
					reveal(next(count-1, -1))
				case KeyPageUp:
					reveal(next(max(0, hiIdx-page), -1))
				case KeyPageDown:
					reveal(next(min(count-1, hiIdx+page), 1))
				case KeyEnter, KeySpace:
					commitIdx(hiIdx)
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

func (d switchGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	accent := th.RoleColor(d.Role)
	if d.Role == RoleDefault {
		accent = th.Primary
	}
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
			knobFG = th.FGDisabled.BlendOver(th.BG)
		}
		buf.SetCell(r.X, r.Y, Cell{Rune: '\uE0B6', Width: 1, FG: rail})
		buf.FillRect(Rect{r.X + 1, r.Y, r.W - 2, 1}, rail, ' ')
		buf.SetCell(r.X+r.W-1, r.Y, Cell{Rune: '\uE0B4', Width: 1, FG: rail})
		buf.SetCell(r.X+knob, r.Y, Cell{Rune: '●', Width: 1, FG: knobFG, BG: rail, Attrs: AttrBold})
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
			track = th.FGDisabled.BlendOver(th.BG)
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
		knobFG = th.FGDisabled.BlendOver(th.BG)
		trackFG = knobFG
	}
	buf.setRune(r.X, r.Y, '○', knobFG, NoColor)
	for x := r.X + 1; x < r.X+r.W-1; x++ {
		buf.setRune(x, r.Y, '─', trackFG, NoColor)
	}
}

func (d checkboxGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	accent := th.Primary
	if d.Role != RoleDefault {
		accent = th.RoleColor(d.Role)
	}
	selected := d.Checked || d.Indeterminate
	if !selected {
		fg := th.FGSecondary
		if d.Focused {
			fg = accent
		}
		if d.Disabled {
			fg = th.FGDisabled.BlendOver(th.BG)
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
		ink = th.FGDisabled.BlendOver(th.BG)
	}
	if d.Focused && !d.Disabled {
		tile = Mix(tile, th.ShadowLight, .18)
	}
	attrs := AttrBold
	if buf.Caps.RoundedCaps && r.W >= 3 {
		buf.SetCell(r.X, r.Y, Cell{Rune: '\uE0B6', Width: 1, FG: tile})
		buf.SetCell(r.X+1, r.Y, Cell{Rune: glyph, Width: 1, FG: ink, BG: tile, Attrs: attrs})
		buf.SetCell(r.X+2, r.Y, Cell{Rune: '\uE0B4', Width: 1, FG: tile})
		return
	}
	buf.SetCell(r.X, r.Y, Cell{Rune: '▐', Width: 1, FG: tile})
	buf.SetCell(r.X+1, r.Y, Cell{Rune: glyph, Width: 1, FG: ink, BG: tile, Attrs: attrs})
	buf.SetCell(r.X+2, r.Y, Cell{Rune: '▌', Width: 1, FG: tile})
}

func (d radioGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	ch, fg := '○', th.FGSecondary
	var attrs TextAttr
	if d.Checked {
		ch, fg = '●', th.Primary
		if d.Role != RoleDefault {
			fg = th.RoleColor(d.Role)
		}
		if d.Focused {
			attrs = AttrBold
		}
	} else if d.Focused {
		fg = th.Primary
	}
	if d.Disabled {
		fg = th.FGDisabled
	}
	buf.SetCell(r.X, r.Y, Cell{Rune: ch, Width: 1, FG: fg, Attrs: attrs})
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
	outerBG := buf.At(r.X+thumb, py).BG
	if !outerBG.IsSet() || outerBG.IsDefault() {
		outerBG = th.BG
	}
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
	buf.SetCell(r.X+thumb, py, Cell{Rune: '●', Width: 1, FG: knobFG, BG: knobBG, Attrs: attrs})
}
