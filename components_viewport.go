package matrix

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// VirtualViewportProps configures a [VirtualViewport] over immutable items measured in terminal rows.
type VirtualViewportProps[T any] struct {
	Items      []T                     // Immutable slice of items to render.
	ItemKey    func(T) string          // Stable identity key enabling scroll anchoring across updates.
	ItemHeight func(T) int             // Row height per item in terminal cells (defaults to 1).
	Group      func(T) string          // Optional sticky heading label for the first visible item.
	RenderItem func(T, int) Node       // Renders the item at index; defaults to formatted text when nil.
	ID         string                  // Focus identifier for the viewport.
	AutoFocus  bool                    // Focus the viewport when mounted.
	Style      Style                   // Container layout and appearance overrides.
	OnScroll   func(first, offset int) // Invoked on scroll with the first visible item index and row offset within it.
}

// VirtualViewport renders variable-height rows. Indexing costs O(n) when
// items or sizing callbacks change. Scrolling costs O(log n + visible rows).
func VirtualViewport[T any](props VirtualViewportProps[T]) *Element {
	return genericComponent("VirtualViewport", props, func(c *Ctx, p VirtualViewportProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		ref, r := UseMeasure(c)
		ix := UseMemo(c, func() *rowIndex { return indexRows(p) }, p.Items, p.ItemKey, p.ItemHeight)
		anchor, setAnchor := UseState(c, viewportAnchor{})
		boxStyle := fillStyle(p.Style)
		innerH := r.H
		if !r.Empty() {
			innerH = r.Inset(boxStyle.borderInsetsAt(r.W, r.H)).Inset(boxStyle.Padding).H
		}
		page := max(1, innerH)
		grouped := p.Group != nil && page > 1 && len(p.Items) > 0
		if grouped {
			page--
		}
		total := ix.offsets[len(p.Items)]
		clamp := func(n int) int { return max(0, min(n, total-page)) }
		top := clamp(anchor.resolve(ix))
		first := ix.at(top)
		if anchor.index != ix || anchor.top != top {
			setAnchor(viewportAnchor{ix, top})
		}
		move := func(y int) {
			y = clamp(y)
			if y == top {
				return
			}
			setAnchor(viewportAnchor{ix, y})
			if p.OnScroll != nil {
				i := ix.at(y)
				p.OnScroll(i, y-ix.offsets[i])
			}
		}
		keys := func(ev *KeyEvent) {
			if ev.Mod&(ModAlt|ModCtrl|ModSuper) != 0 {
				return
			}
			switch ev.Key {
			case KeyUp:
				move(top - 1)
			case KeyDown:
				move(top + 1)
			case KeyPageUp:
				move(top - page)
			case KeyPageDown:
				move(top + page)
			case KeyHome:
				move(0)
			case KeyEnd:
				move(total)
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
		rows := make([]Node, 0, min(page, len(p.Items)))
		for i := first; i < len(p.Items) && ix.offsets[i] < top+page; i++ {
			val := p.Items[i]
			var child Node
			if p.RenderItem != nil {
				child = p.RenderItem(val, i)
			} else {
				child = Text(toLabel(val))
			}
			st := NewStyle().Absolute().TopOffset(ix.offsets[i] - top).H(ix.offsets[i+1] - ix.offsets[i]).WPct(100).Clip()
			rows = append(rows, Box(Props{Style: st, Key: rowKey(p.ItemKey, val, i)}, child))
		}
		return Col(Props{Style: boxStyle, ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, Ref: ref, OnKeyDown: keys,
			OnWheel: wheelRows(func(delta int) { move(top + delta) })}, heading,
			Row(Props{Style: NewStyle().WPct(100).Grow(1).Clip()}, rowBody(rows, nil), useScrollbar(c, page, page, total, top, move)))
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
	offsets []int
	keys    []string
	byKey   map[string]int
}

func indexRows[T any](p VirtualViewportProps[T]) *rowIndex {
	ix := &rowIndex{offsets: make([]int, len(p.Items)+1)}
	if p.ItemKey != nil {
		ix.byKey = make(map[string]int, len(p.Items))
		ix.keys = make([]string, len(p.Items))
	}
	for i, item := range p.Items {
		h := 1
		if p.ItemHeight != nil {
			h = max(1, p.ItemHeight(item))
		}
		ix.offsets[i+1] = ix.offsets[i] + h
		if p.ItemKey != nil {
			k := p.ItemKey(item)
			ix.keys[i] = k
			ix.byKey[k] = i
		}
	}
	return ix
}

func (ix *rowIndex) at(top int) int {
	return sort.Search(len(ix.offsets)-1, func(i int) bool { return ix.offsets[i+1] > top })
}

type viewportAnchor struct {
	index *rowIndex
	top   int
}

func (a viewportAnchor) resolve(ix *rowIndex) int {
	if old := a.index; old != nil && old != ix && len(old.keys) > 0 {
		i := old.at(a.top)
		if j, ok := ix.byKey[old.keys[i]]; ok {
			return min(ix.offsets[j]+a.top-old.offsets[i], ix.offsets[j+1]-1)
		}
	}
	return a.top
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
	lineIdx int
	subRow  int
	text    string
	spans   []Span
}

type streamWrapMap struct {
	rows      []streamVisualRow
	lineStart []int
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
	var wrapLines []string
	if p.SoftWrap {
		wrapLines = p.Lines
	}
	wrapped := UseMemo(c, func() streamWrapMap {
		if !p.SoftWrap {
			return streamWrapMap{}
		}
		m := streamWrapMap{
			rows:      make([]streamVisualRow, 0, len(wrapLines)),
			lineStart: make([]int, len(wrapLines)),
		}
		for i, raw := range wrapLines {
			m.lineStart[i] = len(m.rows)
			if useStyledWrap {
				var baseSpans []Span
				if p.ANSI {
					baseSpans = ParseANSI(raw)
				} else {
					baseSpans = []Span{{Text: raw}}
				}
				styledLines := wrapStyledSpansOpts(baseSpans, Style{}, wrapW, WrapWord, true)
				if len(styledLines) == 0 {
					m.rows = append(m.rows, streamVisualRow{lineIdx: i, subRow: 0})
					continue
				}
				for sr, sl := range styledLines {
					m.rows = append(m.rows, streamVisualRow{lineIdx: i, subRow: sr, spans: sl.spans})
				}
				continue
			}
			parts := WrapText(ExpandTabs(raw, textTabWidth), wrapW, WrapWord)
			if len(parts) == 0 {
				parts = []string{""}
			}
			for sr, part := range parts {
				m.rows = append(m.rows, streamVisualRow{lineIdx: i, subRow: sr, text: part})
			}
		}
		return m
	}, p.SoftWrap, useStyledWrap, p.ANSI, wrapW, wrapLines)

	var searchSrc []string
	if activeQuery != "" {
		searchSrc = p.Lines
	}
	matchLines := UseMemo(c, func() []int {
		if activeQuery == "" {
			return nil
		}
		var out []int
		for i, raw := range searchSrc {
			plain := raw
			if p.ANSI {
				plain = joinSpanText(ParseANSI(raw))
			}
			if len(findSearchRanges(plain, activeQuery, Style{}, 1)) > 0 {
				out = append(out, i)
			}
		}
		return out
	}, activeQuery, p.ANSI, searchSrc)

	rowCount := len(p.Lines)
	if p.SoftWrap {
		rowCount = len(wrapped.rows)
	}
	rowToLine := func(r int) int {
		if p.SoftWrap {
			if r >= 0 && r < len(wrapped.rows) {
				return wrapped.rows[r].lineIdx
			}
			return 0
		}
		return r
	}
	lineToRow := func(line int) int {
		if p.SoftWrap {
			if line >= 0 && line < len(wrapped.lineStart) {
				return wrapped.lineStart[line]
			}
			return 0
		}
		return line
	}

	lo, hi := min(start, end), max(start, end)
	valid := lo >= 0 && hi < len(p.Lines)

	page := max(1, bodyRect.H)
	if bodyRect.H <= 0 {
		page = 12
	}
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
	view := useRowIndexWindow(c, rowCount, page, 1, nil, false, 0, true, 0, focus.Focus, onSelectRow, nil)

	jumpMatch := func(dir int) {
		if len(matchLines) == 0 {
			return
		}
		curLine := rowToLine(view.selected)
		var targetLine int
		switch {
		case dir == 0:
			targetLine = matchLines[0]
		case dir > 0:
			idx := sort.Search(len(matchLines), func(i int) bool { return matchLines[i] > curLine })
			if idx >= len(matchLines) {
				idx = 0
			}
			targetLine = matchLines[idx]
		default:
			idx := sort.Search(len(matchLines), func(i int) bool { return matchLines[i] >= curLine }) - 1
			if idx < 0 {
				idx = len(matchLines) - 1
			}
			targetLine = matchLines[idx]
		}
		extend.Current = false
		view.jump(lineToRow(targetLine))
	}

	keyDown := func(ev *KeyEvent) {
		if fb.editing {
			return
		}
		if fb.handleKey(ev) {
			return
		}
		if hasSearch && len(matchLines) > 0 {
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
				vr := wrapped.rows[visIdx]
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
			vr = wrapped.rows[visIdx]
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
		if len(matchLines) == 0 {
			right = "0/0"
		} else {
			curLine := rowToLine(view.selected)
			idx := sort.Search(len(matchLines), func(i int) bool { return matchLines[i] >= curLine })
			if idx < len(matchLines) && matchLines[idx] == curLine {
				right = fmt.Sprintf("%d/%d", idx+1, len(matchLines))
			} else {
				right = fmt.Sprintf("%d matches", len(matchLines))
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
			if q != "" {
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
