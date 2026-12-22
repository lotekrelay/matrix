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
)

// PopoverProps configures an anchored [Popover] panel. Dimensions are in cells.
type PopoverProps struct {
	Open          bool   // Whether the popover panel is visible.
	Width, Height int    // Panel dimensions in cells; zero uses defaults.
	Above         bool   // Prefer anchoring above the anchor rectangle when space permits.
	NonModal      bool   // Omit the focus trap and click-blocking backdrop so focus stays on the trigger.
	AnchorRect    *Rect  // Explicit anchor rectangle in terminal coordinates; overrides measured trigger bounds when non-empty.
	Content       Node   // Content rendered inside the popover surface.
	OnClose       func() // Invoked on Escape or, when modal, an outside click.
	Style         Style  // Style applied to the trigger wrapper box.
}

// Popover displays Content beside its trigger or [PopoverProps.AnchorRect] and dismisses on Escape or, when modal, an outside click.
func Popover(props PopoverProps, trigger Node) *Element { return popoverComp(props, trigger) }

// DialogProps configures a modal Neo morphonic [Dialog] rendered inside a focus-trapped [Portal].
type DialogProps struct {
	Open       bool      // Whether the dialog is visible.
	Title      string    // Primary heading shown in the dialog header.
	Subtitle   string    // Secondary text shown under the title.
	Footer     Node      // Optional footer node rendered at the bottom of the dialog.
	Width      int       // Card width in cells; zero sizes automatically to the viewport.
	Glass      bool      // Enable translucent glass surface styling.
	Rounded    Radius    // Corner radius; defaults to [RadiusLG].
	Role       ColorRole // Semantic accent color role.
	HideClose  bool      // Hide the close control even when OnClose is set.
	NoBackdrop bool      // Omit the dimmed backdrop behind the dialog.
	ID         string    // Optional element identifier for the dialog card.
	Style      Style     // Extra styling merged onto the dialog card.
	OnClose    func()    // Invoked on Escape, backdrop click, or close button click.
}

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
	Open    bool       // Whether the drawer is open.
	Side    DrawerSide // Viewport edge the drawer slides from.
	Title   string     // Heading shown in the drawer header.
	Footer  Node       // Optional footer node rendered at the bottom of the drawer.
	Size    int        // Width for Left/Right (default half width, clamped to [20, 40]), Height for Top/Bottom (half height, clamped to [8, 16]).
	Glass   bool       // Enable translucent glass surface styling.
	ID      string     // Optional element identifier for the drawer card.
	OnClose func()     // Invoked on Escape, backdrop click, or close button click.
}

// Drawer renders an edge-anchored modal Neo morphonic sheet animated smoothly via [UseSpring].
func Drawer(props DrawerProps, children ...Node) *Element {
	return drawerComp(props, children...)
}

// TooltipProps configures a pure VDOM hover/focus [Tooltip].
type TooltipProps struct {
	Text  string        // Tooltip label; empty text disables the tooltip.
	Delay time.Duration // Hover/focus delay before showing; defaults to 250ms.
	Glass bool          // Enable translucent glass surface styling.
	Role  ColorRole     // Semantic accent color role.
}

// Tooltip wraps child with a pure VDOM hover/focus delayed Neo morphonic tooltip bubble.
func Tooltip(props TooltipProps, child Node) *Element {
	return tooltipComp(tooltipBag{props: props, child: child})
}

// ToastLevel classifies the semantic severity of a [Toast] or [ToastItem].
type ToastLevel uint8

// ToastLevel constants configure [ToastProps.Level] and [ToastItem.Level].
const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarning
	ToastError
)

// String returns the display label for l ("Notice", "Success", "Warning", or "Error").
func (l ToastLevel) String() string {
	switch l {
	case ToastSuccess:
		return "Success"
	case ToastWarning:
		return "Warning"
	case ToastError:
		return "Error"
	default:
		return "Notice"
	}
}

// ToastPosition anchors a [ToastProvider] stack to a viewport edge or corner.
type ToastPosition uint8

// ToastPosition constants configure [ToastProviderProps.Position].
// ToastBottomRight is the default.
const (
	ToastBottomRight ToastPosition = iota
	ToastBottomCenter
	ToastBottomLeft
	ToastTopRight
	ToastTopCenter
	ToastTopLeft
)

// ToastProps configures a framed, word-wrapping [Toast] notification card.
type ToastProps struct {
	ID        string     // Optional element identifier for the toast card.
	Title     string     // Bold heading displayed at the top of the card.
	Message   string     // Primary notification body text.
	Detail    string     // Optional extended diagnostics (stack traces, logs, payloads).
	Level     ToastLevel // ToastInfo (default), ToastSuccess, ToastWarning, ToastError.
	Role      ColorRole  // Optional semantic role override.
	Icon      string     // Optional custom leading glyph; defaults by Level.
	Action    Node       // Optional trailing/footer action element.
	Count     int        // Coalesced repeat count; displayed as (N) when > 1.
	Width     int        // Fixed card width in cells (default 42 when MaxWidth is unset).
	MaxWidth  int        // Maximum card width in cells (caps Width when set).
	MaxLines  int        // Max visible body lines before showing inspect/expand hint (default 4; <0 = unlimited).
	Timestamp time.Time  // Optional timestamp rendered in the header when non-zero.
	Selected  bool       // Highlight border (e.g., focused record in notification history).
	Closable  bool       // Render a compact 1-cell dismiss control when OnClose != nil.
	OnClose   func()     // Invoked when the dismiss control is clicked.
	OnInspect func()     // Invoked when clicking the card to inspect long content or details.
	Style     Style      // Extra styling merged onto the toast container.
}

// Toast renders a framed, word-wrapping notification card with an opaque
// background, rounded border, optional extended Detail section, and clean
// click-to-expand or click-to-inspect behavior.
func Toast(props ToastProps) *Element {
	return toastComp(props)
}

// ToastItem describes a transient notification pushed via [ToastHandle].
type ToastItem struct {
	ID       string        // Optional stable ID; pushing with an existing ID updates that toast in place.
	Title    string        // Bold notification heading.
	Message  string        // Primary notification text.
	Detail   string        // Optional multi-line diagnostics shown when inspected in notification history.
	Level    ToastLevel    // Semantic severity level.
	Role     ColorRole     // Optional semantic color role override.
	Icon     string        // Optional custom leading glyph.
	Action   Node          // Optional action element rendered inside the toast.
	Duration time.Duration // 0 uses level default (4s info/success, 6s warning, 8s error); negative is sticky.
	Count    int           // Coalesced repeat count (1 on first push).
}

// ToastRecord captures a pushed notification stored in [ToastProvider]'s history.
type ToastRecord struct {
	Item      ToastItem // Notification payload.
	Timestamp time.Time // Time the notification was pushed or last updated.
	Active    bool      // Whether the toast is currently shown in the floating stack.
	Unread    bool      // Whether the user has not yet viewed the notification in history.
}

// ToastHistoryState is the reactive notification history snapshot returned by [UseToastHistory].
type ToastHistoryState struct {
	Records      []ToastRecord // Newest first.
	Unread       int           // Count of unread notification records.
	HighestLevel ToastLevel    // Highest severity among unread records.
	Open         bool          // Whether the Notification Center drawer is currently open.
}

// ToastHandle pushes, dismisses, and inspects notifications inside a [ToastProvider] subtree.
type ToastHandle struct {
	Push         func(ToastItem) string             // Adds or updates a toast and returns its ID.
	Show         func(message string) string        // Pushes an info toast with message.
	Info         func(title, message string) string // Pushes an info toast with title and message.
	Success      func(title, message string) string // Pushes a success toast with title and message.
	Warning      func(title, message string) string // Pushes a warning toast with title and message.
	Error        func(title, message string) string // Pushes an error toast with title and message.
	Dismiss      func(id string)                    // Dismisses the active floating toast with id.
	Clear        func()                             // Dismisses all active floating toasts.
	OpenCenter   func()                             // Opens the Notification Center drawer.
	CloseCenter  func()                             // Closes the Notification Center drawer.
	ToggleCenter func()                             // Toggles the Notification Center drawer.
	ClearHistory func()                             // Removes all notification records from history.
}

// UseToast returns the stable [ToastHandle] provided by the nearest [ToastProvider].
// Calling UseToast does not cause a component to re-render when notifications change.
func UseToast(c *Ctx) ToastHandle {
	return UseContext(c, toastContext)
}

