package matrix

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// VirtualViewportProps configures a [VirtualViewport] over immutable items measured in terminal rows.
type VirtualViewportProps[T any] struct {
	Items            []T                         // Immutable slice of items to render.
	ItemKey          func(T) string              // Stable identity key enabling scroll anchoring across updates.
	ItemHeight       func(T) int                 // Row height per item in terminal cells (defaults to 1).
	EstimateHeight   func(item T, width int) int // Initial row height estimate per item for measured dynamic-height rows.
	FollowEnd        bool                        // Stays pinned to the bottom as items append or grow until the user scrolls up.
	Overscan         int                         // Extra items rendered above and below the visible window.
	Group            func(T) string              // Optional sticky heading label for the first visible item.
	RenderItem       func(T, int) Node           // Renders the item at index; defaults to formatted text when nil.
	ID               string                      // Focus identifier for the viewport.
	AutoFocus        bool                        // Focus the viewport when mounted.
	Style            Style                       // Container layout and appearance overrides.
	OnScroll         func(first, offset int)     // Invoked with the first visible item index and row offset within it whenever scrolling, by the user, the handle, or FollowEnd, changes them.
	OnRangeChange    func(start, end int)        // Invoked when the rendered item index range [start, end) changes.
	OnAtBottomChange func(bool)                  // Invoked when the viewport enters or leaves the bottommost scroll offset.
	HandleRef        *Ref[*ScrollHandle]         // Populated with imperative scroll controls while mounted.
}

