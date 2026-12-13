package matrix

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// DialogProps configures a modal Neo morphonic [Dialog] rendered inside a focus-trapped [Portal].
type DialogProps struct {
	Open       bool
	Title      string
	Subtitle   string
	Footer     Node
	Width      int
	Glass      bool
	Rounded    Radius
	Role       ColorRole
	HideClose  bool
	NoBackdrop bool
	ID         string
	Style      Style
	OnClose    func()
}

type dialogBag struct {
	props    DialogProps
	children []Node
}

var dialogComp = Component(func(c *Ctx, bag dialogBag) Node {
	p := bag.props
	th := UseTheme(c)
	win := UseWindowSize(c)

	UseKey(c, func(ev *KeyEvent) {
		if p.Open && ev.Key == KeyEscape && p.OnClose != nil {
			ev.StopPropagation()
			ev.PreventDefault()
			p.OnClose()
		}
	})
	if !p.Open {
		return nil
	}

	w := p.Width
	if w <= 0 {
		w = min(max(24, win.W-6), 60)
	}
	rad := p.Rounded
	if rad == RadiusMD {
		rad = RadiusLG
	}

	backdropBG := NoColor
	if !p.NoBackdrop {
		backdropBG = th.Backdrop
	}

	st := p.Style
	st.Width = Cells(w)
	st.MaxHeight = max(6, win.H-2)

	card := Box(Props{
		OnClick: func(ev *MouseEvent) {
			ev.StopPropagation()
		},
	}, Card(CardProps{
		ID:        p.ID,
		Title:     p.Title,
		Subtitle:  p.Subtitle,
		Footer:    p.Footer,
		Closable:  !p.HideClose && p.OnClose != nil,
		OnClose:   p.OnClose,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Shadow:    true,
		Rounded:   rad,
		Role:      p.Role,
		Style:     st,
	}, bag.children...))

	return PortalWith(PortalProps{ZIndex: 500, FocusTrap: true},
		Box(Props{
			Style: Style{
				Width:          Pct(100),
				Height:         Pct(100),
				BG:             backdropBG,
				JustifyContent: JustifyCenter,
				AlignItems:     AlignCenter,
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if p.OnClose != nil {
					p.OnClose()
				}
			},
		}, card),
	)
})

// Dialog renders a focus-trapped modal Neo morphonic dialog with backdrop fog and Escape dismissal.
func Dialog(props DialogProps, children ...Node) *Element {
	return dialogComp(dialogBag{props: props, children: children})
}

// DrawerSide selects which viewport edge a [Drawer] anchors to.
type DrawerSide uint8

// DrawerSide constants enumerate viewport edges for [Drawer].
const (
	DrawerRight DrawerSide = iota
	DrawerLeft
	DrawerBottom
	DrawerTop
)

// DrawerProps configures a spring-animated edge-anchored Neo [Drawer].
type DrawerProps struct {
	Open    bool
	Side    DrawerSide
	Title   string
	Footer  Node
	Size    int // Width for Left/Right (default 36), Height for Top/Bottom (default 12)
	Glass   bool
	ID      string
	OnClose func()
}

type drawerBag struct {
	props    DrawerProps
	children []Node
}

