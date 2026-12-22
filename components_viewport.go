package matrix

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ScrollAlign selects how [ViewportHandle.ScrollToIndex] positions the target item within the viewport.
type ScrollAlign uint8

// ScrollAlign constants configure [ViewportHandle.ScrollToIndex].
const (
	ScrollAlignAuto   ScrollAlign = iota // Minimal scroll to bring the item into view.
	ScrollAlignStart                     // Align the item's top edge with the top of the viewport.
	ScrollAlignCenter                    // Center the item vertically within the viewport.
	ScrollAlignEnd                       // Align the item's bottom edge with the bottom of the viewport.
)

// ViewportHandle exposes imperative scroll controls on a mounted [VirtualViewport].
type ViewportHandle struct {
	ScrollToIndex func(index int, align ScrollAlign) // Scrolls to bring item index into view.
	ScrollToEnd   func()                             // Scrolls to the bottom and re-engages FollowEnd when enabled.
	AtBottom      func() bool                        // Reports whether the viewport is currently at the bottom.
}

// VirtualViewportProps configures a [VirtualViewport] over immutable items measured in terminal rows.
type VirtualViewportProps[T any] struct {
	Items          []T                         // Immutable slice of items to render.
	ItemKey        func(T) string              // Stable identity key enabling scroll anchoring across updates.
	ItemHeight     func(T) int                 // Row height per item in terminal cells (defaults to 1).
	EstimateHeight func(item T, width int) int // Initial row height estimate per item for measured dynamic-height rows.
	FollowEnd      bool                        // Stays pinned to the bottom as items append or grow until the user scrolls up.
	Overscan       int                         // Extra items rendered above and below the visible window.
	Group          func(T) string              // Optional sticky heading label for the first visible item.
	RenderItem     func(T, int) Node           // Renders the item at index; defaults to formatted text when nil.
	ID             string                      // Focus identifier for the viewport.
	AutoFocus      bool                        // Focus the viewport when mounted.
	Style          Style                       // Container layout and appearance overrides.
	OnScroll       func(first, offset int)     // Invoked on scroll with the first visible item index and row offset within it.
	OnRangeChange  func(start, end int)        // Invoked when the rendered item index range [start, end) changes.
	OnAtBottom     func(bool)                  // Invoked when the viewport enters or leaves the bottommost scroll offset.
	HandleRef      *Ref[*ViewportHandle]       // Populated with imperative scroll controls while mounted.
}

