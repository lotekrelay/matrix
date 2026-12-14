package matrix

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

const (
	zLayerSelect         = 350
	zLayerPopover        = 400
	zLayerDrawer         = 450
	zLayerDialog         = 500
	zLayerCommandPalette = 600
	zLayerTooltip        = 650
	zLayerToast          = 700
)

func stopClick(ev *MouseEvent) { ev.StopPropagation() }

func modalPortal(c *Ctx, level int, trap bool, backdropStyle Style, onBackdropClick func(), content Node) *Element {
	return PortalWith(PortalProps{ZIndex: overlayLevel(c, level), FocusTrap: trap},
		Box(Props{
			Style: backdropStyle,
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if onBackdropClick != nil {
					onBackdropClick()
				}
			},
		}, content),
	)
}

// anchorPanel prefers one side, flips when the other has more space and
// clamps both dimensions to the available terminal area.
func anchorPanel(win, anchor Rect, w, h int, above, center bool) Rect {
	w = min(max(1, w), win.W)
	h = min(max(1, h), win.H)
	x := anchor.X
	if center {
		x += (anchor.W - w) / 2
	}
	x = max(win.X, min(x, win.X+win.W-w))
	before, after := anchor.Y-win.Y, win.Y+win.H-anchor.Y-anchor.H
	if above && before < h && after > before {
		above = false
	}
	if !above && after < h && before > after {
		above = true
	}
	y := anchor.Y + anchor.H
	if above {
		if before > 0 {
			h = min(h, before)
		}
		y = anchor.Y - h
	} else if after > 0 {
		h = min(h, after)
	}
	return Rect{X: x, Y: max(win.Y, min(y, win.Y+win.H-h)), W: w, H: h}
}

func anchoredStyle(r Rect) Style {
	return NewStyle().Absolute().LeftOffset(r.X).TopOffset(r.Y).W(r.W).H(r.H)
}

// PopoverProps configures an anchored panel. Size is in cells.
type PopoverProps struct {
	Open          bool
	Width, Height int
	Above         bool
	Content       Node
	OnClose       func()
	Style         Style
}

var popoverComp = Component(func(c *Ctx, p PopoverProps) Node {
	win := UseWindowSize(c)
	ref, anchor := UseMeasure(c)
	useDismiss(c, p.Open, zLayerPopover, p.OnClose)
	var popup Node
	if p.Open && !anchor.Empty() {
		w, h := p.Width, p.Height
		if w <= 0 {
			w = max(24, anchor.W)
		}
		if h <= 0 {
			h = 6
		}
		r := anchorPanel(win, anchor, w, h, p.Above, false)
		surfSt := anchoredStyle(r).Clip()
		if r.W >= 16 {
			surfSt = surfSt.PadXY(1, 0)
		}
		popup = modalPortal(c, zLayerPopover, true, NewStyle().WPct(100).HPct(100), p.OnClose,
			Surface(SurfaceProps{
				Style:     surfSt,
				Opaque:    true,
				Elevation: 3,
				Rounded:   RadiusLG,
				OnClick:   stopClick,
			}, p.Content),
		)
	}
	return Fragment(Box(Props{Style: p.Style, Ref: ref}, c.Children()...), popup)
})

// Popover displays Content beside its trigger and dismisses on Escape or an outside click.
func Popover(props PopoverProps, trigger Node) *Element { return popoverComp(props, trigger) }

// Keep a child panel above its owner for both painting and hit testing.
// Top-level panels retain their normal order relative to unrelated overlays.
func overlayLevel(c *Ctx, level int) int {
	for parent := c.workInProgress.Return; parent != nil; parent = parent.Return {
		if parent.Tag == tagPortal {
			p, _ := parent.PendingProps.(PortalProps)
			if p.ZIndex >= level && p.ZIndex < math.MaxInt {
				level = p.ZIndex + 1
			}
		}
	}
	return level
}

// Escape belongs to the topmost open overlay: the highest level, then the most
// recently opened. Root key subscribers run newest first, and a parent overlay
// can subscribe after an overlay nested inside it.
type openOverlay struct {
	root  runtimeServices
	level int
	seq   uint64
}

var openOverlays struct {
	sync.Mutex
	set map[*openOverlay]struct{}
	seq uint64
}