var drawerComp = Component(func(c *Ctx, bag drawerBag) Node {
	p := bag.props
	th := UseTheme(c)
	win := UseWindowSize(c)

	target := 0.0
	if p.Open {
		target = 1.0
	}
	springProg := UseSpring(c, target, SpringSmooth)
	prog := target
	if th.Animations {
		prog = springProg
	}

	UseKey(c, func(ev *KeyEvent) {
		if p.Open && ev.Key == KeyEscape && p.OnClose != nil {
			ev.StopPropagation()
			ev.PreventDefault()
			p.OnClose()
		}
	})
	if !p.Open && prog <= 0.02 {
		return nil
	}

	horiz := p.Side == DrawerLeft || p.Side == DrawerRight
	fullSize := p.Size
	if fullSize <= 0 {
		if horiz {
			fullSize = min(max(20, win.W/2), 40)
		} else {
			fullSize = min(max(8, win.H/2), 16)
		}
	}
	curSize := max(3, int(math.Round(float64(fullSize)*clamp01(prog))))

	jc := JustifyEnd
	ai := AlignStretch
	cardStyle := NewStyle()
	switch p.Side {
	case DrawerLeft:
		jc = JustifyStart
		cardStyle = cardStyle.W(curSize).HPct(100)
	case DrawerRight:
		jc = JustifyEnd
		cardStyle = cardStyle.W(curSize).HPct(100)
	case DrawerTop:
		jc = JustifyStart
		cardStyle = cardStyle.WPct(100).H(curSize)
	case DrawerBottom:
		jc = JustifyEnd
		cardStyle = cardStyle.WPct(100).H(curSize)
	}

	dir := FlexRow
	if !horiz {
		dir = FlexColumn
	}

	sheet := Box(Props{
		OnClick: func(ev *MouseEvent) { ev.StopPropagation() },
	}, Card(CardProps{
		ID:        p.ID,
		Title:     p.Title,
		Footer:    p.Footer,
		Closable:  p.OnClose != nil,
		OnClose:   p.OnClose,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Style:     cardStyle,
	}, bag.children...))

	return PortalWith(PortalProps{ZIndex: 450, FocusTrap: p.Open},
		Box(Props{
			Style: Style{
				Width:          Pct(100),
				Height:         Pct(100),
				FlexDirection:  dir,
				JustifyContent: jc,
				AlignItems:     ai,
				BG:             th.Backdrop.Alpha(th.Backdrop.FloatAlpha() * clamp01(prog)),
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if p.OnClose != nil {
					p.OnClose()
				}
			},
		}, sheet),
	)
})

// Drawer renders an edge-anchored modal Neo morphonic sheet animated smoothly via [UseSpring].
func Drawer(props DrawerProps, children ...Node) *Element {
	return drawerComp(drawerBag{props: props, children: children})
}

// TooltipProps configures a pure VDOM hover/focus [Tooltip].
type TooltipProps struct {
	Text  string
	Delay time.Duration
	Glass bool
	Role  ColorRole
}

type tooltipBag struct {
	props TooltipProps
	child Node
}

var tooltipComp = Component(func(c *Ctx, bag tooltipBag) Node {
	p := bag.props
	win := UseWindowSize(c)
	measureRef, anchor := UseMeasure(c)
	active, setActive := UseState(c, false)
	visible, setVisible := UseState(c, false)

	delay := p.Delay
	if delay <= 0 {
		delay = 250 * time.Millisecond
	}
	wait := time.Duration(-1)
	if p.Text != "" && active && !visible {
		wait = delay
	}
	UseTimeout(c, wait, func() {
		if p.Text != "" && active {
			setVisible(true)
		}
	})
	if p.Text == "" {
		return bag.child
	}

	var bubble Node
	if visible && !anchor.Empty() {
		tipW := min(max(8, win.W-2), StringWidth(p.Text)+4)
		tipX := anchor.X + (anchor.W-tipW)/2
		tipX = max(0, min(max(0, win.W-tipW), tipX))
		tipY := anchor.Y - 3
		if tipY < 0 {
			tipY = min(max(0, win.H-3), anchor.Y+anchor.H)
		}
		bubble = PortalWith(PortalProps{ZIndex: 650},
			Surface(SurfaceProps{
				Elevation: 3,
				Opaque:    !p.Glass,
				Glass:     p.Glass,
				Rounded:   RadiusLG,
				Role:      p.Role,
				Style: NewStyle().
					Absolute().
					LeftOffset(tipX).
					TopOffset(tipY).
					W(tipW).
					H(3).
					PadXY(1, 0).
					Row().
					Align(AlignCenter).
					IgnorePointer(),
			}, Text(p.Text, NewStyle().Truncate())),
		)
	}

	return Box(Props{
		Ref: measureRef,
		OnMouseEnter: func(*MouseEvent) {
			setActive(true)
		},
		OnMouseLeave: func(*MouseEvent) {
			setActive(false)
			setVisible(false)
		},
		OnFocusCapture: func(*FocusEvent) {
			setActive(true)
		},
		OnBlurCapture: func(*FocusEvent) {
			setActive(false)
			setVisible(false)
		},
	}, bag.child, bubble)
})

