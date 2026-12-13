package matrix

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/rivo/uniseg"
)

// ButtonProps configures a tactile Neo morphonic [Button].
type ButtonProps struct {
	Label    string
	Icon     string
	Children Node

	Text       bool // Flat borderless text button
	Flat       bool // Flat 1px rimmed button
	Raised     bool // Borderless button rising on hover
	Solid      bool // High-contrast inverted solid role fill
	Filled     bool // Opaque page-colored panel fill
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

	Toggle    bool
	Checked   bool
	Loading   bool
	Disabled  bool
	Pulse     bool
	Coalesce  bool
	Compact   bool // 1-row capsule button (default is 3-row tactile Neo button unless Text is true)
	ID        string
	AutoFocus bool
	Style     Style

	OnClick   func()
	OnChecked func(bool)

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

	checkedState, setCheckedState := UseState(c, p.Checked)
	prevChecked := UseRef(c, p.Checked)
	if p.Checked != prevChecked.Current {
		prevChecked.Current = p.Checked
		checkedState = p.Checked
		setCheckedState(p.Checked)
	}

	waveStep, setWaveStep := UseUpdater(c, 0)
	wantWave := (p.Pulse || p.Coalesce) && !p.Disabled && th.Animations
	waveIV := time.Duration(0)
	if wantWave {
		waveIV = buttonWaveTick
	}
	UseInterval(c, waveIV, func() {
		setWaveStep(func(n int) int { return (n + 1) % buttonWaveSteps })
	})

	spinTick, bumpSpin := UseUpdater(c, 0)
	spinIV := time.Duration(0)
	if p.Loading && th.Animations {
		spinIV = 80 * time.Millisecond
	}
	UseInterval(c, spinIV, func() {
		bumpSpin(func(n int) int { return (n + 1) % len(spinnerFrames) })
	})

	baseElev := p.Elevation
	hoverDelta := p.Hover
	activeElev := p.Active
	borderless := p.Borderless
	switch {
	case p.Text:
		baseElev = 0
		if hoverDelta == 0 {
			hoverDelta = -1
		}
		if activeElev == 0 {
			activeElev = -2
		}
		borderless = true
	case p.Flat:
		baseElev = 0
		if hoverDelta == 0 {
			hoverDelta = -1
		}
		if activeElev == 0 {
			activeElev = -2
		}
	case p.Raised:
		baseElev = 0
		if hoverDelta == 0 {
			hoverDelta = 1
		}
		if activeElev == 0 {
			activeElev = -1
		}
		borderless = true
	default:
		if baseElev == 0 {
			baseElev = 2
		}
		if hoverDelta == 0 {
			hoverDelta = -1
		}
		if activeElev == 0 {
			activeElev = -2
		}
	}

	isToggled := p.Toggle && checkedState
	isPressed := !p.Disabled && (pressedFlash || isToggled)
	lifted := !p.Disabled && (hovered || focus.Focused)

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
			next := !checkedState
			setCheckedState(next)
			if p.OnChecked != nil {
				p.OnChecked(next)
			}
		}
		if p.OnClick != nil {
			p.OnClick()
		}
	}

	vis := morphVisual{
		Elevation: ResolveElevation(baseElev, hoverDelta, activeElev, lifted, isPressed),
		Pressed:   isPressed,
		Glass:     p.Glass,
		Filled:    p.Solid,
		Opaque:    p.Filled && !p.Solid,
		Tinted:    p.Tinted,
		Role:      p.Role,
		Hovered:   lifted,
		Focused:   focus.Focused && !p.Disabled,
		Active:    isPressed,
	}
	fgCol := surfaceTextColor(vis, &th)
	if p.Disabled {
		fgCol = th.FGDisabled.BlendOver(th.BG)
	} else if p.hoverRole != RoleDefault && (lifted || isPressed) {
		fgCol = th.RoleColor(p.hoverRole)
	}

	var attrs TextAttr
	if focus.Focused && !p.Disabled {
		attrs |= AttrBold
	}
	if p.Disabled {
		attrs |= AttrDim
	}

	icon := p.Icon
	if p.Loading {
		icon = spinnerFrames[spinTick%len(spinnerFrames)]
	}
	var parts []Node
	if icon != "" {
		parts = append(parts, Text(icon, Style{FG: fgCol, Attrs: attrs, TextWrap: WrapNone, NoShrink: true}))
	}
	if p.Label != "" {
		parts = append(parts, Text(p.Label, Style{FG: fgCol, Attrs: attrs, TextWrap: WrapNone, NoShrink: true}))
	}
	if p.Children != nil {
		parts = append(parts, p.Children)
	}

	st := p.Style
	st.FlexDirection = FlexRow
	st.JustifyContent = JustifyCenter
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	if st.AlignSelf == AlignStretch {
		st.AlignSelf = AlignStart
	}
	compact := p.Compact || p.Text
	if st.Height.IsAuto() {
		if compact {
			st.Height = Cells(1)
		} else {
			st.Height = Cells(3)
		}
	}
	if st.Padding == (Edges{}) {
		if compact {
			st.Padding = PadXY(1, 0)
		} else {
			st.Padding = PadXY(2, 0)
		}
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
		Filled:       p.Solid,
		Opaque:       p.Filled && !p.Solid,
		Tinted:       p.Tinted,
		Borderless:   borderless,
		Shadow:       p.Shadow,
		Rounded:      p.Rounded,
		Role:         p.Role,
		Hovered:      lifted,
		Focused:      focus.Focused && !p.Disabled,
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
func Button(props ButtonProps) *Element {
	return buttonComp(props)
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
		Text:      true,
		Compact:   true,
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
	if st.AlignSelf == AlignStretch {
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
	var out []string
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		out = append(out, g.Str())
	}
	return out
}

func graphemesWidth(gs []string) int {
	w := 0
	for _, g := range gs {
		w += max(1, StringWidth(g))
	}
	return w
}

// InputProps configures a grapheme-aware single-line Neo [Input].
type InputProps struct {
	Value        string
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
	Width        Dimension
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

	initVal := p.Value
	if initVal == "" && p.DefaultValue != "" {
		initVal = p.DefaultValue
	}
	internalVal, setInternalVal := UseState(c, initVal)
	prevPropVal := UseRef(c, p.Value)
	if p.Value != prevPropVal.Current {
		prevPropVal.Current = p.Value
		internalVal = p.Value
		setInternalVal(p.Value)
	} else if p.OnChange != nil && p.DefaultValue == "" {
		internalVal = p.Value
	}

	clusters := splitGraphemes(internalVal)
	cursorIdx, setCursorIdx := UseState(c, len(clusters))
	scrollOff, setScrollOff := UseState(c, 0)
	if cursorIdx > len(clusters) {
		cursorIdx = len(clusters)
	}
	if cursorIdx < 0 {
		cursorIdx = 0
	}

	commitValue := func(nextClusters []string, nextCursor int) {
		if p.Disabled || p.ReadOnly {
			return
		}
		nextStr := strings.Join(nextClusters, "")
		setInternalVal(nextStr)
		setCursorIdx(max(0, min(len(nextClusters), nextCursor)))
		if p.OnChange != nil {
			p.OnChange(nextStr)
		}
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

	availW := max(4, fieldRect.W)
	curScroll := min(scrollOff, cursorIdx)
	if curScroll < 0 {
		curScroll = 0
	}
	for curScroll < cursorIdx && graphemesWidth(displayClusters[curScroll:cursorIdx]) >= availW {
		curScroll++
	}
	if curScroll != scrollOff {
		setScrollOff(curScroll)
	}

	var visText strings.Builder
	usedW := 0
	for i := curScroll; i < len(displayClusters); i++ {
		gw := max(1, StringWidth(displayClusters[i]))
		if usedW+gw > availW {
			break
		}
		visText.WriteString(displayClusters[i])
		usedW += gw
	}
	cursorCellX := graphemesWidth(displayClusters[curScroll:cursorIdx])

	fg := th.FG
	shown := visText.String()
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
			x := max(0, ev.LocalX)
			idx := curScroll
			acc := 0
			for idx < len(displayClusters) {
				gw := max(1, StringWidth(displayClusters[idx]))
				if acc+gw > x {
					break
				}
				acc += gw
				idx++
			}
			setCursorIdx(idx)
		},
	}, Text(shown, Style{FG: fg, TextWrap: WrapNone}))

	var children []Node
	if p.Prefix != "" {
		children = append(children, Text(p.Prefix, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()))
	}
	children = append(children, textCell)
	if p.Suffix != "" {
		children = append(children, Text(p.Suffix, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()))
	}

	st := p.Style
	if !p.Width.IsAuto() {
		st.Width = p.Width
	} else if st.Width.IsAuto() {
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
		st.Padding = PadXY(1, 0)
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.MouseShape = MouseShapeText

	rad := p.Rounded
	if rad == RadiusMD && !p.Framed {
		rad = RadiusPill
	}

	return Surface(SurfaceProps{
		ID:         focus.ID,
		Focusable:  !p.Disabled,
		AutoFocus:  p.AutoFocus,
		Elevation:  -2,
		Borderless: !p.Framed && !focus.Focused,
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
			clean := strings.ReplaceAll(strings.ReplaceAll(ev.Text, "\r\n", " "), "\n", " ")
			ins := splitGraphemes(clean)
			if len(ins) == 0 {
				return
			}
			next := make([]string, 0, len(clusters)+len(ins))
			next = append(next, clusters[:cursorIdx]...)
			next = append(next, ins...)
			next = append(next, clusters[cursorIdx:]...)
			commitValue(next, cursorIdx+len(ins))
		},
		OnKeyDown: func(ev *KeyEvent) {
			if p.Disabled {
				return
			}
			switch {
			case ev.Key == KeyEnter:
				ev.StopPropagation()
				ev.PreventDefault()
				if p.OnSubmit != nil {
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
	Value           string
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

	initVal := p.Value
	if initVal == "" && p.DefaultValue != "" {
		initVal = p.DefaultValue
	}
	val, setVal := UseState(c, initVal)
	prevProp := UseRef(c, p.Value)
	if p.Value != prevProp.Current {
		prevProp.Current = p.Value
		val = p.Value
		setVal(p.Value)
	} else if p.OnChange != nil && p.DefaultValue == "" {
		val = p.Value
	}

	rawLines := strings.Split(strings.ReplaceAll(val, "\r\n", "\n"), "\n")
	if len(rawLines) == 0 {
		rawLines = []string{""}
	}
	lines := make([][]string, len(rawLines))
	for i, l := range rawLines {
		lines[i] = splitGraphemes(l)
	}

	curRow, setCurRow := UseState(c, len(lines)-1)
	curCol, setCurCol := UseState(c, len(lines[len(lines)-1]))
	topRow, setTopRow := UseState(c, 0)

	curRow = max(0, min(len(lines)-1, curRow))
	curCol = max(0, min(len(lines[curRow]), curCol))

	visRows := p.Rows
	if visRows <= 0 {
		visRows = max(3, vpRect.H)
	}
	if curRow < topRow {
		topRow = curRow
		setTopRow(topRow)
	} else if curRow >= topRow+visRows {
		topRow = curRow - visRows + 1
		setTopRow(topRow)
	}
	topRow = max(0, min(max(0, len(lines)-1), topRow))

	commitLines := func(next [][]string, r, col int) {
		if p.Disabled || p.ReadOnly {
			return
		}
		strs := make([]string, len(next))
		for i, cl := range next {
			strs[i] = strings.Join(cl, "")
		}
		joined := strings.Join(strs, "\n")
		setVal(joined)
		r = max(0, min(len(next)-1, r))
		col = max(0, min(len(next[r]), col))
		setCurRow(r)
		setCurCol(col)
		if p.OnChange != nil {
			p.OnChange(joined)
		}
	}

	gutterW := 0
	if p.ShowLineNumbers {
		gutterW = len(fmt.Sprintf("%d", max(9, len(lines)))) + 2
	}
	availW := max(6, vpRect.W-gutterW)

	rowNodes := make([]Node, 0, visRows)
	if val == "" && p.Placeholder != "" {
		rowNodes = append(rowNodes, Text(Truncate(p.Placeholder, availW, "…"), NewStyle().FGColor(th.FGSecondary).NoWrapText()))
	} else {
		for r := topRow; r < min(len(lines), topRow+visRows); r++ {
			lineStr := Truncate(strings.Join(lines[r], ""), availW, "")
			if p.ShowLineNumbers {
				num := fmt.Sprintf("%*d │", gutterW-2, r+1)
				numFG := th.FGSecondary
				if r == curRow && focus.Focused {
					numFG = th.Primary
				}
				rowNodes = append(rowNodes, RichText(Props{Style: NewStyle().NoWrapText()},
					S(num, NewStyle().FGColor(numFG)),
					S(lineStr, NewStyle().FGColor(th.FG)),
				).Key(fmt.Sprintf("ta-%d", r)))
			} else {
				rowNodes = append(rowNodes, Text(lineStr, NewStyle().FGColor(th.FG).NoWrapText()).Key(fmt.Sprintf("ta-%d", r)))
			}
		}
	}

	var hwCursor Cursor
	if focus.Focused && !p.Disabled && curRow >= topRow && curRow < topRow+visRows {
		cx := gutterW + graphemesWidth(lines[curRow][:curCol])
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
		st.Height = Cells(visRows + 2)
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
			pasted := strings.Split(strings.ReplaceAll(ev.Text, "\r\n", "\n"), "\n")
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
					setCurRow(nr)
					setCurCol(min(curCol, len(lines[nr])))
				}
			case ev.Key == KeyDown:
				ev.StopPropagation()
				ev.PreventDefault()
				if curRow < len(lines)-1 {
					nr := curRow + 1
					setCurRow(nr)
					setCurCol(min(curCol, len(lines[nr])))
				}
			case ev.Key == KeyLeft:
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol > 0 {
					setCurCol(curCol - 1)
				} else if curRow > 0 {
					setCurRow(curRow - 1)
					setCurCol(len(lines[curRow-1]))
				}
			case ev.Key == KeyRight:
				ev.StopPropagation()
				ev.PreventDefault()
				if curCol < len(lines[curRow]) {
					setCurCol(curCol + 1)
				} else if curRow < len(lines)-1 {
					setCurRow(curRow + 1)
					setCurCol(0)
				}
			case ev.Key == KeyHome || ev.Matches("ctrl+a"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCurCol(0)
			case ev.Key == KeyEnd || ev.Matches("ctrl+e"):
				ev.StopPropagation()
				ev.PreventDefault()
				setCurCol(len(lines[curRow]))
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
		OnWheel: func(ev *MouseEvent) {
			ev.StopPropagation()
			ev.PreventDefault()
			delta := 2
			if ev.Action == MouseWheelUp {
				delta = -2
			}
			setTopRow(max(0, min(max(0, len(lines)-visRows), topRow+delta)))
		},
		OnClick: func(ev *MouseEvent) {
			if p.Disabled {
				return
			}
			focus.Focus()
			r := max(0, min(len(lines)-1, topRow+max(0, ev.LocalY)))
			x := max(0, ev.LocalX-gutterW)
			col := 0
			acc := 0
			for col < len(lines[r]) {
				gw := max(1, StringWidth(lines[r][col]))
				if acc+gw > x {
					break
				}
				acc += gw
				col++
			}
			setCurRow(r)
			setCurCol(col)
		},
	}, rowNodes...))
})

// TextArea renders a multi-line grapheme-aware Neo morphonic editor.
func TextArea(props TextAreaProps) *Element {
	return textAreaComp(props)
}

// SwitchProps configures a tactile Neo SDF pill toggle [Switch].
type SwitchProps struct {
	Checked   bool
	Label     string
	Disabled  bool
	Tinted    bool
	Elevation int
	Role      ColorRole
	ID        string
	AutoFocus bool
	Style     Style
	OnChange  func(bool)
}

type switchPixelData struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Tinted   bool
	Depth    int
	Role     ColorRole
	Theme    Theme
	PhysCW   int
	PhysCH   int
}

