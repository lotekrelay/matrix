package matrix

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

var nextNodeID atomic.Uint64

type nodeKind uint8

const (
	kindBox nodeKind = iota
	kindText
	kindPixels
)

type eventHandlers struct {
	OnClick            func(*MouseEvent)
	OnClickCapture     func(*MouseEvent)
	OnMouseDown        func(*MouseEvent)
	OnMouseDownCapture func(*MouseEvent)
	OnMouseUp          func(*MouseEvent)
	OnMouseUpCapture   func(*MouseEvent)
	OnMouseMove        func(*MouseEvent)
	OnMouseMoveCapture func(*MouseEvent)
	OnMouseEnter       func(*MouseEvent)
	OnMouseLeave       func(*MouseEvent)
	OnWheel            func(*MouseEvent)
	OnWheelCapture     func(*MouseEvent)
	OnKeyDown          func(*KeyEvent)
	OnKeyDownCapture   func(*KeyEvent)
	OnKeyUp            func(*KeyEvent)
	OnKeyUpCapture     func(*KeyEvent)
	OnFocus            func(*FocusEvent)
	OnFocusCapture     func(*FocusEvent)
	OnBlur             func(*FocusEvent)
	OnBlurCapture      func(*FocusEvent)
	OnPaste            func(*PasteEvent)
	OnPasteCapture     func(*PasteEvent)
	OnScroll           func(ScrollOffset)
}

type layoutObserver struct {
	id uint64
	fn func(Rect)
}

// HostNode is a read-only handle to a mounted host element's computed layout geometry,
// scroll metrics, and truncation state (obtained via [Props.Ref] or synthetic event Target fields).
// All UI mutations must flow through React VDOM state updates — HostNode exposes no imperative mutation methods.
type HostNode struct {
	id               uint64
	kind             nodeKind
	tag              string
	style            Style
	theme            Theme
	text             string
	spans            []Span
	spanWidth        int
	singleLineSpans  bool
	tooltip          string
	scrollX          int
	scrollY          int
	controlledScroll bool
	handlers         eventHandlers
	cursor           Cursor

	// Declarative Pixels[D] state
	pixelsMode  GraphicsMode
	pixelsData  any
	pixelsDraw  func(fb *Framebuffer, data any)
	pixelsFB    *Framebuffer
	pixelsHash  uint64
	pixelsBG    Color
	pixelsDirty bool

	focusID       string
	focusable     bool
	autoFocus     bool
	focusTabIndex int
	focusTrap     bool

	parent   *HostNode
	children []*HostNode
	tree     *hostTree

	rect        Rect
	contentRect Rect
	clipRect    Rect
	contentW    int
	contentH    int
	truncated   bool

	onLayout   func(Rect)
	obsMu      sync.Mutex
	obsSeq     uint64
	layoutObs  []layoutObserver
	lastSent   Rect
	hasSentRec bool

	dirty           bool
	paintDirty      bool
	lastAvailW      int
	lastAvailH      int
	lastX           int
	lastY           int
	lastClip        Rect
	lastScrollX     int
	lastScrollY     int
	stickyOffX      int
	stickyOffY      int
	wasScrollport   bool
	childOverflow   bool
	layoutGen       uint64
	pendingOnLayout []*HostNode
	intrinsicValid  bool
	measureN        uint8
	measureNext     uint8
	measureCache    [measureCacheSize]measureEntry
	// The widest unbreakable run of the text, kept until the text or wrap mode changes.
	minWordText     string
	minWordWidth    int
	minWordChars    bool
	minWordKnown    bool
	measureSpill    []measureEntry
	measureSpillGen uint64

	layerBuf             *Buffer
	layerW               int
	layerH               int
	layerBaseBG, layerFG Color
	layerCursor          cursorState
	lastCompositeBuf     *Buffer
	lastOverlayRects     []Rect

	paintPending bool
	paintState   paintState
	paintedRect  Rect
	paintedOwn   Rect
	paintOrphans []Rect
	frame        *paintFrame

	tabSource   string
	tabExpanded string
}