// Tooltip wraps child with a pure VDOM hover/focus delayed Neo morphonic tooltip bubble.
func Tooltip(props TooltipProps, child Node) *Element {
	return tooltipComp(tooltipBag{props: props, child: child})
}

// ToastLevel classifies the semantic severity of a [ToastItem].
type ToastLevel uint8

// ToastLevel constants configure [ToastItem.Level].
const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarning
	ToastError
)

// ToastItem describes a stacked notification pushed via [ToastHandle].
type ToastItem struct {
	ID       string
	Title    string
	Message  string
	Level    ToastLevel
	Duration time.Duration // Default 4s; negative disables auto-dismiss
}

// ToastHandle pushes and dismisses notifications inside a [ToastProvider] subtree.
type ToastHandle struct {
	Push    func(ToastItem) string
	Info    func(title, message string) string
	Success func(title, message string) string
	Warning func(title, message string) string
	Error   func(title, message string) string
	Dismiss func(id string)
	Clear   func()
}

func noopToastHandle() ToastHandle {
	return ToastHandle{
		Push:    func(ToastItem) string { return "" },
		Info:    func(_, _ string) string { return "" },
		Success: func(_, _ string) string { return "" },
		Warning: func(_, _ string) string { return "" },
		Error:   func(_, _ string) string { return "" },
		Dismiss: func(string) {},
		Clear:   func() {},
	}
}

var toastContext = NewContext(noopToastHandle())

// UseToast returns the active [ToastHandle] provided by the nearest [ToastProvider].
func UseToast(c *Ctx) ToastHandle {
	return UseContext(c, toastContext)
}

// ToastViewportProps configures the stacked notification overlay of [ToastProvider].
type ToastViewportProps struct {
	MaxVisible int
	Width      int
	Top        bool // Anchor to top-right instead of bottom-right
	Glass      bool
}

type toastEntry struct {
	item    ToastItem
	expires time.Time
	sticky  bool
}

type toastProviderBag struct {
	props    ToastViewportProps
	children []Node
}

var nextToastSeq atomic.Uint64