// UseToastHistory subscribes to live notification history, unread count, and
// Notification Center open state from the nearest [ToastProvider].
func UseToastHistory(c *Ctx) ToastHistoryState {
	return UseContext(c, toastHistoryContext)
}

// ToastProviderProps configures the notification overlay and history center of [ToastProvider].
type ToastProviderProps struct {
	Position   ToastPosition                             // Viewport anchor; defaults to [ToastBottomRight].
	MaxVisible int                                       // Maximum simultaneous floating toasts (default 3).
	MaxHistory int                                       // Maximum retained history entries (default 50; <0 disables history).
	Width      int                                       // Floating toast width in cells (default 42).
	MaxLines   int                                       // Max wrapped body lines per floating toast before inspect hint (default 4).
	Duration   time.Duration                             // Override default auto-dismiss duration (0 uses level defaults: 4s/6s/8s).
	Render     func(item ToastItem, dismiss func()) Node // Optional custom floating toast renderer.
}

// ToastProvider supplies [UseToast] and [UseToastHistory] to descendant components,
// renders floating framed [Toast] notifications via [Portal], and retains a
// reviewable Notification Center drawer for past and multi-line notifications.
func ToastProvider(props ToastProviderProps, children ...Node) *Element {
	return toastProviderComp(props, children...)
}

// ToastTriggerProps configures a compact [ToastTrigger] button for opening the
// enclosing [ToastProvider]'s Notification Center and displaying unread counts.
type ToastTriggerProps struct {
	ID      string        // Optional element identifier for the trigger button.
	Label   string        // Optional text label; defaults to compact status indicator + count.
	Variant ButtonVariant // Defaults to [ButtonFlat].
	Rounded Radius        // Defaults to [RadiusSM].
	Compact bool          // Render a compact button with narrower minimum width.
	Style   Style         // Extra styling merged onto the trigger button.
}

// ToastTrigger renders a compact header/toolbar button that shows live unread
// notification status and toggles the enclosing [ToastProvider]'s history drawer.
func ToastTrigger(props ...ToastTriggerProps) *Element {
	var p ToastTriggerProps
	if len(props) > 0 {
		p = props[0]
	}
	return toastTriggerComp(p)
}

// CommandPaletteProps configures a modal fuzzy-filtering [CommandPalette].
type CommandPaletteProps struct {
	Open                bool          // Whether the command palette is open.
	Commands            []CommandItem // Command items available for search or display.
	Query               *string       // Controlled search query owned by the parent.
	OnQueryChange       func(string)  // Invoked whenever the palette query changes.
	DisableClientFilter bool          // Skip built-in fuzzy filtering and show Commands in caller order.
	Loading             bool          // Display a subtle loading indicator in the search row.
	Placeholder         string        // Search input placeholder; defaults to "Type a command…".
	Width               int           // Palette card width in cells; zero sizes automatically to the viewport.
	Glass               bool          // Enable translucent glass surface styling.
	ID                  string        // Optional element identifier for the palette surface.
	OnClose             func()        // Invoked on Escape, backdrop click, or after running a command.
}

// CommandPalette renders a modal fuzzy-filtering Neo command launcher.
func CommandPalette(props CommandPaletteProps) *Element {
	return commandPaletteComp(props)
}

const (
	zLayerBand           = 1_000_000
	zLayerSelect         = 35 * zLayerBand
	zLayerPopover        = 40 * zLayerBand
	zLayerDrawer         = 45 * zLayerBand
	zLayerDialog         = 50 * zLayerBand
	zLayerCommandPalette = 60 * zLayerBand
	zLayerTooltip        = 65 * zLayerBand
	zLayerToast          = 70 * zLayerBand
)

func stopClick(ev *MouseEvent) { ev.StopPropagation() }

func modalPortal(level int, trap bool, backdropStyle Style, onBackdropClick func(), content Node) *Element {
	return PortalWith(PortalProps{ZIndex: level, FocusTrap: trap},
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

// Escape belongs to the topmost open overlay: the highest level, then the most
// recently opened. Root key subscribers run newest first, and a parent overlay
// can subscribe after an overlay nested inside it.
type openOverlay struct {
	level int
	seq   uint64
}

type overlayState struct {
	nextOrder atomic.Int64
	mu        sync.Mutex
	set       map[*openOverlay]struct{}
	seq       uint64
}

func (s *overlayState) allocOrder() int {
	return int(min(s.nextOrder.Add(1), int64(zLayerBand-1)))
}

func (s *overlayState) register(o *openOverlay) {
	s.mu.Lock()
	if s.set == nil {
		s.set = make(map[*openOverlay]struct{})
	}
	s.seq++
	o.seq = s.seq
	s.set[o] = struct{}{}
	s.mu.Unlock()
}

func (s *overlayState) unregister(o *openOverlay) {
	s.mu.Lock()
	delete(s.set, o)
	s.mu.Unlock()
}

func (s *overlayState) isTop(o *openOverlay) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.set[o]; !ok {
		return true
	}
	for other := range s.set {
		if other.level > o.level || (other.level == o.level && other.seq > o.seq) {
			return false
		}
	}
	return true
}

// Keep a child panel above its owner for both painting and hit testing.
// Top-level panels retain their normal order relative to unrelated overlays.
func overlayLevel(c *Ctx, level int) int {
	return overlayLevelWithOrder(c, level, 0)
}

func overlayLevelWithOrder(c *Ctx, baseLevel, order int) int {
	var parentZ int
	hasParent := false
	for parent := c.workInProgress.Return; parent != nil; parent = parent.Return {
		if parent.Tag == tagPortal {
			p, _ := parent.PendingProps.(PortalProps)
			if !hasParent || p.ZIndex > parentZ {
				parentZ = p.ZIndex
				hasParent = true
			}
		}
	}
	level := baseLevel + order
	if hasParent && parentZ >= level {
		band := (parentZ / zLayerBand) * zLayerBand
		if band+order > parentZ {
			level = band + order
		} else {
			offset := max(1, order)
			if parentZ <= math.MaxInt-offset {
				level = parentZ + offset
			} else {
				level = math.MaxInt
			}
		}
	}
	return level
}

// useOverlayLevel assigns a monotonic open-order offset within baseLevel's
// band so sibling overlays share a single topmost order across painting,
// hit-testing, focus trapping, and keyboard dismissal.
func useOverlayLevel(c *Ctx, open bool, baseLevel int) int {
	orderRef := UseRef(c, 0)
	if !open {
		orderRef.Current = 0
	} else if orderRef.Current == 0 {
		if st := c.overlays(); st != nil {
			orderRef.Current = st.allocOrder()
		} else {
			orderRef.Current = 1
		}
	}
	return overlayLevelWithOrder(c, baseLevel, orderRef.Current)
}

// useTopOverlay registers an open overlay and reports whether it is on top.
func useTopOverlay(c *Ctx, open bool, level int) func() bool {
	st := c.overlays()
	entry := UseRef(c, (*openOverlay)(nil))
	UseLayoutEffect(c, func() Cleanup {
		if !open || st == nil {
			return nil
		}
		o := &openOverlay{level: level}
		st.register(o)
		entry.Current = o
		return func() {
			st.unregister(o)
		}
	}, open, level)
	return func() bool {
		if st == nil {
			return true
		}
		return st.isTop(entry.Current)
	}
}

func useDismiss(c *Ctx, open bool, level int, closeFn func()) {
	onTop := useTopOverlay(c, open, level)
	UseKey(c, func(ev *KeyEvent) {
		if open && ev.Key == KeyEscape && closeFn != nil && onTop() {
			ev.StopPropagation()
			ev.PreventDefault()
			closeFn()
		}
	})
}

var popoverComp = Component(func(c *Ctx, p PopoverProps) Node {
	win := UseWindowSize(c)
	ref, measured := UseMeasure(c)
	level := useOverlayLevel(c, p.Open, zLayerPopover)
	useDismiss(c, p.Open && (!p.NonModal || p.OnClose != nil), level, p.OnClose)

	anchor := measured
	if p.AnchorRect != nil && !p.AnchorRect.Empty() {
		anchor = *p.AnchorRect
	}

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
		panel := Surface(SurfaceProps{
			Style:     surfSt,
			Opaque:    true,
			Elevation: 3,
			Shadow:    true,
			Rounded:   RadiusLG,
			OnClick:   stopClick,
		}, p.Content)
		if p.NonModal {
			popup = PortalWith(PortalProps{ZIndex: level, FocusTrap: false}, panel)
		} else {
			popup = modalPortal(level, true, NewStyle().WPct(100).HPct(100), p.OnClose, panel)
		}
	}
	children := c.Children()
	if len(children) == 0 && p.Style.Equal(Style{}) {
		return popup
	}
	return Fragment(Box(Props{Style: p.Style, Ref: ref}, children...), popup)
})

