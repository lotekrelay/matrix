package matrix

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// HostNode is a read-only handle to a mounted host element's computed layout geometry,
// scroll metrics, and truncation state (obtained via [Props.Ref] or synthetic event Target fields).
// All UI mutations flow through VDOM state updates; HostNode exposes no mutation methods.
type HostNode struct {
	id              uint64
	kind            nodeKind
	tag             string
	style           Style
	theme           *Theme // Shared by the nodes of one theme, never nil.
	text            string
	spans           []Span
	spanWidth       int
	singleLineSpans bool
	levels          []uint8
	goesOn          bool
	lead            string
	scrollX         int
	scrollY         int
	props           *Props // The committed element's props, never nil.
	inert           bool   // The [Portal] is there to be seen only.

	// Declarative Pixels[D] state.

	pixelsMode   GraphicsMode
	pixelsData   any
	pixelsDraw   func(fb *Framebuffer, data any)
	pixelsFB     *Framebuffer
	pixelsHash   uint64
	pixelsOpaque bool
	pixelsStatic bool
	pixelsBG     Color
	pixelsDirty  bool

	parent   *HostNode
	children []*HostNode

	rect        Rect
	contentRect Rect
	clipRect    Rect
	contentW    int
	contentH    int
	truncated   bool

	obsMu      sync.Mutex
	layoutObs  subList[func(Rect)]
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
	measureCacheState
	// The widest unbreakable run of the text, kept until the text or wrap mode changes.
	minWordText  string
	minWordWidth int
	minWordChars bool
	minWordKnown bool

	layer                *layerCache // What painting this node as a layer did.
	layerBuf             *Buffer     // The rest is the picture of a root under its overlays.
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
	return n.props.ID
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

// ScrollBounds returns the maximum scrollable horizontal and vertical offsets (content size minus content rect).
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

var nextNodeID atomic.Uint64

type nodeKind uint8

const (
	kindBox nodeKind = iota
	kindText
	kindPixels
)

func (n *HostNode) observeLayout(fn func(Rect)) Cleanup {
	if n == nil || fn == nil {
		return func() {}
	}
	unsub := subscribeLocked(&n.obsMu, &n.layoutObs, fn)
	if !n.dirty && (!n.rect.Empty() || n.hasSentRec) {
		fn(n.rect)
	}
	return unsub
}

func (n *HostNode) hasLayoutListeners() bool {
	if n.props.OnLayout != nil {
		return true
	}
	n.obsMu.Lock()
	has := n.layoutObs.len() > 0
	n.obsMu.Unlock()
	return has
}

func (n *HostNode) fireLayoutObservers() {
	r := n.rect
	if n.props.OnLayout != nil {
		n.props.OnLayout(r)
	}
	n.hasSentRec = true
	n.obsMu.Lock()
	fns := n.layoutObs.snapshot(nil)
	n.obsMu.Unlock()
	for _, fn := range fns {
		fn(r)
	}
}

const measureCacheSize = 4

type measureCacheState struct {
	intrinsicValid  bool
	measureN        uint8
	measureNext     uint8
	measureCache    [measureCacheSize]measureEntry
	measureSpill    []measureEntry
	measureSpillGen uint64
	collapse        collapseState
}

// collapseState is what is known of [HostNode.canCollapse].
type collapseState uint8

const (
	collapseUnknown collapseState = iota
	collapseNever
	collapsePossible
)

type measureEntry struct {
	lo, hi   int32
	maxH     int32
	w, h     int32
	mode     measureMode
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

// textLines returns the lines of a text node wrapped to its width, however many of them there is room for.
func (n *HostNode) textLines() []textLine {
	spans := n.spans
	if len(spans) == 0 {
		spans = []Span{{Text: n.text}}
	}
	lines := wrapSpans(spans, n.style.Direction, n.contentRect.W, n.style.TextWrap, true)
	if len(n.levels) > 0 && len(lines) == 1 {
		lines[0].setLevels(n.levels)
	}
	return lines
}

// An unwrapped row can be measured and painted directly from its spans.
// Measure each span separately since graphemes cannot span style boundaries.
func (p *hostTextPayload) unwrappedSpanWidth() (int, bool) {
	if len(p.spans) == 0 {
		return 0, false
	}
	if p.props.Style.TextWrap == WrapTruncate {
		width := 0
		for i := range p.spans {
			cells, ok := narrowWidth(p.spans[i].Text)
			if !ok {
				return 0, false
			}
			width += cells
		}
		return width, true
	}
	if p.props.Style.TextWrap != WrapNone || strings.ContainsAny(p.text, "\t\r\n") {
		return 0, false
	}
	width := 0
	for i := range p.spans {
		width += StringWidth(p.spans[i].Text)
	}
	return width, true
}

var noProps Props

func newHostNode(kind nodeKind, tag string) *HostNode {
	return &HostNode{
		id:           nextNodeID.Add(1),
		kind:         kind,
		tag:          tag,
		theme:        &defaultDarkThemeVal,
		props:        &noProps,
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
	h.Root = root
	return h
}

func applyCommonProps(n *HostNode, p *Props, th *Theme) {
	n.props, n.style, n.theme = p, p.Style, th
	if p.Scroll != nil {
		n.scrollX, n.scrollY = p.Scroll.X, p.Scroll.Y
	}
}

func applyPortalProps(n *HostNode, p PortalProps) {
	n.style.ZIndex = p.ZIndex
	n.style.PointerEvents = PointerNone
	n.props, n.inert = &Props{FocusTrap: p.FocusTrap}, p.inert
}

func (h *hostTree) initNode(kind nodeKind, tag string, props *Props, th *Theme) *HostNode {
	n := newHostNode(kind, tag)
	n.scrollX, n.scrollY = props.DefaultScroll.X, props.DefaultScroll.Y
	applyCommonProps(n, props, th)
	return n
}

func (h *hostTree) createBox(tag string, props *Props, th *Theme) *HostNode {
	return h.initNode(kindBox, tag, props, th)
}

func (h *hostTree) createText(tag string, payload *hostTextPayload, th *Theme) *HostNode {
	n := h.initNode(kindText, tag, &payload.props, th)
	n.text = StripANSI(payload.text)
	n.spans, n.levels, n.goesOn, n.lead = payload.spans, payload.levels, payload.goesOn, payload.lead
	n.spanWidth, n.singleLineSpans = payload.unwrappedSpanWidth()
	return n
}

func (h *hostTree) createPixels(tag string, payload *hostPixelsPayload, th *Theme) *HostNode {
	n := h.initNode(kindPixels, tag, &payload.props, th)
	n.pixelsMode = payload.mode
	n.pixelsData = payload.data
	n.pixelsDraw = payload.draw
	n.pixelsStatic = payload.static
	n.pixelsDirty = true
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
	out := slices.Clone(h.autoFocusPending)
	h.autoFocusPending = h.autoFocusPending[:0]
	return out
}

// requestAutoFocus has the element with the committed props p claim the focus.
func (h *hostTree) requestAutoFocus(p *Props) {
	if p.ID != "" {
		h.autoFocusPending = append(h.autoFocusPending, p.ID)
		h.focusTargetsChanged = true
	}
}

// commitProps makes next the props of n, whose node still holds those of the last commit.
func (h *hostTree) commitProps(n *HostNode, next *Props, th *Theme, flags fiberFlags, notify, contentResized bool) {
	prev := n.props
	if flags&flagUpdate == 0 {
		n.props = next
		if next.OnLayout != nil && notify {
			h.layoutNotify = append(h.layoutNotify, n)
		}
		return
	}
	h.focusTargetsChanged = h.focusTargetsChanged || prev.ID != next.ID || prev.Focusable != next.Focusable ||
		prev.FocusTrap != next.FocusTrap || prev.TabIndex != next.TabIndex
	if next.AutoFocus && !prev.AutoFocus {
		h.requestAutoFocus(next)
	}
	layout := contentResized || !sameScroll(prev.Scroll, next.Scroll) || !sameStyleGeometry(&n.style, &next.Style) ||
		n.style.borderInsets() != next.Style.borderInsets() || n.style.Shadow != next.Style.Shadow ||
		n.style.SurfaceShadow != next.Style.SurfaceShadow ||
		n.style.Layer != next.Style.Layer || n.style.Morph != next.Style.Morph
	move := layout && sameTheme(n.theme, th) && n.style.Layer && next.Style.Layer &&
		n.kind == kindBox && hostPropsOnlyPositionChanged(prev, next)
	applyCommonProps(n, next, th)
	switch {
	case move:
		n.markLayoutOnlyDirty()
	case layout:
		n.markDirty()
	default:
		n.invalidatePaint()
		if notify && next.OnLayout != nil {
			h.layoutNotify = append(h.layoutNotify, n)
		}
	}
}

func (h *hostTree) commitTextUpdate(n *HostNode, next *hostTextPayload, th *Theme, flags fiberFlags, notify bool) {
	if flags&flagUpdate == 0 {
		h.commitProps(n, &next.props, th, flags, notify, false)
		return
	}
	text := StripANSI(next.text)
	resized := n.text != text || len(n.spans) != len(next.spans)
	// Replacing a single-line label with one of the same cell width
	// preserves all its measurements, including cached shrink constraints.
	if resized && len(n.spans) == 0 && len(next.spans) == 0 && (n.style.TextWrap == WrapNone || n.style.TextWrap == WrapTruncate) {
		if old, ok := narrowWidth(n.text); ok {
			width, simple := narrowWidth(text)
			resized = !simple || width != old
		}
	}
	width, singleLine := next.unwrappedSpanWidth()
	if singleLine && n.singleLineSpans {
		resized = width != n.spanWidth
	} else if !resized {
		for i, span := range next.spans {
			if span.Text != n.spans[i].Text {
				resized = true
				break
			}
		}
	}
	n.text, n.spans, n.levels, n.goesOn, n.lead = text, next.spans, next.levels, next.goesOn, next.lead
	n.spanWidth, n.singleLineSpans = width, singleLine
	h.commitProps(n, &next.props, th, flags, notify, resized)
}

func (h *hostTree) commitPixelsUpdate(n *HostNode, next *hostPixelsPayload, th *Theme, flags fiberFlags, notify bool) {
	n.pixelsDraw, n.pixelsMode, n.pixelsData, n.pixelsStatic = next.draw, next.mode, next.data, next.static
	n.pixelsDirty = n.pixelsDirty || flags&flagRaster != 0 || (next.draw == nil && !sameTheme(n.theme, th))
	h.commitProps(n, &next.props, th, flags, notify, false)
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
	applyPortalProps(n, props)
	return n
}

func (h *hostTree) updatePortal(node *HostNode, props PortalProps) {
	if node.props.FocusTrap != props.FocusTrap || node.inert != props.inert {
		h.focusTargetsChanged = true
	}
	applyPortalProps(node, props)
	node.markDirty()
}

func (h *hostTree) setPortals(portals []*HostNode) {
	ordered := orderPortals(make([]*HostNode, 0, len(portals)), portals)
	if !slices.Equal(h.Portals, ordered) {
		h.Portals = ordered
		h.focusTargetsChanged = true
	}
}

func (h *hostTree) setWindows(windows []WindowProps) {
	h.Windows = append(h.Windows[:0], windows...)
}