// VirtualViewport renders variable-height rows. Indexing costs O(n) when
// items or sizing callbacks change. Scrolling costs O(log n + visible rows).
func VirtualViewport[T any](props VirtualViewportProps[T]) *Element {
	return genericComponent("VirtualViewport", props, func(c *Ctx, p VirtualViewportProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		ref, r := UseMeasure(c)
		bodyRef, bodyRect := UseMeasure(c)
		measureCache := useOnce(c, func() *measuredHeights { return &measuredHeights{heights: make(map[string]int)} })
		measureRev, bumpMeasure := UseUpdater(c, uint64(0))
		_, bumpPos := UseUpdater(c, uint64(0))
		itemsRevRef := UseRef(c, uint64(0))
		itemsRev := UseMemo(c, func() uint64 {
			itemsRevRef.Current++
			return itemsRevRef.Current
		}, p.Items)

		boxStyle := fillStyle(p.Style)
		innerRect := r
		if !r.Empty() {
			innerRect = r.Inset(boxStyle.borderInsetsAt(r.W, r.H)).Inset(boxStyle.Padding)
		}
		innerH := innerRect.H
		dynamic := p.EstimateHeight != nil
		innerW := bodyRect.W
		if innerW <= 0 {
			if !r.Empty() && innerRect.W > 0 {
				innerW = innerRect.W
			} else {
				winW := 80
				if svc := c.services(); svc != nil {
					if w := svc.WindowSize().W; w > 0 {
						winW = w
					}
				}
				if w, ok := boxStyle.Width.Resolve(winW); ok && w > 0 {
					winW = w
				}
				innerW = max(1, winW-boxStyle.borderInsets().Horizontal()-boxStyle.Padding.Horizontal())
			}
		}
		indexW := 0
		if dynamic {
			indexW = innerW
		}
		ix := UseMemo(c, func() *rowIndex {
			return indexRows(p, innerW, measureCache, itemsRev)
		}, p.Items, p.ItemKey, p.ItemHeight, p.EstimateHeight, indexW, measureRev)

		anchorRef := UseRef(c, viewportAnchor{following: p.FollowEnd, followSet: p.FollowEnd})
		pendingScrollRef := UseRef(c, (*pendingIndexScroll)(nil))
		measureDirtyRef := UseRef(c, false)
		lastRangeRef := UseRef(c, viewportItemRange{})
		atBottomRef := UseRef(c, atBottomState{})
		actionsRef := UseRef(c, viewportActions{})

		page := max(1, innerH)
		grouped := p.Group != nil && page > 1 && len(p.Items) > 0
		if grouped {
			page--
		}
		total := ix.offsets[len(p.Items)]
		maxTop := max(0, total-page)
		clamp := func(n int) int { return max(0, min(n, maxTop)) }

		curAnchor := anchorRef.Current
		following := curAnchor.following
		if p.FollowEnd != curAnchor.followSet {
			following = p.FollowEnd
		}
		var top int
		if p.FollowEnd && following {
			top = maxTop
		} else {
			top = clamp(curAnchor.resolve(ix))
		}
		if pending := pendingScrollRef.Current; pending != nil && len(p.Items) > 0 && (curAnchor.index != ix || curAnchor.page != page) {
			idx := -1
			if p.ItemKey != nil {
				if j, ok := ix.byKey[pending.key]; ok {
					idx = j
				}
			} else if pending.itemsRev == itemsRev && pending.index >= 0 && pending.index < len(p.Items) {
				idx = pending.index
			}
			if idx >= 0 {
				top, _, _ = alignItemTop(ix, idx, pending.align, top, page, maxTop)
				following = p.FollowEnd && top >= maxTop
			}
		}
		committedAnchor := viewportAnchor{
			index:     ix,
			top:       top,
			page:      page,
			following: following,
			followSet: p.FollowEnd,
		}

		first := 0
		visEnd := 0
		if len(p.Items) > 0 {
			first = min(ix.at(top), len(p.Items)-1)
			visEnd = first
			for visEnd < len(p.Items) && ix.offsets[visEnd] < top+page {
				visEnd++
			}
		}
		overscan := max(0, p.Overscan)
		renderStart := max(0, first-overscan)
		renderEnd := min(len(p.Items), visEnd+overscan)

		move := func(y int) {
			pendingScrollRef.Current = nil
			prev := anchorRef.Current
			y = clamp(y)
			nextFollow := p.FollowEnd && y >= maxTop
			next := viewportAnchor{
				index:     ix,
				top:       y,
				page:      page,
				following: nextFollow,
				followSet: p.FollowEnd,
			}
			if y == prev.top && nextFollow == prev.following && prev.followSet == p.FollowEnd {
				return
			}
			anchorRef.Current = next
			bumpPos(incrementCounter)
			if y != prev.top && p.OnScroll != nil && len(p.Items) > 0 {
				i := min(ix.at(y), len(p.Items)-1)
				p.OnScroll(i, y-ix.offsets[i])
			}
		}
		scrollToIndex := func(index int, align ScrollAlign) {
			if len(p.Items) == 0 {
				return
			}
			index = max(0, min(index, len(p.Items)-1))
			prev := anchorRef.Current
			targetTop, resolvedAlign, track := alignItemTop(ix, index, align, prev.top, page, maxTop)
			if track && (dynamic || r.Empty()) {
				pendingScrollRef.Current = &pendingIndexScroll{
					key:      rowKey(p.ItemKey, p.Items[index], index),
					index:    index,
					align:    resolvedAlign,
					itemsRev: itemsRev,
				}
			} else {
				pendingScrollRef.Current = nil
			}
			nextFollow := p.FollowEnd && targetTop >= maxTop
			next := viewportAnchor{
				index:     ix,
				top:       targetTop,
				page:      page,
				following: nextFollow,
				followSet: p.FollowEnd,
			}
			if targetTop == prev.top && nextFollow == prev.following && prev.followSet == p.FollowEnd {
				return
			}
			anchorRef.Current = next
			bumpPos(incrementCounter)
			if targetTop != prev.top && p.OnScroll != nil {
				i := min(ix.at(targetTop), len(p.Items)-1)
				p.OnScroll(i, targetTop-ix.offsets[i])
			}
		}
		scrollToEnd := func() {
			if len(p.Items) > 0 && (dynamic || r.Empty()) {
				last := len(p.Items) - 1
				pendingScrollRef.Current = &pendingIndexScroll{
					key:      rowKey(p.ItemKey, p.Items[last], last),
					index:    last,
					align:    ScrollAlignEnd,
					itemsRev: itemsRev,
				}
			} else {
				pendingScrollRef.Current = nil
			}
			prev := anchorRef.Current
			targetTop := maxTop
			nextFollow := p.FollowEnd
			next := viewportAnchor{
				index:     ix,
				top:       targetTop,
				page:      page,
				following: nextFollow,
				followSet: p.FollowEnd,
			}
			if targetTop == prev.top && nextFollow == prev.following && prev.followSet == p.FollowEnd {
				return
			}
			anchorRef.Current = next
			bumpPos(incrementCounter)
			if targetTop != prev.top && p.OnScroll != nil && len(p.Items) > 0 {
				i := min(ix.at(targetTop), len(p.Items)-1)
				p.OnScroll(i, targetTop-ix.offsets[i])
			}
		}
		atBottom := func() bool {
			return anchorRef.Current.top >= maxTop
		}

		UseInsertionEffect(c, func() Cleanup {
			anchorRef.Current = committedAnchor
			measureDirtyRef.Current = false
			actionsRef.Current = viewportActions{
				scrollToIndex: scrollToIndex,
				scrollToEnd:   scrollToEnd,
				atBottom:      atBottom,
			}
			return nil
		})
		UseImperativeHandle(c, p.HandleRef, func() *ViewportHandle {
			return &ViewportHandle{
				ScrollToIndex: func(index int, align ScrollAlign) {
					if fn := actionsRef.Current.scrollToIndex; fn != nil {
						fn(index, align)
					}
				},
				ScrollToEnd: func() {
					if fn := actionsRef.Current.scrollToEnd; fn != nil {
						fn()
					}
				},
				AtBottom: func() bool {
					if fn := actionsRef.Current.atBottom; fn != nil {
						return fn()
					}
					return false
				},
			}
		}, OnMount)

		UseLayoutEffect(c, func() Cleanup {
			if r.Empty() {
				return nil
			}
			next := viewportItemRange{valid: true, start: renderStart, end: renderEnd}
			if lastRangeRef.Current != next {
				lastRangeRef.Current = next
				if p.OnRangeChange != nil {
					p.OnRangeChange(renderStart, renderEnd)
				}
			}
			return nil
		}, renderStart, renderEnd, r.Empty())

		atBottomNow := top >= maxTop
		UseLayoutEffect(c, func() Cleanup {
			if r.Empty() {
				return nil
			}
			st := atBottomRef.Current
			if !st.known {
				atBottomRef.Current = atBottomState{known: true, value: atBottomNow}
				return nil
			}
			if st.value != atBottomNow {
				atBottomRef.Current.value = atBottomNow
				if p.OnAtBottom != nil {
					p.OnAtBottom(atBottomNow)
				}
			}
			return nil
		}, atBottomNow, r.Empty())

		// Clear pending ScrollToIndex re-alignment once layout measurement converges and paints.
		UseEffect(c, func() Cleanup {
			if !measureDirtyRef.Current && !r.Empty() {
				pendingScrollRef.Current = nil
			}
			return nil
		})

		keys := func(ev *KeyEvent) {
			if ev.Mod&(ModAlt|ModCtrl|ModSuper) != 0 {
				return
			}
			curTop := anchorRef.Current.top
			switch ev.Key {
			case KeyUp:
				move(curTop - 1)
			case KeyDown:
				move(curTop + 1)
			case KeyPageUp:
				move(curTop - page)
			case KeyPageDown:
				move(curTop + page)
			case KeyHome:
				move(0)
			case KeyEnd:
				scrollToEnd()
			default:
				return
			}
			ev.StopPropagation()
			ev.PreventDefault()
		}
		var heading Node
		if grouped {
			heading = Text(p.Group(p.Items[first]), NewStyle().H(1).Fixed().Truncate().Bold().FGColor(th.Primary))
		}
		rows := make([]Node, 0, renderEnd-renderStart)
		for i := renderStart; i < renderEnd; i++ {
			val := p.Items[i]
			var child Node
			if p.RenderItem != nil {
				child = p.RenderItem(val, i)
			} else {
				child = Text(toLabel(val))
			}
			k := rowKey(p.ItemKey, val, i)
			rowH := ix.offsets[i+1] - ix.offsets[i]
			measureRow := dynamic && (p.ItemHeight == nil || p.ItemHeight(val) <= 0)
			if measureRow {
				st := NewStyle().Absolute().TopOffset(ix.offsets[i] - top).WPct(100)
				key := k
				expectedH := rowH
				rows = append(rows, Box(Props{
					Style: st,
					Key:   key,
					OnLayout: func(rect Rect) {
						if rect.W <= 0 {
							return
						}
						h := max(1, rect.H)
						widthChanged := measureCache.width != rect.W
						if widthChanged {
							clear(measureCache.heights)
							measureCache.width = rect.W
						}
						prev, ok := measureCache.heights[key]
						if ok && prev == h && !widthChanged {
							return
						}
						measureCache.heights[key] = h
						if expectedH != h {
							measureDirtyRef.Current = true
							bumpMeasure(incrementCounter)
						}
					},
				}, child))
			} else {
				st := NewStyle().Absolute().TopOffset(ix.offsets[i] - top).H(rowH).WPct(100).Clip()
				rows = append(rows, Box(Props{Style: st, Key: k}, child))
			}
		}
		var body Node
		if dynamic {
			body = Col(Props{Ref: bodyRef, Style: NewStyle().Flex(1).HPct(100).Clip()}, rows...)
		} else {
			body = rowBody(rows, nil)
		}
		return Col(Props{Style: boxStyle, ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, Ref: ref, OnKeyDown: keys,
			OnWheel: wheelRows(func(delta int) { move(anchorRef.Current.top + delta) })}, heading,
			Row(Props{Style: NewStyle().WPct(100).Grow(1).Clip()}, body, useScrollbar(c, page, page, total, top, move)))
	})
}