type dialogScrollBodyProps struct {
	gap      int
	onTop    func() bool
	children []Node
}

var dialogScrollBody = Component(func(c *Ctx, p dialogScrollBodyProps) Node {
	scrollRef := UseRef(c, (*HostNode)(nil))
	offset, setOffset := UseState(c, ScrollOffset{})
	contentH, setContentH := UseState(c, 0)
	viewH, setViewH := UseState(c, 0)

	syncMetrics := func() {
		n := scrollRef.Current
		if n == nil {
			return
		}
		maxX, maxY := n.ScrollBounds()
		vh := n.ContentRect().H
		ch := vh + maxY
		if vh != viewH {
			setViewH(vh)
		}
		if ch != contentH {
			setContentH(ch)
		}
		nx := max(0, min(maxX, offset.X))
		ny := max(0, min(maxY, offset.Y))
		if nx != offset.X || ny != offset.Y {
			setOffset(ScrollOffset{X: nx, Y: ny})
		}
	}

	UseKey(c, func(ev *KeyEvent) {
		if ev == nil || ev.Mod != ModNone || ev.PropagationStopped() || ev.DefaultPrevented() {
			return
		}
		if p.onTop != nil && !p.onTop() {
			return
		}
		n := scrollRef.Current
		if n == nil {
			return
		}
		_, maxY := n.ScrollBounds()
		if maxY <= 0 {
			return
		}
		page := max(1, n.ContentRect().H-1)
		var target int
		switch ev.Key {
		case KeyUp:
			target = offset.Y - 1
		case KeyDown:
			target = offset.Y + 1
		case KeyPageUp:
			target = offset.Y - page
		case KeyPageDown:
			target = offset.Y + page
		case KeyHome:
			target = 0
		case KeyEnd:
			target = maxY
		default:
			return
		}
		ny := max(0, min(maxY, target))
		if ny != offset.Y {
			setOffset(ScrollOffset{X: offset.X, Y: ny})
			ev.StopPropagation()
			ev.PreventDefault()
		}
	})

	bar := useScrollbar(c, viewH, viewH, contentH, offset.Y, func(y int) {
		setOffset(ScrollOffset{X: offset.X, Y: y})
	})

	return Row(Props{Style: NewStyle().WPct(100).Grow(1)},
		Col(Props{
			Ref:      scrollRef,
			Scroll:   &offset,
			Style:    NewStyle().Flex(1).GapAll(p.gap).Scroll(),
			OnLayout: func(Rect) { syncMetrics() },
			OnScroll: setOffset,
		}, p.children...),
		bar,
	)
})

