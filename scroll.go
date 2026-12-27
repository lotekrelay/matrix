package matrix

import (
	"math"
	"strings"
)

// ScrollHandle exposes imperative scroll controls on a mounted [ScrollView], [VirtualViewport],
// [VirtualList], [Table], [Tree] or [Stream]. A call that comes before the first layout takes effect
// with it. None of them moves a selection.
type ScrollHandle struct {
	// ScrollTo scrolls to the clamped offset (x, y) in cells. Only a [ScrollView] scrolls sideways, and
	// a view of rows higher than a cell shows the row at y first.
	ScrollTo func(x, y int)
	// ScrollToIndex brings an item into view: a child of a [ScrollView], a row that a [Tree] shows, or
	// an element of Items, Rows or Lines. An index out of range means the first or last item, and an
	// item hidden by a filter leaves the view where it is.
	ScrollToIndex func(index int, align ScrollAlign)
	// ScrollToEnd scrolls to the bottom and re-engages FollowEnd when enabled.
	ScrollToEnd func()
	// AtBottom reports whether the view is at its bottommost offset, which a view too small for any row never is
	// while there are rows.
	AtBottom func() bool
}

// ScrollAlign selects how [ScrollHandle.ScrollToIndex] positions the target item within the viewport.
type ScrollAlign uint8

// ScrollAlign constants configure [ScrollHandle.ScrollToIndex].
const (
	ScrollAlignAuto   ScrollAlign = iota // Minimal scroll to bring the item into view.
	ScrollAlignStart                     // Align the item's top edge with the top of the viewport.
	ScrollAlignCenter                    // Center the item vertically within the viewport.
	ScrollAlignEnd                       // Align the item's bottom edge with the bottom of the viewport.
)

const (
	wheelStep  = 3 // Rows that a step of the wheel scrolls.
	columnStep = 4 // Cells that a key or a step of the wheel scrolls sideways.
)

// pageStep is how far a page key goes in a view of page rows. One row stays in view for context.
func pageStep(page int) int { return max(1, page-1) }

// navKey returns by how many rows a key goes through a view of page out of total rows, 0 for any
// other key. letters adds j and k, for a view whose typing goes nowhere else. Keys with Shift are for
// what is around, such as a [Selectable].
func navKey(ev *KeyEvent, total, page int, letters bool) int {
	switch {
	case ev.Mod != ModNone:
	case ev.Key == KeyUp || letters && ev.Matches("k"):
		return -1
	case ev.Key == KeyDown || letters && ev.Matches("j"):
		return 1
	case ev.Key == KeyPageUp:
		return -pageStep(page)
	case ev.Key == KeyPageDown:
		return pageStep(page)
	case ev.Key == KeyHome:
		return -max(1, total)
	case ev.Key == KeyEnd:
		return max(1, total)
	}
	return 0
}

// wheelRows has the wheel call move with a number of rows. A step goes to what is around when move
// reports that nothing moved, and to a scroll container inside that can still take it.
func wheelRows(move func(delta int) bool) func(*MouseEvent) {
	return func(ev *MouseEvent) {
		_, delta := ev.wheel()
		if delta == 0 {
			return
		}
		for n := ev.Target; n != nil && n != ev.CurrentTarget; n = n.parent {
			if n.scrolledBy(0, delta) != n.scrollOffset() {
				return
			}
		}
		if move(delta) {
			ev.consume()
		}
	}
}

// scrollPos is where a scroller is, and which row is selected in one that has a selection.
type scrollPos struct {
	x, top    int
	following bool   // The end stays in view as content grows.
	follow    bool   // The FollowEnd that following is based on.
	free      bool   // The view was not placed by the selection, so it may leave that outside.
	selected  int    // The row that shows as selected, -1 for none.
	item      int    // The item that is selected. A filter that hides it has the first row stand in for it.
	key       string // The query the position is for.
}