// StreamProps configures a [Stream] log viewer with optional ANSI styling,
// soft-wrapping, gutter columns, built-in search, and custom range highlighting.
type StreamProps struct {
	Lines              []string                                 // Append-only sequence of logical lines to display.
	ANSI               bool                                     // Parse ANSI SGR and OSC 8 escape sequences into styled spans.
	SoftWrap           bool                                     // Wrap long lines across multiple visual rows.
	LeftGutter         func(line int) Node                      // Optional left gutter column rendered per logical line.
	Searchable         bool                                     // Enable the '/' inline search bar and n/N match navigation.
	SearchQuery        *string                                  // Controlled search query owned by the parent.
	DefaultSearchQuery string                                   // Initial uncontrolled search query.
	OnSearchChange     func(string)                             // Invoked whenever the search query changes.
	Highlights         func(line int, text string) []StyleRange // Custom byte-range highlights per logical line.
	ID                 string                                   // Focus identifier for the stream container.
	AutoFocus          bool                                     // Focus the stream container when mounted.
	Style              Style                                    // Container layout and appearance overrides.
	OnSelect           func(first, last int)                    // Invoked with the inclusive selected line range on selection change.
	OnCopy             func(text string)                        // Invoked with the copied text when the user presses y.
}

// Stream follows new lines until the user scrolls back. Select with the
// mouse or arrows, extend with Shift, copy with y, search with / and n/N,
// and resume following with End.
func Stream(props StreamProps) *Element { return streamComp(props) }