// ID returns the element's [Props.ID], or "" if unset or nil.
func (n *HostNode) ID() string {
	if n == nil {
		return ""
	}
	return n.focusID
}

// Tag returns the host element tag ("Box", "Row", "Col", "Grid", "Text", "RichText", "Pixels", "Viewport", "Portal").
func (n *HostNode) Tag() string {
	if n == nil {
		return ""
	}
	return n.tag
}

// Bounds returns the node's computed border-box [Rect] in terminal cell coordinates.
func (n *HostNode) Bounds() Rect {
	if n == nil {
		return Rect{}
	}
	return n.rect
}

// ContentRect returns the node's inner content [Rect] (inside borders, morphonic ring, and padding).
func (n *HostNode) ContentRect() Rect {
	if n == nil {
		return Rect{}
	}
	return n.contentRect
}

// ClipRect returns the visible intersection of [HostNode.Bounds] with enclosing overflow clip containers.
func (n *HostNode) ClipRect() Rect {
	if n == nil {
		return Rect{}
	}
	return n.clipRect
}

// ScrollOffset returns the horizontal and vertical scroll offsets applied to the node's children.
func (n *HostNode) ScrollOffset() (scrollX, scrollY int) {
	if n == nil {
		return 0, 0
	}
	return n.scrollX, n.scrollY
}

// ScrollBounds returns the maximum scrollable horizontal and vertical offsets (`ContentSize - ContentRect`).
func (n *HostNode) ScrollBounds() (maxX, maxY int) {
	if n == nil {
		return 0, 0
	}
	return max(0, n.contentW-n.contentRect.W), max(0, n.contentH-n.contentRect.H)
}

// Truncated reports whether a text node's content was clipped horizontally or vertically during paint.
func (n *HostNode) Truncated() bool {
	if n == nil {
		return false
	}
	return n.truncated
}

// Parent returns the enclosing host node in the retained layout tree, or nil at a tree root.
func (n *HostNode) Parent() *HostNode {
	if n == nil {
		return nil
	}
	return n.parent
}

func (n *HostNode) observeLayout(fn func(Rect)) Cleanup {
	if n == nil || fn == nil {
		return func() {}
	}
	n.obsMu.Lock()
	n.obsSeq++
	id := n.obsSeq
	n.layoutObs = append(n.layoutObs, layoutObserver{id: id, fn: fn})
	cur := n.rect
	ready := !n.dirty && (!cur.Empty() || n.hasSentRec)
	n.obsMu.Unlock()
	if ready {
		fn(cur)
	}
	return func() {
		n.obsMu.Lock()
		for i := range n.layoutObs {
			if n.layoutObs[i].id == id {
				n.layoutObs = slices.Delete(n.layoutObs, i, i+1)
				break
			}
		}
		n.obsMu.Unlock()
	}
}

func (n *HostNode) hasLayoutListeners() bool {
	if n.onLayout != nil {
		return true
	}
	n.obsMu.Lock()
	has := len(n.layoutObs) > 0
	n.obsMu.Unlock()
	return has
}

func (n *HostNode) fireLayoutObservers() {
	r := n.rect
	if n.onLayout != nil {
		n.onLayout(r)
	}
	n.obsMu.Lock()
	n.hasSentRec = true
	n.lastSent = r
	if len(n.layoutObs) == 0 {
		n.obsMu.Unlock()
		return
	}
	fns := make([]func(Rect), len(n.layoutObs))
	for i, o := range n.layoutObs {
		fns[i] = o.fn
	}
	n.obsMu.Unlock()
	for _, fn := range fns {
		fn(r)
	}
}

const measureCacheSize = 4

type measureEntry struct {
	lo, hi   int32
	maxH     int32
	w, h     int32
	exactW   bool
	dependsH bool
}

const textTabWidth = 4