func startPos(follow bool, selected int, key string) scrollPos {
	return scrollPos{following: follow, follow: follow, selected: selected, item: selected, key: key}
}

func (p scrollPos) offset() ScrollOffset { return ScrollOffset{p.x, p.top} }

type scrollerOpts struct {
	pos         *Ref[scrollPos]
	at          scrollPos // The position to render, which is that in pos if the caller has no other.
	owned       bool      // The offset in at belongs to the parent, who is only asked to change it.
	total, page int       // Rows there are and rows in view.
	height      int       // Measured cells of the view, -1 before the first layout.
	step        int       // Cells per row.
	maxX        int
	follow      bool
	hideBar     bool
	resolve     func(*scrollPos)               // Adjusts the position to what this render shows.
	items       int                            // What [ScrollHandle.ScrollToIndex] counts.
	span        func(i int) (first, rows int)  // Where item i is, at -1 if it is not shown. By default it is row i.
	aim         func(i int, align ScrollAlign) // Called with the item a scroll goes to, or -1.
	onScroll    func(ScrollOffset)
	onAtBottom  func(bool)
	handle      *Ref[*ScrollHandle]
}

// scroller is a [useScroller] in one render.
type scroller struct {
	scrollPos
	opts    scrollerOpts
	maxTop  int
	bar     Node
	told    *Ref[scrollReport]
	refresh func(func(uint64) uint64)
}

// scrollReport is what the callbacks of a scroller were told last.
type scrollReport struct {
	offset          ScrollOffset // Reported, or set by the parent.
	owned           int          // The top row the parent set.
	bottom, reached bool
}

// useScroller holds the vertical position of a view. All that scrolls uses it: it clamps the offset,
// follows the end, answers keys, wheel, scrollbar and [ScrollHandle], and calls onScroll for each
// change of the offset, whatever made it, and onAtBottom when the view comes to the bottom or leaves it.
func useScroller(c *Ctx, o scrollerOpts) *scroller {
	_, refresh := UseUpdater(c, uint64(0))
	told := UseRef(c, scrollReport{offset: o.at.offset(), owned: o.at.top})
	latest := UseRef(c, (*scroller)(nil))
	queued := UseRef(c, (func(*scroller))(nil))

	maxTop := max(0, o.total-o.page)
	at := o.at
	if o.owned && at.top != told.Current.owned {
		at.following = o.follow && at.top >= maxTop
	}
	if at.follow != o.follow {
		at.follow, at.following, at.free = o.follow, o.follow, true
	}
	if at.following && !o.owned {
		at.top = maxTop
	}
	if o.resolve != nil {
		o.resolve(&at)
	}
	if o.page > 0 {
		at.x, at.top = clamp(at.x, 0, o.maxX), clamp(at.top, 0, maxTop)
	}

	s := &scroller{scrollPos: at, opts: o, maxTop: maxTop, told: told, refresh: refresh}
	barH := o.height
	if o.hideBar {
		barH = 0
	}
	s.bar = useScrollbar(c, barH, o.page, o.total, at.top, func(top int) { s.scroll(o.pos.Current.x, top) })

	UseInsertionEffect(c, func() Cleanup {
		o.pos.Current, told.Current.owned, latest.Current = at, o.at.top, s
		return nil
	})
	UseImperativeHandle(c, o.handle, func() *ScrollHandle {
		do := func(fn func(*scroller)) {
			if latest.Current.opts.height > 0 {
				fn(latest.Current)
			} else {
				queued.Current = fn
			}
		}
		return &ScrollHandle{
			ScrollTo:      func(x, y int) { do(func(s *scroller) { s.scroll(x, y/max(1, s.opts.step)) }) },
			ScrollToIndex: func(i int, align ScrollAlign) { do(func(s *scroller) { s.toIndex(i, align) }) },
			ScrollToEnd:   func() { do((*scroller).toEnd) },
			AtBottom:      func() bool { return latest.Current.atBottom(o.pos.Current.top) },
		}
	}, OnMount)
	UseLayoutEffect(c, func() Cleanup {
		if o.height > 0 {
			if fn := queued.Current; fn != nil {
				queued.Current = nil
				if fn(s); o.pos.Current.offset() != at.offset() {
					return nil
				}
			}
			if to := at.offset(); !o.owned && to != told.Current.offset {
				s.report(to)
			} else if o.owned {
				to = o.at.offset()
				if at.following && to.Y != maxTop {
					to.Y = maxTop
					if to != told.Current.offset {
						// Whether the view is at the bottom shows once the parent has answered.
						s.report(to)
						refresh(incrementCounter)
						return nil
					}
				}
				told.Current.offset = to
			}
		} else if !told.Current.reached {
			return nil
		}
		bottom, first := s.atBottom(at.top), !told.Current.reached
		changed := bottom != told.Current.bottom
		told.Current.bottom, told.Current.reached = bottom, true
		if changed && !first && o.onAtBottom != nil {
			o.onAtBottom(bottom)
		}
		return nil
	})
	return s
}