type rowIndex struct {
	offsets  []int
	keys     []string
	byKey    map[string]int
	itemsRev uint64
}

type measuredHeights struct {
	width   int
	heights map[string]int
}

type viewportItemRange struct {
	valid bool
	start int
	end   int
}

type pendingIndexScroll struct {
	key      string
	index    int
	align    ScrollAlign
	itemsRev uint64
}

type viewportActions struct {
	scrollToIndex func(index int, align ScrollAlign)
	scrollToEnd   func()
	atBottom      func() bool
}

func indexRows[T any](p VirtualViewportProps[T], innerW int, mc *measuredHeights, itemsRev uint64) *rowIndex {
	ix := &rowIndex{
		offsets:  make([]int, len(p.Items)+1),
		itemsRev: itemsRev,
	}
	if p.ItemKey != nil {
		ix.byKey = make(map[string]int, len(p.Items))
		ix.keys = make([]string, len(p.Items))
	}
	useMeasured := p.EstimateHeight != nil && mc != nil && mc.width == innerW && len(mc.heights) > 0
	for i, item := range p.Items {
		var k string
		if p.ItemKey != nil {
			k = p.ItemKey(item)
			ix.keys[i] = k
			ix.byKey[k] = i
		}
		h := 0
		if p.ItemHeight != nil {
			h = p.ItemHeight(item)
		}
		if h <= 0 && p.EstimateHeight != nil {
			if useMeasured {
				mk := k
				if p.ItemKey == nil {
					mk = strconv.Itoa(i)
				}
				if mh, ok := mc.heights[mk]; ok && mh > 0 {
					h = mh
				}
			}
			if h <= 0 {
				h = p.EstimateHeight(item, innerW)
			}
		}
		ix.offsets[i+1] = ix.offsets[i] + max(1, h)
	}
	return ix
}

func (ix *rowIndex) at(top int) int {
	return sort.Search(len(ix.offsets)-1, func(i int) bool { return ix.offsets[i+1] > top })
}

type viewportAnchor struct {
	index     *rowIndex
	top       int
	page      int
	following bool
	followSet bool
}

func (a viewportAnchor) resolve(ix *rowIndex) int {
	old := a.index
	if old == nil || old == ix || len(old.offsets) <= 1 || len(ix.offsets) <= 1 {
		return a.top
	}
	i := old.at(a.top)
	if i >= len(old.offsets)-1 {
		i = len(old.offsets) - 2
	}
	if len(old.keys) > 0 && len(ix.byKey) > 0 && i < len(old.keys) {
		if j, ok := ix.byKey[old.keys[i]]; ok {
			return min(ix.offsets[j]+a.top-old.offsets[i], ix.offsets[j+1]-1)
		}
	} else if old.itemsRev == ix.itemsRev && i < len(ix.offsets)-1 {
		return min(ix.offsets[i]+a.top-old.offsets[i], ix.offsets[i+1]-1)
	}
	return a.top
}

