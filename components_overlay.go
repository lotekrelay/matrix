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

// PopoverProps configures an anchored [Popover] panel. The panel is as large as its content, up to Width by
// Height cells and the room on its side of the anchor. Content that is higher than that scrolls.
type PopoverProps struct {
	Open          bool   // Whether the popover panel is visible.
	Width, Height int    // Most cells the panel takes up, frame included; zero leaves only the limits of the window.
	Above         bool   // Prefer anchoring above the anchor rectangle when space permits.
	NonModal      bool   // Omit the focus trap and click-blocking backdrop so focus stays on the trigger.
	AnchorRect    *Rect  // Explicit anchor rectangle in terminal coordinates; overrides measured trigger bounds when non-empty.
	Content       Node   // Content rendered inside the popover surface.
	OnClose       func() // Invoked on Escape or, when modal, an outside click.
	Style         Style  // Style applied to the trigger wrapper box.
}

// Popover displays Content beside its trigger or [PopoverProps.AnchorRect] and dismisses on Escape or, when modal, an outside click.
// It opens on the side it prefers unless the content does not fit there and the other side has more room.
func Popover(props PopoverProps, trigger Node) *Element { return popoverComp(props, trigger) }

// DialogProps configures a modal Neo morphonic [Dialog] rendered inside a focus-trapped [Portal].
type DialogProps struct {
	Open       bool      // Whether the dialog is visible.
	Title      string    // Primary heading shown in the dialog header.
	Subtitle   string    // Secondary text shown under the title.
	Footer     Node      // Optional footer node rendered at the bottom of the dialog.
	Width      int       // Card width in cells; zero takes that of Style, or else sizes automatically to the viewport.
	Glass      bool      // Enable translucent glass surface styling.
	Rounded    Radius    // Corner radius; defaults to [RadiusLG].
	Role       ColorRole // Semantic accent color role.
	HideClose  bool      // Hide the close control even when OnClose is set.
	NoBackdrop bool      // Omit the dimmed backdrop behind the dialog, which takes clicks all the same.
	ID         string    // Optional element identifier for the dialog card.
	Style      Style     // Extra styling of the card, which is centered in the window unless it says otherwise. No size exceeds the window; the direction of the layout and the clipping are the card's own.
	OnClose    func()    // Invoked on Escape, backdrop click, or close button click.

	bar Node // Stays between the header and the children, which scroll.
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
	Open       bool       // Whether the drawer is open.
	Side       DrawerSide // Viewport edge the drawer slides from.
	Title      string     // Heading shown in the drawer header.
	Subtitle   string     // Secondary text shown under the title.
	Footer     Node       // Optional footer node rendered at the bottom of the drawer.
	Size       int        // Width for Left/Right, height for Top/Bottom. Zero takes that of Style, or else half the window, clamped to [20, 40] columns or [12, 16] rows.
	Glass      bool       // Enable translucent glass surface styling.
	Rounded    Radius     // Corner radius; defaults to that of any [Card].
	Role       ColorRole  // Semantic accent color role.
	HideClose  bool       // Hide the close control even when OnClose is set.
	NoBackdrop bool       // Omit the dimmed backdrop behind the drawer, which takes clicks all the same.
	ID         string     // Optional element identifier for the drawer card.
	Style      Style      // Extra styling of the card, which is at its edge of the window. No size exceeds the window; the position, the direction of the layout and the clipping are the card's own.
	OnClose    func()     // Invoked on Escape, backdrop click, or close button click.

	bar Node // Stays between the header and the children, which scroll.
}

// Drawer renders an edge-anchored modal Neo morphonic sheet animated smoothly via [UseSpring]. Children that
// are higher than the sheet scroll between its header and its footer.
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

// ToastVariant selects how a [Toast] card is drawn.
type ToastVariant uint8

// ToastVariant constants configure [ToastProps.Variant] and [ToastProviderProps.Variant].
// ToastFramed is the default.
const (
	// ToastFramed draws the card inside a thin frame on the very edge of its background. Its icon shows the level.
	ToastFramed ToastVariant = iota
	// ToastSurface draws the card as a raised Neo [Surface] without box lines, like a [Dialog] or a [CommandPalette], tinted
	// with the color of its level.
	ToastSurface
)

// ToastProps configures a framed, word-wrapping [Toast] notification card.
type ToastProps struct {
	ID        string       // Optional element identifier for the toast card.
	Title     string       // Bold heading displayed at the top of the card.
	Message   string       // Primary notification body text.
	Detail    string       // Optional extended diagnostics (stack traces, logs, payloads).
	Level     ToastLevel   // ToastInfo (default), ToastSuccess, ToastWarning, ToastError.
	Variant   ToastVariant // ToastFramed (default) or ToastSurface.
	Role      ColorRole    // Optional semantic role override.
	Icon      string       // Optional custom leading glyph; defaults by Level.
	Action    Node         // Optional trailing/footer action element.
	Count     int          // Coalesced repeat count; displayed as (N) when > 1.
	Width     int          // Card width in cells; zero takes that of Style, or else 42.
	MaxWidth  int          // Maximum card width in cells (caps Width when set).
	MaxLines  int          // Max visible body lines before showing inspect/expand hint (default 4; <0 = unlimited). Fewer are shown where a height of Style in cells has no room for them.
	Timestamp time.Time    // Optional timestamp rendered in the header when non-zero.
	Selected  bool         // Highlight border (e.g., focused record in notification history).
	Closable  bool         // Render a dismiss control when OnClose != nil.
	OnClose   func()       // Invoked when the dismiss control is clicked.
	OnInspect func()       // Invoked when clicking the card to inspect long content or details.
	Style     Style        // Extra styling of the card. FG is the ink of its text, and Gap is between its rows. The direction of the layout and the clipping are the card's own, as is the border of [ToastSurface].

	closeStop bool // The dismiss control is a Tab stop.
}

// Toast renders a framed, word-wrapping notification card with an opaque
// background, rounded border, optional extended Detail section, and clean
// click-to-expand or click-to-inspect behavior.
func Toast(props ToastProps) *Element {
	return toastComp(props)
}

// ToastItem describes a transient notification pushed via [ToastHandle].
type ToastItem struct {
	ID       string        // Optional stable ID; pushing with the ID of a toast, or of a record in the history, replaces it and brings it to the front.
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
	Push         func(ToastItem) string             // Adds or updates a toast and returns its ID. One without an ID that repeats a toast on the screen counts on that one, which then has both IDs and lasts as long as the longer of the two.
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
	return Use(c, toastContext)
}

// UseToastHistory subscribes to live notification history, unread count, and
// Notification Center open state from the nearest [ToastProvider].
func UseToastHistory(c *Ctx) ToastHistoryState {
	return Use(c, toastHistoryContext)
}

// ToastProviderProps configures the notification overlay and history center of [ToastProvider].
type ToastProviderProps struct {
	Position   ToastPosition                             // Viewport anchor; defaults to [ToastBottomRight].
	MaxVisible int                                       // Maximum simultaneous floating toasts (default 3).
	MaxHistory int                                       // Most toasts kept in the history once they are off the screen (default 50; <0 none). Those on the screen are always in it and do not count.
	Variant    ToastVariant                              // How floating toasts and notification center cards are drawn; defaults to [ToastFramed].
	Margin     Edges                                     // Cells kept free between the floating toasts and each window edge, such as a header row they must not cover.
	Width      int                                       // Floating toast width in cells (default 42), as far as the window has room.
	MaxLines   int                                       // Max wrapped body lines per floating toast before inspect hint (default 4).
	Duration   time.Duration                             // Override default auto-dismiss duration (0 uses level defaults: 4s/6s/8s; negative is sticky).
	Render     func(item ToastItem, dismiss func()) Node // Optional custom floating toast renderer.
}

// ToastProvider supplies [UseToast] and [UseToastHistory] to descendant components,
// renders floating framed [Toast] notifications via [Portal], and retains a
// reviewable Notification Center drawer for past and multi-line notifications.
// Toasts that the window has no room for are counted below the others. The time of
// all toasts stands still while the pointer is on one or the center is open.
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

// CommandPaletteLayout selects how a [CommandPalette] lays its results out.
type CommandPaletteLayout uint8

// CommandPaletteLayout constants configure [CommandPaletteProps.Layout].
// PaletteStacked is the default.
const (
	// PaletteStacked writes the category before each title and the description on a second line.
	PaletteStacked CommandPaletteLayout = iota
	// PaletteGrouped gives every command one line, with its description beside its title. Commands in caller
	// order sit under one heading per category; while the user searches, the ranked results carry their
	// category at the end of the line instead.
	PaletteGrouped
)