// useTopOverlay registers an open overlay and reports whether it is on top.
func useTopOverlay(c *Ctx, open bool, level int) func() bool {
	services := c.services()
	entry := UseRef(c, (*openOverlay)(nil))
	UseLayoutEffect(c, func() Cleanup {
		if !open {
			return nil
		}
		o := &openOverlay{root: services, level: level}
		openOverlays.Lock()
		if openOverlays.set == nil {
			openOverlays.set = make(map[*openOverlay]struct{})
		}
		openOverlays.seq++
		o.seq = openOverlays.seq
		openOverlays.set[o] = struct{}{}
		openOverlays.Unlock()
		entry.Current = o
		return func() {
			openOverlays.Lock()
			delete(openOverlays.set, o)
			openOverlays.Unlock()
		}
	}, open, level)
	return func() bool {
		o := entry.Current
		openOverlays.Lock()
		defer openOverlays.Unlock()
		if _, ok := openOverlays.set[o]; !ok {
			return true
		}
		for other := range openOverlays.set {
			if other.root == o.root && (other.level > o.level || other.level == o.level && other.seq > o.seq) {
				return false
			}
		}
		return true
	}
}

func useDismiss(c *Ctx, open bool, level int, closeFn func()) {
	onTop := useTopOverlay(c, open, overlayLevel(c, level))
	UseKey(c, func(ev *KeyEvent) {
		if open && ev.Key == KeyEscape && closeFn != nil && onTop() {
			ev.StopPropagation()
			ev.PreventDefault()
			closeFn()
		}
	})
}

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

var dialogComp = Component(func(c *Ctx, p DialogProps) Node {
	th := UseTheme(c)
	win := UseWindowSize(c)

	useDismiss(c, p.Open, zLayerDialog, p.OnClose)
	if !p.Open {
		return nil
	}

	w := p.Width
	if w <= 0 {
		w = min(max(24, win.W-6), 60)
	}
	rad := p.Rounded
	if rad == RadiusAuto {
		rad = RadiusLG
	}

	backdropBG := NoColor
	if !p.NoBackdrop {
		backdropBG = th.Backdrop
	}

	st := p.Style
	st.Width = Cells(min(w, win.W))
	st.MaxHeight = max(1, win.H)
	if win.H < 16 && st.Padding == (Edges{}) {
		st.Padding = PadXY(1, 0)
	}
	st.Overflow = OverflowHidden

	card := Box(Props{OnClick: stopClick}, Card(CardProps{
		ID:        p.ID,
		Title:     p.Title,
		Subtitle:  p.Subtitle,
		Action:    p.Footer,
		Closable:  !p.HideClose && p.OnClose != nil,
		OnClose:   p.OnClose,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Shadow:    win.H >= 16,
		Rounded:   rad,
		Role:      p.Role,
		Style:     st,
	}, c.Children()...))

	return modalPortal(c, zLayerDialog, true, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		BG:             backdropBG,
		JustifyContent: JustifyCenter,
		AlignItems:     AlignCenter,
	}, p.OnClose, card)
})

// Dialog renders a focus-trapped modal Neo morphonic dialog with backdrop fog and Escape dismissal.
func Dialog(props DialogProps, children ...Node) *Element {
	return dialogComp(props, children...)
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
	Size    int // Width for Left/Right (default half width, clamped to [20, 40]), Height for Top/Bottom (half height, clamped to [8, 16]).
	Glass   bool
	ID      string
	OnClose func()
}

var drawerComp = Component(func(c *Ctx, p DrawerProps) Node {
	th := UseTheme(c)
	win := UseWindowSize(c)

	target := 0.0
	if p.Open {
		target = 1.0
	}
	prog := UseSpring(c, target, SpringSmooth)

	useDismiss(c, p.Open, zLayerDrawer, p.OnClose)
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
	// Translate a fixed-size sheet so its children never reflow or lose
	// their scroll position during the spring.
	dir, jc := FlexColumn, JustifyEnd
	available := win.H
	if horiz {
		dir, available = FlexRow, win.W
	}
	fullSize = min(fullSize, available)
	offset := int(math.Round(float64(fullSize) * (1 - clamp01(prog))))
	if p.Side == DrawerLeft || p.Side == DrawerTop {
		jc, offset = JustifyStart, -offset
	}
	cardStyle := NewStyle().WPct(100).H(fullSize).Translate(0, offset)
	if horiz {
		cardStyle = NewStyle().W(fullSize).HPct(100).Translate(offset, 0)
	}

	sheet := Box(Props{OnClick: stopClick}, Card(CardProps{
		ID:        p.ID,
		Title:     p.Title,
		Footer:    p.Footer,
		Closable:  p.OnClose != nil,
		OnClose:   p.OnClose,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Style:     cardStyle,
	}, c.Children()...))

	return modalPortal(c, zLayerDrawer, p.Open, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		FlexDirection:  dir,
		JustifyContent: jc,
		AlignItems:     AlignStretch,
		Overflow:       OverflowHidden,
		BG:             th.Backdrop.Alpha(th.Backdrop.FloatAlpha() * clamp01(prog)),
	}, p.OnClose, sheet)
})