func drawSwitchPixels(fb *Framebuffer, d switchPixelData) {
	th := &d.Theme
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
	knobOK := th.BG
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
	prim := okRGB(th.Primary)
	border := okRGB(th.Border.BlendOver(th.BG))

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	line := min(physH, float64(d.PhysCH))
	cx, cy := physW*0.5, physH*0.5
	hy := max(3.0, line*0.5*switchRailPx*controlScale)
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
				in = mixRGB(in, prim, clamp01(1.0-(-dist)/1.6)*0.85)
			}
			dShd := math.Hypot(fx-(knobCX-ml.lx*1.2), fy-(cy-ml.ly*1.2)) - knobR
			in = mixRGB(in, dark, gaussianShadowWeight(dShd, max(1.0, knobR*0.40))*0.55)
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

var switchComp = Component(func(c *Ctx, p SwitchProps) Node {
	th := UseTheme(c)
	caps, usePixels := useWidgetPixels(c, th)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

	checked, setChecked := UseState(c, p.Checked)
	prev := UseRef(c, p.Checked)
	if p.Checked != prev.Current {
		prev.Current = p.Checked
		checked = p.Checked
		setChecked(p.Checked)
	} else if p.OnChange != nil {
		checked = p.Checked
	}

	toggle := func() {
		if p.Disabled {
			return
		}
		next := !checked
		setChecked(next)
		if p.OnChange != nil {
			p.OnChange(next)
		}
	}

	depth := controlDepth(p.Elevation, switchDefaultDepth)
	var pillNode Node
	if usePixels {
		physCW, physCH := physicalCellPixels(caps)
		pillNode = Pixels(switchPixelData{
			Checked: checked, Focused: focus.Focused && !p.Disabled, Disabled: p.Disabled,
			Tinted: p.Tinted, Depth: depth, Role: p.Role, Theme: th, PhysCW: physCW, PhysCH: physCH,
		}, Props{Style: NewStyle().W(5).H(1).Fixed()}, drawSwitchPixels)
	} else {
		accentOK := th.Primary
		if p.Role != RoleDefault {
			accentOK = th.RoleColor(p.Role)
		}
		ml := controlWell(th.BG, 0.25, -2, depth, switchDefaultDepth, &th, th.Light)
		railCol := ml.bodyOK
		if checked {
			railCol = accentOK
		}
		if focus.Focused && !p.Disabled {
			railCol = Mix(railCol, th.Primary, 0.25)
		}
		knobCol := th.BG
		if !p.Disabled && !checked {
			knobCol = ml.lightPeak
		}
		if p.Disabled {
			railCol = Mix(th.BG, th.FG, 0.12)
			knobCol = th.FGDisabled.BlendOver(th.BG)
		}
		mid := [3]Span{
			S("●", NewStyle().FGColor(knobCol).BGColor(railCol).Bold()),
			S("  ", NewStyle().BGColor(railCol)),
		}
		var spans []Span
		if checked {
			spans = []Span{
				S("\ue0b6", NewStyle().FGColor(railCol).BGColor(th.BG)),
				S("  ", NewStyle().BGColor(railCol)),
				S("●", NewStyle().FGColor(knobCol).BGColor(railCol).Bold()),
				S("\ue0b4", NewStyle().FGColor(railCol).BGColor(th.BG)),
			}
		} else {
			spans = []Span{
				S("\ue0b6", NewStyle().FGColor(railCol).BGColor(th.BG)),
				mid[0],
				mid[1],
				S("\ue0b4", NewStyle().FGColor(railCol).BGColor(th.BG)),
			}
		}
		pillNode = RichText(Props{Style: NewStyle().W(5).H(1).NoWrapText().Fixed()}, spans...)
	}

	var lblNode Node
	if p.Label != "" {
		lblFG := th.FG
		var attrs TextAttr
		if focus.Focused && !p.Disabled {
			attrs |= AttrBold
		}
		if p.Disabled {
			lblFG = th.FGDisabled.BlendOver(th.BG)
			attrs |= AttrDim
		}
		lblNode = Text(p.Label, Style{FG: lblFG, Attrs: attrs, TextWrap: WrapNone, NoShrink: true})
	}

	st := p.Style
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
	}, pillNode, lblNode)
})