var toastProviderComp = Component(func(c *Ctx, bag toastProviderBag) Node {
	p := bag.props
	th := UseTheme(c)
	app := UseApp(c)
	entries, setEntries := UseUpdater(c, ([]toastEntry)(nil))
	hovering, setHovering := UseState(c, false)

	nowFn := func() time.Time {
		if clk := app.Clock(); clk != nil {
			return clk.Now()
		}
		return time.Now()
	}

	dismiss := func(id string) {
		setEntries(func(prev []toastEntry) []toastEntry {
			out := make([]toastEntry, 0, len(prev))
			for _, e := range prev {
				if e.item.ID != id {
					out = append(out, e)
				}
			}
			return out
		})
	}

	push := func(it ToastItem) string {
		if it.ID == "" {
			it.ID = fmt.Sprintf("toast-%d", nextToastSeq.Add(1))
		}
		dur := it.Duration
		if dur == 0 {
			dur = 4 * time.Second
		}
		e := toastEntry{
			item:   it,
			sticky: dur < 0,
		}
		if dur > 0 {
			e.expires = nowFn().Add(dur)
		}
		setEntries(func(prev []toastEntry) []toastEntry {
			next := make([]toastEntry, 0, len(prev)+1)
			next = append(next, prev...)
			next = append(next, e)
			return next
		})
		return it.ID
	}

	iv := time.Duration(0)
	if len(entries) > 0 && !hovering {
		iv = 200 * time.Millisecond
	}
	UseInterval(c, iv, func() {
		now := nowFn()
		setEntries(func(prev []toastEntry) []toastEntry {
			changed := false
			for _, e := range prev {
				if !e.sticky && !now.Before(e.expires) {
					changed = true
					break
				}
			}
			if !changed {
				return prev
			}
			kept := make([]toastEntry, 0, len(prev))
			for _, e := range prev {
				if e.sticky || now.Before(e.expires) {
					kept = append(kept, e)
				}
			}
			return kept
		})
	})

	handle := ToastHandle{
		Push: push,
		Info: func(title, msg string) string {
			return push(ToastItem{Title: title, Message: msg, Level: ToastInfo})
		},
		Success: func(title, msg string) string {
			return push(ToastItem{Title: title, Message: msg, Level: ToastSuccess})
		},
		Warning: func(title, msg string) string {
			return push(ToastItem{Title: title, Message: msg, Level: ToastWarning})
		},
		Error: func(title, msg string) string {
			return push(ToastItem{Title: title, Message: msg, Level: ToastError})
		},
		Dismiss: dismiss,
		Clear: func() {
			setEntries(func([]toastEntry) []toastEntry { return nil })
		},
	}

	var viewport Node
	if len(entries) > 0 {
		maxVis := p.MaxVisible
		if maxVis <= 0 {
			maxVis = 4
		}
		cardW := p.Width
		if cardW <= 0 {
			cardW = 38
		}
		start := max(0, len(entries)-maxVis)
		visible := entries[start:]
		cards := make([]Node, 0, len(visible))
		for _, e := range visible {
			item := e.item
			role := RolePrimary
			icon := "ℹ"
			switch item.Level {
			case ToastSuccess:
				role = RoleSuccess
				icon = "✓"
			case ToastWarning:
				role = RoleWarning
				icon = "⚠"
			case ToastError:
				role = RoleDanger
				icon = "✕"
			}
			roleCol := th.RoleColor(role)
			hdr := Row(Props{Style: NewStyle().GapAll(1).Align(AlignCenter)},
				Text(icon, NewStyle().FGColor(roleCol).Bold().Fixed()),
				Text(item.Title, NewStyle().FGColor(roleCol).Bold().Truncate()),
			)
			var msgNode Node
			if item.Message != "" {
				msgNode = Text(item.Message, NewStyle().FGColor(th.FG))
			}
			cards = append(cards, Card(CardProps{
				ID:        item.ID,
				Header:    hdr,
				Closable:  true,
				OnClose:   func() { dismiss(item.ID) },
				Elevation: 3,
				Opaque:    !p.Glass,
				Glass:     p.Glass,
				Rounded:   RadiusLG,
				Style:     NewStyle().W(cardW),
			}, msgNode).Key("toast-"+item.ID))
		}
		jc := JustifyEnd
		if p.Top {
			jc = JustifyStart
		}
		viewport = PortalWith(PortalProps{ZIndex: 700},
			Box(Props{
				Style: NewStyle().WPct(100).HPct(100).PadAll(1).Justify(jc).Align(AlignEnd).IgnorePointer(),
			},
				Col(Props{
					Style: NewStyle().GapAll(1).Fixed(),
					OnMouseEnter: func(*MouseEvent) {
						setHovering(true)
					},
					OnMouseLeave: func(*MouseEvent) {
						setHovering(false)
					},
				}, cards...),
			),
		)
	}

	children := make([]Node, 0, len(bag.children)+1)
	children = append(children, bag.children...)
	children = append(children, viewport)
	return toastContext.Provider(handle, Fragment(children...))
})

// ToastProvider supplies [UseToast] to descendant components and renders stacked Neo notifications via [Portal].
func ToastProvider(props ToastViewportProps, children ...Node) *Element {
	return toastProviderComp(toastProviderBag{props: props, children: children})
}

// CommandItem defines an executable command entry in a [CommandPalette].
type CommandItem struct {
	ID       string
	Title    string
	Category string
	Shortcut string
	Disabled bool
	Action   func()
}