// CommandPaletteProps configures a modal fuzzy-filtering [CommandPalette].
type CommandPaletteProps struct {
	Open                bool                 // Whether the command palette is open.
	Commands            []CommandItem        // Command items available for search or display.
	Query               *string              // Controlled search query owned by the parent.
	OnQueryChange       func(string)         // Invoked whenever the palette query changes. Without Query it is cleared as the palette closes.
	DisableClientFilter bool                 // Skip built-in fuzzy filtering and show Commands in caller order.
	Loading             bool                 // Display a subtle loading indicator in the search row.
	Placeholder         string               // Search input placeholder; defaults to "Type a command…".
	Empty               string               // Message shown when nothing matches; defaults to "No matching commands".
	HidePrefix          bool                 // Omit the "/" glyph in front of the search input.
	Layout              CommandPaletteLayout // Result layout: [PaletteStacked] (default) or [PaletteGrouped].
	MaxRows             int                  // Most result rows shown at once; zero uses 10 ([PaletteStacked]) or 14 ([PaletteGrouped]).
	Width               int                  // Palette card width in cells; zero sizes automatically to the viewport.
	Glass               bool                 // Enable translucent glass surface styling.
	Rounded             Radius               // Corner radius; defaults to [RadiusLG].
	ID                  string               // Optional element identifier for the palette surface.
	OnClose             func()               // Invoked on Escape without a query, backdrop click, or after running a command.
}

// CommandPalette renders a modal fuzzy-filtering Neo command launcher. Its search is open all the time. What the
// query finds is ranked, as in a [Select], with the best match selected, and Enter runs it; white space around
// the query does not count. Escape clears the query first, with the selection staying on its command, and closes
// the palette then.
func CommandPalette(props CommandPaletteProps) *Element {
	return commandPaletteComp(props)
}

// Overlays that open go one above the other from zLayerOverlay on, two levels apart, which leaves one for the
// menu of a [Select] inside. Tooltips and toasts are above all of them.
const (
	zLayerSelect  = 35_000_000
	zLayerOverlay = 40_000_000
	zLayerTooltip = 1 << 30
	zLayerToast   = zLayerTooltip + 1
)

func stopClick(ev *MouseEvent) { ev.StopPropagation() }

// modalPortal covers the window behind content, which keeps the focus and the pointer from all below as long as
// it is open. One that is on its way out lets both through.
func modalPortal(level int, open bool, backdropStyle Style, onBackdropClick func(), content Node) *Element {
	return Portal(PortalProps{ZIndex: level, FocusTrap: open, inert: !open},
		Box(Props{
			Style: backdropStyle,
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if onBackdropClick != nil {
					onBackdropClick()
				}
			},
		}, leavingContext.Provider(!open, content)),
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
	return NewStyle().Absolute().LeftOffset(r.X).TopOffset(r.Y).W(Cells(r.W)).H(Cells(r.H))
}

// overlayState holds the levels of the overlays that are open. Escape belongs to the topmost one. Root key
// subscribers run newest first, and a parent overlay can subscribe after an overlay nested inside it.
type overlayState struct {
	opened atomic.Int64
	mu     sync.Mutex
	levels map[*Ref[overlayPlace]]int
}

// overlayPlace is where an overlay is among those that opened before it and after it.
type overlayPlace struct {
	order int
	shown bool // The order is that of an overlay on the screen, so it stays.
}

func (s *overlayState) register(o *Ref[overlayPlace], level int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.levels == nil {
		s.levels = make(map[*Ref[overlayPlace]]int)
	}
	s.levels[o] = level
}

func (s *overlayState) unregister(o *Ref[overlayPlace]) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.levels, o)
}

// isTop reports whether nothing is above o. One that is not registered is on top while no other is.
func (s *overlayState) isTop(o *Ref[overlayPlace]) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	level := s.levels[o]
	for _, other := range s.levels {
		if other > level {
			return false
		}
	}
	return true
}

// overlayLevel returns the level of a layer that c renders: base and order, or a higher one if c is inside
// a layer that is not below that.
func overlayLevel(c *Ctx, base, order int) int {
	parentZ := 0
	for parent := c.workInProgress.Return; parent != nil; parent = parent.Return {
		if parent.Tag == tagPortal {
			p, _ := parent.PendingProps.(PortalProps)
			parentZ = max(parentZ, p.ZIndex)
		}
	}
	if base+order > parentZ {
		return base + order
	}
	return parentZ + min(max(1, order), math.MaxInt-parentZ)
}

// leavingContext tells the overlays inside one that is on its way out, which close with it.
var leavingContext = NewContext(false)

// useOverlay places an overlay that is on the screen while open. It returns its level, above all that opened
// before, which it keeps after it closed, whether it is open, and what reports whether it is on top. That one
// closes on Escape. One that is passive leaves Escape to the others.
func useOverlay(c *Ctx, open, passive bool, closeFn func()) (level int, shown bool, onTop func() bool) {
	open = open && !Use(c, leavingContext)
	st := &c.app().overlay
	place := UseRef(c, overlayPlace{})
	if open && !place.Current.shown {
		place.Current.order = 2 * int(st.opened.Add(1))
	}
	level = overlayLevel(c, zLayerOverlay, place.Current.order)
	UseLayoutEffect(c, func() Cleanup {
		if !open {
			return nil
		}
		place.Current.shown = true
		if !passive {
			st.register(place, level)
		}
		return func() {
			place.Current.shown = false
			st.unregister(place)
		}
	}, open, passive, level)
	onTop = func() bool { return st.isTop(place) }
	UseKey(c, func(ev *KeyEvent) {
		if open && ev.Key == KeyEscape && closeFn != nil && onTop() {
			ev.consume()
			closeFn()
		}
	})
	return level, open, onTop
}

// shortCard drops the blank rows of an overlay's card less than 16 rows high, which would take the room of its
// content, and pads it with padX columns.
func shortCard(st Style, rows, padX int) Style {
	if rows < 16 {
		if st.Padding == (Edges{}) {
			st.Padding = XY(padX, 0)
		}
		if !st.RowGap.Set {
			st.RowGap = Int(0)
		}
	}
	return st
}

// overlayBody is the part of an overlay that scrolls when it is higher than the room there is. The keys that
// scroll it need no focus inside while onTop reports true.
func overlayBody(st Style, gap int, onTop func() bool, children ...Node) Node {
	return ScrollView(ScrollViewProps{Style: st, gap: gap, keys: onTop}, children...)
}

// fitRoom keeps the size that a style sets for a box, and its bounds, within a room of n cells.
func fitRoom(n int, size, least, most *Dimension) {
	if most.IsAuto() {
		*most = Pct(100)
	}
	for _, d := range [...]*Dimension{size, least, most} {
		if v, ok := d.Resolve(n); ok {
			*d = Cells(max(0, min(v, n)))
		}
	}
}

// modalCard is the card of a [Dialog] or a [Drawer], which has the look that p asks for and the size and the
// place of st. The children of c scroll between its header and its footer.
func modalCard(c *Ctx, p DialogProps, st Style, win Rect, padX int, onTop func() bool) Node {
	// Offsets count where the style places the card absolutely.
	fitRoom(win.W-st.Margin.Left-st.Margin.Right-st.Left.Val-st.Right.Val, &st.Width, &st.MinWidth, &st.MaxWidth)
	fitRoom(win.H-st.Margin.Top-st.Margin.Bottom-st.Top.Val-st.Bottom.Val, &st.Height, &st.MinHeight, &st.MaxHeight)
	rows := win.H
	if n, ok := st.Height.Resolve(rows); ok {
		rows = n
	}
	st = shortCard(st, st.clampH(rows, win.H), padX)
	st.Overflow = OverflowHidden
	glass := p.Glass || st.SurfaceGlass

	body := []Node{p.bar}
	if children := c.Children(); len(children) > 0 {
		body = append(body, overlayBody(Style{}, max(0, p.Style.Gap), onTop, children...))
	}
	return Card(CardProps{
		ID:        p.ID,
		Title:     p.Title,
		Subtitle:  p.Subtitle,
		Footer:    p.Footer,
		Closable:  !p.HideClose && p.OnClose != nil,
		OnClose:   p.OnClose,
		Elevation: cmp.Or(st.SurfaceElevation, 4),
		Opaque:    !glass,
		Glass:     glass,
		Shadow:    st.SurfaceShadow,
		Rounded:   p.Rounded,
		Role:      cmp.Or(p.Role, st.SurfaceRole),
		Style:     st,
		onClick:   stopClick,
	}, body...)
}