// atBottom reports whether nothing is below the view with top as its first row. All rows are below one
// that has no room for any.
func (s *scroller) atBottom(top int) bool {
	return top >= s.maxTop && (s.opts.height != 0 || s.opts.total == 0)
}

func (s *scroller) report(to ScrollOffset) {
	s.told.Current.offset = to
	if s.opts.onScroll != nil {
		s.opts.onScroll(to)
	}
}

// set goes to next, or asks the parent for its offset, and reports whether that is another offset.
func (s *scroller) set(next scrollPos) bool {
	cur := s.opts.pos.Current
	moved := next.offset() != cur.offset()
	if next != cur && !(s.opts.owned && moved) {
		s.opts.pos.Current = next
		s.refresh(incrementCounter)
	}
	if moved {
		s.report(next.offset())
	}
	return moved
}

// place scrolls to an offset, which shows item as align says, or -1.
func (s *scroller) place(x, top, item int, align ScrollAlign) bool {
	if s.opts.aim != nil {
		s.opts.aim(item, align)
		if item >= 0 {
			s.refresh(incrementCounter)
		}
	}
	next := s.opts.pos.Current
	next.x, next.top = clamp(x, 0, s.opts.maxX), clamp(top, 0, s.maxTop)
	next.following, next.free = s.opts.follow && next.top == s.maxTop, true
	return s.set(next)
}

func (s *scroller) scroll(x, top int) bool { return s.place(x, top, -1, ScrollAlignAuto) }

func (s *scroller) toEnd() {
	s.place(s.opts.pos.Current.x, s.maxTop, s.opts.items-1, ScrollAlignEnd)
}

func (s *scroller) toIndex(i int, align ScrollAlign) {
	if s.opts.items <= 0 {
		return
	}
	i = clamp(i, 0, s.opts.items-1)
	first, rows := i, 1
	if s.opts.span != nil {
		first, rows = s.opts.span(i)
	}
	if first < 0 {
		return
	}
	cur := s.opts.pos.Current
	top, align, moves := alignTop(first, first+rows, align, cur.top, s.opts.page)
	if !moves {
		i = -1
	}
	s.place(cur.x, top, i, align)
}

// keyDown scrolls by the keys that go through a view, unless there is nothing to scroll.
func (s *scroller) keyDown(ev *KeyEvent) {
	delta := navKey(ev, s.opts.total, s.opts.page, true)
	if delta == 0 || s.maxTop == 0 {
		return
	}
	ev.consume()
	if cur := s.opts.pos.Current; ev.Key == KeyEnd {
		s.toEnd()
	} else {
		s.scroll(cur.x, cur.top+delta)
	}
}

func (s *scroller) wheel(ev *MouseEvent) {
	wheelRows(func(delta int) bool {
		cur := s.opts.pos.Current
		top := clamp(cur.top+delta, 0, s.maxTop)
		return top != cur.top && s.scroll(cur.x, top)
	})(ev)
}