var dialogComp = Component(func(c *Ctx, p DialogProps) Node {
	th := UseTheme(c)
	win := UseWindowSize(c)

	level := useOverlayLevel(c, p.Open, zLayerDialog)
	onTop := useTopOverlay(c, p.Open, level)
	UseKey(c, func(ev *KeyEvent) {
		if p.Open && ev.Key == KeyEscape && p.OnClose != nil && onTop() {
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
	if rad == RadiusAuto {
		rad = RadiusLG
	}

	backdropBG := NoColor
	if !p.NoBackdrop {
		backdropBG = th.Backdrop
	}

	maxH := max(1, win.H)
	st := p.Style
	if callerMaxH, ok := st.MaxHeight.Resolve(win.H); ok && callerMaxH > 0 {
		maxH = min(maxH, callerMaxH)
	}
	st.Width = Cells(min(w, win.W))
	st.MaxHeight = Cells(maxH)
	if win.H < 16 && st.Padding == (Edges{}) {
		st.Padding = PadXY(1, 0)
	}
	st.Overflow = OverflowHidden

	var body []Node
	if children := c.Children(); len(children) > 0 {
		body = []Node{dialogScrollBody(dialogScrollBodyProps{
			gap:      max(0, p.Style.Gap),
			onTop:    onTop,
			children: children,
		})}
	}

	card := Box(Props{Style: NewStyle().MaxH(maxH), OnClick: stopClick}, Card(CardProps{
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
	}, body...))

	return modalPortal(level, true, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		BG:             backdropBG,
		JustifyContent: JustifyCenter,
		AlignItems:     AlignCenter,
	}, p.OnClose, card)
})

var drawerComp = Component(func(c *Ctx, p DrawerProps) Node {
	th := UseTheme(c)
	win := UseWindowSize(c)

	target := 0.0
	if p.Open {
		target = 1.0
	}
	prog := UseSpring(c, target, SpringSmooth)

	level := useOverlayLevel(c, p.Open, zLayerDrawer)
	useDismiss(c, p.Open, level, p.OnClose)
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
	absOffset := int(math.Round(float64(fullSize) * (1 - clamp01(prog))))
	if !p.Open && (prog <= 0.02 || fullSize <= 0 || absOffset >= fullSize) {
		return nil
	}
	offset := absOffset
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

	return modalPortal(level, p.Open, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		FlexDirection:  dir,
		JustifyContent: jc,
		AlignItems:     AlignStretch,
		Overflow:       OverflowHidden,
		BG:             th.Backdrop,
	}, p.OnClose, sheet)
})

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

	// Reset hover/focus state when Text clears because returning bag.child
	// unmounts the wrapper Box holding OnMouseLeave/OnBlurCapture.
	empty := p.Text == ""
	UseLayoutEffect(c, func() Cleanup {
		if empty {
			if active {
				setActive(false)
			}
			if visible {
				setVisible(false)
			}
		}
		return nil
	}, empty, active, visible)

	delay := p.Delay
	if delay <= 0 {
		delay = 250 * time.Millisecond
	}
	wait := time.Duration(-1)
	if !empty && active && !visible {
		wait = delay
	}
	UseTimeout(c, wait, func() {
		if !empty && active {
			setVisible(true)
		}
	})
	if empty {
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
				Shadow:    true,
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

func toastAppearance(level ToastLevel, roleOverride ColorRole, iconOverride string) (ColorRole, string) {
	role := RolePrimary
	icon := "●"
	switch level {
	case ToastSuccess:
		role = RoleSuccess
		icon = "✓"
	case ToastWarning:
		role = RoleWarning
		icon = "▲"
	case ToastError:
		role = RoleDanger
		icon = "!"
	}
	if roleOverride != RoleDefault {
		role = roleOverride
	}
	if iconOverride != "" {
		icon = iconOverride
	}
	return role, icon
}

func toastColors(th Theme, level ToastLevel, accent Color, selected bool) (bg, border Color) {
	if th.Mode == ModeLight {
		bg = Mix(th.BG, NeoWhite, 0.78).Alpha(1)
	} else {
		bg = Mix(th.BG, th.ShadowLight, 0.42).Alpha(1)
	}
	neutral := Mix(bg, th.FG, 0.22)
	if selected {
		return bg, accent
	}
	switch level {
	case ToastError:
		border = Mix(neutral, accent, 0.55)
	case ToastWarning:
		border = Mix(neutral, accent, 0.48)
	case ToastSuccess:
		border = Mix(neutral, accent, 0.36)
	default:
		border = neutral
	}
	return bg, border
}

var toastComp = Component(func(c *Ctx, p ToastProps) Node {
	th := UseTheme(c)
	closeHover, setCloseHover := UseState(c, false)
	expanded, setExpanded := UseState(c, false)

	role, icon := toastAppearance(p.Level, p.Role, p.Icon)
	accent := th.RoleColor(role)
	bg, borderCol := toastColors(th, p.Level, accent, p.Selected)
	if p.Style.BG.IsSet() && p.Style.BG.IsOpaque() {
		bg = p.Style.BG
	}

	width := p.Width
	if width <= 0 {
		width = 42
	}
	if p.MaxWidth > 0 && width > p.MaxWidth {
		width = p.MaxWidth
	}
	width = max(12, width)
	// BorderRounded uses 2 columns, PadXY(1, 0) uses 2 columns.
	innerW := max(6, width-4)

	iconW := StringWidth(icon)
	indent := 0
	if iconW > 0 {
		indent = iconW + 1
	}

	countLabel := ""
	if p.Count > 1 {
		countLabel = fmt.Sprintf("(%d)", p.Count)
	}
	timeLabel := ""
	if !p.Timestamp.IsZero() {
		timeLabel = p.Timestamp.Format("15:04:05")
	}

	closable := p.Closable && p.OnClose != nil
	var closeBtn Node
	if closable {
		closeFG := th.FGSecondary
		if closeHover {
			closeFG = th.Close
		}
		closeBtn = Box(Props{
			ID:    suffixID(p.ID, "close"),
			Style: NewStyle().Fixed().CursorShape(MouseShapePointer),
			OnMouseEnter: func(*MouseEvent) {
				setCloseHover(true)
			},
			OnMouseLeave: func(*MouseEvent) {
				setCloseHover(false)
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				p.OnClose()
			},
		}, Text("✕", NewStyle().FGColor(closeFG).Fixed()))
	}

	var iconNode Node
	if icon != "" {
		iconNode = Text(icon, NewStyle().FGColor(accent).Bold().Fixed())
	}
	var countNode Node
	if countLabel != "" {
		countNode = Text(countLabel, NewStyle().FGColor(th.FGSecondary).Fixed())
	}
	var timeNode Node
	if timeLabel != "" {
		timeNode = Text(timeLabel, NewStyle().FGColor(th.FGSecondary).Fixed())
	}

	maxLines := p.MaxLines
	if maxLines == 0 {
		maxLines = 4
	}
	unlimited := maxLines < 0 || expanded

	// Check if a clean single-row body fits comfortably inside innerW.
	canSingleLine := p.Detail == "" && p.Action == nil && timeLabel == "" && !expanded &&
		!strings.Contains(p.Title, "\n") && !strings.Contains(p.Message, "\n")
	if canSingleLine {
		singleW := indent
		switch {
		case p.Title != "" && p.Message != "":
			singleW += StringWidth(p.Title) + 3 + StringWidth(p.Message)
		case p.Title != "":
			singleW += StringWidth(p.Title)
		case p.Message != "":
			singleW += StringWidth(p.Message)
		}
		if countLabel != "" {
			singleW += 1 + StringWidth(countLabel)
		}
		if closable {
			singleW += 2
		}
		canSingleLine = singleW <= innerW
	}

	outerStyle := p.Style
	outerStyle.BG = bg
	outerStyle.FG = borderCol
	if outerStyle.Border.IsZero() {
		outerStyle.Border = BorderRounded
	}
	outerStyle.Padding = PadXY(1, 0)
	outerStyle.Overflow = OverflowHidden
	if outerStyle.Width.IsAuto() {
		outerStyle.Width = Cells(width)
	}
	outerStyle.FlexDirection = FlexColumn
	outerStyle.Gap = 0

	if canSingleLine {
		var content Node
		switch {
		case p.Title != "" && p.Message != "":
			content = RichText(Props{Style: NewStyle().Truncate()},
				S(p.Title, NewStyle().FGColor(th.FG).Bold()),
				S(" · ", NewStyle().FGColor(th.FGSecondary)),
				S(p.Message, NewStyle().FGColor(th.FGSecondary)),
			)
		case p.Title != "":
			content = Text(p.Title, NewStyle().FGColor(th.FG).Bold().Truncate())
		case p.Message != "":
			content = Text(p.Message, NewStyle().FGColor(th.FG).Truncate())
		}
		row := Row(Props{Style: NewStyle().WPct(100).Align(AlignCenter).GapAll(1)},
			iconNode, content, countNode, Spacer(), closeBtn,
		)
		if p.OnInspect != nil {
			outerStyle.MouseShape = MouseShapePointer
		}
		return Box(Props{
			ID:    p.ID,
			Style: outerStyle,
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if p.OnInspect != nil {
					p.OnInspect()
				}
			},
		}, row)
	}

	// Multi-line wrapped layout preserves long error text without truncation.
	bodyW := max(4, innerW-indent)
	var rows []Node
	var bodyLines []string
	if p.Title != "" {
		rows = append(rows, Row(Props{Style: NewStyle().WPct(100).Align(AlignCenter).GapAll(1)},
			iconNode,
			Text(p.Title, NewStyle().FGColor(th.FG).Bold().Truncate()),
			countNode,
			Spacer(),
			timeNode,
			closeBtn,
		))
		if p.Message != "" {
			bodyLines = WrapText(p.Message, bodyW, WrapWord)
		}
	} else {
		firstW := bodyW
		if closable {
			firstW = max(4, firstW-2)
		}
		if timeLabel != "" {
			firstW = max(4, firstW-StringWidth(timeLabel)-1)
		}
		all := WrapText(p.Message, firstW, WrapWord)
		firstLine := ""
		if len(all) > 0 {
			firstLine = all[0]
			bodyLines = all[1:]
		}
		rows = append(rows, Row(Props{Style: NewStyle().WPct(100).Align(AlignCenter).GapAll(1)},
			iconNode,
			Text(firstLine, NewStyle().FGColor(th.FG).Truncate()),
			countNode,
			Spacer(),
			timeNode,
			closeBtn,
		))
	}

	indentPad := func(child Node) Node {
		if indent <= 0 {
			return child
		}
		return Row(Props{Style: NewStyle().WPct(100)},
			Box(Props{Style: NewStyle().W(indent).Fixed()}),
			child,
		)
	}

	visibleBody := bodyLines
	hiddenLines := 0
	if !unlimited && len(bodyLines) > maxLines {
		visibleBody = bodyLines[:maxLines]
		hiddenLines = len(bodyLines) - maxLines
	}
	msgColor := th.FGSecondary
	if p.Title == "" {
		msgColor = th.FG
	}
	for _, ln := range visibleBody {
		rows = append(rows, indentPad(Text(ln, NewStyle().FGColor(msgColor).NoWrapText())))
	}

	if p.Detail != "" && unlimited {
		detailW := max(4, bodyW-2)
		detailLines := WrapText(p.Detail, detailW, WrapWord)
		detailNodes := make([]Node, 0, len(detailLines))
		for _, ln := range detailLines {
			if ln == "" {
				detailNodes = append(detailNodes, Box(Props{Style: NewStyle().H(1)}))
				continue
			}
			detailNodes = append(detailNodes, Text(ln, NewStyle().FGColor(th.FGSecondary).NoWrapText()))
		}
		detailBox := Col(Props{
			Style: NewStyle().WPct(100).BGColor(th.BGInset).PadXY(1, 0),
		}, detailNodes...)
		rows = append(rows, Box(Props{Style: NewStyle().H(1)}), indentPad(detailBox))
	}

	hasMore := hiddenLines > 0 || (p.Detail != "" && !unlimited)
	if hasMore {
		var hint string
		switch {
		case hiddenLines > 0 && p.Detail != "":
			hint = fmt.Sprintf("+%d more lines · Details ▸", hiddenLines)
		case hiddenLines > 0:
			hint = fmt.Sprintf("+%d more lines ▸", hiddenLines)
		default:
			hint = "Details ▸"
		}
		rows = append(rows, indentPad(Text(hint, NewStyle().FGColor(accent).NoWrapText())))
	} else if expanded && (len(bodyLines) > maxLines || p.Detail != "") {
		rows = append(rows, indentPad(Text("Show less ▴", NewStyle().FGColor(th.FGSecondary).NoWrapText())))
	}

	if p.Action != nil {
		rows = append(rows, Box(Props{Style: NewStyle().H(1)}), indentPad(p.Action))
	}

	interactive := p.OnInspect != nil || hasMore || expanded
	if interactive {
		outerStyle.MouseShape = MouseShapePointer
	}

	return Box(Props{
		ID:    p.ID,
		Style: outerStyle,
		OnClick: func(ev *MouseEvent) {
			ev.StopPropagation()
			switch {
			case p.OnInspect != nil:
				p.OnInspect()
			case hasMore || expanded:
				setExpanded(!expanded)
			}
		},
	}, rows...)
})

func noopToastHandle() ToastHandle {
	return ToastHandle{
		Push:         func(ToastItem) string { return "" },
		Show:         func(string) string { return "" },
		Info:         func(_, _ string) string { return "" },
		Success:      func(_, _ string) string { return "" },
		Warning:      func(_, _ string) string { return "" },
		Error:        func(_, _ string) string { return "" },
		Dismiss:      func(string) {},
		Clear:        func() {},
		OpenCenter:   func() {},
		CloseCenter:  func() {},
		ToggleCenter: func() {},
		ClearHistory: func() {},
	}
}

var (
	toastContext        = NewContext(noopToastHandle())
	toastHistoryContext = NewContext(ToastHistoryState{})
)

type toastEntry struct {
	seq       uint64
	item      ToastItem
	timestamp time.Time
	expires   time.Time
	sticky    bool
	active    bool
	unread    bool
}

type toastStoreState struct {
	entries    []toastEntry // chronological (oldest -> newest)
	centerOpen bool
	selectedID string
}

var nextToastSeq atomic.Uint64

func toastDefaultDuration(level ToastLevel, providerDur time.Duration) time.Duration {
	if providerDur > 0 {
		return providerDur
	}
	switch level {
	case ToastError:
		return 8 * time.Second
	case ToastWarning:
		return 6 * time.Second
	default:
		return 4 * time.Second
	}
}

func toastPositionLayout(pos ToastPosition) (JustifyContent, AlignItems) {
	switch pos {
	case ToastBottomCenter:
		return JustifyEnd, AlignCenter
	case ToastBottomLeft:
		return JustifyEnd, AlignStart
	case ToastTopRight:
		return JustifyStart, AlignEnd
	case ToastTopCenter:
		return JustifyStart, AlignCenter
	case ToastTopLeft:
		return JustifyStart, AlignStart
	default: // ToastBottomRight
		return JustifyEnd, AlignEnd
	}
}

func toastCopyPayload(it ToastItem) string {
	var parts []string
	if it.Title != "" {
		parts = append(parts, it.Title)
	}
	if it.Message != "" {
		parts = append(parts, it.Message)
	}
	if it.Detail != "" {
		parts = append(parts, it.Detail)
	}
	return strings.Join(parts, "\n")
}

type toastHistoryCardProps struct {
	record   ToastRecord
	width    int
	selected bool
	onRemove func()
}

var toastHistoryCard = Component(func(c *Ctx, p toastHistoryCardProps) Node {
	th := UseTheme(c)
	clipboard := UseClipboard(c)
	copied, setCopied := UseState(c, false)
	copyHover, setCopyHover := UseState(c, false)

	wait := time.Duration(-1)
	if copied {
		wait = 1500 * time.Millisecond
	}
	UseTimeout(c, wait, func() { setCopied(false) })

	copyLabel := "Copy"
	copyFG := th.FGSecondary
	if copied {
		copyLabel = "Copied ✓"
		copyFG = th.Success
	} else if copyHover {
		copyFG = th.FG
	}
	copyBtn := Box(Props{
		ID:    suffixID("hist-"+p.record.Item.ID, "copy"),
		Style: NewStyle().Fixed().CursorShape(MouseShapePointer),
		OnMouseEnter: func(*MouseEvent) {
			setCopyHover(true)
		},
		OnMouseLeave: func(*MouseEvent) {
			setCopyHover(false)
		},
		OnClick: func(ev *MouseEvent) {
			ev.StopPropagation()
			clipboard.Copy(toastCopyPayload(p.record.Item))
			setCopied(true)
		},
	}, Text(copyLabel, NewStyle().FGColor(copyFG).NoWrapText()))

	it := p.record.Item
	if it.Title == "" {
		it.Title = it.Level.String()
	}
	var action Node = copyBtn
	if it.Action != nil {
		action = Row(Props{Style: NewStyle().GapAll(1).Align(AlignCenter)}, it.Action, copyBtn)
	}

	return Toast(ToastProps{
		ID:        "hist-" + it.ID,
		Title:     it.Title,
		Message:   it.Message,
		Detail:    it.Detail,
		Level:     it.Level,
		Role:      it.Role,
		Icon:      it.Icon,
		Action:    action,
		Count:     it.Count,
		Width:     p.width,
		MaxLines:  -1, // Always show full untruncated text + Detail in Notification Center
		Timestamp: p.record.Timestamp,
		Selected:  p.selected,
		Closable:  true,
		OnClose:   p.onRemove,
	})
})

type toastCenterBodyProps struct {
	records       []ToastRecord
	errorCount    int
	drawerSize    int
	selectedID    string
	errorsOnly    bool
	setErrorsOnly func(bool)
	onRemove      func(string)
}

var toastCenterBody = Component(func(c *Ctx, p toastCenterBodyProps) Node {
	th := UseTheme(c)
	centerRef, centerBounds := UseMeasure(c)
	if len(p.records) == 0 {
		return Box(Props{
			Style: NewStyle().WPct(100).Flex(1).Justify(JustifyCenter).Align(AlignCenter),
		}, Text("No notifications", NewStyle().FGColor(th.FGSecondary)))
	}
	errorsOnly := p.errorsOnly
	if errorsOnly && p.errorCount == 0 {
		errorsOnly = false
	}
	activeAllBG := Mix(th.BGSecondary, th.ShadowLight, 0.55)
	if th.Mode == ModeLight {
		activeAllBG = th.BGSecondaryHover
	}
	activeErrBG := Mix(activeAllBG, th.Error, 0.18)

	filterTab := func(id, label string, active bool, fgActive, fgInactive, bgActive Color, onClick func()) Node {
		st := NewStyle().PadXY(1, 0).H(1).Fixed().CursorShape(MouseShapePointer)
		txtSt := NewStyle().NoWrapText()
		if active {
			st.BG = bgActive
			txtSt = txtSt.FGColor(fgActive).Bold()
		} else {
			txtSt = txtSt.FGColor(fgInactive)
		}
		return Box(Props{
			ID:    id,
			Style: st,
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				onClick()
			},
		}, Text(label, txtSt))
	}

	issuesFG := th.FGSecondary
	if p.errorCount > 0 {
		issuesFG = th.Error
	}
	filterBar := Row(Props{Style: NewStyle().WPct(100).H(1).GapAll(1).Align(AlignCenter).Fixed()},
		filterTab("toast-filter-all", fmt.Sprintf("All (%d)", len(p.records)), !errorsOnly, th.FGHighlight, th.FGSecondary, activeAllBG, func() { p.setErrorsOnly(false) }),
		filterTab("toast-filter-issues", fmt.Sprintf("Issues (%d)", p.errorCount), errorsOnly, th.Error, issuesFG, activeErrBG, func() {
			if p.errorCount > 0 {
				p.setErrorsOnly(true)
			}
		}),
	)

	cw := max(20, p.drawerSize-2*th.Density.padding()-2)
	if centerBounds.W > 4 {
		cw = max(20, centerBounds.W-2)
	}
	cards := make([]Node, 0, len(p.records))
	for _, rec := range p.records {
		if errorsOnly && rec.Item.Level != ToastError && rec.Item.Level != ToastWarning {
			continue
		}
		id := rec.Item.ID
		cards = append(cards, toastHistoryCard(toastHistoryCardProps{
			record:   rec,
			width:    cw,
			selected: p.selectedID != "" && p.selectedID == id,
			onRemove: func() { p.onRemove(id) },
		}).Key("hist-card-"+id))
	}

	return Col(Props{Style: NewStyle().WPct(100).Flex(1).GapAll(1)},
		filterBar,
		Box(Props{Ref: centerRef, Style: NewStyle().WPct(100).Flex(1)},
			ScrollView(ScrollViewProps{Style: NewStyle().WPct(100).HPct(100)},
				Col(Props{Style: NewStyle().WPct(100).GapAll(1)}, cards...),
			),
		),
	)
})