// Switch renders a tactile Neo morphonic toggle switch with convex knob and optional label.
func Switch(props SwitchProps) *Element {
	return switchComp(props)
}

// CheckboxProps configures a tactile Neo SDF [Checkbox].
type CheckboxProps struct {
	Checked       bool
	Indeterminate bool
	Label         string
	Disabled      bool
	Role          ColorRole
	ID            string
	AutoFocus     bool
	Style         Style
	OnChange      func(bool)
}

type checkboxPixelData struct {
	Checked       bool
	Indeterminate bool
	Focused       bool
	Disabled      bool
	Role          ColorRole
	Theme         Theme
	PhysCW        int
	PhysCH        int
}

func drawCheckboxPixels(fb *Framebuffer, d checkboxPixelData) {
	th := &d.Theme
	accentOK := controlAccent(d.Role, th)
	if d.Role == RoleDefault && (d.Checked || d.Indeterminate) {
		accentOK = th.Primary
	}
	if d.Disabled {
		accentOK = th.FGDisabled.BlendOver(th.BG)
	}
	ml := resolveMorphLighting(morphVisual{Elevation: -2}, Mix(th.BG, th.ShadowDark, 0.25), th, th.Light)
	tileOK := ml.bodyOK
	if d.Disabled {
		tileOK = th.BG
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
	line := min(physH, float64(d.PhysCH))
	cx, cy := physW*0.5, physH*0.5
	h := max(3.0, line*0.5*checkboxSidePx*controlScale)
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
		var in rgbF
		if d.Disabled {
			in = tile
			if dist > -1.0 {
				in = mixRGB(in, border, clamp01(dist+1.0))
			}
		} else {
			in = insetWell(sdRoundedBox(fx+offX, fy+offY, cx, cy, h, h, rad), sdRoundedBox(fx-offX, fy-offY, cx, cy, h, h, rad), sigma, tile, dark, lit, 0.78, 0.72)
			if d.Focused && dist > -1.6 {
				in = mixRGB(in, prim, clamp01(1.0-(-dist)/1.6)*0.85)
			}
		}
		switch {
		case d.Indeterminate:
			dm := sdSeg(fx, fy, cx-5*u, cy, cx+5*u, cy) - barHW
			in = mixRGB(in, acc, clamp01(0.5-dm))
		case d.Checked:
			d1 := sdSeg(fx, fy, cx-4*u, cy, cx-1*u, cy+3*u)
			d2 := sdSeg(fx, fy, cx-1*u, cy+3*u, cx+4*u, cy-2*u)
			dc := min(d1, d2) - checkHW
			in = mixRGB(in, acc, clamp01(0.5-dc))
		}
		out := mixRGB(canvas, in, cov)
		return out[0], out[1], out[2]
	})
}