// alignTop returns the top row that puts the rows from first to end into a view of page rows as align
// says, and how it did that for [ScrollAlignAuto]. It reports false if they are in view as it is.
func alignTop(first, end int, align ScrollAlign, top, page int) (int, ScrollAlign, bool) {
	if align == ScrollAlignAuto {
		switch {
		case first >= top && end <= top+page, first <= top && end >= top+page:
			return top, align, false
		case first < top || end-first > page:
			align = ScrollAlignStart
		default:
			align = ScrollAlignEnd
		}
	}
	switch align {
	case ScrollAlignCenter:
		return first - (page-end+first)/2, align, true
	case ScrollAlignEnd:
		return end - page, align, true
	}
	return first, align, true
}

// Keep the grab point in terminal cells across renders. The scroll offset
// can be in cells or items, including lists with multi-row items.
func useScrollbar(c *Ctx, height, page, total, top int, scroll func(int)) Node {
	th := UseTheme(c)
	grab := UseRef(c, 0)
	hover, setHover := UseState(c, false)
	if height < 2 || page <= 0 || total <= page {
		return nil
	}
	size := min(height-1, max(1, int(math.Round(float64(height)*float64(page)/float64(total)))))
	limit, travel := total-page, height-size
	start := int(math.Round(float64(top) * float64(travel) / float64(limit)))
	seek := func(y int) {
		offset := max(0, min(travel, y-grab.Current))
		scroll(int(math.Round(float64(offset) * float64(limit) / float64(travel))))
	}
	// Right-aligned edge blocks keep clear breathing room between content cards and the
	// scrollbar track so the thumb never looks welded onto an adjacent panel edge.
	thumb := "▕"
	thumbCol := th.Scrollbar
	if hover {
		thumb = "▐"
		thumbCol = th.Primary
	}
	// Two plain runs keep the thumb independent of the track without
	// allocating wrapped Span slices for every screen row on scroll.
	column := func(mark string, rows int) string {
		return strings.Repeat(mark+"\n", rows-1) + mark
	}
	run := NewStyle().W(Cells(1)).WrapMode(WrapNone).IgnorePointer().Shrink(0).Decorative()
	return Box(Props{
		Style:        NewStyle().W(Cells(1)).H(Pct(100)).MinH(Cells(0)).Shrink(0).CursorShape(MouseShapeGrab).Clip(),
		OnMouseEnter: func(*MouseEvent) { setHover(true) },
		OnMouseLeave: func(*MouseEvent) { setHover(false) },
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button != MouseLeft {
				return
			}
			ev.StopPropagation()
			grab.Current = ev.LocalY - start
			if grab.Current < 0 || grab.Current >= size {
				grab.Current = size / 2
				seek(ev.LocalY)
			}
		},
		OnClick: func(ev *MouseEvent) { ev.StopPropagation() },
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag {
				ev.StopPropagation()
				seek(ev.LocalY)
			}
		},
	},
		Text(column("▕", height), run.H(Cells(height)).Absolute().TopOffset(0).LeftOffset(0).FGColor(th.BorderDisabled)),
		Text(column(thumb, size), run.H(Cells(size)).Absolute().TopOffset(start).LeftOffset(0).FGColor(thumbCol)),
	)
}

// enabledItem searches in the requested direction, returning fallback if none match. A nil disabled
// disables nothing.
func enabledItem(count, start, direction, fallback int, disabled func(int) bool) int {
	for i := start; i >= 0 && i < count; i += direction {
		if disabled == nil || !disabled(i) {
			return i
		}
	}
	return fallback
}

// nearestEnabled searches from start in dir, falling back to the opposite direction.
func nearestEnabled(count, start, dir, fallback int, disabled func(int) bool) int {
	if i := enabledItem(count, start, dir, -1, disabled); i >= 0 {
		return i
	}
	return enabledItem(count, start, -dir, fallback, disabled)
}