func (n *HostNode) displayText() string {
	if strings.IndexByte(n.text, '\t') < 0 {
		return n.text
	}
	if n.tabSource != n.text || n.tabExpanded == "" {
		n.tabSource = n.text
		n.tabExpanded = ExpandTabs(n.text, textTabWidth)
	}
	return n.tabExpanded
}

// An unwrapped row can be measured and painted directly from its spans.
// Measure each span separately since graphemes cannot span style boundaries.
func (p *hostTextPayload) unwrappedSpanWidth() (int, bool) {
	if len(p.spans) == 0 || p.props.Style.TextWrap != WrapNone || strings.ContainsAny(p.text, "\t\r\n") {
		return 0, false
	}
	width := 0
	for i := range p.spans {
		width += StringWidth(p.spans[i].Text)
	}
	return width, true
}

func newHostNode(kind nodeKind, tag string) *HostNode {
	return &HostNode{
		id:           nextNodeID.Add(1),
		kind:         kind,
		tag:          tag,
		theme:        DefaultDarkTheme(),
		dirty:        true,
		paintDirty:   true,
		paintPending: true,
		paintState:   paintFresh,
	}
}

func (n *HostNode) markDirty() {
	n.markPaintChanged()
	n.markChildrenDirty()
}

func (n *HostNode) invalidatePaint() {
	n.markPaintChanged()
	for cur := n; cur != nil; cur = cur.parent {
		cur.paintDirty = true
		cur.paintPending = true
	}
}

func (n *HostNode) markChildrenDirty() {
	for cur := n; cur != nil; cur = cur.parent {
		cur.dirty = true
		cur.paintDirty = true
		cur.paintPending = true
		cur.intrinsicValid = false
	}
}

func (n *HostNode) markLayoutOnlyDirty() {
	n.dirty = true
	n.paintPending = true
	n.intrinsicValid = false
	n.parent.markChildrenDirty()
}

func (n *HostNode) appendChild(child *HostNode) {
	if child == nil {
		return
	}
	if child.parent != nil {
		child.parent.removeChild(child)
	}
	child.parent = n
	n.children = append(n.children, child)
	n.markChildrenDirty()
}

func (n *HostNode) removeChild(child *HostNode) {
	for i, c := range n.children {
		if c == child {
			copy(n.children[i:], n.children[i+1:])
			n.children[len(n.children)-1] = nil
			n.children = n.children[:len(n.children)-1]
			child.parent = nil
			child.releaseSticky()
			n.forgetPainted(child)
			n.markChildrenDirty()
			return
		}
	}
}

func (n *HostNode) releaseSticky() {
	if n.stickyOffX != 0 || n.stickyOffY != 0 {
		n.dirty = true
	}
}

func (n *HostNode) setChildren(children []*HostNode) bool {
	if slices.Contains(children, nil) {
		filtered := make([]*HostNode, 0, len(children))
		for _, ch := range children {
			if ch != nil {
				filtered = append(filtered, ch)
			}
		}
		children = filtered
	}
	if slices.Equal(n.children, children) {
		return false
	}
	reordered := false
	next := 0
	for _, ch := range children {
		if ch.parent != n {
			continue
		}
		for next < len(n.children) && n.children[next] != ch {
			next++
		}
		if next == len(n.children) {
			reordered = true
			break
		}
		next++
	}
	for _, old := range n.children {
		if old.parent == n {
			old.parent = nil
		}
	}
	for _, ch := range children {
		ch.parent = n
	}
	for _, old := range n.children {
		if old.parent != n {
			old.releaseSticky()
			n.forgetPainted(old)
		}
	}
	prev := len(n.children)
	n.children = append(n.children[:0], children...)
	if kept := len(n.children); kept < prev {
		clear(n.children[kept:prev])
	}
	if reordered {
		n.markPaintChanged()
	}
	n.markChildrenDirty()
	return true
}

func orderPortals(dst, portals []*HostNode) []*HostNode {
	for _, p := range portals {
		if p != nil {
			dst = append(dst, p)
		}
	}
	slices.SortStableFunc(dst, func(a, b *HostNode) int {
		return cmp.Compare(a.style.ZIndex, b.style.ZIndex)
	})
	return dst
}