// Drawer renders an edge-anchored modal Neo morphonic sheet animated smoothly via [UseSpring].
func Drawer(props DrawerProps, children ...Node) *Element {
	return drawerComp(props, children...)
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
		tip := anchorPanel(win, anchor, StringWidth(p.Text)+4, 3, true, true)
		bubble = PortalWith(PortalProps{ZIndex: overlayLevel(c, zLayerTooltip)},
			Surface(SurfaceProps{
				Elevation: 3,
				Opaque:    !p.Glass,
				Glass:     p.Glass,
				Rounded:   RadiusLG,
				Role:      p.Role,
				Style: anchoredStyle(tip).PadXY(1, 0).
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

// ToastProviderProps configures the stacked notification overlay of [ToastProvider].
type ToastProviderProps struct {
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

var nextToastSeq atomic.Uint64

var toastProviderComp = Component(func(c *Ctx, p ToastProviderProps) Node {
	th := UseTheme(c)
	app := UseApp(c)
	win := UseWindowSize(c)
	entries, setEntries := UseUpdater(c, ([]toastEntry)(nil))
	hovering, setHovering := UseState(c, false)

	appRef := UseRef(c, app)
	appRef.Current = app
	nowFn := func() time.Time {
		if clk := appRef.Current.Clock(); clk != nil {
			return clk.Now()
		}
		return time.Now()
	}

	handle := UseMemo(c, func() ToastHandle {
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
		return ToastHandle{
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
	}, OnMount)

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
		cardW = min(cardW, max(1, win.W-2))
		start := max(0, len(entries)-maxVis)
		visible := entries[start:]
		cards := make([]Node, 0, len(visible))
		for _, e := range visible {
			item := e.item
			role := RolePrimary
			icon := "●"
			switch item.Level {
			case ToastSuccess:
				role = RoleSuccess
				icon = "✓"
			case ToastWarning:
				role = RoleWarning
				icon = "▲"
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
				OnClose:   func() { handle.Dismiss(item.ID) },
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
		viewport = PortalWith(PortalProps{ZIndex: overlayLevel(c, zLayerToast)},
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

	children := make([]Node, 0, len(c.Children())+1)
	children = append(children, c.Children()...)
	children = append(children, viewport)
	return toastContext.Provider(handle, Fragment(children...))
})

// ToastProvider supplies [UseToast] to descendant components and renders stacked Neo notifications via [Portal].
func ToastProvider(props ToastProviderProps, children ...Node) *Element {
	return toastProviderComp(props, children...)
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

	disabled := func(i int) bool { return matches[i].cmd.Disabled }
	selIdx = max(0, min(len(matches)-1, selIdx))
	if len(matches) > 0 && disabled(selIdx) {
		selIdx = nearestEnabled(len(matches), selIdx, 1, 0, disabled)
	}

	runCmd := func(idx int) {
		if idx < 0 || idx >= len(matches) || matches[idx].cmd.Disabled {
			return
		}
		cmd := matches[idx].cmd
		if p.OnClose != nil {
			p.OnClose()
		}
		cmd.invoke(nil)
	}

	// Reserve the frame and input before sizing the result window. Space
	// short lists out only if the full window will remain visible.
	top, gap, padY := max(1, win.H/7), 1, 0
	shadow := win.H >= 18
	frame := 2
	if shadow {
		frame = 4
		padY = 1
	}
	if win.H < 10 {
		top, gap = 0, 0
	}
	available := max(1, win.H-top-frame-2*padY-1-gap)
	maxList := min(10, available)
	rowGap := 0
	if len(p.Commands)*2-1 <= available && th.Density != DensityCompact {
		rowGap = 1
	}
	first, setFirst := UseState(c, 0)
	start := windowReveal(first, selIdx, maxList, len(matches))
	if start != first {
		setFirst(start)
	}
	end := min(len(matches), start+maxList)
	move := func(delta int) {
		if len(matches) == 0 || selIdx < 0 {
			return
		}
		target := min(len(matches)-1, max(0, selIdx+delta))
		dir := 1
		if delta < 0 {
			dir = -1
		}
		setSelIdx(nearestEnabled(len(matches), target, dir, selIdx, disabled))
	}

	onTop := useTopOverlay(c, p.Open, overlayLevel(c, zLayerCommandPalette))
	UseKey(c, func(ev *KeyEvent) {
		if !p.Open || !onTop() {
			return
		}
		switch ev.Key {
		case KeyEscape:
			if p.OnClose != nil {
				ev.StopPropagation()
				ev.PreventDefault()
				p.OnClose()
			}
		case KeyUp, KeyDown, KeyPageUp, KeyPageDown:
			ev.StopPropagation()
			ev.PreventDefault()
			delta := 1
			if ev.Key == KeyPageUp || ev.Key == KeyPageDown {
				delta = maxList
			}
			if ev.Key == KeyUp || ev.Key == KeyPageUp {
				delta = -delta
			}
			move(delta)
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
		Value:       &query,
		Prefix:      "/",
		Placeholder: placeholder,
		OnChange: func(v string) {
			setQuery(v)
			setSelIdx(0)
		},
		OnSubmit: func(string) {
			runCmd(selIdx)
		},
	})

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
				fg = th.disabledInk()
			} else if isSel {
				bg = th.FGHighlightBG
				fg = th.FGHighlight
			}
			var spans []Span
			if m.cmd.Category != "" {
				spans = append(spans, S(m.cmd.Category+": ", NewStyle().FGColor(th.FGSecondary)))
			}
			spans = append(spans, highlightFuzzySpans(m.cmd.Title, m.positions, fg, th.Primary, isSel)...)

			var right Node
			if m.cmd.Shortcut != "" {
				capBG, ink := th.BGInset, th.FGSecondary
				if isSel {
					capBG, ink = th.Primary, contrastInk(th.Primary)
				}
				right = Text(" "+m.cmd.Shortcut+" ", NewStyle().FGColor(ink).BGColor(capBG).Bold().NoWrapText().Fixed())
			}
			mark := " "
			if isSel {
				mark = "▎"
			}
			cursor := MouseShapePointer
			if m.cmd.Disabled {
				cursor = MouseShapeAuto
			}
			listNodes = append(listNodes, Row(Props{
				Style: Style{
					Width:          Pct(100),
					Height:         Cells(1),
					Padding:        PadTRBL(0, 1, 0, 0),
					MouseShape:     cursor,
					Gap:            1,
					BG:             bg,
					JustifyContent: JustifySpaceBetween,
					AlignItems:     AlignCenter,
					NoShrink:       true,
				},
				OnMouseEnter: func(*MouseEvent) {
					if !m.cmd.Disabled {
						setSelIdx(idx)
					}
				},
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					runCmd(idx)
				},
			},
				Text(mark, NewStyle().FGColor(th.Primary).Fixed()),
				RichText(Props{Style: NewStyle().Grow(1).Truncate()}, spans...),
				right,
			).Key("cmd-"+m.cmd.ID))
		}
	}

	w := p.Width
	if w <= 0 {
		w = min(max(32, win.W-6), 56)
	}

	paletteCard := Surface(SurfaceProps{
		ID:        p.ID,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Shadow:    shadow,
		Rounded:   RadiusLG,
		Style:     NewStyle().W(min(w, win.W)).Col().PadXY(2, padY).GapAll(gap).Clip(),
		OnClick:   stopClick,
	},
		searchInput,
		Col(Props{Style: NewStyle().WPct(100).GapAll(rowGap), OnWheel: wheelRows(move)}, listNodes...),
	)

	return modalPortal(c, zLayerCommandPalette, true, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		Padding:        PadTRBL(top, 0, 0, 0),
		BG:             th.Backdrop,
		JustifyContent: JustifyStart,
		AlignItems:     AlignCenter,
	}, p.OnClose, paletteCard)
})

// CommandPalette renders a modal fuzzy-filtering Neo command launcher.
func CommandPalette(props CommandPaletteProps) *Element {
	return commandPaletteComp(props)
}