var popoverComp = Component(func(c *Ctx, p PopoverProps) Node {
	win := UseWindowSize(c)
	ref, measured := UseMeasure(c)
	panelRef := UseRef(c, (*HostNode)(nil))
	natural, setNatural := UseState(c, Rect{})

	anchor := measured
	if p.AnchorRect != nil && !p.AnchorRect.Empty() {
		anchor = *p.AnchorRect
	}
	level, open, onTop := useOverlay(c, p.Open && !anchor.Empty(), p.NonModal && p.OnClose == nil, p.OnClose)

	var popup Node
	if open {
		limit := Rect{W: win.W, H: win.H}
		if p.Width > 0 {
			limit.W = min(limit.W, p.Width)
		}
		if p.Height > 0 {
			limit.H = min(limit.H, p.Height)
		}
		w, h := limit.W, limit.H
		if !natural.Empty() {
			w, h = min(w, natural.W), min(h, natural.H)
		}
		r := anchorPanel(win, anchor, w, h, p.Above, false)
		// The width stays automatic, for the content to be measured without the limit of the last one.
		surfSt := anchoredStyle(r).W(Auto()).MaxW(Cells(limit.W)).Clip()
		surfSt.surfaceFloats = true
		if limit.W >= 16 {
			surfSt = surfSt.Pad(XY(1, 0))
		}
		panel := Surface(SurfaceProps{
			Ref:       panelRef,
			Style:     surfSt,
			Opaque:    true,
			Elevation: 3,
			Shadow:    true,
			Rounded:   RadiusLG,
			OnClick:   stopClick,
			OnLayout: func(r Rect) {
				_, h, _ := measureAtWidth(panelRef.Current, r.W, win.H, anyHeight)
				setNatural(Rect{W: r.W, H: h})
			},
		}, overlayBody(Style{Width: Clamp(Cells(0), Auto(), Pct(100))}, 0, onTop, p.Content))
		if p.NonModal {
			popup = Portal(PortalProps{ZIndex: level}, panel)
		} else {
			popup = modalPortal(level, true, NewStyle().W(Pct(100)).H(Pct(100)), p.OnClose, panel)
		}
	}
	children := c.Children()
	if len(children) == 0 && sameStyle(&p.Style, &Style{}) {
		return popup
	}
	return Fragment(Box(Props{Style: p.Style, Ref: ref}, children...), popup)
})

var dialogComp = Component(func(c *Ctx, p DialogProps) Node {
	th := UseTheme(c)
	win := UseWindowSize(c)
	level, open, onTop := useOverlay(c, p.Open, false, p.OnClose)
	if !open {
		return nil
	}

	st := p.Style
	if p.Width > 0 {
		st.Width = Cells(p.Width)
	} else if st.Width.IsAuto() {
		st.Width = Cells(min(max(24, win.W-6), 60))
	}
	st.SurfaceShadow, st.surfaceFloats = true, true
	p.Rounded = cmp.Or(p.Rounded, st.SurfaceRadius, RadiusLG)
	backdrop := Style{Width: Pct(100), Height: Pct(100), JustifyContent: JustifyCenter, AlignItems: AlignCenter}
	if !p.NoBackdrop {
		backdrop.BG = th.Backdrop
	}
	return modalPortal(level, true, backdrop, p.OnClose, modalCard(c, p, st, win, th.Density.padding(), onTop))
})