// moveEnabled returns the item that moving a selection from at by delta selects: the enabled one at or
// past the target, or else the nearest before it. With wrap, a single step past the last enabled item
// goes on from the other end.
func moveEnabled(count, at, delta int, wrap bool, disabled func(int) bool) int {
	dir, end := 1, 0
	if delta < 0 {
		dir, end = -1, count-1
	}
	start := clamp(at+delta, 0, count-1)
	if wrap && delta == dir && enabledItem(count, at+delta, dir, -1, disabled) < 0 {
		start = end
	}
	return nearestEnabled(count, start, dir, at, disabled)
}

// windowReveal adjusts top so index sel stays inside [top, top+page) while
// clamping top to [0, max(0, total-page)].
func windowReveal(top, sel, page, total int) int {
	return max(0, min(total-page, max(sel-page+1, min(top, sel))))
}

// windowRevealMargin behaves like windowReveal while keeping margin context rows
// above and below sel when possible.
func windowRevealMargin(top, sel, page, total, margin int) int {
	if margin <= 0 || page <= 1 {
		return windowReveal(top, sel, page, total)
	}
	if total <= page {
		return 0
	}
	m := min(margin, (page-1)/2)
	if sel-m < top {
		top = sel - m
	}
	if sel+m >= top+page {
		top = sel + m - page + 1
	}
	return max(0, min(total-page, top))
}

// viewRows returns how many rows of step cells fit into a view that r was measured for and that has h cells for
// them, and that height as [scrollerOpts] takes it. Before the first layout there are guess rows.
func viewRows(r Rect, h, step, guess int) (page, height int) {
	if r.W <= 0 && r.H <= 0 {
		return guess, -1
	}
	return max(1, h/step), max(0, h)
}

type rowWindowOpts struct {
	scrollerOpts
	key        string             // The query the rows are for. Another one shows them from the first, or the selected one.
	ranked     bool               // The best match for key is the first row, so that is selected for another key.
	item       func(row int) int  // The item in a row. By default an item is a row.
	row        func(item int) int // The row of an item, or -1.
	selected   *int               // The item a caller has selected. There is no selection if no row shows it.
	accepts    bool               // That caller always takes the selection it is offered through onSelect.
	wrap       bool               // A step past the last row leads to the first, and back.
	scrollOff  int                // Rows kept in view around the selection.
	disabled   func(row int) bool
	reveal     func(top, row int) int // Improves on a top that shows row, which is selected.
	focus      func()
	onSelect   func(row int, moved bool) bool // Called for each selection made. Reports whether it changed anything.
	onActivate func(row int)
}

// rowWindow is a scroller over rows, one of which is selected.
type rowWindow struct {
	*scroller
	opts rowWindowOpts
	end  int // The row after the last in view.
}

// useRowWindow puts a selection on top of [useScroller]. Keys and clicks move it, and the view goes
// along; the wheel, the scrollbar and a [ScrollHandle] move the view alone. While the end is followed,
// a selection on the last row stays on the last row.
func useRowWindow(c *Ctx, o rowWindowOpts) *rowWindow {
	w := &rowWindow{opts: o}
	o.resolve = w.resolve
	w.scroller = useScroller(c, o.scrollerOpts)
	w.end = min(o.total, w.top+o.page)
	return w
}

func (o *rowWindowOpts) itemOf(row int) int {
	if o.item == nil || row < 0 {
		return row
	}
	return o.item(row)
}

func (o *rowWindowOpts) rowOf(item int) int {
	if o.row == nil || item < 0 {
		return item
	}
	return o.row(item)
}