// VirtualViewport renders variable-height rows. Indexing costs O(n) when
// items or sizing callbacks change. Scrolling costs O(log n + visible rows).
func VirtualViewport[T any](props VirtualViewportProps[T]) *Element {
	return genericComponent("VirtualViewport", props, func(c *Ctx, p VirtualViewportProps[T]) Node {
		th := UseTheme(c)
		ctl := useControl(c, fieldControl, p.ID, p.AutoFocus, false)
		ref, r := UseMeasure(c)
		bodyRef, bodyRect := UseMeasure(c)
		measureCache := useOnce(c, func() *measuredHeights { return &measuredHeights{heights: make(map[string]int)} })
		measureRev, bumpMeasure := UseUpdater(c, uint64(0))
		itemsRevRef := UseRef(c, uint64(0))
		itemsRev := UseMemo(c, func() uint64 {
			itemsRevRef.Current++
			return itemsRevRef.Current
		}, p.Items)

		boxStyle := boundStyle(fillStyle(p.Style))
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
				innerW = max(1, unmeasuredWidth(c, boxStyle.Width)-boxStyle.borderInsets().Horizontal()-boxStyle.Padding.Horizontal())
			}
		}
		indexW := 0
		if dynamic {
			indexW = innerW
		}
		ix := UseMemo(c, func() *rowIndex {
			return indexRows(p, innerW, measureCache, itemsRev)
		}, p.Items, p.ItemKey, p.ItemHeight, p.EstimateHeight, indexW, measureRev)

		pos := UseRef(c, startPos(p.FollowEnd, 0, ""))
		shownRef := UseRef(c, shownRows{})
		scrolledRef := UseRef(c, [2]int{})
		pendingScrollRef := UseRef(c, (*pendingIndexScroll)(nil))
		measureDirtyRef := UseRef(c, false)
		lastRangeRef := UseRef(c, viewportItemRange{})

		page, height := viewRows(r, innerH, 1, 1)
		grouped := p.Group != nil && page > 1 && len(p.Items) > 0
		if grouped {
			page, height = page-1, height-1
		}
		view := useScroller(c, scrollerOpts{
			pos: pos, at: pos.Current,
			total: ix.offsets[len(p.Items)], page: page, height: height, follow: p.FollowEnd,
			resolve: func(at *scrollPos) {
				was := shownRef.Current
				if !at.following {
					at.top = was.index.moved(at.top, ix)
				}
				pending := pendingScrollRef.Current
				if pending == nil || was.index == ix && was.page == page {
					return
				}
				i, ok := ix.byKey[pending.key]
				if p.ItemKey == nil {
					i, ok = pending.index, pending.itemsRev == itemsRev
				}
				if ok {
					maxTop := max(0, ix.offsets[len(p.Items)]-page)
					top, _, _ := alignTop(ix.offsets[i], ix.offsets[i+1], pending.align, at.top, page)
					at.top = clamp(top, 0, maxTop)
					at.following = p.FollowEnd && at.top == maxTop
				}
			},
			items: len(p.Items),
			span:  func(i int) (int, int) { return ix.offsets[i], ix.offsets[i+1] - ix.offsets[i] },
			// Rows on the way to an item can turn out higher or lower than estimated, so it is aimed at
			// again until they are measured.
			aim: func(i int, align ScrollAlign) {
				pendingScrollRef.Current = nil
				if dynamic && i >= 0 {
					pendingScrollRef.Current = &pendingIndexScroll{
						key: rowKey(p.ItemKey, p.Items[i], i), index: i, align: align, itemsRev: itemsRev,
					}
				}
			},
			onScroll: func(to ScrollOffset) {
				if len(p.Items) == 0 {
					return
				}
				i := min(ix.at(to.Y), len(p.Items)-1)
				if at := [2]int{i, to.Y - ix.offsets[i]}; at != scrolledRef.Current {
					scrolledRef.Current = at
					if p.OnScroll != nil {
						p.OnScroll(at[0], at[1])
					}
				}
			},
			onAtBottom: p.OnAtBottomChange, handle: p.HandleRef,
		})
		top := view.top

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

		UseInsertionEffect(c, func() Cleanup {
			shownRef.Current = shownRows{ix, page}
			measureDirtyRef.Current = false
			return nil
		})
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

		// Heights are kept for the items there are.
		UseEffect(c, func() Cleanup {
			maps.DeleteFunc(measureCache.heights, func(key string, _ int) bool {
				if p.ItemKey != nil {
					_, ok := ix.byKey[key]
					return !ok
				}
				i, _ := strconv.Atoi(key)
				return i >= len(p.Items)
			})
			return nil
		}, ix)

		// Clear pending ScrollToIndex re-alignment once layout measurement converges and paints.
		UseEffect(c, func() Cleanup {
			if !measureDirtyRef.Current && !r.Empty() {
				pendingScrollRef.Current = nil
			}
			return nil
		})

		var heading Node
		if grouped {
			heading = Text(p.Group(p.Items[first]), NewStyle().H(Cells(1)).Shrink(0).WrapMode(WrapTruncate).Bold().FGColor(th.Primary))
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
				st := NewStyle().Absolute().TopOffset(ix.offsets[i] - top).W(Pct(100))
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
				st := NewStyle().Absolute().TopOffset(ix.offsets[i] - top).H(Cells(rowH)).W(Pct(100)).Clip()
				rows = append(rows, Box(Props{Style: st, Key: k}, child))
			}
		}
		var body Node
		if dynamic {
			body = Col(Props{Ref: bodyRef, Style: NewStyle().Flex(1).H(Pct(100)).Clip()}, rows...)
		} else {
			body = rowBody(rows, nil)
		}
		ctl.props.Style, ctl.props.Ref = boxStyle, ref
		ctl.props.OnKeyDown, ctl.props.OnWheel = view.keyDown, view.wheel
		return Col(ctl.props, heading,
			Row(Props{Style: NewStyle().W(Pct(100)).Grow(1).MinH(Cells(0)).Clip()}, body, view.bar))
	})
}

// StreamProps configures a [Stream] log viewer with optional ANSI styling,
// soft-wrapping, gutter columns, built-in search, and custom range highlighting.
type StreamProps struct {
	Lines              []string                                 // Logical lines to display. What is known of a line is kept while lines are added at the end and dropped from the front.
	ANSI               bool                                     // Parse ANSI SGR and OSC 8 escape sequences into styled spans.
	SoftWrap           bool                                     // Wrap long lines across multiple visual rows.
	LeftGutter         func(line int) Node                      // Optional left gutter column rendered per logical line.
	Searchable         bool                                     // Enable the '/' inline search bar and n/N match navigation. It finds the query as it is typed, with its spaces.
	SearchQuery        *string                                  // Controlled search query owned by the parent.
	DefaultSearchQuery string                                   // Initial uncontrolled search query.
	OnSearchChange     func(string)                             // Invoked whenever the search query changes.
	Highlights         func(line int, text string) []StyleRange // Custom byte-range highlights per logical line.
	ID                 string                                   // Focus identifier for the stream container.
	AutoFocus          bool                                     // Focus the stream container when mounted.
	Style              Style                                    // Container layout and appearance overrides.
	OnSelect           func(first, last int)                    // Invoked with the inclusive selected line range on selection change.
	OnAtBottomChange   func(bool)                               // Invoked when the viewport enters or leaves the bottommost scroll offset.
	HandleRef          *Ref[*ScrollHandle]                      // Populated with imperative scroll controls while mounted.
	OnCopy             func(text string, err error)             // Invoked with the text when the user presses y, and the error if it did not reach the clipboard.
}