func alignItemTop(ix *rowIndex, index int, align ScrollAlign, curTop, page, maxTop int) (int, ScrollAlign, bool) {
	itemTop := ix.offsets[index]
	itemBottom := ix.offsets[index+1]
	itemH := itemBottom - itemTop
	var target int
	resolved := align
	switch align {
	case ScrollAlignStart:
		target = itemTop
	case ScrollAlignCenter:
		target = itemTop - (page-itemH)/2
	case ScrollAlignEnd:
		target = itemBottom - page
	default:
		switch {
		case (itemTop >= curTop && itemBottom <= curTop+page) || (itemTop <= curTop && itemBottom >= curTop+page):
			return max(0, min(curTop, maxTop)), ScrollAlignAuto, false
		case itemTop < curTop:
			target = itemTop
			resolved = ScrollAlignStart
		default:
			if itemH > page {
				target = itemTop
				resolved = ScrollAlignStart
			} else {
				target = itemBottom - page
				resolved = ScrollAlignEnd
			}
		}
	}
	return max(0, min(target, maxTop)), resolved, true
}

func isASCIIString(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func lowerASCIIByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// findSearchRanges returns non-overlapping case-insensitive byte intervals matching query in s.
// If limit > 0, scanning stops once limit matches are collected.
func findSearchRanges(s, query string, st Style, limit int) []StyleRange {
	if query == "" || len(s) == 0 {
		return nil
	}
	var out []StyleRange
	if isASCIIString(query) && isASCIIString(s) {
		ql := len(query)
		if ql > len(s) {
			return nil
		}
		first := lowerASCIIByte(query[0])
		for i := 0; i <= len(s)-ql; {
			if lowerASCIIByte(s[i]) != first {
				i++
				continue
			}
			match := true
			for j := 1; j < ql; j++ {
				if lowerASCIIByte(s[i+j]) != lowerASCIIByte(query[j]) {
					match = false
					break
				}
			}
			if match {
				out = append(out, StyleRange{Start: i, End: i + ql, Style: st})
				if limit > 0 && len(out) >= limit {
					return out
				}
				i += ql
			} else {
				i++
			}
		}
		return out
	}

	qr := []rune(strings.ToLower(query))
	if len(qr) == 0 {
		return nil
	}
	type runePos struct {
		r   rune
		off int
	}
	sr := make([]runePos, 0, len(s))
	for off, r := range s {
		sr = append(sr, runePos{r: unicode.ToLower(r), off: off})
	}
	ql := len(qr)
	for i := 0; i <= len(sr)-ql; {
		match := true
		for j := range ql {
			if sr[i+j].r != qr[j] {
				match = false
				break
			}
		}
		if match {
			start := sr[i].off
			end := len(s)
			if i+ql < len(sr) {
				end = sr[i+ql].off
			}
			out = append(out, StyleRange{Start: start, End: end, Style: st})
			if limit > 0 && len(out) >= limit {
				return out
			}
			i += ql
		} else {
			i++
		}
	}
	return out
}

// applyRangesToSpans overlays byte-offset StyleRanges (indexed into the concatenated plain text)
// onto an existing slice of styled spans (such as ParseANSI output).
func applyRangesToSpans(spans []Span, base Style, ranges []StyleRange) []Span {
	if len(spans) == 0 || len(ranges) == 0 {
		return spans
	}
	if len(spans) == 1 && spans[0].Style.Equal(Style{}) {
		return StyleRanges(spans[0].Text, base, ranges...)
	}
	out := make([]Span, 0, len(spans)+len(ranges))
	var local []StyleRange
	pos := 0
	for _, sp := range spans {
		end := pos + len(sp.Text)
		local = local[:0]
		for _, r := range ranges {
			if r.End <= pos || r.Start >= end || r.Start >= r.End {
				continue
			}
			local = append(local, StyleRange{
				Start: max(0, r.Start-pos),
				End:   min(len(sp.Text), r.End-pos),
				Style: r.Style,
			})
		}
		spBase := base.Merge(sp.Style)
		if len(local) == 0 {
			out = append(out, Span{Text: sp.Text, Style: spBase})
		} else {
			out = append(out, StyleRanges(sp.Text, spBase, local...)...)
		}
		pos = end
	}
	return out
}

func joinSpanText(spans []Span) string {
	switch len(spans) {
	case 0:
		return ""
	case 1:
		return spans[0].Text
	}
	n := 0
	for _, sp := range spans {
		n += len(sp.Text)
	}
	var sb strings.Builder
	sb.Grow(n)
	for _, sp := range spans {
		sb.WriteString(sp.Text)
	}
	return sb.String()
}

type streamGutterState struct {
	active         bool
	maxLines       int
	adoptNextWidth bool
	adoptLineCount int
	adoptViewStart int
}

type streamVisualRow struct {
	grapheme int
	lineIdx  int
	subRow   int
	text     string
	spans    []Span
}

var streamComp = Component(func(c *Ctx, p StreamProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	bodyRef, bodyRect := UseMeasure(c)
	clipboard := UseClipboard(c)

	start, setStart := UseState(c, -1)
	end, setEnd := UseState(c, -1)
	extend := UseRef(c, false)
	gutterWState, setGutterW := UseState(c, 0)
	gutterStateRef := UseRef(c, streamGutterState{})

	hasSearch := p.Searchable || p.SearchQuery != nil || p.DefaultSearchQuery != ""
	fb := useFilterBar(c, filterBarOpts{
		Enabled:      hasSearch,
		Interactive:  p.Searchable,
		ParentID:     focus.ID,
		ParentFocus:  focus.Focused,
		FocusParent:  focus.Focus,
		Query:        p.SearchQuery,
		DefaultQuery: p.DefaultSearchQuery,
		OnChange:     p.OnSearchChange,
	})
	activeQuery := ""
	if hasSearch {
		activeQuery = fb.query
	}

	prevGS := gutterStateRef.Current
	hasGutter := p.LeftGutter != nil
	lineCount := len(p.Lines)

	nextGS := prevGS
	gutterW := gutterWState
	shrunk := false
	if !hasGutter {
		nextGS = streamGutterState{}
		gutterW = 0
	} else {
		if !prevGS.active || lineCount == 0 || (prevGS.maxLines > 0 && lineCount < prevGS.maxLines/2) {
			nextGS.active = true
			nextGS.maxLines = lineCount
			shrunk = true
			if lineCount == 0 {
				gutterW = 0
				nextGS.adoptNextWidth = false
			}
		} else if lineCount > prevGS.maxLines {
			nextGS.maxLines = lineCount
		}
	}
	availW := bodyRect.W
	if availW <= 0 {
		winW := 80
		if svc := c.services(); svc != nil {
			if w := svc.WindowSize().W; w > 0 {
				winW = w
			}
		}
		availW = max(1, winW-1)
	}
	wrapW := max(1, availW-gutterW)

	useStyledWrap := p.ANSI || p.Highlights != nil || activeQuery != ""
	matchLines, searchPending := useStreamSearch(c, p.Lines, activeQuery, p.ANSI)
	page := max(1, bodyRect.H)
	if bodyRect.H <= 0 {
		page = 12
	}
	posRef := UseRef(c, rowPosition{following: true})
	history := UseRef(c, &streamIndex{})
	wrapped, pos := prepareStream(p, history.Current, posRef.Current, wrapW, page, useStyledWrap)
	rowCount := wrapped.start(lineCount)
	rowToLine := func(r int) int { line, _ := wrapped.locate(r); return line }
	lineToRow := wrapped.start

	lo, hi := min(start, end), max(start, end)
	valid := lo >= 0 && hi < len(p.Lines)

	onSelectRow := func(r int) {
		lineIdx := rowToLine(r)
		from := start
		if !extend.Current || !valid {
			from = lineIdx
			setStart(lineIdx)
		}
		setEnd(lineIdx)
		if p.OnSelect != nil {
			p.OnSelect(min(from, lineIdx), max(from, lineIdx))
		}
	}
	view := usePositionedRowWindow(c, rowCount, page, 1, nil, false, true, 0, focus.Focus, onSelectRow, nil, pos, posRef)
	wrapped.commit(view.position)
	UseLayoutEffect(c, func() Cleanup { history.Current = wrapped; return nil })

	jumpMatch := func(dir int) {
		n := matchLines.Len()
		if n == 0 {
			return
		}
		rank, found := matchLines.index(rowToLine(view.selected))
		switch {
		case dir == 0:
			rank = 0
		case dir > 0 && found:
			rank++
		case dir < 0:
			rank--
		}
		targetLine := matchLines.at((rank + n) % n)
		extend.Current = false
		view.jump(lineToRow(targetLine))
	}
	pendingJump := UseRef(c, "")
	UseLayoutEffect(c, func() Cleanup {
		if pendingJump.Current != "" {
			switch {
			case fb.editing || pendingJump.Current != activeQuery:
				pendingJump.Current = ""
			case !searchPending:
				pendingJump.Current = ""
				jumpMatch(0)
			}
		}
		return nil
	})

	keyDown := func(ev *KeyEvent) {
		if fb.editing {
			return
		}
		if fb.handleKey(ev) {
			return
		}
		pendingJump.Current = ""
		if hasSearch && matchLines.Len() > 0 {
			if ev.Matches("n") {
				ev.StopPropagation()
				ev.PreventDefault()
				jumpMatch(1)
				return
			}
			if ev.Matches("N") {
				ev.StopPropagation()
				ev.PreventDefault()
				jumpMatch(-1)
				return
			}
		}
		extend.Current = ev.Mod.Has(ModShift)
		if ev.Matches("y") && valid {
			ev.StopPropagation()
			ev.PreventDefault()
			var text string
			if p.ANSI {
				cleaned := make([]string, hi-lo+1)
				for i := lo; i <= hi; i++ {
					cleaned[i-lo] = joinSpanText(ParseANSI(p.Lines[i]))
				}
				text = strings.Join(cleaned, "\n")
			} else {
				text = strings.Join(p.Lines[lo:hi+1], "\n")
			}
			clipboard.Copy(text)
			if p.OnCopy != nil {
				p.OnCopy(text)
			}
			return
		}
		view.keyDown(ev)
	}
	onClick := func(ev *MouseEvent) {
		pendingJump.Current = ""
		extend.Current = ev.Mod.Has(ModShift)
		view.click(ev)
	}

	count := view.end - view.start
	rows := make([]Node, count)
	var gutterNodes []Node
	lastGutterRow := -1
	sawSubRow0 := false
	if hasGutter && count > 0 {
		gutterNodes = make([]Node, count)
		for i := range count {
			visIdx := view.start + i
			lineIdx := visIdx
			subRow := 0
			if p.SoftWrap {
				vr := wrapped.visual(visIdx)
				lineIdx, subRow = vr.lineIdx, vr.subRow
			}
			if subRow == 0 {
				sawSubRow0 = true
				gNode := p.LeftGutter(lineIdx)
				gutterNodes[i] = gNode
				if !isNilNode(gNode) {
					lastGutterRow = i
				}
			}
		}
	}

	targetGutterW := gutterW
	if hasGutter && lineCount > 0 {
		if shrunk {
			if lastGutterRow >= 0 {
				nextGS.adoptNextWidth = true
				nextGS.adoptLineCount = lineCount
				nextGS.adoptViewStart = view.start
			} else {
				nextGS.adoptNextWidth = false
				if sawSubRow0 {
					targetGutterW = 0
				}
			}
		} else if nextGS.adoptNextWidth && (lineCount != nextGS.adoptLineCount || view.start != nextGS.adoptViewStart) {
			nextGS.adoptNextWidth = false
		}
	}

	var layoutAdopted bool
	adoptedW := -1
	var onGutterLayout func(Rect)
	if hasGutter && lastGutterRow >= 0 {
		adopt := nextGS.adoptNextWidth
		onGutterLayout = func(r Rect) {
			if r.W < 0 {
				return
			}
			gs := &gutterStateRef.Current
			if adopt {
				layoutAdopted = true
				adoptedW = r.W
				adopt = false
				gs.adoptNextWidth = false
				if r.W != gutterWState {
					setGutterW(r.W)
				}
				return
			}
			if r.W > gutterWState {
				setGutterW(r.W)
			}
		}
	}

	UseLayoutEffect(c, func() Cleanup {
		committed := nextGS
		nextTargetW := targetGutterW
		if layoutAdopted {
			committed.adoptNextWidth = false
			if adoptedW >= 0 {
				nextTargetW = adoptedW
			}
		}
		gutterStateRef.Current = committed
		if nextTargetW != gutterWState {
			setGutterW(nextTargetW)
		}
		return nil
	})
	cachedLine := -1
	cachedSelected := false
	var cachedWrapped []styledLine

	for i := range rows {
		visIdx := view.start + i
		lineIdx := visIdx
		subRow := 0
		var vr streamVisualRow
		if p.SoftWrap {
			vr = wrapped.visual(visIdx)
			lineIdx, subRow = vr.lineIdx, vr.subRow
		}
		raw := p.Lines[lineIdx]
		selected := visIdx == view.selected

		baseSt := NewStyle().H(1).Fixed().Truncate().CursorShape(MouseShapeText).FGColor(th.FG)
		if p.LeftGutter != nil {
			baseSt = baseSt.Grow(1)
		} else {
			baseSt = baseSt.WPct(100)
		}
		switch {
		case valid && lineIdx >= lo && lineIdx <= hi:
			baseSt = baseSt.BGColor(th.FGHighlightBG).FGColor(th.FGHighlight)
		case lineIdx == len(p.Lines)-1:
			baseSt = baseSt.BGColor(th.BGTinted)
		}
		if selected && fb.hasFocus {
			baseSt = baseSt.Bold()
		}

		var ansiSpans []Span
		plain := raw
		if p.ANSI {
			ansiSpans = ParseANSI(raw)
			plain = joinSpanText(ansiSpans)
		}

		var ranges []StyleRange
		if p.Highlights != nil {
			ranges = append(ranges, p.Highlights(lineIdx, plain)...)
		}
		if activeQuery != "" {
			matchBG := th.Warning
			if selected {
				matchBG = th.Primary
			}
			matchSt := NewStyle().BGColor(matchBG).FGColor(contrastInk(matchBG)).Bold()
			ranges = append(ranges, findSearchRanges(plain, activeQuery, matchSt, 0)...)
		}

		var content Node
		if p.SoftWrap {
			if useStyledWrap {
				var spans []Span
				if len(ranges) > 0 {
					if lineIdx != cachedLine || selected != cachedSelected {
						var baseSpans []Span
						if p.ANSI {
							baseSpans = ansiSpans
						} else {
							baseSpans = []Span{{Text: plain}}
						}
						baseSpans = applyRangesToSpans(baseSpans, Style{}, ranges)
						cachedWrapped = wrapStyledSpansOpts(baseSpans, Style{}, wrapW, WrapWord, true)
						cachedLine = lineIdx
						cachedSelected = selected
					}
					if subRow < len(cachedWrapped) {
						spans = cachedWrapped[subRow].spans
					}
				} else {
					spans = vr.spans
				}
				if len(spans) > 0 {
					content = RichText(Props{Style: baseSt}, spans...)
				} else {
					content = Text("", baseSt)
				}
			} else {
				content = Text(vr.text, baseSt)
			}
		} else {
			switch {
			case p.ANSI:
				spans := ansiSpans
				if len(ranges) > 0 {
					spans = applyRangesToSpans(spans, Style{}, ranges)
				}
				if len(spans) > 0 {
					content = RichText(Props{Style: baseSt}, spans...)
				} else {
					content = Text("", baseSt)
				}
			case len(ranges) > 0:
				content = RichText(Props{Style: baseSt}, StyleRanges(plain, Style{}, ranges...)...)
			default:
				content = Text(raw, baseSt)
			}
		}

		rowKeyStr := strconv.Itoa(visIdx)
		if p.LeftGutter != nil {
			var gBox Node
			if subRow == 0 {
				gSt := NewStyle().Row().H(1).Fixed().Clip()
				if gutterW > 0 {
					gSt.MinWidth = Cells(gutterW)
				}
				gutterContent := gutterNodes[i]
				if i == lastGutterRow {
					gutterContent = Box(Props{OnLayout: onGutterLayout, Style: NewStyle().H(1).Fixed()}, gutterContent)
				}
				gBox = Box(Props{Style: gSt}, gutterContent)
			} else {
				gBox = Box(Props{Style: NewStyle().W(gutterW).H(1).Fixed()})
			}
			rows[i] = Row(Props{Key: rowKeyStr, Style: NewStyle().WPct(100).H(1).Fixed().Clip()}, gBox, content)
		} else {
			rows[i] = Box(Props{Key: rowKeyStr, Style: NewStyle().WPct(100).H(1).Fixed().Clip()}, content)
		}
	}

	right := ""
	if hasSearch && (fb.editing || fb.query != "") && activeQuery != "" {
		if searchPending {
			right = "searching…"
		} else if matchLines.Len() == 0 {
			right = "0/0"
		} else {
			curLine := rowToLine(view.selected)
			if idx, found := matchLines.index(curLine); found {
				right = fmt.Sprintf("%d/%d", idx+1, matchLines.Len())
			} else {
				right = fmt.Sprintf("%d matches", matchLines.Len())
			}
		}
	}
	searchBar := fb.render(th, filterBarView{
		Key:         "stream-search",
		Prefix:      "/",
		Placeholder: "Search…",
		Trailing:    filterCountNode(th, right),
		OnNavKey: func(ev *KeyEvent) {
			extend.Current = ev.Mod.Has(ModShift)
			view.keyDown(ev)
		},
		OnSubmit: func(q string) {
			fb.close(false, true)
			if searchPending || q != activeQuery {
				pendingJump.Current = q
			} else if q != "" {
				jumpMatch(0)
			}
		},
	})

	st := fillStyle(p.Style)
	st.FlexDirection = FlexColumn
	return Col(Props{
		ID:        focus.ID,
		Focusable: true,
		AutoFocus: p.AutoFocus,
		Style:     st,
		OnKeyDown: keyDown,
	},
		searchBar,
		Row(Props{Key: "stream-body", Style: NewStyle().WPct(100).Grow(1).Clip(), OnWheel: view.wheel},
			Col(Props{Ref: bodyRef, Style: NewStyle().Grow(1).HPct(100).Clip(), OnClick: onClick}, rows...),
			useScrollbar(c, bodyRect.H, page, rowCount, view.start, view.scroll),
		),
	)
})