// CommandPaletteProps configures a modal fuzzy-filtering [CommandPalette].
type CommandPaletteProps struct {
	Open        bool
	Commands    []CommandItem
	Placeholder string
	Width       int
	Glass       bool
	ID          string
	OnClose     func()
}

type scoredCommand struct {
	cmd       CommandItem
	score     int
	positions []int
}

func fuzzyMatch(query, candidate string) (score int, positions []int, ok bool) {
	if query == "" {
		return 1, nil, true
	}
	qr := []rune(strings.ToLower(query))
	cr := []rune(candidate)
	qi := 0
	prevMatch := -2
	for ci, r := range cr {
		if qi < len(qr) && unicode.ToLower(r) == qr[qi] {
			positions = append(positions, ci)
			score += 10
			if ci == 0 || cr[ci-1] == ' ' || cr[ci-1] == ':' || cr[ci-1] == '-' {
				score += 15
			}
			if ci == prevMatch+1 {
				score += 12
			}
			prevMatch = ci
			qi++
		}
	}
	return score, positions, qi == len(qr)
}

func highlightFuzzySpans(text string, positions []int, baseFG, matchFG Color, bold bool) []Span {
	if len(positions) == 0 {
		st := NewStyle().FGColor(baseFG)
		if bold {
			st = st.Bold()
		}
		return []Span{S(text, st)}
	}
	runes := []rune(text)
	var spans []Span
	var cur strings.Builder
	curHit := false
	posIdx := 0
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		st := NewStyle().FGColor(baseFG)
		if bold {
			st = st.Bold()
		}
		if curHit {
			st = NewStyle().FGColor(matchFG).Bold().Underline()
		}
		spans = append(spans, S(cur.String(), st))
		cur.Reset()
	}
	for i, r := range runes {
		hit := posIdx < len(positions) && positions[posIdx] == i
		if hit {
			posIdx++
		}
		if i > 0 && hit != curHit {
			flush()
		}
		curHit = hit
		cur.WriteRune(r)
	}
	flush()
	return spans
}