// Stream follows new lines until the user scrolls back. Select with the
// mouse or arrows, extend with Shift, copy with y, search with / and n/N,
// and resume following with End or by scrolling to the bottom. A selection stays with its lines and ends
// when one of them changes or all of them are gone.
//
// Unlike the fuzzy filter of a [VirtualList] or [Table], a search hides no line, so that a match keeps the lines
// around it: Enter goes to the first match, and neither a new query nor Escape, which clears it, moves the cursor.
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

// shownRows is what a [VirtualViewport] rendered.
type shownRows struct {
	index *rowIndex
	page  int
}

// moved returns where the row at top of ix is in to.
func (ix *rowIndex) moved(top int, to *rowIndex) int {
	if ix == nil || ix == to || len(ix.offsets) <= 1 || len(to.offsets) <= 1 {
		return top
	}
	i := min(ix.at(top), len(ix.offsets)-2)
	j, ok := i, ix.itemsRev == to.itemsRev && i < len(to.offsets)-1
	if len(ix.keys) > 0 && len(to.byKey) > 0 {
		j, ok = to.byKey[ix.keys[i]]
	}
	if !ok {
		return top
	}
	return min(to.offsets[j]+top-ix.offsets[i], to.offsets[j+1]-1)
}

// findSearchRanges returns the non-overlapping byte intervals of s that contain query, whatever the case.
func findSearchRanges(s string, query foldedQuery, st Style) (out []StyleRange) {
	for start, end := query.in(s, 0); start >= 0; start, end = query.in(s, end) {
		out = append(out, StyleRange{Start: start, End: end, Style: st})
	}
	return out
}