type toastCenterFooterProps struct {
	onClear func()
}

var toastCenterFooter = Component(func(c *Ctx, p toastCenterFooterProps) Node {
	th := UseTheme(c)
	return Row(Props{Style: NewStyle().WPct(100).Justify(JustifySpaceBetween).Align(AlignCenter)},
		Text("Esc to close", NewStyle().FGColor(th.FGSecondary)),
		Button(ButtonProps{
			ID:        "toast-center-clear",
			Label:     "Clear all",
			Variant:   ButtonText,
			Rounded:   RadiusNone,
			HoverRole: RoleDanger,
			Compact:   true,
			OnClick:   p.onClear,
		}),
	)
})

var toastProviderComp = Component(func(c *Ctx, p ToastProviderProps) Node {
	th := UseTheme(c)
	clk := c.clock()
	win := UseWindowSize(c)
	state, setState := UseUpdater(c, toastStoreState{})
	hovering, setHovering := UseState(c, false)
	errorsOnly, setErrorsOnly := UseState(c, false)

	durAtomRef := UseRef(c, (*atomic.Int64)(nil))
	if durAtomRef.Current == nil {
		durAtomRef.Current = &atomic.Int64{}
	}
	durAtom := durAtomRef.Current
	durAtom.Store(int64(p.Duration))

	maxHist := p.MaxHistory
	if maxHist == 0 {
		maxHist = 50
	}
	histAtomRef := UseRef(c, (*atomic.Int64)(nil))
	if histAtomRef.Current == nil {
		histAtomRef.Current = &atomic.Int64{}
	}
	histAtom := histAtomRef.Current
	histAtom.Store(int64(maxHist))

	trimHistory := func(entries []toastEntry, limit int) []toastEntry {
		if limit < 0 {
			// History disabled: keep only active entries.
			out := make([]toastEntry, 0, len(entries))
			for _, e := range entries {
				if e.active {
					out = append(out, e)
				}
			}
			return out
		}
		if len(entries) <= limit {
			return entries
		}
		// Drop oldest inactive entries first, then oldest overall.
		drop := len(entries) - limit
		out := make([]toastEntry, 0, limit)
		for _, e := range entries {
			if drop > 0 && !e.active {
				drop--
				continue
			}
			out = append(out, e)
		}
		if len(out) > limit {
			out = out[len(out)-limit:]
		}
		return out
	}

	openRecord := UseCallback(c, func(id string) {
		setState(func(prev toastStoreState) toastStoreState {
			next := slices.Clone(prev.entries)
			for i := range next {
				next[i].unread = false
			}
			return toastStoreState{entries: next, centerOpen: true, selectedID: id}
		})
	}, OnMount)

	removeRecord := UseCallback(c, func(id string) {
		setState(func(prev toastStoreState) toastStoreState {
			out := make([]toastEntry, 0, len(prev.entries))
			for _, e := range prev.entries {
				if e.item.ID != id {
					out = append(out, e)
				}
			}
			sel := prev.selectedID
			if sel == id {
				sel = ""
			}
			return toastStoreState{entries: out, centerOpen: prev.centerOpen, selectedID: sel}
		})
	}, OnMount)

	handle := UseMemo(c, func() ToastHandle {
		dismiss := func(id string) {
			limit := int(histAtom.Load())
			setState(func(prev toastStoreState) toastStoreState {
				changed := false
				next := make([]toastEntry, 0, len(prev.entries))
				for _, e := range prev.entries {
					if e.item.ID == id && e.active {
						changed = true
						e.active = false
					}
					if limit >= 0 || e.active {
						next = append(next, e)
					}
				}
				if !changed {
					return prev
				}
				return toastStoreState{entries: trimHistory(next, limit), centerOpen: prev.centerOpen, selectedID: prev.selectedID}
			})
		}
		push := func(it ToastItem) string {
			explicitID := it.ID != ""
			seq := nextToastSeq.Add(1)
			if !explicitID {
				it.ID = fmt.Sprintf("toast-%d", seq)
			}
			now := clockNow(clk)
			dur := it.Duration
			if dur == 0 {
				dur = toastDefaultDuration(it.Level, time.Duration(durAtom.Load()))
			}
			if it.Count <= 0 {
				it.Count = 1
			}
			var exp time.Time
			if dur > 0 {
				exp = now.Add(dur)
			}
			sticky := dur < 0
			limit := int(histAtom.Load())

			setState(func(prev toastStoreState) toastStoreState {
				unread := !prev.centerOpen
				if explicitID {
					for i := range prev.entries {
						if prev.entries[i].item.ID == it.ID {
							next := slices.Clone(prev.entries)
							next[i] = toastEntry{
								seq:       prev.entries[i].seq,
								item:      it,
								timestamp: now,
								expires:   exp,
								sticky:    sticky,
								active:    true,
								unread:    unread,
							}
							return toastStoreState{entries: next, centerOpen: prev.centerOpen, selectedID: prev.selectedID}
						}
					}
				} else if it.Action == nil {
					for i := len(prev.entries) - 1; i >= 0; i-- {
						cur := prev.entries[i]
						if !cur.active {
							continue
						}
						ci := cur.item
						if ci.Action == nil && ci.Level == it.Level && ci.Role == it.Role &&
							ci.Icon == it.Icon && ci.Title == it.Title && ci.Message == it.Message && ci.Detail == it.Detail {
							next := slices.Clone(prev.entries)
							ci.ID = it.ID
							ci.Count = max(1, ci.Count) + 1
							next[i] = toastEntry{
								seq:       cur.seq,
								item:      ci,
								timestamp: now,
								expires:   exp,
								sticky:    sticky,
								active:    true,
								unread:    unread,
							}
							return toastStoreState{entries: next, centerOpen: prev.centerOpen, selectedID: prev.selectedID}
						}
					}
				}
				next := make([]toastEntry, 0, len(prev.entries)+1)
				next = append(next, prev.entries...)
				next = append(next, toastEntry{
					seq:       seq,
					item:      it,
					timestamp: now,
					expires:   exp,
					sticky:    sticky,
					active:    true,
					unread:    unread,
				})
				return toastStoreState{entries: trimHistory(next, limit), centerOpen: prev.centerOpen, selectedID: prev.selectedID}
			})
			return it.ID
		}
		return ToastHandle{
			Push: push,
			Show: func(msg string) string {
				return push(ToastItem{Message: msg, Level: ToastInfo})
			},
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
				limit := int(histAtom.Load())
				setState(func(prev toastStoreState) toastStoreState {
					next := make([]toastEntry, 0, len(prev.entries))
					for _, e := range prev.entries {
						e.active = false
						if limit >= 0 {
							next = append(next, e)
						}
					}
					return toastStoreState{entries: trimHistory(next, limit), centerOpen: prev.centerOpen, selectedID: prev.selectedID}
				})
			},
			OpenCenter: func() { openRecord("") },
			CloseCenter: func() {
				setState(func(prev toastStoreState) toastStoreState {
					if !prev.centerOpen {
						return prev
					}
					return toastStoreState{entries: prev.entries, centerOpen: false}
				})
			},
			ToggleCenter: func() {
				setState(func(prev toastStoreState) toastStoreState {
					if prev.centerOpen {
						return toastStoreState{entries: prev.entries, centerOpen: false}
					}
					next := slices.Clone(prev.entries)
					for i := range next {
						next[i].unread = false
					}
					return toastStoreState{entries: next, centerOpen: true}
				})
			},
			ClearHistory: func() {
				setState(func(prev toastStoreState) toastStoreState {
					return toastStoreState{centerOpen: prev.centerOpen}
				})
			},
		}
	}, OnMount)

	var activeEntries []toastEntry
	hasExpiring := false
	for _, e := range state.entries {
		if e.active {
			activeEntries = append(activeEntries, e)
			if !e.sticky {
				hasExpiring = true
			}
		}
	}

	// Reset hover when the floating toast stack unmounts so a missed OnMouseLeave
	// cannot freeze auto-dismiss for future toasts.
	emptyActive := len(activeEntries) == 0 || state.centerOpen
	UseLayoutEffect(c, func() Cleanup {
		if emptyActive && hovering {
			setHovering(false)
		}
		return nil
	}, emptyActive, hovering)

	iv := time.Duration(0)
	if hasExpiring && !hovering && !state.centerOpen {
		iv = 200 * time.Millisecond
	}
	UseInterval(c, iv, func() {
		now := clockNow(clk)
		limit := int(histAtom.Load())
		setState(func(prev toastStoreState) toastStoreState {
			changed := false
			for _, e := range prev.entries {
				if e.active && !e.sticky && !now.Before(e.expires) {
					changed = true
					break
				}
			}
			if !changed {
				return prev
			}
			next := make([]toastEntry, 0, len(prev.entries))
			for _, e := range prev.entries {
				if e.active && !e.sticky && !now.Before(e.expires) {
					e.active = false
				}
				if limit >= 0 || e.active {
					next = append(next, e)
				}
			}
			return toastStoreState{entries: trimHistory(next, limit), centerOpen: prev.centerOpen, selectedID: prev.selectedID}
		})
	})

	// Build reactive history snapshot (newest first) for UseToastHistory / ToastTrigger.
	historyRecords := make([]ToastRecord, 0, len(state.entries))
	unread := 0
	highestLevel := ToastInfo
	errorCount := 0
	for i := len(state.entries) - 1; i >= 0; i-- {
		e := state.entries[i]
		historyRecords = append(historyRecords, ToastRecord{
			Item:      e.item,
			Timestamp: e.timestamp,
			Active:    e.active,
			Unread:    e.unread,
		})
		if e.item.Level == ToastError || e.item.Level == ToastWarning {
			errorCount++
		}
		if e.unread {
			unread++
			if toastSeverityRank(e.item.Level) > toastSeverityRank(highestLevel) {
				highestLevel = e.item.Level
			}
		}
	}
	historyState := ToastHistoryState{
		Records:      historyRecords,
		Unread:       unread,
		HighestLevel: highestLevel,
		Open:         state.centerOpen,
	}

	// Render floating toast stack when active toasts exist and the center drawer is closed.
	var viewport Node
	if len(activeEntries) > 0 && !state.centerOpen {
		maxVis := p.MaxVisible
		if maxVis <= 0 {
			maxVis = 3
		}
		padX, padY := 2, 1
		if win.W < 24 {
			padX = 0
		}
		if win.H < 8 {
			padY = 0
		}
		toastW := p.Width
		if toastW <= 0 {
			toastW = 42
		}
		toastW = min(toastW, max(12, win.W-2*padX))

		start := max(0, len(activeEntries)-maxVis)
		hidden := start
		visible := activeEntries[start:]
		items := make([]Node, 0, len(visible)+1)
		for _, e := range visible {
			item := e.item
			key := fmt.Sprintf("toast-%d", e.seq)
			dismiss := func() { handle.Dismiss(item.ID) }
			inspect := func() { openRecord(item.ID) }
			var node Node
			if p.Render != nil {
				node = Box(Props{Key: key, OnClick: stopClick}, p.Render(item, dismiss))
			} else {
				node = Toast(ToastProps{
					ID:        item.ID,
					Title:     item.Title,
					Message:   item.Message,
					Detail:    item.Detail,
					Level:     item.Level,
					Role:      item.Role,
					Icon:      item.Icon,
					Action:    item.Action,
					Count:     item.Count,
					Width:     toastW,
					MaxLines:  p.MaxLines,
					Closable:  true,
					OnClose:   dismiss,
					OnInspect: inspect,
				}).Key(key)
			}
			items = append(items, node)
		}
		if hidden > 0 {
			moreBG, moreBorder := toastColors(th, ToastInfo, th.Primary, false)
			items = append(items, Box(Props{
				Key: "toast-overflow",
				Style: NewStyle().
					W(toastW).
					BGColor(moreBG).
					FGColor(moreBorder).
					PadXY(2, 0).
					Row().
					Justify(JustifyCenter).
					CursorShape(MouseShapePointer),
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					openRecord("")
				},
			}, Text(fmt.Sprintf("+%d more notifications · Click to view", hidden), NewStyle().FGColor(th.FGSecondary).NoWrapText())))
		}

		jc, ai := toastPositionLayout(p.Position)
		viewport = PortalWith(PortalProps{ZIndex: overlayLevel(c, zLayerToast)},
			Box(Props{
				Style: NewStyle().WPct(100).HPct(100).PadXY(padX, padY).Justify(jc).Align(ai).IgnorePointer(),
			},
				Col(Props{
					Style: NewStyle().GapAll(1).Align(ai).Fixed(),
					OnMouseEnter: func(*MouseEvent) {
						setHovering(true)
					},
					OnMouseLeave: func(*MouseEvent) {
						setHovering(false)
					},
				}, items...),
			),
		).Key("__toast_viewport")
	}

	// Render slide-over Notification Center Drawer for reviewing past & long notifications.
	drawerSize := min(max(46, win.W*45/100), 62)
	if win.W > 0 {
		drawerSize = min(drawerSize, win.W)
	}
	centerTitle := "Notifications"
	if len(historyRecords) > 0 {
		centerTitle = fmt.Sprintf("Notifications (%d)", len(historyRecords))
	}

	var centerFooter Node
	if len(historyRecords) > 0 {
		centerFooter = toastCenterFooter(toastCenterFooterProps{onClear: handle.ClearHistory})
	}
	centerBody := toastCenterBody(toastCenterBodyProps{
		records:       historyRecords,
		errorCount:    errorCount,
		drawerSize:    drawerSize,
		selectedID:    state.selectedID,
		errorsOnly:    errorsOnly,
		setErrorsOnly: setErrorsOnly,
		onRemove:      removeRecord,
	})

	centerDrawer := Drawer(DrawerProps{
		ID:      "toast-center",
		Open:    state.centerOpen,
		Side:    DrawerRight,
		Size:    drawerSize,
		Title:   centerTitle,
		Footer:  centerFooter,
		OnClose: handle.CloseCenter,
	}, centerBody).Key("__toast_center")

	children := make([]Node, 0, len(c.Children())+2)
	children = append(children, c.Children()...)
	children = append(children, viewport, centerDrawer)
	return toastContext.Provider(handle, toastHistoryContext.Provider(historyState, Fragment(children...)))
})