var checkboxComp = Component(func(c *Ctx, p CheckboxProps) Node {
	th := UseTheme(c)
	caps, usePixels := useWidgetPixels(c, th)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

	checked, setChecked := UseState(c, p.Checked)
	prev := UseRef(c, p.Checked)
	if p.Checked != prev.Current {
		prev.Current = p.Checked
		checked = p.Checked
		setChecked(p.Checked)
	} else if p.OnChange != nil {
		checked = p.Checked
	}

	toggle := func() {
		if p.Disabled {
			return
		}
		next := !checked
		setChecked(next)
		if p.OnChange != nil {
			p.OnChange(next)
		}
	}

	var boxNode Node
	if usePixels {
		physCW, physCH := physicalCellPixels(caps)
		boxNode = Pixels(checkboxPixelData{
			Checked: checked, Indeterminate: p.Indeterminate, Focused: focus.Focused && !p.Disabled,
			Disabled: p.Disabled, Role: p.Role, Theme: th, PhysCW: physCW, PhysCH: physCH,
		}, Props{Style: NewStyle().W(3).H(1).Fixed()}, drawCheckboxPixels)
	} else {
		ml := resolveMorphLighting(morphVisual{Elevation: -2}, Mix(th.BG, th.ShadowDark, 0.25), &th, th.Light)
		tileCol := ml.bodyOK
		if focus.Focused && !p.Disabled {
			tileCol = Mix(tileCol, th.Primary, 0.25)
		}
		accentOK := th.Primary
		if p.Role != RoleDefault {
			accentOK = th.RoleColor(p.Role)
		}
		if p.Disabled {
			accentOK = th.FGDisabled.BlendOver(th.BG)
		}
		glyph := " "
		if p.Indeterminate {
			glyph = "−"
		} else if checked {
			glyph = "✓"
		}
		boxNode = RichText(Props{Style: NewStyle().W(3).H(1).NoWrapText().Fixed()},
			S("\ue0b6", NewStyle().FGColor(tileCol).BGColor(th.BG)),
			S(glyph, NewStyle().FGColor(accentOK).BGColor(tileCol).Bold()),
			S("\ue0b4", NewStyle().FGColor(tileCol).BGColor(th.BG)),
		)
	}

	var lblNode Node
	if p.Label != "" {
		lblFG := th.FG
		var attrs TextAttr
		if focus.Focused && !p.Disabled {
			attrs |= AttrBold
		}
		if p.Disabled {
			lblFG = th.FGDisabled.BlendOver(th.BG)
			attrs |= AttrDim
		}
		lblNode = Text(p.Label, Style{FG: lblFG, Attrs: attrs, TextWrap: WrapNone, NoShrink: true})
	}

	st := p.Style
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
	}, boxNode, lblNode)
})