type hostTree struct {
	Root    *HostNode
	Portals []*HostNode
	Windows []WindowProps

	layoutNotify        []*HostNode
	focusTargetsChanged bool
	autoFocusPending    []string
}

func newHostTree() *hostTree {
	h := &hostTree{}
	root := newHostNode(kindBox, "Viewport")
	root.style.FlexDirection = FlexColumn
	root.tree = h
	h.Root = root
	return h
}

func applyCommonProps(n *HostNode, prev *Props, p *Props, th Theme) {
	n.style = p.Style
	n.theme = th
	n.controlledScroll = p.Scroll != nil
	if p.Scroll != nil {
		n.scrollX, n.scrollY = p.Scroll.X, p.Scroll.Y
	} else if prev == nil {
		n.scrollX, n.scrollY = p.DefaultScroll.X, p.DefaultScroll.Y
	}
	n.handlers = p.eventHandlers()
	n.cursor = p.Cursor
	n.tooltip = p.Tooltip
	n.focusID = p.ID
	n.focusable = p.Focusable
	n.autoFocus = p.AutoFocus
	n.focusTabIndex = p.TabIndex
	n.focusTrap = p.FocusTrap
	n.onLayout = p.OnLayout
	if p.AutoFocus && p.ID != "" && (prev == nil || !prev.AutoFocus) && n.tree != nil {
		n.tree.autoFocusPending = append(n.tree.autoFocusPending, p.ID)
	}
}

func applyPortalProps(n *HostNode, p PortalProps) {
	n.style.ZIndex = p.ZIndex
	n.style.PointerEvents = PointerNone
	n.focusTrap = p.FocusTrap
}

func (h *hostTree) createBox(tag string, props Props, th Theme) *HostNode {
	n := newHostNode(kindBox, tag)
	n.tree = h
	applyCommonProps(n, nil, &props, th)
	if n.focusable || n.focusID != "" {
		h.focusTargetsChanged = true
	}
	return n
}

func (h *hostTree) createText(tag string, payload hostTextPayload, th Theme) *HostNode {
	n := newHostNode(kindText, tag)
	n.tree = h
	n.text = payload.text
	n.spans = payload.spans
	n.spanWidth, n.singleLineSpans = payload.unwrappedSpanWidth()
	applyCommonProps(n, nil, &payload.props, th)
	if n.focusable || n.focusID != "" {
		h.focusTargetsChanged = true
	}
	return n
}

func (h *hostTree) createPixels(tag string, payload hostPixelsPayload, th Theme) *HostNode {
	n := newHostNode(kindPixels, tag)
	n.tree = h
	n.pixelsMode = payload.mode
	n.pixelsData = payload.data
	n.pixelsDraw = payload.draw
	n.pixelsDirty = true
	applyCommonProps(n, nil, &payload.props, th)
	if n.focusable || n.focusID != "" {
		h.focusTargetsChanged = true
	}
	return n
}

func (h *hostTree) syncChildren(parent *HostNode, children []*HostNode) bool {
	changed := parent.setChildren(children)
	h.focusTargetsChanged = h.focusTargetsChanged || changed
	return changed
}

func (h *hostTree) takeFocusTargetsChanged() bool {
	changed := h.focusTargetsChanged
	h.focusTargetsChanged = false
	return changed
}

func (h *hostTree) takeAutoFocusIDs() []string {
	if len(h.autoFocusPending) == 0 {
		return nil
	}
	out := slices.Clone(h.autoFocusPending)
	h.autoFocusPending = h.autoFocusPending[:0]
	return out
}