func (w *rowWindow) resolve(p *scrollPos) {
	o, last := &w.opts, w.opts.total-1
	fresh := p.key != o.key
	if fresh && !p.following {
		p.top, p.free = 0, false
	}
	p.key = o.key
	row := p.selected
	switch {
	case o.selected != nil:
		p.item = *o.selected
		if row = o.rowOf(p.item); row > last {
			row = -1
		}
	case p.following && !p.free:
		row = last
	case o.row == nil, o.ranked && !fresh:
		row = max(0, row)
	case o.ranked && o.key != "":
		row = 0
	default:
		if row = o.rowOf(p.item); p.item >= 0 || o.ranked {
			row = max(0, row)
		}
	}
	row = clamp(row, -1, last)
	if row >= 0 {
		row = nearestEnabled(o.total, row, 1, row, o.disabled)
	}
	if row != p.selected && !p.following || p.following && row == last {
		p.free = false
	}
	p.selected = row
	if o.selected == nil && (o.row == nil || o.ranked || p.following && !p.free) {
		p.item = o.itemOf(row)
	}
	if row >= 0 && !p.free {
		p.top = w.reveal(p.top, row)
	}
}

func (w *rowWindow) reveal(top, row int) int {
	o := &w.opts
	top = windowRevealMargin(top, row, o.page, o.total, o.scrollOff)
	if o.reveal != nil {
		top = clamp(o.reveal(top, row), 0, max(0, o.total-o.page))
	}
	return top
}

// point selects a row under the pointer, which leaves the view as it is.
func (w *rowWindow) point(row int) {
	next := w.opts.pos.Current
	next.selected, next.item, next.free = row, w.opts.itemOf(row), w.reveal(next.top, row) != next.top
	w.set(next)
}

// move selects a row and brings it into view. It reports whether that changed anything.
func (w *rowWindow) move(row int) bool {
	o, next := &w.opts, w.opts.pos.Current
	item := o.itemOf(row)
	moved := row != next.selected || item != next.item || o.selected != nil && item != *o.selected
	if o.selected == nil || o.accepts || row == next.selected {
		next.selected, next.item, next.free, next.following = row, item, false, o.follow && row == o.total-1
		next.top = w.reveal(next.top, row)
		w.set(next)
	}
	if o.onSelect != nil {
		return o.onSelect(row, moved)
	}
	return moved
}

func (w *rowWindow) moveBy(delta int) bool {
	o, at := &w.opts, w.opts.pos.Current.selected
	if at < 0 && delta == -1 {
		at = o.total
	}
	return o.total > 0 && w.move(moveEnabled(o.total, at, delta, o.wrap, o.disabled))
}

// nav moves by what [navKey] made of a key, and reports whether that was anything. A key that can
// move neither the selection nor the view goes on to what is around.
func (w *rowWindow) nav(ev *KeyEvent, delta int) bool {
	if delta == 0 {
		return false
	}
	if ev.Key == KeyPageDown && w.opts.pos.Current.selected < 0 {
		delta = 1
	}
	o := &w.opts
	movable := w.maxTop > 0 || enabledItem(o.total, 0, 1, -1, o.disabled) != enabledItem(o.total, o.total-1, -1, -1, o.disabled)
	if w.moveBy(delta) || movable {
		ev.consume()
	}
	return true
}

func (w *rowWindow) keyDown(ev *KeyEvent) {
	o := &w.opts
	if w.nav(ev, navKey(ev, o.total, o.page, true)) || ev.Key != KeyEnter || o.onActivate == nil || ev.Mod&(ModAlt|ModCtrl|ModSuper) != 0 {
		return
	}
	ev.consume()
	if i := w.opts.pos.Current.selected; i >= 0 && i < o.total {
		o.onActivate(i)
	}
}

// click selects and activates the row at the pointer. One delegated listener per viewport does: each
// row occupies an exact number of cells, so scrolling never needs to rebind per-row closures.
func (w *rowWindow) click(ev *MouseEvent) {
	i := w.top + ev.LocalY/max(1, w.opts.step)
	if ev.LocalY < 0 || i >= w.end {
		return
	}
	ev.StopPropagation()
	w.opts.focus()
	w.move(i)
	if w.opts.onActivate != nil {
		w.opts.onActivate(i)
	}
}