var drawerComp = Component(func(c *Ctx, p DrawerProps) Node {
	th := UseTheme(c)
	win := UseWindowSize(c)
	level, open, onTop := useOverlay(c, p.Open, false, p.OnClose)
	target := 0.0
	if open {
		target = 1.0
	}
	prog := UseSpring(c, target, SpringSmooth)

	st := p.Style
	st.Position, st.Top, st.Right, st.Bottom, st.Left = PositionRelative, OptInt{}, OptInt{}, OptInt{}, OptInt{}
	horiz := p.Side == DrawerLeft || p.Side == DrawerRight
	along, across, room, size := &st.Height, &st.Width, win.H, min(max(12, win.H/2), 16)
	if horiz {
		along, across, room, size = &st.Width, &st.Height, win.W, min(max(20, win.W/2), 40)
	}
	if n, ok := along.Resolve(room); p.Size > 0 {
		size = p.Size
	} else if ok {
		size = n
	}
	// Translate a fixed-size sheet so its children never reflow or lose
	// their scroll position during the spring.
	axis := st.axis(horiz)
	size = max(0, min(axis.clamp(size, room), room-axis.margins()))
	offset := int(math.Round(float64(size+axis.margins()) * (1 - clamp01(prog))))
	if !open && (prog <= 0.02 || offset >= size+axis.margins()) {
		return nil
	}
	*along = Cells(size)
	st.surfaceFloats = true
	if across.IsAuto() {
		*across = Pct(100)
	}
	backdrop := Style{Width: Pct(100), Height: Pct(100), JustifyContent: JustifyEnd, AlignItems: AlignStretch, Overflow: OverflowHidden}
	if p.Side == DrawerLeft || p.Side == DrawerTop {
		backdrop.JustifyContent, offset = JustifyStart, -offset
	}
	if horiz {
		backdrop.FlexDirection = FlexRow
		st.TranslateX += offset
	} else {
		st.TranslateY += offset
	}
	if !p.NoBackdrop {
		backdrop.BG = th.Backdrop
	}
	return modalPortal(level, open, backdrop, p.OnClose, modalCard(c, DialogProps{
		Title:     p.Title,
		Subtitle:  p.Subtitle,
		Footer:    p.Footer,
		Glass:     p.Glass,
		Rounded:   p.Rounded,
		Role:      p.Role,
		HideClose: p.HideClose,
		ID:        p.ID,
		Style:     p.Style,
		OnClose:   p.OnClose,
		bar:       p.bar,
	}, st, win, th.Density.padding(), func() bool { return open && onTop() }))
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

	empty := p.Text == ""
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

	var bubble Node
	if visible && !empty && !anchor.Empty() {
		w, lines := 0, WrapText(p.Text, max(1, win.W-4), WrapWord)
		for _, line := range lines {
			w = max(w, StringWidth(line))
		}
		tipStyle := anchoredStyle(anchorPanel(win, anchor, w+4, len(lines)+2, true, true))
		tipStyle.surfaceFloats = true
		bubble = Portal(PortalProps{ZIndex: overlayLevel(c, zLayerTooltip, 0), inert: true},
			Surface(SurfaceProps{
				Elevation: 3,
				Opaque:    !p.Glass,
				Glass:     p.Glass,
				Shadow:    true,
				Rounded:   RadiusLG,
				Role:      p.Role,
				Style: tipStyle.Pad(XY(1, 0)).
					Row().
					Align(AlignCenter),
			}, Text(p.Text)),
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

// toastColors returns the background and border of a toast. All levels have the same.
func toastColors(th *Theme, accent Color, selected bool) (bg, border Color) {
	if th.Mode == ModeLight {
		bg = Mix(th.BG, NeoWhite, 0.78).Alpha(1)
	} else {
		bg = Mix(th.BG, th.ShadowLight, 0.42).Alpha(1)
	}
	if selected {
		return bg, insetLineInk(accent, bg)
	}
	return bg, insetLineInk(Mix(bg, th.FG, 0.22), bg)
}

// toastWidth is the width that a card got which asked for another.
type toastWidth struct{ asked, width int }

var toastComp = Component(func(c *Ctx, p ToastProps) Node {
	th := UseTheme(c)
	words := UseWords(c)
	win := UseWindowSize(c)
	expanded, setExpanded := UseState(c, false)
	drawn, setDrawn := UseState(c, toastWidth{})
	actionH, setActionH := UseState(c, 1)

	role, icon := toastAppearance(p.Level, p.Role, p.Icon)
	accent := th.RoleColor(role)
	bg, borderCol := toastColors(&th, accent, p.Selected)
	ink, soft := th.FG, th.FGSecondary
	if p.Style.FG.IsSet() {
		ink, soft = p.Style.FG, p.Style.FG
	}

	st := p.Style
	if p.Width > 0 {
		st.Width = Cells(p.Width)
	} else if st.Width.IsAuto() {
		st.Width = Cells(42)
	}
	if p.MaxWidth > 0 {
		st.MaxWidth = Cells(p.MaxWidth)
	}
	if st.Padding == (Edges{}) {
		st.Padding = XY(2, 0)
	}
	st.Overflow, st.FlexDirection = OverflowHidden, FlexColumn
	if p.Variant == ToastSurface {
		st = st.Surface()
		st.surfaceFloats = true
	} else {
		if st.Border.IsZero() {
			st.Border = borderInset
		}
		if !st.BG.IsSet() || !st.BG.IsOpaque() {
			st.BG = bg
		}
		if !st.FG.IsSet() {
			st.FG = borderCol
		} else if len(st.BorderGradient) == 0 {
			for i, col := range st.BorderColors {
				st.BorderColors[i] = cmp.Or(col, borderCol)
			}
		}
	}

	// The text is wrapped to the width that the layout gives the card, which is known up front unless
	// the style leaves it open or the parent has no room for it.
	asked, ok := st.Width.Resolve(win.W)
	if !ok {
		asked = win.W
	}
	asked = st.clampW(asked, win.W)
	width := asked
	if drawn.asked == asked {
		width = drawn.width
	}
	onLayout := func(r Rect) {
		if r.W > 0 && r.W != width {
			setDrawn(toastWidth{asked: asked, width: r.W})
		}
	}
	frame := st.borderInsetsAt(width, 3)
	innerW := max(1, width-frame.Left-frame.Right-st.Padding.Left-st.Padding.Right)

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
		btn := ButtonProps{
			ID: suffixID(p.ID, "close"), Icon: "✕", Variant: ButtonText, Rounded: RadiusPill, HoverRole: RoleDanger,
			Style: NewStyle().Shrink(0), OnClick: p.OnClose, closes: true,
		}
		if p.closeStop {
			closeBtn = Button(btn)
		} else {
			closeBtn = unfocusableButtonComp(unfocusableButtonProps{props: btn})
		}
	}

	var iconNode Node
	if icon != "" {
		iconNode = Text(icon, NewStyle().FGColor(accent).Bold().Shrink(0))
	}
	var countNode, timeNode, spacer Node
	side := 0 // The columns that what follows the first text takes, with the gaps before it.
	if countLabel != "" {
		countNode = Text(countLabel, NewStyle().FGColor(soft).Shrink(0))
		side += 1 + StringWidth(countLabel)
	}
	if timeLabel != "" {
		timeNode = Text(timeLabel, NewStyle().FGColor(soft).Shrink(0))
		side += 1 + StringWidth(timeLabel)
	}
	if closable {
		side += 1 + 3
	}
	if timeNode != nil || closeBtn != nil {
		spacer = Spacer()
		side++
	}

	maxLines := p.MaxLines
	if maxLines == 0 {
		maxLines = 4
	}
	// Check if a clean single-row body fits comfortably inside innerW.
	canSingleLine := p.Detail == "" && p.Action == nil && timeLabel == "" && !expanded &&
		!strings.Contains(p.Title, "\n") && !strings.Contains(p.Message, "\n")
	if canSingleLine {
		singleW := indent + StringWidth(p.Title) + StringWidth(p.Message) + side
		if p.Title != "" && p.Message != "" {
			singleW += 3
		}
		canSingleLine = singleW <= innerW
	}

	// card frames the rows of the toast the way its variant asks.
	card := func(interactive bool, onClick func(), rows ...Node) Node {
		if interactive {
			st.MouseShape = MouseShapePointer
		}
		click := func(ev *MouseEvent) {
			ev.StopPropagation()
			if interactive {
				onClick()
			}
		}
		if p.Variant != ToastSurface {
			return Box(Props{ID: p.ID, Style: st, OnClick: click, OnLayout: onLayout}, rows...)
		}
		return Surface(SurfaceProps{
			ID:        p.ID,
			Elevation: cmp.Or(st.SurfaceElevation, 3),
			Opaque:    !st.SurfaceGlass,
			Shadow:    true,
			Rounded:   cmp.Or(st.SurfaceRadius, RadiusLG),
			Role:      role,
			Tinted:    p.Level != ToastInfo || p.Role != RoleDefault,
			Focused:   p.Selected,
			Style:     st,
			OnClick:   click,
			OnLayout:  onLayout,
		}, rows...)
	}

	if canSingleLine {
		var content Node
		switch {
		case p.Title != "" && p.Message != "":
			content = RichText(Props{Style: NewStyle().WrapMode(WrapTruncate)},
				S(p.Title, NewStyle().FGColor(ink).Bold()),
				S(" · ", NewStyle().FGColor(soft)),
				S(p.Message, NewStyle().FGColor(soft)),
			)
		case p.Title != "":
			content = Text(p.Title, NewStyle().FGColor(ink).Bold().WrapMode(WrapTruncate))
		case p.Message != "":
			content = Text(p.Message, NewStyle().FGColor(ink).WrapMode(WrapTruncate))
		}
		return card(p.OnInspect != nil, p.OnInspect, Row(Props{Style: NewStyle().W(Pct(100)).Align(AlignCenter).GapAll(1)},
			iconNode, content, countNode, spacer, closeBtn,
		))
	}

	// Multi-line wrapped layout preserves long error text without truncation.
	bodyW := max(1, innerW-indent)
	wrap := func(text string, w int) []textLine {
		return wrapSpans([]Span{{Text: StripANSI(text)}}, DirLTR, w, WrapWord, true)
	}
	var bodyLines, detailLines []textLine
	var first Node
	msgColor := soft
	if p.Title != "" {
		first = Text(p.Title, NewStyle().FGColor(ink).Bold().WrapMode(WrapTruncate))
		if p.Message != "" {
			bodyLines = wrap(p.Message, bodyW)
		}
	} else {
		msgColor = ink
		all := wrap(p.Message, max(1, bodyW-side))
		first, bodyLines = all[0].element(NewStyle().FGColor(ink).WrapMode(WrapTruncate)), all[1:]
	}
	if p.Detail != "" {
		detailLines = wrap(p.Detail, max(1, bodyW-2))
	}

	// spare is how many rows there are for the message and what follows it, up to the action.
	gap := max(0, st.effectiveRowGap())
	rowsOf := func(n int) int {
		if n == 0 {
			return 0
		}
		return n + gap
	}
	spare := math.MaxInt
	for _, d := range [...]Dimension{st.Height, st.MaxHeight} {
		if h, ok := d.isFixedCells(); ok {
			spare = min(spare, h)
		}
	}
	spare -= frame.Top + frame.Bottom + st.Padding.Top + st.Padding.Bottom + 1
	if p.Action != nil {
		spare -= rowsOf(actionH)
	}

	shown := len(bodyLines)
	need := rowsOf(shown)
	if p.Detail != "" {
		need += rowsOf(1) + rowsOf(len(detailLines))
	}
	long := p.Detail != "" || maxLines >= 0 && shown > maxLines || need > spare
	folded, hint := false, ""
	switch {
	case !expanded && (maxLines >= 0 && long || need > spare):
		folded = true
		if maxLines >= 0 {
			shown = min(shown, maxLines)
		}
		need = rowsOf(shown)
		if shown < len(bodyLines) || p.Detail != "" {
			need += rowsOf(1)
		}
		if need > spare {
			shown = clamp(spare-rowsOf(1)-gap, 0, shown)
			need = rowsOf(shown) + rowsOf(1)
		}
		if need <= spare {
			hidden := len(bodyLines) - shown
			switch {
			case hidden > 0 && p.Detail != "":
				hint = words.MoreLines(hidden) + " · " + words.Details + " ▸"
			case hidden > 0:
				hint = words.MoreLines(hidden) + " ▸"
			default:
				hint = words.Details + " ▸"
			}
		}
	case expanded && long:
		hint = words.ShowLess + " ▴"
		need += rowsOf(1)
	}

	// line is a row of the card below the first, which starts where the text does.
	line := func(pr Props, child Node) Node {
		pr.Style = pr.Style.W(Pct(100))
		if indent == 0 {
			return Row(pr, child)
		}
		return Row(pr, Box(Props{Style: NewStyle().W(Cells(indent)).Shrink(0)}), child)
	}
	blank := func() Node { return Box(Props{Style: NewStyle().H(Cells(1))}) }
	rows := []Node{Row(Props{Style: NewStyle().W(Pct(100)).Align(AlignCenter).GapAll(1)},
		iconNode, first, countNode, spacer, timeNode, closeBtn,
	)}
	if shown > 0 {
		lines := make([]Node, shown)
		for i := range lines {
			lines[i] = bodyLines[i].element(NewStyle().FGColor(msgColor).WrapMode(WrapNone).Shrink(0))
		}
		// The message gives way before the title and the action do.
		rows = append(rows, line(Props{}, Col(Props{Style: NewStyle().Clip()}, lines...)))
	}
	if p.Detail != "" && !folded {
		detailNodes := make([]Node, len(detailLines))
		for i, ln := range detailLines {
			if len(ln.toks) == 0 {
				detailNodes[i] = blank()
				continue
			}
			detailNodes[i] = ln.element(NewStyle().FGColor(soft).WrapMode(WrapNone))
		}
		rows = append(rows, blank(), line(Props{}, Col(Props{
			Style: NewStyle().W(Pct(100)).BGColor(th.BGInset).Pad(XY(1, 0)).Clip(),
		}, detailNodes...)))
	}
	if hint != "" {
		hintColor := soft
		if folded {
			hintColor = readableInk(accent, st.BG.BlendOver(th.BG))
		}
		rows = append(rows, line(Props{}, Text(hint, NewStyle().FGColor(hintColor).WrapMode(WrapNone))))
	}
	if p.Action != nil {
		if need+rowsOf(1) <= spare {
			rows = append(rows, blank())
		}
		rows = append(rows, line(Props{Style: NewStyle().Shrink(0), OnLayout: func(r Rect) { setActionH(r.H) }}, p.Action))
	}

	onClick := p.OnInspect
	if onClick == nil {
		onClick = func() { setExpanded(!expanded) }
	}
	return card(p.OnInspect != nil || folded || expanded, onClick, rows...)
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

// toastEntry is a toast on the screen or in the history.
type toastEntry struct {
	seq       uint64   // Stays the same for as long as the entry is there.
	rev       uint64   // Changes with every push.
	ids       *toastID // All the IDs that callers know it by; item.ID is the first of them.
	item      ToastItem
	timestamp time.Time
	expires   time.Duration // On the toastClock.
	sticky    bool
	active    bool
	unread    bool
}

// toastID is an ID in the list of those that one toast has.
type toastID struct {
	id   string
	next *toastID
}

func (e *toastEntry) has(id string) bool {
	for l := e.ids; l != nil; l = l.next {
		if l.id == id {
			return true
		}
	}
	return false
}

// repeats reports whether pushing it says again what e, which is on the screen, does.
func (e *toastEntry) repeats(it *ToastItem) bool {
	cur := &e.item
	return e.active && cur.Action == nil && it.Action == nil && cur.Level == it.Level && cur.Role == it.Role &&
		cur.Icon == it.Icon && cur.Title == it.Title && cur.Message == it.Message && cur.Detail == it.Detail
}

// toastStoreState is a state of the toasts, which nothing changes: an update puts another in its place.
type toastStoreState struct {
	entries    []toastEntry // From the one pushed first to the one pushed last.
	centerOpen bool
	selectedID string
}

func (*toastStoreState) immutable() {}

// toastMaxTimed is how many toasts that are not sticky wait on the screen at once. Their number has no other
// limit while their time stands still.
const toastMaxTimed = 100

// push adds e, or puts it in the place of the toast that has its ID or, without an ID of its own, of the one
// that it repeats.
func (s *toastStoreState) push(e toastEntry, ownID bool, limit int) {
	next := slices.Clone(s.entries)
	e.ids = &toastID{id: e.item.ID}
	for i := len(next) - 1; i >= 0; i-- {
		cur := next[i]
		if ownID && !cur.has(e.item.ID) || !ownID && !cur.repeats(&e.item) {
			continue
		}
		e.seq = cur.seq
		if ownID {
			e.ids = cur.ids
		} else {
			e.ids.next = cur.ids
			e.item.Count = cur.item.Count + 1
			if cur.sticky || !e.sticky && cur.expires > e.expires {
				e.sticky, e.expires, e.item.Duration = cur.sticky, cur.expires, cur.item.Duration
			}
		}
		e.item.ID = cur.item.ID
		next = slices.Delete(next, i, i+1)
		break
	}
	s.entries = append(next, e)
	timed := 0
	for _, e := range s.entries {
		if e.active && !e.sticky {
			timed++
		}
	}
	s.retire(limit, func(e *toastEntry) bool {
		if e.sticky || timed <= toastMaxTimed {
			return false
		}
		timed--
		return true
	})
}

// retire takes the toasts that gone picks from the screen and reports whether there are any. Of those off the
// screen the newest limit stay.
func (s *toastStoreState) retire(limit int, gone func(*toastEntry) bool) bool {
	next := slices.Clone(s.entries)
	changed, drop := false, -max(0, limit)
	for i := range next {
		if e := &next[i]; e.active && gone(e) {
			e.active, changed = false, true
		}
		if !next[i].active {
			drop++
		}
	}
	if changed {
		s.entries = slices.DeleteFunc(next, func(e toastEntry) bool {
			if e.active || drop <= 0 {
				return false
			}
			drop--
			return true
		})
	}
	return changed
}

// setOpen opens the notification center for the record id, if there is one, or closes it.
func (s *toastStoreState) setOpen(open bool, id string) bool {
	if s.centerOpen == open && s.selectedID == id {
		return false
	}
	s.centerOpen, s.selectedID = open, id
	if open {
		s.entries = slices.Clone(s.entries)
		for i := range s.entries {
			s.entries[i].unread = false
		}
	}
	return true
}

var nextToastSeq atomic.Uint64

// toastClock measures the time that toasts have been on view. It stands still while it is held.
type toastClock struct {
	Clock
	mu    sync.Mutex
	held  bool
	ran   time.Duration // What it read at since.
	since time.Time
}

func (t *toastClock) read() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.readLocked()
}

func (t *toastClock) readLocked() time.Duration {
	if t.held {
		return t.ran
	}
	return t.ran + t.Now().Sub(t.since)
}

func (t *toastClock) hold(held bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ran, t.since, t.held = t.readLocked(), t.Now(), held
}

func toastDefaultDuration(level ToastLevel, providerDur time.Duration) time.Duration {
	if providerDur != 0 {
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
	record  ToastRecord
	width   int
	variant ToastVariant
	// focus moves the focus by delta cards, to the same part of that card, and reports whether there is one.
	focus    func(delta int, part string) bool
	onRemove func()
}

// The parts of a card in the notification center that take the focus.
const (
	toastCardPart  = "card"
	toastClosePart = "close"
)

func toastPartID(id, part string) string { return "hist-" + id + "-" + part }

var toastHistoryCard = Component(func(c *Ctx, p toastHistoryCardProps) Node {
	words := UseWords(c)
	clipboard := UseClipboard(c)
	copied, setCopied := UseState(c, false)
	focused, setFocused := UseState(c, false)
	it := p.record.Item
	focus := UseFocus(c, FocusOpts{ID: toastPartID(it.ID, toastCardPart)})

	wait := time.Duration(-1)
	if copied {
		wait = 1500 * time.Millisecond
	}
	UseTimeout(c, wait, func() { setCopied(false) })

	copyText := func() { setCopied(clipboard.Copy(toastCopyPayload(p.record.Item)) == nil) }
	remove := func(part string) {
		if !p.focus(1, part) {
			p.focus(-1, part)
		}
		p.onRemove()
	}
	copyBtn := ButtonProps{
		ID: toastPartID(it.ID, "copy"), Label: words.Copy, Variant: ButtonText, Rounded: RadiusNone,
		Style: NewStyle().Shrink(0), OnClick: copyText,
	}
	if copied {
		copyBtn.Label, copyBtn.Role = words.Copied+" ✓", RoleSuccess
	}
	if it.Title == "" {
		it.Title = words.level(it.Level)
	}

	return Box(Props{
		ID: focus.ID, Focusable: true,
		OnFocusCapture: func(*FocusEvent) { setFocused(true) },
		OnBlurCapture:  func(*FocusEvent) { setFocused(false) },
		OnKeyDown: func(ev *KeyEvent) {
			own := ev.Target == ev.CurrentTarget
			switch {
			case ev.Mod != ModNone:
				return
			case ev.Key == KeyUp || ev.Key == KeyDown:
				if !p.focus(navKey(ev, 0, 0, false), toastCardPart) {
					return
				}
			case own && pressesControl(ev):
				copyText()
			case own && (ev.Key == KeyDelete || ev.Key == KeyBackspace):
				remove(toastCardPart)
			default:
				return
			}
			ev.consume()
		},
	}, Toast(ToastProps{
		ID:        "hist-" + it.ID,
		Title:     it.Title,
		Message:   it.Message,
		Detail:    it.Detail,
		Level:     it.Level,
		Variant:   p.variant,
		Role:      it.Role,
		Icon:      it.Icon,
		Action:    Row(Props{Style: NewStyle().GapAll(1).Align(AlignCenter)}, it.Action, Button(copyBtn)),
		Count:     it.Count,
		Width:     p.width,
		MaxLines:  -1, // Always show full untruncated text + Detail in Notification Center
		Timestamp: p.record.Timestamp,
		Selected:  focused,
		Closable:  true,
		OnClose:   func() { remove(toastClosePart) },
		closeStop: true,
	}))
})

type toastCenterListProps struct {
	records    []ToastRecord
	width      int
	open       bool
	selectedID string
	variant    ToastVariant
	onRemove   func(string)
}

// toastCenterList shows the cards of the notification center. Up and Down go from card to card. As the center
// opens, the focus goes to the card it is opened for, or else to the first.
var toastCenterList = Component(func(c *Ctx, p toastCenterListProps) Node {
	app, th, words := UseApp(c), UseTheme(c), UseWords(c)
	focus := func(i int, part string) bool {
		if i < 0 || i >= len(p.records) {
			return false
		}
		app.SetFocus(toastPartID(p.records[i].Item.ID, part))
		return true
	}
	UseLayoutEffect(c, func() Cleanup {
		if p.open {
			focus(max(0, slices.IndexFunc(p.records, func(r ToastRecord) bool { return r.Item.ID == p.selectedID })), toastCardPart)
		}
		return nil
	}, p.open)
	if len(p.records) == 0 {
		return Box(Props{
			Style: NewStyle().W(Pct(100)).Flex(1).Justify(JustifyCenter).Align(AlignCenter),
		}, Text(words.NoNotifications, NewStyle().FGColor(th.FGSecondary)))
	}
	cards := make([]Node, len(p.records))
	for i, rec := range p.records {
		cards[i] = toastHistoryCard(toastHistoryCardProps{
			record:   rec,
			width:    p.width,
			variant:  p.variant,
			focus:    func(delta int, part string) bool { return focus(i+delta, part) },
			onRemove: func() { p.onRemove(rec.Item.ID) },
		}).Key("hist-card-" + rec.Item.ID)
	}
	return Col(Props{Style: NewStyle().W(Pct(100)).GapAll(1)}, cards...)
})

type toastCenterFooterProps struct {
	onClear func()
}

var toastCenterFooter = Component(func(c *Ctx, p toastCenterFooterProps) Node {
	th := UseTheme(c)
	words := UseWords(c)
	return Row(Props{Style: NewStyle().W(Pct(100)).Justify(JustifySpaceBetween).Align(AlignCenter)},
		Text(words.CloseHint, NewStyle().FGColor(th.FGSecondary)),
		Button(ButtonProps{
			ID:        "toast-center-clear",
			Label:     words.ClearAll,
			Variant:   ButtonText,
			Rounded:   RadiusNone,
			HoverRole: RoleDanger,
			Compact:   true,
			OnClick:   p.onClear,
		}),
	)
})

type toastStackProps struct {
	ToastProviderProps
	entries []toastEntry // Those on the screen, the newest last.
	covered bool         // The notification center is open, which shows them too.
	clock   *toastClock
	dismiss func(id string)
	open    func(id string)
	expire  func(at time.Duration)
}

// toastStack shows the newest toasts, as many as the window has room for, and how many more there are. It holds
// the clock while the pointer is on them and has them expire.
var toastStack = Component(func(c *Ctx, p toastStackProps) Node {
	th, words, win := UseTheme(c), UseWords(c), UseWindowSize(c)
	hovered, setHovered := UseState(c, false)
	pointer := UseRef(c, (*MouseEvent)(nil)) // Where the pointer went last, unless it left the stack.
	type geometry struct{ w, h int }
	sizes := UseRef(c, map[uint64]geometry{}) // By toastEntry.rev, for the bounds sizedFor.
	sizedFor := UseRef(c, geometry{})
	_, resized := UseUpdater(c, 0)

	shown := len(p.entries) > 0 && !p.covered
	held := p.covered || shown && hovered
	UseLayoutEffect(c, func() Cleanup {
		if !shown {
			// The nodes that would tell that the pointer leaves are gone.
			pointer.Current = nil
			setHovered(false)
		}
		return nil
	}, shown)
	UseLayoutEffect(c, func() Cleanup {
		p.clock.hold(held)
		return nil
	}, held)

	timed, next := false, time.Duration(0)
	for _, e := range p.entries {
		if !e.sticky && (!timed || e.expires < next) {
			timed, next = true, e.expires
		}
	}
	UseEffect(c, func() Cleanup {
		if held || !timed {
			return nil
		}
		return p.clock.AfterFunc(max(0, next-p.clock.read()), func() { p.expire(next) })
	}, held, timed, next)

	pad := XY(2, 1)
	if win.W < 24 {
		pad.Left, pad.Right = 0, 0
	}
	if win.H < 8 {
		pad.Top, pad.Bottom = 0, 0
	}
	pad.Top += max(0, p.Margin.Top)
	pad.Right += max(0, p.Margin.Right)
	pad.Bottom += max(0, p.Margin.Bottom)
	pad.Left += max(0, p.Margin.Left)
	roomW, roomH := win.W-pad.Left-pad.Right, win.H-pad.Top-pad.Bottom
	if !shown || roomW <= 0 || roomH <= 0 {
		return nil
	}
	if p.Width <= 0 {
		p.Width = 42
	}
	width := min(p.Width, roomW)
	if p.MaxVisible <= 0 {
		p.MaxVisible = 3
	}

	// most is the height of the highest toast that has room, below which the number of the others may stand.
	gap, more, most := 1, 0, roomH
	if roomH < 10 {
		gap = 0
	}
	if len(p.entries) > 1 && roomH-gap-1 >= 3 {
		more = gap + 1
		most -= more
	}
	if bounds := (geometry{width, most}); sizedFor.Current != bounds {
		sizedFor.Current = bounds
		clear(sizes.Current)
	}
	first, used := len(p.entries), -gap
	for i, e := range slices.Backward(p.entries) {
		// One that has not been laid out yet counts as if it had room, which has it laid out.
		used += gap + max(1, sizes.Current[e.rev].h)
		rest := more
		if i == 0 {
			rest = 0
		}
		if first < len(p.entries) && used+rest > roomH || len(p.entries)-i > p.MaxVisible {
			break
		}
		first = i
	}
	for rev := range sizes.Current {
		if !slices.ContainsFunc(p.entries, func(e toastEntry) bool { return e.rev == rev }) {
			delete(sizes.Current, rev)
		}
	}

	items := make([]Node, 0, len(p.entries)-first+1)
	for _, e := range p.entries[first:] {
		item := e.item
		dismiss := func() { p.dismiss(item.ID) }
		st := NewStyle().MaxW(Cells(roomW)).MaxH(Cells(most)).Shrink(0)
		var node Node
		if p.Render != nil {
			node = p.Render(item, dismiss)
			if size := sizes.Current[e.rev]; size.w >= roomW || size.h >= most {
				st = st.Clip()
			}
		} else {
			node = Toast(ToastProps{
				ID:        item.ID,
				Title:     item.Title,
				Message:   item.Message,
				Detail:    item.Detail,
				Level:     item.Level,
				Variant:   p.Variant,
				Role:      item.Role,
				Icon:      item.Icon,
				Action:    item.Action,
				Count:     item.Count,
				Width:     width,
				MaxLines:  p.MaxLines,
				Closable:  true,
				OnClose:   dismiss,
				OnInspect: func() { p.open(item.ID) },
				Style:     NewStyle().MaxH(Cells(most)),
			})
		}
		items = append(items, Box(Props{
			Key: fmt.Sprintf("toast-%d", e.seq), Style: st, OnClick: stopClick,
			OnLayout: func(r Rect) {
				if size := (geometry{r.W, r.H}); sizes.Current[e.rev] != size {
					sizes.Current[e.rev] = size
					resized(func(n int) int { return n + 1 })
				}
			},
		}, node))
	}
	if first > 0 && more > 0 {
		moreBG, moreBorder := toastColors(&th, th.Primary, false)
		items = append(items, Box(Props{
			Key: "toast-overflow",
			Style: NewStyle().
				W(Cells(width)).
				BGColor(moreBG).
				FGColor(moreBorder).
				Pad(XY(2, 0)).
				Row().
				Justify(JustifyCenter).
				CursorShape(MouseShapePointer),
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				p.open("")
			},
		}, Text(words.MoreNotifications(first)+" · "+words.ClickToView, NewStyle().FGColor(th.FGSecondary).WrapMode(WrapTruncate))))
	}

	point := func(ev *MouseEvent) {
		at := *ev
		pointer.Current = &at
		setHovered(true)
	}
	jc, ai := toastPositionLayout(p.Position)
	return Portal(PortalProps{ZIndex: overlayLevel(c, zLayerToast, 0)},
		Box(Props{
			Style: NewStyle().W(Pct(100)).H(Pct(100)).Pad(pad).Justify(jc).Align(ai).IgnorePointer(),
		},
			Col(Props{
				Style:              NewStyle().GapAll(gap).Align(ai).Shrink(0),
				OnMouseEnter:       point,
				OnMouseMoveCapture: point,
				OnMouseLeave: func(*MouseEvent) {
					pointer.Current = nil
					setHovered(false)
				},
				// Toasts that come and go move the stack under a pointer that rests.
				OnLayout: func(r Rect) {
					at := pointer.Current
					setHovered(at != nil && r.Contains(at.X, at.Y))
				},
			}, items...),
		),
	)
})

var toastProviderComp = Component(func(c *Ctx, p ToastProviderProps) Node {
	th := UseTheme(c)
	words := UseWords(c)
	clk := c.clock()
	win := UseWindowSize(c)
	state, setState := UseUpdater(c, &toastStoreState{})
	errorsOnly, setErrorsOnly := UseState(c, false)
	timer := useOnce(c, func() *toastClock { return &toastClock{Clock: clk, since: clk.Now()} })

	durAtom := useOnce(c, func() *atomic.Int64 { return new(atomic.Int64) })
	durAtom.Store(int64(p.Duration))
	histAtom := useOnce(c, func() *atomic.Int64 { return new(atomic.Int64) })
	histAtom.Store(int64(cmp.Or(p.MaxHistory, 50)))

	// update has change work on a copy of the state, which takes its place if change reports true.
	update := func(change func(s *toastStoreState) bool) {
		setState(func(prev *toastStoreState) *toastStoreState {
			next := *prev
			if !change(&next) {
				return prev
			}
			return &next
		})
	}
	retire := func(gone func(*toastEntry) bool) {
		limit := int(histAtom.Load())
		update(func(s *toastStoreState) bool { return s.retire(limit, gone) })
	}
	setOpen := func(open bool, id string) {
		update(func(s *toastStoreState) bool { return s.setOpen(open, id) })
	}
	openRecord := func(id string) {
		if id != "" {
			setErrorsOnly(false) // The filter would hide the record if it is no issue.
		}
		setOpen(true, id)
	}
	removeRecord := func(id string) {
		update(func(s *toastStoreState) bool {
			n := len(s.entries)
			s.entries = slices.DeleteFunc(slices.Clone(s.entries), func(e toastEntry) bool { return e.item.ID == id })
			if s.selectedID == id {
				s.selectedID = ""
			}
			return len(s.entries) != n
		})
	}

	handle := UseMemo(c, func() ToastHandle {
		push := func(it ToastItem) string {
			seq := nextToastSeq.Add(1)
			ownID := it.ID != ""
			if !ownID {
				it.ID = fmt.Sprintf("toast-%d", seq)
			}
			it.Count = max(1, it.Count)
			dur := it.Duration
			if dur == 0 {
				dur = toastDefaultDuration(it.Level, time.Duration(durAtom.Load()))
			}
			e := toastEntry{
				seq: seq, rev: seq, item: it, active: true,
				timestamp: clk.Now(), expires: timer.read() + dur, sticky: dur < 0,
			}
			limit := int(histAtom.Load())
			update(func(s *toastStoreState) bool {
				e := e
				e.unread = !s.centerOpen
				s.push(e, ownID, limit)
				return true
			})
			return it.ID
		}
		pushLevel := func(level ToastLevel) func(title, msg string) string {
			return func(title, msg string) string { return push(ToastItem{Title: title, Message: msg, Level: level}) }
		}
		return ToastHandle{
			Push:         push,
			Show:         func(msg string) string { return push(ToastItem{Message: msg}) },
			Info:         pushLevel(ToastInfo),
			Success:      pushLevel(ToastSuccess),
			Warning:      pushLevel(ToastWarning),
			Error:        pushLevel(ToastError),
			Dismiss:      func(id string) { retire(func(e *toastEntry) bool { return e.has(id) }) },
			Clear:        func() { retire(func(*toastEntry) bool { return true }) },
			OpenCenter:   func() { openRecord("") },
			CloseCenter:  func() { setOpen(false, "") },
			ToggleCenter: func() { update(func(s *toastStoreState) bool { return s.setOpen(!s.centerOpen, "") }) },
			ClearHistory: func() {
				update(func(s *toastStoreState) bool {
					had := len(s.entries) > 0
					s.entries, s.selectedID = nil, ""
					return had
				})
			},
		}
	}, OnMount)

	var activeEntries []toastEntry
	for _, e := range state.entries {
		if e.active {
			activeEntries = append(activeEntries, e)
		}
	}
	stack := toastStack(toastStackProps{
		ToastProviderProps: p,
		entries:            activeEntries,
		covered:            state.centerOpen,
		clock:              timer,
		dismiss:            handle.Dismiss,
		open:               openRecord,
		expire: func(at time.Duration) {
			at = max(at, timer.read())
			retire(func(e *toastEntry) bool { return !e.sticky && e.expires <= at })
		},
	}).Key("__toast_viewport")

	// Build reactive history snapshot (newest first) for UseToastHistory / ToastTrigger.
	historyRecords := make([]ToastRecord, 0, len(state.entries))
	unread := 0
	highestLevel := ToastInfo
	var issues []ToastRecord
	for i := len(state.entries) - 1; i >= 0; i-- {
		e := state.entries[i]
		historyRecords = append(historyRecords, ToastRecord{
			Item:      e.item,
			Timestamp: e.timestamp,
			Active:    e.active,
			Unread:    e.unread,
		})
		if e.item.Level == ToastError || e.item.Level == ToastWarning {
			issues = append(issues, historyRecords[len(historyRecords)-1])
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

	// Render slide-over Notification Center Drawer for reviewing past & long notifications.
	drawerSize := min(max(46, win.W*45/100), 62)
	if win.W > 0 {
		drawerSize = min(drawerSize, win.W)
	}
	centerTitle, shown := words.Notifications, historyRecords
	var centerFooter, centerBar Node
	if len(historyRecords) > 0 {
		centerTitle = fmt.Sprintf("%s (%d)", words.Notifications, len(historyRecords))
		centerFooter = toastCenterFooter(toastCenterFooterProps{onClear: handle.ClearHistory})
		active, role := "all", RoleDefault
		if errorsOnly && len(issues) > 0 {
			active, role, shown = "issues", RoleDanger, issues
		}
		centerBar = Tabs(TabsProps{
			ID: "toast-filter", ActiveID: &active, Role: role, plain: true, Style: NewStyle().WithMargin(TRBL(0, 0, 1, 0)).Shrink(0),
			Items: []TabItem{
				{ID: "all", Label: fmt.Sprintf("%s (%d)", words.All, len(historyRecords))},
				{ID: "issues", Label: fmt.Sprintf("%s (%d)", words.Issues, len(issues)), Disabled: len(issues) == 0},
			},
			OnChange: func(id string) { setErrorsOnly(id == "issues") },
		})
	}

	centerDrawer := Drawer(DrawerProps{
		ID:      "toast-center",
		Open:    state.centerOpen,
		Side:    DrawerRight,
		Size:    drawerSize,
		Title:   centerTitle,
		Footer:  centerFooter,
		OnClose: handle.CloseCenter,
		bar:     centerBar,
	}, toastCenterList(toastCenterListProps{
		records:    shown,
		width:      drawerSize - 2*th.Density.padding() - 4, // The frame, the scrollbar and a column before it take one each.
		open:       state.centerOpen,
		selectedID: state.selectedID,
		variant:    p.Variant,
		onRemove:   removeRecord,
	})).Key("__toast_center")

	children := make([]Node, 0, len(c.Children())+2)
	children = append(children, c.Children()...)
	children = append(children, stack, centerDrawer)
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

var commandPaletteComp = Component(func(c *Ctx, p CommandPaletteProps) Node {
	fb := useFilterBar(c, filterBarOpts{
		ID: suffixID(p.ID, "search"), Interactive: true, AlwaysOpen: true, Disabled: !p.Open,
		Query: p.Query, OnChange: p.OnQueryChange,
	})
	UseLayoutEffect(c, func() Cleanup {
		if !p.Open && p.Query == nil {
			fb.close(true, false)
		}
		return nil
	}, p.Open)

	th := UseTheme(c)
	words := UseWords(c)
	win := UseWindowSize(c)

	cmds := UseMemo(c, func() []CommandItem {
		cmds := slices.Clone(p.Commands)
		for i := range cmds {
			cmd := &cmds[i]
			cmd.Title, cmd.Category, cmd.Description = StripANSI(cmd.Title), StripANSI(cmd.Category), StripANSI(cmd.Description)
		}
		return cmds
	}, p.Commands)
	query := fb.match
	if p.DisableClientFilter {
		query = ""
	}
	matches := UseMemo(c, func() []rankedMatch {
		if !p.Open {
			return nil
		}
		return rankMatches(len(cmds), query, func(i int) rankedText {
			cmd := &cmds[i]
			return rankedText{cmd.Title, cmd.Category, cmd.Description, cmd.Keywords}
		})
	}, p.Open, cmds, query)

	runCmd := func(idx int) {
		// A command with nothing to run stays in the palette rather than closing it for no effect.
		if idx < 0 || idx >= len(matches) {
			return
		}
		cmd := cmds[matches[idx].index]
		if cmd.Disabled || !cmd.hasHandler() {
			return
		}
		if p.OnClose != nil {
			p.OnClose()
		}
		cmd.invoke(nil)
	}

	// Reserve the frame, bottom breathing room, and input before sizing the result window.
	// Space short lists out only if the full window will remain visible.
	top, bot, gap, padY := max(1, win.H/7), 0, 1, 0
	if win.H >= 14 {
		bot = max(2, top/2)
	}
	if win.H >= 18 {
		padY = 1
	}
	if win.H < 10 {
		top, bot, gap = 0, 0, 0
	}
	available := max(1, win.H-top-bot-2-2*padY-1-gap)
	anyDesc := false
	for _, m := range matches {
		if cmds[m.index].Description != "" {
			anyDesc = true
			break
		}
	}
	rowCap := 10
	if p.MaxRows > 0 {
		rowCap = p.MaxRows
	}
	maxList := min(rowCap, available)
	if anyDesc && available >= 2 {
		maxList = min(rowCap, max(1, available/2))
	}

	// The window is over display lines: one per command, plus in the grouped layout one per category
	// heading while the commands show in caller order.
	grouped := p.Layout == PaletteGrouped
	searching := fb.match != ""
	type paletteLine struct {
		heading string
		spacer  bool
		idx     int
	}
	if grouped {
		if p.MaxRows <= 0 {
			rowCap = 14
		}
		maxList = min(rowCap, available)
	}
	lines := make([]paletteLine, 0, len(matches)+12)
	last := ""
	for i, m := range matches {
		if category := cmds[m.index].Category; grouped && !searching && category != last {
			last = category
			if last != "" {
				if len(lines) > 0 {
					lines = append(lines, paletteLine{spacer: true, idx: -2})
				}
				lines = append(lines, paletteLine{heading: last, idx: -1})
			}
		}
		lines = append(lines, paletteLine{idx: i})
	}
	rowGap := 0
	if th.Density != DensityCompact && !grouped {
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
	pos := UseRef(c, startPos(false, 0, fb.match))
	view := useRowWindow(c, rowWindowOpts{
		scrollerOpts: scrollerOpts{pos: pos, at: pos.Current, total: len(lines), page: maxList},
		key:          fb.match, ranked: true,
		item: func(row int) int {
			if lines[row].idx < 0 {
				return -1
			}
			return matches[lines[row].idx].index
		},
		row: func(item int) int {
			return slices.IndexFunc(lines, func(line paletteLine) bool {
				return !p.DisableClientFilter && line.idx >= 0 && matches[line.idx].index == item
			})
		},
		disabled: func(row int) bool { return lines[row].idx < 0 || cmds[matches[lines[row].idx].index].Disabled },
		reveal: func(top, row int) int {
			// Never waste the top row of the scrolled viewport on an inter-group spacer.
			if lines[top].spacer && row > top {
				top++
			}
			// Keep the heading of the first visible command in view while the selection still fits under it.
			if top > 0 && lines[top].idx >= 0 && lines[top-1].idx == -1 && row < top+maxList-1 {
				top--
			}
			return top
		},
	})
	start, end, selIdx := view.top, view.end, -1
	if view.selected >= 0 {
		selIdx = lines[view.selected].idx
	}

	level, open, _ := useOverlay(c, p.Open, false, fb.escape(p.OnClose))
	if !open {
		return nil
	}

	placeholder := p.Placeholder
	if placeholder == "" {
		placeholder = words.TypeCommand
	}
	prefix := "/"
	if p.HidePrefix {
		prefix = ""
	}
	rad := p.Rounded
	if rad == RadiusAuto {
		rad = RadiusLG
	}
	var loadingNode Node
	if p.Loading {
		loadingNode = Spinner(SpinnerProps{Kind: SpinnerDot, Role: RolePrimary})
	}
	searchRow := fb.render(th, filterBarView{
		Placeholder: placeholder,
		Trailing:    loadingNode,
		Field:       &InputProps{Prefix: prefix, Rounded: p.Rounded, Style: NewStyle().Flex(1)},
		OnNavKey: func(ev *KeyEvent) { // Home and End are the caret's.
			view.nav(ev, navKey(ev, len(lines), maxList, false))
			ev.consume()
		},
		OnSubmit: func(string) { runCmd(selIdx) },
	})

	w := p.Width
	if w <= 0 {
		w = min(max(32, win.W-6), 56)
	}
	w = min(w, win.W)

	listNodes := make([]Node, 0, max(1, end-start))
	if len(matches) == 0 {
		emptyMsg := words.NoCommands
		if p.Empty != "" {
			emptyMsg = p.Empty
		}
		if p.Loading {
			emptyMsg = words.Loading
		}
		listNodes = append(listNodes, Text(emptyMsg, NewStyle().FGColor(th.FGSecondary).Pad(XY(1, 0))))
	}
	// Titles share one column in the grouped layout, so the descriptions line up beside them.
	titleW := 0
	for _, line := range lines[start:end] {
		if line.idx >= 0 {
			titleW = max(titleW, StringWidth(cmds[matches[line.idx].index].Title))
		}
	}
	titleW = max(1, min(titleW, max(12, (w-8)*2/5)))
	commandRow := func(at, idx int) Node {
		m := matches[idx]
		cmd := cmds[m.index]
		isSel := idx == selIdx
		bg, fg, descFG, keyFG := NoColor, th.FG, th.FGSecondary, th.FGSecondary
		badgeBG, badgeFG := th.BGSecondary, th.Primary
		keyStyle, cursor := NewStyle(), MouseShapePointer
		if !grouped {
			keyStyle = keyStyle.BGColor(th.BGInset).Bold()
		}
		switch {
		case cmd.Disabled:
			fg, descFG, badgeBG, badgeFG = th.disabledInk(), th.disabledInk(), th.BGInset, th.disabledInk()
			cursor = MouseShapeAuto
		case isSel:
			bg, fg, keyFG, badgeBG, badgeFG = th.FGHighlightBG, th.FGHighlight, th.FGHighlight, th.BGInset, th.FGHighlight
			if !grouped {
				keyFG, keyStyle = contrastInk(th.Primary), keyStyle.BGColor(th.Primary)
			}
		}
		titleSt, mark := NewStyle().FGColor(fg), " "
		if isSel {
			titleSt, mark = titleSt.Bold(), "▎"
		}
		title := styleRuneIndices(cmd.Title, m.positions, th.matchStyle(false), titleSt)

		height, gap := 1, 1
		var cells []Node
		if grouped {
			gap = 2
			cells = []Node{
				RichText(Props{Style: NewStyle().W(Cells(titleW)).WrapMode(WrapTruncate).Shrink(0)}, title...),
				Text(cmd.Description, NewStyle().Grow(1).MinW(Cells(0)).FGColor(descFG).WrapMode(WrapTruncate)),
			}
			if searching && cmd.Category != "" {
				cells = append(cells, Text(cmd.Category, NewStyle().FGColor(Mix(th.FGSecondary, th.BG, .35)).WrapMode(WrapNone).Shrink(0)))
			}
		} else {
			if cmd.Category != "" {
				title = append([]Span{S(cmd.Category+": ", NewStyle().FGColor(th.FGSecondary))}, title...)
			}
			if cmd.Description != "" && available >= 2 {
				height = 2
			} else if cmd.Description != "" {
				title = append(title, S(" · "+cmd.Description, NewStyle().FGColor(descFG)))
			}
			cells = []Node{RichText(Props{Style: NewStyle().Grow(1).WrapMode(WrapTruncate)}, title...)}
		}
		if cmd.Badge != "" {
			cells = append(cells, Text(" "+cmd.Badge+" ", NewStyle().FGColor(badgeFG).BGColor(badgeBG).WrapMode(WrapNone).Shrink(0)))
		}
		if key := cmd.shortcutLabel(); key != "" {
			if !grouped {
				key = " " + key + " "
			}
			cells = append(cells, Text(key, keyStyle.FGColor(keyFG).WrapMode(WrapNone).Shrink(0)))
		}
		if height == 2 {
			cells = []Node{Col(Props{Style: NewStyle().Flex(1).Clip()},
				Row(Props{Style: NewStyle().W(Pct(100)).H(Cells(1)).GapAll(gap).Shrink(0)}, cells...),
				Text(cmd.Description, NewStyle().W(Pct(100)).H(Cells(1)).FGColor(descFG).WrapMode(WrapTruncate).Shrink(0)),
			)}
			mark += "\n" + mark
		}
		itemKey := "cmd-" + cmd.ID
		if cmd.ID == "" {
			itemKey = fmt.Sprintf("cmd-%d", idx)
		}
		return Row(Props{
			Style: NewStyle().W(Pct(100)).H(Cells(height)).Pad(TRBL(0, 1, 0, 0)).GapAll(gap).BGColor(bg).CursorShape(cursor).Shrink(0),
			OnMouseEnter: func(*MouseEvent) {
				if !cmd.Disabled {
					view.point(at)
				}
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				runCmd(idx)
			},
		}, Text(mark, NewStyle().FGColor(th.Primary).Shrink(0).Decorative()), Fragment(cells...)).Key(itemKey)
	}
	for at := start; at < end; at++ {
		switch line := lines[at]; {
		case line.idx >= 0:
			listNodes = append(listNodes, commandRow(at, line.idx))
		case !line.spacer:
			listNodes = append(listNodes, Text(line.heading,
				NewStyle().W(Pct(100)).H(Cells(1)).FGColor(th.FGSecondary).Bold().Pad(TRBL(0, 1, 0, 3)).WrapMode(WrapTruncate).Shrink(0)).Key(fmt.Sprintf("head-%d-%s", at, line.heading)))
		case at > start:
			listNodes = append(listNodes, Box(Props{Style: NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0)}).Key(fmt.Sprintf("gap-%d", at)))
		}
	}

	cardStyle := NewStyle().W(Cells(w)).Col().Pad(XY(2, padY)).GapAll(gap).Clip()
	cardStyle.surfaceFloats = true
	paletteCard := Surface(SurfaceProps{
		ID:        p.ID,
		Elevation: 4,
		Opaque:    !p.Glass,
		Glass:     p.Glass,
		Shadow:    true,
		Rounded:   rad,
		Style:     cardStyle,
		OnClick:   stopClick,
	},
		searchRow,
		Col(Props{Style: NewStyle().W(Pct(100)).GapAll(rowGap), OnWheel: wheelRows(view.moveBy)}, listNodes...),
	)

	return modalPortal(level, true, Style{
		Width:          Pct(100),
		Height:         Pct(100),
		Padding:        TRBL(top, 0, 0, 0),
		BG:             th.Backdrop,
		JustifyContent: JustifyStart,
		AlignItems:     AlignCenter,
	}, p.OnClose, paletteCard)
})