func (h *hostTree) commitProps(n *HostNode, prev, next *Props, th Theme, flags fiberFlags, notify, contentResized bool) {
	if flags&flagUpdate == 0 {
		if flags&flagCallbacks != 0 {
			n.handlers = next.eventHandlers()
			n.onLayout = next.OnLayout
			if next.OnLayout != nil && notify {
				h.layoutNotify = append(h.layoutNotify, n)
			}
		}
		return
	}
	h.focusTargetsChanged = h.focusTargetsChanged || n.focusID != next.ID || n.focusable != next.Focusable ||
		n.focusTrap != next.FocusTrap || n.focusTabIndex != next.TabIndex
	layout := contentResized || prev == nil || !sameScroll(prev.Scroll, next.Scroll) || !n.style.sameGeometry(&next.Style) ||
		n.style.borderInsets() != next.Style.borderInsets() || n.style.Shadow != next.Style.Shadow ||
		n.style.Layer != next.Style.Layer || n.style.Morph != next.Style.Morph
	move := layout && prev != nil && n.theme == th && n.style.Layer && next.Style.Layer &&
		n.kind == kindBox && hostPropsOnlyPositionChanged(prev, next)
	applyCommonProps(n, prev, next, th)
	switch {
	case move:
		n.markLayoutOnlyDirty()
	case layout:
		n.markDirty()
	default:
		n.invalidatePaint()
		if notify && n.onLayout != nil {
			h.layoutNotify = append(h.layoutNotify, n)
		}
	}
}

func (h *hostTree) commitTextUpdate(n *HostNode, prev, next *hostTextPayload, th Theme, flags fiberFlags, notify bool) {
	var before *Props
	if prev != nil {
		before = &prev.props
	}
	resized := n.text != next.text || len(n.spans) != len(next.spans)
	// Replacing a single-line label with one of the same cell width
	// preserves all its measurements, including cached shrink constraints.
	if resized && len(n.spans) == 0 && len(next.spans) == 0 && (n.style.TextWrap == WrapNone || n.style.TextWrap == WrapTruncate) {
		if old, ok := narrowWidth(n.text); ok {
			width, simple := narrowWidth(next.text)
			resized = !simple || width != old
		}
	}
	width, singleLine := next.unwrappedSpanWidth()
	if singleLine && n.singleLineSpans {
		resized = width != n.spanWidth
	} else if !resized && flags&flagUpdate != 0 {
		for i, span := range next.spans {
			if span.Text != n.spans[i].Text {
				resized = true
				break
			}
		}
	}
	n.text, n.spans = next.text, next.spans
	n.spanWidth, n.singleLineSpans = width, singleLine
	h.commitProps(n, before, &next.props, th, flags, notify, resized)
}

func (h *hostTree) commitPixelsUpdate(n *HostNode, prev, next *hostPixelsPayload, th Theme, flags fiberFlags, notify bool) {
	var before *Props
	if prev != nil {
		before = &prev.props
	}
	n.pixelsDraw, n.pixelsMode, n.pixelsData = next.draw, next.mode, next.data
	n.pixelsDirty = n.pixelsDirty || flags&flagRaster != 0 || (next.draw == nil && n.theme != th)
	h.commitProps(n, before, &next.props, th, flags, notify, false)
}

func (h *hostTree) resetAfterCommit() {
	for _, n := range h.layoutNotify {
		if !n.dirty {
			n.fireLayoutObservers()
		}
	}
	clear(h.layoutNotify)
	h.layoutNotify = h.layoutNotify[:0]
}

func (h *hostTree) createPortal(props PortalProps) *HostNode {
	n := newHostNode(kindBox, "Portal")
	n.tree = h
	applyPortalProps(n, props)
	return n
}

func (h *hostTree) updatePortal(node *HostNode, props PortalProps) {
	applyPortalProps(node, props)
	node.markDirty()
}

func (h *hostTree) setPortals(portals []*HostNode) {
	if !slices.Equal(h.Portals, portals) {
		h.Portals = slices.Clone(portals)
		h.focusTargetsChanged = true
	}
}

func (h *hostTree) setWindows(windows []WindowProps) {
	h.Windows = append(h.Windows[:0], windows...)
}