var commandPaletteComp = Component(func(c *Ctx, p CommandPaletteProps) Node {
	query, setQuery := UseState(c, "")
	selIdx, setSelIdx := UseState(c, 0)
	prevOpen := UseRef(c, p.Open)
	if p.Open != prevOpen.Current {
		prevOpen.Current = p.Open
		if p.Open {
			query = ""
			selIdx = 0
			setQuery("")
			setSelIdx(0)
		}
	}

	th := UseTheme(c)
	win := UseWindowSize(c)

	matches := UseMemo(c, func() []scoredCommand {
		if !p.Open {
			return nil
		}
		q := strings.TrimSpace(query)
		out := make([]scoredCommand, 0, len(p.Commands))
		for _, cmd := range p.Commands {
			sc, pos, ok := fuzzyMatch(q, cmd.Title)
			if !ok && cmd.Category != "" {
				var catOK bool
				sc, _, catOK = fuzzyMatch(q, cmd.Category+" "+cmd.Title)
				ok = catOK
				pos = nil
			}
			if ok {
				out = append(out, scoredCommand{cmd: cmd, score: sc, positions: pos})
			}
		}
		if q != "" {
			slices.SortStableFunc(out, func(a, b scoredCommand) int {
				return cmp.Compare(b.score, a.score)
			})
		}
		return out
	}, p.Open, p.Commands, query)

	if len(matches) > 0 {
		selIdx = max(0, min(len(matches)-1, selIdx))
	} else {
		selIdx = 0
	}

	runCmd := func(idx int) {
		if idx < 0 || idx >= len(matches) || matches[idx].cmd.Disabled {
			return
		}
		act := matches[idx].cmd.Action
		if p.OnClose != nil {
			p.OnClose()
		}
		if act != nil {
			act()
		}
	}

	UseKey(c, func(ev *KeyEvent) {
		if !p.Open {
			return
		}
		switch ev.Key {
		case KeyEscape:
			if p.OnClose != nil {
				ev.StopPropagation()
				ev.PreventDefault()
				p.OnClose()
			}
		case KeyUp:
			ev.StopPropagation()
			ev.PreventDefault()
			setSelIdx(max(0, selIdx-1))
		case KeyDown:
			ev.StopPropagation()
			ev.PreventDefault()
			setSelIdx(min(max(0, len(matches)-1), selIdx+1))
		}
	})
	if !p.Open {
		return nil
	}

	placeholder := p.Placeholder
	if placeholder == "" {
		placeholder = "Type a command…"
	}
	searchInput := Input(InputProps{
		ID:          suffixID(p.ID, "search"),
		AutoFocus:   true,
		Value:       query,
		Prefix:      "⌘",
		Placeholder: placeholder,
		OnChange: func(v string) {
			setQuery(v)
			setSelIdx(0)
		},
		OnSubmit: func(string) {
			runCmd(selIdx)
		},
	})

	maxList := min(10, max(3, win.H-10))
	start := 0
	if selIdx >= maxList {
		start = selIdx - maxList + 1
	}
	end := min(len(matches), start+maxList)

	listNodes := make([]Node, 0, max(1, end-start))
	if len(matches) == 0 {
		listNodes = append(listNodes, Text("No matching commands", NewStyle().FGColor(th.FGSecondary).PadXY(1, 0)))
	} else {
		for i := start; i < end; i++ {
			idx := i
			m := matches[idx]
			isSel := idx == selIdx
			bg := NoColor
			fg := th.FG
			if m.cmd.Disabled {
				fg = th.FGDisabled.BlendOver(th.BG)
			} else if isSel {
				bg = th.BGInset
				fg = th.FGHighlight
			}
			var spans []Span
			if m.cmd.Category != "" {
				spans = append(spans, S(m.cmd.Category+": ", NewStyle().FGColor(th.FGSecondary)))
			}
			spans = append(spans, highlightFuzzySpans(m.cmd.Title, m.positions, fg, th.Primary, isSel)...)

			var right Node
			if m.cmd.Shortcut != "" {
				right = Text(m.cmd.Shortcut, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
			}
			listNodes = append(listNodes, Row(Props{
				Style: Style{
					Width:          Pct(100),
					Height:         Cells(1),
					Padding:        PadXY(1, 0),
					Gap:            2,
					BG:             bg,
					JustifyContent: JustifySpaceBetween,
					AlignItems:     AlignCenter,
					NoShrink:       true,
				},
				OnMouseEnter: func(*MouseEvent) {
					setSelIdx(idx)
				},
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					runCmd(idx)
				},
			},
				RichText(Props{Style: NewStyle().Grow(1).Truncate().BGColor(bg)}, spans...),
				right,
			).Key("cmd-"+m.cmd.ID))
		}
	}

	w := p.Width
	if w <= 0 {
		w = min(max(32, win.W-6), 68)
	}

	paletteCard := Box(Props{
		OnClick: func(ev *MouseEvent) { ev.StopPropagation() },
	}, Surface(SurfaceProps{
		ID:        p.ID,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Shadow:    true,
		Rounded:   RadiusLG,
		Style:     NewStyle().W(w).Col().PadXY(2, 1).GapAll(1),
	},
		searchInput,
		Divider(DividerProps{Elevation: -2}),
		Col(Props{Style: NewStyle().WPct(100)}, listNodes...),
	))

	return PortalWith(PortalProps{ZIndex: 600, FocusTrap: true},
		Box(Props{
			Style: Style{
				Width:          Pct(100),
				Height:         Pct(100),
				Padding:        PadTRBL(max(1, win.H/7), 0, 0, 0),
				BG:             th.Backdrop,
				JustifyContent: JustifyStart,
				AlignItems:     AlignCenter,
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if p.OnClose != nil {
					p.OnClose()
				}
			},
		}, paletteCard),
	)
})

// CommandPalette renders a modal fuzzy-filtering Neo command launcher.
func CommandPalette(props CommandPaletteProps) *Element {
	return commandPaletteComp(props)
}