func toastSeverityRank(l ToastLevel) int {
	switch l {
	case ToastError:
		return 3
	case ToastWarning:
		return 2
	case ToastSuccess:
		return 1
	default:
		return 0
	}
}

var toastTriggerComp = Component(func(c *Ctx, p ToastTriggerProps) Node {
	toast := UseToast(c)
	hist := UseToastHistory(c)

	variant := p.Variant
	if variant == 0 {
		variant = ButtonFlat
	}
	rad := p.Rounded
	if rad == RadiusAuto {
		rad = RadiusSM
	}

	icon := "○"
	role := RoleDefault
	if hist.Unread > 0 {
		icon = "●"
		role, _ = toastAppearance(hist.HighestLevel, RoleDefault, "")
	}

	label := p.Label
	switch {
	case label != "" && hist.Unread > 0:
		label = fmt.Sprintf("%s %d", label, hist.Unread)
	case label == "" && hist.Unread > 0:
		label = fmt.Sprintf("%d", hist.Unread)
	case label == "" && len(hist.Records) > 0:
		label = fmt.Sprintf("%d", len(hist.Records))
	}

	st := p.Style
	if p.Label == "" && st.Width.IsAuto() && st.MinWidth.IsAuto() {
		// Reserve a stable minimum width so sibling header buttons don't shift
		// sideways as the unread count transitions between 0 and N.
		if p.Compact {
			st.MinWidth = Cells(6)
		} else {
			st.MinWidth = Cells(7)
		}
	}

	return Button(ButtonProps{
		ID:      p.ID,
		Icon:    icon,
		Label:   label,
		Variant: variant,
		Rounded: rad,
		Compact: p.Compact,
		Role:    role,
		Style:   st,
		OnClick: toast.ToggleCenter,
	})
})