// Checkbox renders a tactile Neo morphonic checkbox with vector checkmark or indeterminate bar.
func Checkbox(props CheckboxProps) *Element {
	return checkboxComp(props)
}

// RadioOption defines a selectable item in a [RadioGroup].
type RadioOption[T comparable] struct {
	Label    string
	Value    T
	Disabled bool
}

// RadioGroupProps configures a tactile Neo [RadioGroup].
type RadioGroupProps[T comparable] struct {
	Options    []RadioOption[T]
	Value      T
	Horizontal bool
	Disabled   bool
	Role       ColorRole
	ID         string
	AutoFocus  bool
	Style      Style
	OnChange   func(T)
}

type radioPixelData struct {
	Checked  bool
	Focused  bool
	Disabled bool
	Role     ColorRole
	Theme    Theme
	PhysCW   int
	PhysCH   int
}

func drawRadioPixels(fb *Framebuffer, d radioPixelData) {
	th := &d.Theme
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
	line := min(physH, float64(d.PhysCH))
	cx, cy := physW*0.5, physH*0.5
	outerR := max(3.0, line*0.5*radioSidePx*controlScale)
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
			if d.Focused && dOuter > -1.6 {
				in = mixRGB(in, prim, clamp01(1.0-(-dOuter)/1.6)*0.85)
			}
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
		caps, usePixels := useWidgetPixels(c, th)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

		curVal, setCurVal := UseState(c, p.Value)
		prev := UseRef(c, p.Value)
		if p.Value != prev.Current {
			prev.Current = p.Value
			curVal = p.Value
			setCurVal(p.Value)
		} else if p.OnChange != nil {
			curVal = p.Value
		}

		selectVal := func(v T) {
			if p.Disabled {
				return
			}
			setCurVal(v)
			if p.OnChange != nil {
				p.OnChange(v)
			}
		}

		move := func(delta int) {
			if p.Disabled || len(p.Options) == 0 {
				return
			}
			curIdx := 0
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

		physCW, physCH := physicalCellPixels(caps)
		items := make([]Node, 0, len(p.Options))
		for i, opt := range p.Options {
			o := opt
			isChecked := o.Value == curVal
			isDisabled := p.Disabled || o.Disabled
			var orb Node
			if usePixels {
				orb = Pixels(radioPixelData{
					Checked: isChecked, Focused: focus.Focused && isChecked && !isDisabled,
					Disabled: isDisabled, Role: p.Role, Theme: th, PhysCW: physCW, PhysCH: physCH,
				}, Props{Style: NewStyle().W(2).H(1).Fixed()}, drawRadioPixels)
			} else {
				ch := "○"
				fg := Mix(th.BG, th.FGSecondary, 0.65)
				var attrs TextAttr
				if isChecked {
					ch = "●"
					fg = th.Primary
					if p.Role != RoleDefault {
						fg = th.RoleColor(p.Role)
					}
					attrs |= AttrBold
				} else if focus.Focused && !isDisabled {
					fg = th.Primary
				}
				orb = Text(ch, Style{FG: fg, Attrs: attrs, TextWrap: WrapNone, NoShrink: true})
			}

			lblFG := th.FG
			var lblAttrs TextAttr
			if isChecked && focus.Focused && !isDisabled {
				lblAttrs |= AttrBold
			}
			if isDisabled {
				lblFG = th.FGDisabled.BlendOver(th.BG)
				lblAttrs |= AttrDim
			}
			items = append(items, Row(Props{
				Style: NewStyle().Align(AlignCenter).GapAll(1).Fixed(),
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					if !isDisabled {
						focus.Focus()
						selectVal(o.Value)
					}
				},
			}, orb, Text(o.Label, Style{FG: lblFG, Attrs: lblAttrs, TextWrap: WrapNone, NoShrink: true})).Key(fmt.Sprintf("rad-%d", i)))
		}

		st := p.Style
		if p.Horizontal {
			st.FlexDirection = FlexRow
			if st.Gap == 0 {
				st.Gap = 2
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
	Value     float64
	Min       float64
	Max       float64
	Step      float64
	Ticks     int
	Elevation int
	Label     string
	ShowValue bool
	Disabled  bool
	Role      ColorRole
	ID        string
	AutoFocus bool
	Style     Style
	OnChange  func(float64)
}

type sliderPixelData struct {
	Ratio   float64
	Focused bool
	Depth   int
	Ticks   int
	Accent  Color
	Theme   Theme
	PhysCW  int
	PhysCH  int
}

func drawSliderPixels(fb *Framebuffer, d sliderPixelData) {
	th := &d.Theme
	ratio := clamp01(d.Ratio)
	steps := d.Ticks
	if steps < 2 {
		steps = 0
	}
	fillOK := Mix(th.BG, d.Accent, 0.30)
	ml := controlWell(th.BG, 0.25, -2, d.Depth, rangeDefaultDepth, th, th.Light)
	canvas := okRGB(th.BG)
	body := okRGB(ml.bodyOK)
	lit := okRGB(ml.lightPeak)
	dark := okRGB(ml.darkPeak)
	fill := okRGB(fillOK)
	acc := okRGB(d.Accent)
	knob := okRGB(th.BG)
	prim := okRGB(th.Primary)

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	line := min(physH, float64(d.PhysCH))
	cy := physH * 0.5
	hy := max(3.0, line*0.5*rangeSliderPx*controlScale)
	cx := physW * 0.5
	hx := max(hy, physW*0.5-0.5)
	sigma := max(1.0, hy*0.32)
	offX := ml.lx * max(0.8, hy*0.22)
	offY := ml.ly * max(0.8, hy*0.22)
	knobR := max(2.0, hy*rangeKnobFrac)
	fillHY := hy * rangeFillFrac
	knobCX := (cx - hx + hy) + ratio*(2*(hx-hy))
	fillL := cx - hx + (hy - fillHY)
	fillR := max(fillL+2*fillHY, knobCX)
	fillHX := (fillR - fillL) * 0.5
	tickX0, tickPitch := cx-hx+hy, 0.0
	if steps > 0 {
		tickPitch = 2 * (hx - hy) / float64(steps)
	}
	tickR := max(1.0, hy*rangeTickPx/rangeSliderPx)
	reached := ratio + 1e-4

	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
		col := canvas
		dist := sdRoundedBox(fx, fy, cx, cy, hx, hy, hy)
		if cov := clamp01(0.5 - dist); cov > 0 {
			in := insetWell(sdRoundedBox(fx+offX, fy+offY, cx, cy, hx, hy, hy), sdRoundedBox(fx-offX, fy-offY, cx, cy, hx, hy, hy), sigma, body, dark, lit, 0.78, 0.72)
			if fc := clamp01(0.5 - sdRoundedBox(fx, fy, fillL+fillHX, cy, fillHX, fillHY, fillHY)); fc > 0 {
				in = mixRGB(in, fill, fc)
			}
			if tickPitch > 0 {
				j := int(math.Round((fx - tickX0) / tickPitch))
				for i := max(0, j-1); i <= min(steps, j+1); i++ {
					tc := clamp01(0.5 - (math.Hypot(fx-(tickX0+float64(i)*tickPitch), fy-cy) - tickR))
					if tc <= 0 {
						continue
					}
					if float64(i)/float64(steps) <= reached {
						in = mixRGB(in, acc, tc)
					} else {
						in = mixRGB(in, acc, tc*0.15)
					}
				}
			}
			col = mixRGB(col, in, cov)
		}
		dShd := math.Hypot(fx-(knobCX-ml.lx*1.2), fy-(cy-ml.ly*1.2)) - knobR
		col = mixRGB(col, dark, gaussianShadowWeight(dShd, max(1.0, knobR*0.40))*0.55)
		dk := math.Hypot(fx-knobCX, fy-cy) - knobR
		if kc := clamp01(0.5 - dk); kc > 0 {
			k := raisedKnob((fx-knobCX)/max(1, knobR), (fy-cy)/max(1, knobR), ml, knob, dark, lit)
			if d.Focused && dk > -1.4 {
				k = mixRGB(k, prim, clamp01(1.0-(-dk)/1.4)*0.85)
			}
			col = mixRGB(col, k, kc)
		}
		return col[0], col[1], col[2]
	})
}