// applyRangesToSpans overlays byte-offset StyleRanges (indexed into the concatenated plain text)
// onto an existing slice of styled spans (such as ParseANSI output).
func applyRangesToSpans(spans []Span, base Style, ranges []StyleRange) []Span {
	if len(spans) == 0 || len(ranges) == 0 {
		return spans
	}
	if len(spans) == 1 && sameStyle(&spans[0].Style, &Style{}) {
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
	for i := range spans {
		n += len(spans[i].Text)
	}
	var sb strings.Builder
	sb.Grow(n)
	for i := range spans {
		sb.WriteString(spans[i].Text)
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
	line     textLine
}

var streamComp = Component(func(c *Ctx, p StreamProps) Node {
	th := UseTheme(c)
	words := UseWords(c)
	ctl := useControl(c, fieldControl, p.ID, p.AutoFocus, false)
	bodyRef, bodyRect := UseMeasure(c)
	clipboard := UseClipboard(c)

	start, setStart := UseState(c, -1)
	end, setEnd := UseState(c, -1)
	extend := UseRef(c, false)
	gutterWState, setGutterW := UseState(c, 0)
	gutterStateRef := UseRef(c, streamGutterState{})

	fb := useFilterBar(c, filterBarOpts{
		Parent: ctl.focus, Interactive: p.Searchable,
		Query: p.SearchQuery, DefaultQuery: p.DefaultSearchQuery, OnChange: p.OnSearchChange,
	})

	history := UseRef(c, &streamIndex{log: &streamLog{}})
	log, changed := history.Current.log.follow(p.Lines)

	prevGS := gutterStateRef.Current
	hasGutter := p.LeftGutter != nil
	lineCount := len(log.lines)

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
		availW = max(1, unmeasuredWidth(c, Auto())-1)
	}
	wrapW := max(1, availW-gutterW)

	useStyledWrap := p.ANSI || p.Highlights != nil || fb.query != ""
	matchLines, searchPending := useStreamSearch(c, log, fb.query, p.ANSI)
	page, height := viewRows(bodyRect, bodyRect.H, 1, 12)
	posRef := UseRef(c, startPos(true, 0, ""))
	aim := UseRef(c, (*pendingIndexScroll)(nil))
	wrapped, pos := prepareStream(p, history.Current, log, changed, posRef.Current, aim.Current, wrapW, page, useStyledWrap)
	rowCount := wrapped.start(lineCount)
	rowToLine := func(r int) int { line, _ := wrapped.locate(r); return line }
	lineToRow := wrapped.start

	// start and end are numbers of lines, which stay with them when others are dropped.
	lo, hi := max(0, min(start, end)-log.first), max(start, end)-log.first
	valid := start >= 0 && lo <= hi && hi < lineCount && !touchesLines(changed, lo, hi+1)
	UseLayoutEffect(c, func() Cleanup {
		if !valid {
			setStart(-1)
			setEnd(-1)
		}
		return nil
	}, valid, start, end)

	var view *rowWindow
	onSelectRow := func(r int, _ bool) bool {
		to := rowToLine(r) + log.first
		from := to
		if extend.Current && valid {
			from = max(start, log.first)
		} else if extend.Current {
			from = rowToLine(view.selected) + log.first
		}
		if from == start && to == end {
			return false
		}
		setStart(from)
		setEnd(to)
		if p.OnSelect != nil {
			p.OnSelect(min(from, to)-log.first, max(from, to)-log.first)
		}
		return true
	}
	view = useRowWindow(c, rowWindowOpts{
		scrollerOpts: scrollerOpts{
			pos: posRef, at: pos,
			total: rowCount, page: page, height: height, follow: true,
			items: lineCount,
			span:  func(i int) (int, int) { return lineToRow(i), lineToRow(i+1) - lineToRow(i) },
			aim: func(i int, align ScrollAlign) {
				aim.Current = nil
				if i >= 0 {
					aim.Current = &pendingIndexScroll{index: i, align: align}
				}
			},
			onAtBottom: p.OnAtBottomChange, handle: p.HandleRef,
		},
		focus: ctl.focus.Focus, onSelect: onSelectRow,
	})
	wrapped.commit(view.scrollPos)
	nav := func(ev *KeyEvent) {
		plain := *ev
		plain.Mod &^= ModShift
		extend.Current = ev.Mod.Has(ModShift)
		view.nav(ev, navKey(&plain, rowCount, page, true))
	}
	UseInsertionEffect(c, func() Cleanup { history.Current, aim.Current = wrapped, nil; return nil })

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
		view.move(lineToRow(targetLine))
	}
	pendingJump := UseRef(c, "")
	UseLayoutEffect(c, func() Cleanup {
		if pendingJump.Current != "" {
			switch {
			case fb.editing || pendingJump.Current != fb.query:
				pendingJump.Current = ""
			case !searchPending:
				pendingJump.Current = ""
				jumpMatch(0)
			}
		}
		return nil
	})

	keyDown := fb.keyDown(func(ev *KeyEvent) {
		pendingJump.Current = ""
		if matchLines.Len() > 0 {
			if ev.Matches("n") {
				ev.consume()
				jumpMatch(1)
				return
			}
			if ev.Matches("N") {
				ev.consume()
				jumpMatch(-1)
				return
			}
		}
		if ev.Matches("y") && valid {
			ev.consume()
			copied := slices.Clone(log.lines[lo : hi+1])
			for i, line := range copied {
				if p.ANSI {
					copied[i] = streamText(line, true)
				}
			}
			text := strings.Join(copied, "\n")
			err := clipboard.Copy(text)
			if p.OnCopy != nil {
				p.OnCopy(text, err)
			}
			return
		}
		nav(ev)
	})
	onClick := func(ev *MouseEvent) {
		pendingJump.Current = ""
		extend.Current = ev.Mod.Has(ModShift)
		view.click(ev)
	}

	count := view.end - view.top
	rows := make([]Node, count)
	var gutterNodes []Node
	lastGutterRow := -1
	sawSubRow0 := false
	if hasGutter && count > 0 {
		gutterNodes = make([]Node, count)
		for i := range count {
			visIdx := view.top + i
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
				nextGS.adoptViewStart = view.top
			} else {
				nextGS.adoptNextWidth = false
				if sawSubRow0 {
					targetGutterW = 0
				}
			}
		} else if nextGS.adoptNextWidth && (lineCount != nextGS.adoptLineCount || view.top != nextGS.adoptViewStart) {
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
	query := foldQuery(fb.query)
	cachedLine := -1
	cachedSelected := false
	var cachedWrapped []textLine

	for i := range rows {
		visIdx := view.top + i
		lineIdx := visIdx
		subRow := 0
		var vr streamVisualRow
		if p.SoftWrap {
			vr = wrapped.visual(visIdx)
			lineIdx, subRow = vr.lineIdx, vr.subRow
		}
		raw := log.lines[lineIdx]
		selected := visIdx == view.selected

		baseSt := NewStyle().H(Cells(1)).Shrink(0).WrapMode(WrapTruncate).CursorShape(MouseShapeText).FGColor(th.FG)
		if p.LeftGutter != nil {
			baseSt = baseSt.Grow(1)
		} else {
			baseSt = baseSt.W(Pct(100))
		}
		switch {
		case valid && lineIdx >= lo && lineIdx <= hi:
			baseSt = baseSt.BGColor(th.FGHighlightBG).FGColor(th.FGHighlight)
		case lineIdx == lineCount-1:
			baseSt = baseSt.BGColor(th.BGTinted)
		}
		if selected && fb.hasFocus {
			baseSt = baseSt.Bold()
		}

		var ansiSpans []Span
		plain := StripANSI(raw)
		if p.ANSI {
			ansiSpans = ParseANSI(raw)
			plain = joinSpanText(ansiSpans)
		}

		var ranges []StyleRange
		if p.Highlights != nil {
			ranges = append(ranges, p.Highlights(lineIdx, plain)...)
		}
		if fb.query != "" {
			matchBG := th.Warning
			if selected {
				matchBG = th.Primary
			}
			matchSt := NewStyle().BGColor(matchBG).FGColor(contrastInk(matchBG)).Bold()
			ranges = append(ranges, findSearchRanges(plain, query, matchSt)...)
		}

		var content Node
		if p.SoftWrap {
			ln := vr.line
			if len(ranges) > 0 {
				if lineIdx != cachedLine || selected != cachedSelected {
					baseSpans := ansiSpans
					if !p.ANSI {
						baseSpans = []Span{{Text: plain}}
					}
					baseSpans = applyRangesToSpans(baseSpans, Style{}, ranges)
					cachedWrapped = wrapSpans(baseSpans, DirLTR, wrapW, WrapWord, true)
					cachedLine = lineIdx
					cachedSelected = selected
				}
				ln = textLine{}
				if subRow < len(cachedWrapped) {
					ln = cachedWrapped[subRow]
				}
			}
			content = ln.element(baseSt)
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
				gSt := NewStyle().Row().H(Cells(1)).Shrink(0).Clip()
				if gutterW > 0 {
					gSt.MinWidth = Cells(gutterW)
				}
				gutterContent := gutterNodes[i]
				if i == lastGutterRow {
					gutterContent = Box(Props{OnLayout: onGutterLayout, Style: NewStyle().H(Cells(1)).Shrink(0)}, gutterContent)
				}
				gBox = Box(Props{Style: gSt}, gutterContent)
			} else {
				gBox = Box(Props{Style: NewStyle().W(Cells(gutterW)).H(Cells(1)).Shrink(0)})
			}
			rows[i] = Row(Props{Key: rowKeyStr, Style: NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).Clip()}, gBox, content)
		} else {
			rows[i] = Box(Props{Key: rowKeyStr, Style: NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).Clip()}, content)
		}
	}

	right := ""
	if fb.query != "" {
		if searchPending {
			right = words.Searching
		} else if matchLines.Len() == 0 {
			right = "0/0"
		} else {
			curLine := rowToLine(view.selected)
			if idx, found := matchLines.index(curLine); found {
				right = fmt.Sprintf("%d/%d", idx+1, matchLines.Len())
			} else {
				right = words.Matches(matchLines.Len())
			}
		}
	}
	searchBar := fb.render(th, filterBarView{
		Placeholder: words.Search,
		Trailing:    filterCountNode(th.FGSecondary, right),
		OnNavKey:    nav,
		OnSubmit: func(q string) {
			fb.close(false, true)
			if searchPending || q != fb.query {
				pendingJump.Current = q
			} else if q != "" {
				jumpMatch(0)
			}
		},
	})

	st := fillStyle(p.Style)
	st.FlexDirection = FlexColumn
	ctl.props.Style, ctl.props.OnKeyDown = st, keyDown
	return Col(ctl.props,
		searchBar,
		Row(Props{Key: "stream-body", Style: NewStyle().W(Pct(100)).Grow(1).MinH(Cells(0)).Clip(), OnWheel: view.wheel},
			Col(Props{Ref: bodyRef, Style: NewStyle().Grow(1).H(Pct(100)).Clip(), OnClick: onClick}, rows...),
			view.bar,
		),
	)
})