type scoredCommand struct {
	cmd       CommandItem
	rank      int
	score     int
	positions []int
}

func matchCommandItem(query string, cmd CommandItem) (rank, score int, positions []int, ok bool) {
	if query == "" {
		return 0, 1, nil, true
	}
	if sc, pos, matched := FuzzyMatch(query, cmd.Title); matched {
		return 2, sc, pos, true
	}
	bestRank, bestScore := -1, 0
	try := func(r int, candidate string) {
		if candidate == "" {
			return
		}
		if sc, _, matched := FuzzyMatch(query, candidate); matched && (r > bestRank || (r == bestRank && sc > bestScore)) {
			bestRank, bestScore = r, sc
		}
	}
	if cmd.Category != "" {
		try(1, cmd.Category+" "+cmd.Title)
	}
	for _, kw := range cmd.Keywords {
		try(1, kw)
	}
	try(0, cmd.Description)
	if bestRank < 0 {
		return 0, 0, nil, false
	}
	return bestRank, bestScore, nil, true
}

var commandPaletteComp = Component(func(c *Ctx, p CommandPaletteProps) Node {
	localQuery, setLocalQuery := UseState(c, "")
	query := localQuery
	if p.Query != nil {
		query = *p.Query
	}
	selIdx, setSelIdx := UseState(c, 0)
	prevOpen := UseRef(c, p.Open)
	pendingResetNotify := UseRef(c, false)
	if p.Open != prevOpen.Current {
		prevOpen.Current = p.Open
		if p.Open {
			selIdx = 0
			setSelIdx(0)
			if p.Query == nil {
				if localQuery != "" {
					pendingResetNotify.Current = true
				}
				query = ""
				setLocalQuery("")
			}
		}
	}
	UseLayoutEffect(c, func() Cleanup {
		if pendingResetNotify.Current {
			pendingResetNotify.Current = false
			if p.OnQueryChange != nil {
				p.OnQueryChange("")
			}
		}
		return nil
	}, p.Open)

	th := UseTheme(c)
	win := UseWindowSize(c)

	matches := UseMemo(c, func() []scoredCommand {
		if !p.Open {
			return nil
		}
		if p.DisableClientFilter {
			out := make([]scoredCommand, len(p.Commands))
			for i, cmd := range p.Commands {
				out[i] = scoredCommand{cmd: cmd, score: 1}
			}
			return out
		}
		q := strings.TrimSpace(query)
		out := make([]scoredCommand, 0, len(p.Commands))
		for _, cmd := range p.Commands {
			if rk, sc, pos, ok := matchCommandItem(q, cmd); ok {
				out = append(out, scoredCommand{cmd: cmd, rank: rk, score: sc, positions: pos})
			}
		}
		if q != "" {
			slices.SortStableFunc(out, func(a, b scoredCommand) int {
				if c := cmp.Compare(b.rank, a.rank); c != 0 {
					return c
				}
				return cmp.Compare(b.score, a.score)
			})
		}
		return out
	}, p.Open, p.Commands, p.DisableClientFilter, query)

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
	if win.H >= 18 {
		padY = 1
	}
	if win.H < 10 {
		top, gap = 0, 0
	}
	available := max(1, win.H-top-2-2*padY-1-gap)
	anyDesc := false
	for _, m := range matches {
		if m.cmd.Description != "" {
			anyDesc = true
			break
		}
	}
	maxList := min(10, available)
	if anyDesc && available >= 2 {
		maxList = min(10, max(1, available/2))
	}
	rowGap := 0
	if th.Density != DensityCompact {
		totalRows := 0
		for _, cmd := range p.Commands {
			if cmd.Description != "" && available >= 2 {
				totalRows += 2
			} else {
				totalRows++
			}
		}
		if totalRows+max(0, len(p.Commands)-1) <= available {
			rowGap = 1
		}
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

	level := useOverlayLevel(c, p.Open, zLayerCommandPalette)
	onTop := useTopOverlay(c, p.Open, level)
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
			if ev.Mod != ModNone {
				return
			}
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
		Style:       NewStyle().Flex(1),
		OnChange: func(v string) {
			if p.Query == nil {
				setLocalQuery(v)
			}
			setSelIdx(0)
			if p.OnQueryChange != nil {
				p.OnQueryChange(v)
			}
		},
		OnSubmit: func(string) {
			runCmd(selIdx)
		},
	})
	var loadingNode Node
	if p.Loading {
		loadingNode = Spinner(SpinnerProps{Kind: SpinnerDot, Role: RolePrimary})
	}
	searchRow := Row(Props{Style: NewStyle().WPct(100).Align(AlignCenter).GapAll(1).Fixed()}, searchInput, loadingNode)

	listNodes := make([]Node, 0, max(1, end-start))
	if len(matches) == 0 {
		emptyMsg := "No matching commands"
		if p.Loading {
			emptyMsg = "Loading…"
		}
		listNodes = append(listNodes, Text(emptyMsg, NewStyle().FGColor(th.FGSecondary).PadXY(1, 0)))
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
			baseSt := NewStyle().FGColor(fg)
			if isSel {
				baseSt = baseSt.Bold()
			}
			matchSt := NewStyle().FGColor(th.Primary).Bold().Underline()
			spans = append(spans, styleRuneIndices(m.cmd.Title, m.positions, matchSt, baseSt)...)

			var badgeNode Node
			if m.cmd.Badge != "" {
				badgeBG, badgeInk := th.BGSecondary, th.Primary
				if m.cmd.Disabled {
					badgeBG, badgeInk = th.BGInset, th.disabledInk()
				} else if isSel {
					badgeBG, badgeInk = th.BGInset, th.FGHighlight
				}
				badgeNode = Text(" "+m.cmd.Badge+" ", NewStyle().FGColor(badgeInk).BGColor(badgeBG).NoWrapText().Fixed())
			}
			var shortcutNode Node
			if m.cmd.Shortcut != "" {
				capBG, ink := th.BGInset, th.FGSecondary
				if isSel && !m.cmd.Disabled {
					capBG, ink = th.Primary, contrastInk(th.Primary)
				}
				shortcutNode = Text(" "+m.cmd.Shortcut+" ", NewStyle().FGColor(ink).BGColor(capBG).Bold().NoWrapText().Fixed())
			}
			var right Node
			switch {
			case badgeNode != nil && shortcutNode != nil:
				right = Row(Props{Style: NewStyle().GapAll(1).Align(AlignCenter).Fixed()}, badgeNode, shortcutNode)
			case badgeNode != nil:
				right = badgeNode
			default:
				right = shortcutNode
			}

			mark := " "
			if isSel {
				mark = "▎"
			}
			cursor := MouseShapePointer
			if m.cmd.Disabled {
				cursor = MouseShapeAuto
			}
			itemKey := "cmd-" + m.cmd.ID
			if m.cmd.ID == "" {
				itemKey = fmt.Sprintf("cmd-%d", idx)
			}
			onEnter := func(*MouseEvent) {
				if !m.cmd.Disabled {
					setSelIdx(idx)
				}
			}
			onClick := func(ev *MouseEvent) {
				ev.StopPropagation()
				runCmd(idx)
			}

			if m.cmd.Description != "" && available >= 2 {
				descFG := th.FGSecondary
				if m.cmd.Disabled {
					descFG = th.disabledInk()
				}
				topLine := Row(Props{Style: NewStyle().WPct(100).H(1).GapAll(1).Justify(JustifySpaceBetween).Align(AlignCenter).Fixed()},
					RichText(Props{Style: NewStyle().Grow(1).Truncate()}, spans...),
					right,
				)
				descLine := Text(m.cmd.Description, NewStyle().WPct(100).H(1).FGColor(descFG).Truncate().Fixed())
				markCol := Col(Props{Style: NewStyle().W(1).Fixed()},
					Text(mark, NewStyle().FGColor(th.Primary).Fixed()),
					Text(mark, NewStyle().FGColor(th.Primary).Fixed()),
				)
				listNodes = append(listNodes, Row(Props{
					Style: Style{
						Width:          Pct(100),
						Height:         Cells(2),
						Padding:        PadTRBL(0, 1, 0, 0),
						MouseShape:     cursor,
						Gap:            1,
						BG:             bg,
						JustifyContent: JustifySpaceBetween,
						AlignItems:     AlignStart,
						NoShrink:       true,
					},
					OnMouseEnter: onEnter,
					OnClick:      onClick,
				},
					markCol,
					Col(Props{Style: NewStyle().Flex(1).Clip()}, topLine, descLine),
				).Key(itemKey))
			} else {
				if m.cmd.Description != "" {
					descFG := th.FGSecondary
					if m.cmd.Disabled {
						descFG = th.disabledInk()
					}
					spans = append(spans, S(" · "+m.cmd.Description, NewStyle().FGColor(descFG)))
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
					OnMouseEnter: onEnter,
					OnClick:      onClick,
				},
					Text(mark, NewStyle().FGColor(th.Primary).Fixed()),
					RichText(Props{Style: NewStyle().Grow(1).Truncate()}, spans...),
					right,
				).Key(itemKey))
			}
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
		Shadow:    true,
		Rounded:   RadiusLG,
		Style:     NewStyle().W(min(w, win.W)).Col().PadXY(2, padY).GapAll(gap).Clip(),
		OnClick:   stopClick,
	},
		searchRow,
		Col(Props{Style: NewStyle().WPct(100).GapAll(rowGap), OnWheel: wheelRows(move)}, listNodes...),
	)

	return modalPortal(level, true, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		Padding:        PadTRBL(top, 0, 0, 0),
		BG:             th.Backdrop,
		JustifyContent: JustifyStart,
		AlignItems:     AlignCenter,
	}, p.OnClose, paletteCard)
})