var sliderComp = Component(func(c *Ctx, p SliderProps) Node {
	th := UseTheme(c)
	caps, usePixels := useWidgetPixels(c, th)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	measureRef, trackRect := UseMeasure(c)

	minV, maxV := p.Min, p.Max
	if maxV <= minV {
		minV, maxV = 0, 100
	}
	step := p.Step
	if step <= 0 {
		step = (maxV - minV) / 20.0
	}

	val, setVal := UseState(c, p.Value)
	prev := UseRef(c, p.Value)
	if p.Value != prev.Current {
		prev.Current = p.Value
		val = p.Value
		setVal(p.Value)
	} else if p.OnChange != nil {
		val = p.Value
	}
	val = min(maxV, max(minV, val))
	ratio := clamp01((val - minV) / (maxV - minV))

	commitVal := func(next float64) {
		if p.Disabled {
			return
		}
		if p.Step > 0 {
			steps := math.Round((next - minV) / p.Step)
			next = minV + steps*p.Step
		}
		next = min(maxV, max(minV, next))
		setVal(next)
		if p.OnChange != nil {
			p.OnChange(next)
		}
	}

	scrubAt := func(localX int) {
		w := max(2, trackRect.W)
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

	var trackInner Node
	if usePixels {
		physCW, physCH := physicalCellPixels(caps)
		snapped := math.Round(ratio*400.0) / 400.0
		trackInner = Pixels(sliderPixelData{
			Ratio: snapped, Focused: focus.Focused && !p.Disabled, Depth: depth,
			Ticks: p.Ticks, Accent: accent, Theme: th, PhysCW: physCW, PhysCH: physCH,
		}, Props{Style: NewStyle().WPct(100).H(1)}, drawSliderPixels)
	} else {
		w := max(6, trackRect.W)
		trackCol := Mix(th.BG, th.ShadowDark, depthTone(0.42, depth, rangeDefaultDepth))
		fillCol := Mix(th.BG, accent, 0.55)
		thumbIdx := int(math.Round(ratio * float64(w-1)))
		spans := make([]Span, 0, w)
		for i := range w {
			if i == thumbIdx {
				tFG := accent
				if focus.Focused && !p.Disabled {
					tFG = th.Primary
				}
				spans = append(spans, S("●", NewStyle().FGColor(tFG).Bold()))
				continue
			}
			ch := "━"
			if i == 0 && w > 2 {
				ch = "╺"
			} else if i == w-1 && w > 2 {
				ch = "╸"
			}
			fg := trackCol
			if i < thumbIdx {
				fg = fillCol
			}
			spans = append(spans, S(ch, NewStyle().FGColor(fg)))
		}
		trackInner = RichText(Props{Style: NewStyle().NoWrapText()}, spans...)
	}

	trackBox := Box(Props{
		Ref:   measureRef,
		Style: NewStyle().Grow(1).H(1),
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button == MouseLeft && !p.Disabled {
				ev.StopPropagation()
				focus.Focus()
				scrubAt(ev.LocalX)
			}
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag && !p.Disabled {
				ev.StopPropagation()
				scrubAt(ev.LocalX)
			}
		},
	}, trackInner)

	var beforeNode, afterNode Node
	if p.Label != "" {
		beforeNode = Text(p.Label, NewStyle().FGColor(th.FG).NoWrapText().Fixed())
	}
	if p.ShowValue {
		afterNode = Text(fmt.Sprintf("%g", math.Round(val*100)/100), NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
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
				commitVal(val - step)
			case KeyRight, KeyUp:
				ev.StopPropagation()
				ev.PreventDefault()
				commitVal(val + step)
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

// Slider renders a tactile Neo morphonic range slider supporting keyboard & mouse drag scrubbing.
func Slider(props SliderProps) *Element {
	return sliderComp(props)
}

// SelectOption defines a selectable entry in a [Select] dropdown.
type SelectOption[T comparable] struct {
	Label    string
	Value    T
	Disabled bool
}

// SelectProps configures a tactile Neo dropdown [Select].
type SelectProps[T comparable] struct {
	Options     []SelectOption[T]
	Value       T
	Placeholder string
	Disabled    bool
	Compact     bool
	Role        ColorRole
	Width       Dimension
	ID          string
	AutoFocus   bool
	Style       Style
	OnChange    func(T)
}

// Select renders a tactile Neo dropdown trigger and floating Portal menu.
func Select[T comparable](props SelectProps[T]) *Element {
	return genericComponent("Select", props, func(c *Ctx, p SelectProps[T]) Node {
		th := UseTheme(c)
		win := UseWindowSize(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, trigRect := UseMeasure(c)

		open, setOpen := UseState(c, false)
		hiIdx, setHiIdx := UseState(c, 0)
		curVal, setCurVal := UseState(c, p.Value)
		prev := UseRef(c, p.Value)
		if p.Value != prev.Current {
			prev.Current = p.Value
			curVal = p.Value
			setCurVal(p.Value)
		} else if p.OnChange != nil {
			curVal = p.Value
		}

		activeLabel := p.Placeholder
		if activeLabel == "" {
			activeLabel = "Select…"
		}
		hasMatch := false
		matchIdx := 0
		for i, o := range p.Options {
			if o.Value == curVal {
				activeLabel = o.Label
				hasMatch = true
				matchIdx = i
				break
			}
		}

		commitIdx := func(idx int) {
			if idx < 0 || idx >= len(p.Options) || p.Options[idx].Disabled {
				return
			}
			v := p.Options[idx].Value
			setCurVal(v)
			setOpen(false)
			focus.Focus()
			if p.OnChange != nil {
				p.OnChange(v)
			}
		}

		st := p.Style
		if !p.Width.IsAuto() {
			st.Width = p.Width
		} else if st.Width.IsAuto() {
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
			st.Padding = PadXY(1, 0)
		}
		st.FlexDirection = FlexRow
		st.JustifyContent = JustifySpaceBetween
		st.AlignItems = AlignCenter
		st.Gap = 1
		st.NoShrink = true

		lblFG := th.FG
		if !hasMatch {
			lblFG = th.FGSecondary
		}
		arrow := "▾"
		if open {
			arrow = "▴"
		}

		var popup Node
		if open && len(p.Options) > 0 {
			menuW := max(16, trigRect.W)
			menuH := min(max(3, win.H-2), len(p.Options)+2)
			menuX := min(max(0, win.W-menuW), max(0, trigRect.X))
			menuY := trigRect.Y + max(1, trigRect.H)
			if menuY+menuH > win.H && trigRect.Y-menuH >= 0 {
				menuY = trigRect.Y - menuH
			}

			optNodes := make([]Node, 0, len(p.Options))
			for i, opt := range p.Options {
				idx := i
				o := opt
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
					bg = th.BGInset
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

			popup = PortalWith(PortalProps{ZIndex: 350},
				Box(Props{
					Style: NewStyle().WPct(100).HPct(100),
					OnClick: func(ev *MouseEvent) {
						ev.StopPropagation()
						setOpen(false)
					},
				},
					Surface(SurfaceProps{
						Elevation: 3,
						Opaque:    true,
						Rounded:   RadiusLG,
						Style: NewStyle().
							Absolute().
							LeftOffset(menuX).
							TopOffset(menuY).
							W(menuW).
							MaxH(menuH).
							Col().
							Scroll(),
					}, optNodes...),
				),
			)
		}

		return Surface(SurfaceProps{
			ID:        focus.ID,
			Ref:       measureRef,
			Focusable: !p.Disabled,
			AutoFocus: p.AutoFocus,
			Elevation: 2,
			Pressed:   open,
			Active:    -2,
			IsActive:  open,
			Focused:   focus.Focused && !p.Disabled,
			Role:      p.Role,
			Style:     st,
			OnClick: func(ev *MouseEvent) {
				if p.Disabled {
					return
				}
				ev.StopPropagation()
				focus.Focus()
				if !open {
					setHiIdx(matchIdx)
				}
				setOpen(!open)
			},
			OnKeyDown: func(ev *KeyEvent) {
				if p.Disabled {
					return
				}
				if !open {
					if ev.Key == KeyEnter || ev.Key == KeySpace || ev.Key == KeyDown {
						ev.StopPropagation()
						ev.PreventDefault()
						setHiIdx(matchIdx)
						setOpen(true)
					}
					return
				}
				switch ev.Key {
				case KeyEscape:
					ev.StopPropagation()
					ev.PreventDefault()
					setOpen(false)
				case KeyUp:
					ev.StopPropagation()
					ev.PreventDefault()
					setHiIdx(max(0, hiIdx-1))
				case KeyDown:
					ev.StopPropagation()
					ev.PreventDefault()
					setHiIdx(min(len(p.Options)-1, hiIdx+1))
				case KeyHome:
					ev.StopPropagation()
					ev.PreventDefault()
					setHiIdx(0)
				case KeyEnd:
					ev.StopPropagation()
					ev.PreventDefault()
					setHiIdx(max(0, len(p.Options)-1))
				case KeyEnter, KeySpace:
					ev.StopPropagation()
					ev.PreventDefault()
					commitIdx(hiIdx)
				}
			},
		},
			Text(activeLabel, Style{FG: lblFG, TextWrap: WrapTruncate, FlexGrow: 1}),
			Text(arrow, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()),
			popup,
		)
	})
}
