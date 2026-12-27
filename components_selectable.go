package matrix

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// SelectableProps configures a [Selectable] text-selection wrapper around read-only content.
type SelectableProps struct {
	ID            string       // Optional element identifier.
	Focusable     bool         // Makes it a focus target with a caret of its own, which the arrows, Home, and End move.
	AutoFocus     bool         // Requests focus automatically when mounted and Focusable is true.
	CopyOnRelease bool         // Automatically copy the selected text to the clipboard on mouse release.
	OnSelect      func(string) // Invoked when the selected text changes.
	// Invoked when selected text is copied, with the error if it did not reach the clipboard.
	OnCopy func(text string, err error)
	Style  Style // Wrapper layout style.
}

// Selectable wraps read-only children whose text can be selected and copied. A drag selects cells, a
// double click a word and a triple click a line; dragging on extends by the same unit, and scrolls the
// containers around it at their edges. Shift+click, and Shift with the arrows, Home, or End (Ctrl+Left and
// Ctrl+Right by word), extend the selection from where it was begun; keys do so where the focused element
// lets them through. Ctrl+C copies, as [SelectableProps.CopyOnRelease] does, and Escape or a press elsewhere
// clears.
//
// What is copied is the text of the [Text] and [RichText] nodes and border titles, not the cells that show
// it: a line that was wrapped is in one piece, an ellipsis stands for the text it replaces, and text scrolled
// out of view counts. Texts in one row are set apart by the columns between them. [Style.Decorative] text
// and graphics are left out, and so is what is not mounted, such as the rows a [Stream] or
// [VirtualList] has out of view. To select more than fits into a [ScrollView], put the Selectable inside it.
func Selectable(props SelectableProps, children ...Node) *Element {
	return selectableComp(props, children...)
}

// selectPoint is a place between the cells of a Selectable: before column x of row y of its content.
type selectPoint struct{ x, y int }

func (p selectPoint) less(q selectPoint) bool { return p.y < q.y || p.y == q.y && p.x < q.x }

// selectUnit is what a press selects and a drag extends by.
type selectUnit int

const (
	selectByCell selectUnit = iota
	selectByWord
	selectByLine
)

// textSelection is what lies between anchor and head in reading order. Every gesture only moves those.
type textSelection struct {
	anchor, head selectPoint
	from, to     selectPoint // The unit the selection was begun with, which stays selected on both sides of it.
	unit         selectUnit
	placed       bool   // There is a caret, at head, that keys can move.
	goal         OptInt // The column that moves from row to row aim for.
}

// caretAt returns an empty selection to be extended from p.
func caretAt(p selectPoint) textSelection {
	return textSelection{anchor: p, head: p, from: p, to: p, placed: true}
}

// extendTo moves the head to the far end of the unit [from, to).
func (s textSelection) extendTo(from, to selectPoint) textSelection {
	s.anchor, s.head, s.goal = s.from, to, OptInt{}
	if from.less(s.from) {
		s.anchor, s.head = s.to, from
	}
	return s
}

// span returns the selected range within a content of w by h cells.
func (s textSelection) span(w, h int) (from, to selectPoint) {
	within := func(p selectPoint) selectPoint {
		return selectPoint{clamp(p.x, 0, w), clamp(p.y, 0, max(0, h-1))}
	}
	from, to = within(s.anchor), within(s.head)
	if to.less(from) {
		from, to = to, from
	}
	return from, to
}

// selectScrollEvery is the time between two scroll steps of a drag that is held past an edge.
const selectScrollEvery = 50 * time.Millisecond

var selectableComp = Component(func(c *Ctx, p SelectableProps) Node {
	th := UseTheme(c)
	clip := UseClipboard(c)
	app := c.app()
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus, Disabled: !p.Focusable})
	node := UseRef(c, (*HostNode)(nil))
	measure, _ := UseMeasure(c)
	_, setScrolled := UseState(c, ScrollOffset{})
	sel, setSel := UseState(c, textSelection{})
	sel.placed = sel.placed || focus.Focused
	lastSelected := UseRef(c, "")
	held, grab := useHold(c, true, false)
	pointer := UseRef(c, selectPoint{}) // In the window.
	pulling, setPulling := UseState(c, false)
	pulls, pull := UseUpdater(c, uint64(0))

	selected := func(s textSelection) string {
		n := node.Current
		if n == nil || s.anchor == s.head {
			return ""
		}
		area := selectArea(n)
		from, to := s.span(area.W, area.H)
		return selectedText(selectCells(n, from.y, to.y), from, to, area.W)
	}
	update := func(next textSelection) {
		setSel(next)
		if p.OnSelect != nil {
			if text := selected(next); text != lastSelected.Current {
				lastSelected.Current = text
				p.OnSelect(text)
			}
		}
	}
	copySelected := func(s textSelection) bool {
		text := selected(s)
		if text == "" {
			return false
		}
		err := clip.Copy(text)
		if p.OnCopy != nil {
			p.OnCopy(text, err)
		}
		return true
	}
	// drag extends the selection to the cell in view that is nearest to the pointer.
	drag := func(s textSelection) textSelection {
		s = s.extendTo(unitAt(node.Current, cellAt(node.Current, pointer.Current), s.unit))
		update(s)
		return s
	}

	onKey := func(ev *KeyEvent) {
		if node.Current == nil || ev.DefaultPrevented() {
			return
		}
		empty := sel.anchor == sel.head
		switch {
		case !empty && ev.Matches("ctrl+c"):
			if copySelected(sel) {
				ev.consume()
			}
			return
		case !empty && ev.Key == KeyEscape && ev.Mod == ModNone:
			app.letGo(heldInput{})
			update(caretAt(sel.head))
			ev.consume()
			return
		case !sel.placed || !ev.Mod.Has(ModShift) && !focus.Focused:
			return
		}
		next := sel.move(node.Current, *ev)
		if next.head == sel.head && next.anchor == sel.anchor {
			return
		}
		ev.consume()
		update(next)
		area, from := selectArea(node.Current), node.Current
		if from.style.Overflow == OverflowScroll && len(from.children) > 0 {
			from = from.children[0]
		}
		app.revealThroughParents(from, Rect{X: area.X + min(next.head.x, area.W-1), Y: area.Y + next.head.y, W: 1, H: 1})
	}
	// Subscribing again when a selection activates places Selectable at the front of the
	// global key stack so Ctrl+C / Escape take precedence over ancestor shortcuts.
	useRootEvent(c, onKey, &app.keySubs[KeyPhaseBubble], sel.anchor != sel.head)
	useRootEvent(c, func(hit *HostNode) {
		app.mu.Lock()
		dragged := app.capturedNode
		app.mu.Unlock()
		if sel.placed && !isNodeMounted(node.Current, nil, hit) && !isNodeMounted(node.Current, nil, dragged) {
			cleared := caretAt(sel.head)
			cleared.placed = false
			update(cleared)
		}
	}, &app.pressSubs)

	var every time.Duration
	if held && pulling {
		every = selectScrollEvery
	}
	UseInterval(c, every, func() { pull(incrementCounter) })
	UseEffect(c, func() Cleanup {
		if held && pulling && node.Current != nil {
			drag(sel)
			setPulling(app.dragScroll(node.Current, pointer.Current.x, pointer.Current.y, false))
		}
		return nil
	}, pulls)

	style := p.Style
	if style.MouseShape == MouseShapeAuto {
		style.MouseShape = MouseShapeText
	}
	ref := useOnce(c, func() func(*HostNode) Cleanup {
		return func(n *HostNode) Cleanup {
			node.Current = n
			return measure(n)
		}
	})
	box := Props{
		ID:        focus.ID,
		Focusable: p.Focusable,
		AutoFocus: p.Focusable && p.AutoFocus,
		Ref:       ref,
		Style:     style,
		OnScroll:  setScrolled,
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button != MouseLeft {
				return
			}
			grab(heldInput{})
			pointer.Current = selectPoint{ev.X, ev.Y}
			setPulling(false)
			next := sel
			next.unit = selectUnit(max(0, ev.Clicks-1) % 3)
			from, to := unitAt(node.Current, cellAt(node.Current, pointer.Current), next.unit)
			switch {
			case ev.Mod.Has(ModShift) && sel.placed:
				next = next.extendTo(from, to)
			case next.unit == selectByCell:
				next = caretAt(from)
				next.to = to
			default:
				next = textSelection{anchor: from, head: to, from: from, to: to, placed: true, unit: next.unit}
			}
			update(next)
		},
		OnMouseMove: func(ev *MouseEvent) {
			if held && ev.Action == MouseDrag {
				pointer.Current = selectPoint{ev.X, ev.Y}
				setPulling(app.dragScroll(node.Current, ev.X, ev.Y, true))
				drag(sel)
			}
		},
		OnMouseUp: func(ev *MouseEvent) {
			if !held || !ev.releasesLeft() || sel.anchor == sel.head {
				return
			}
			last := sel
			if at := (selectPoint{ev.X, ev.Y}); pulling || at != pointer.Current {
				pointer.Current = at
				last = drag(sel)
			}
			if p.CopyOnRelease {
				copySelected(last)
			}
		},
	}

	if focus.Focused {
		box.OnKeyDown = onKey // Before another Selectable that still has a selection.
	}

	kids := slices.Clone(c.Children())
	if n := node.Current; n != nil {
		kids = append(kids, selectionOverlays(n, sel, focus.Focused, th.Primary)...)
	}
	return Box(box, kids...)
})

// selectArea returns where the content of n is in the window, scrolled out of view or not.
func selectArea(n *HostNode) Rect {
	r := n.contentRect
	if n.style.Overflow != OverflowHidden {
		r.W, r.H = max(r.W, n.contentW), max(r.H, n.contentH)
	}
	r.X, r.Y = r.X-n.scrollX, r.Y-n.scrollY
	return r
}

// cellAt returns the cell of n's content at place p of the window, or the nearest one in view.
func cellAt(n *HostNode, p selectPoint) selectPoint {
	area := selectArea(n)
	view := area
	for a := n; a != nil; a = a.parent {
		if r := view.Intersect(a.contentRect); clipsChildren(a) && !r.Empty() {
			view = r
		}
	}
	return selectPoint{
		x: clamp(p.x, view.X, max(view.X, view.Right()-1)) - area.X,
		y: clamp(p.y, view.Y, max(view.Y, view.Bottom()-1)) - area.Y,
	}
}

// selectCell is a piece of the text in a Selectable, mostly a grapheme cluster, and the cells that show
// it. It is w == 0 cells wide, between two others, if it does not show.
type selectCell struct {
	selectPoint
	w    int
	text string
	node *HostNode
	lead bool // The text was dropped between two lines.
	para int  // Rows that a paragraph was wrapped into have the same one.
	left int  // The column that the content of the node begins at.
}

func (c *selectCell) end() selectPoint { return selectPoint{c.x + c.w, c.y} }

// selectCells returns the text in rows top to bottom of root, node by node and in logical order.
func selectCells(root *HostNode, top, bottom int) []selectCell {
	area := selectArea(root)
	var cells []selectCell
	para := 0
	// add puts a text of n in the columns [x0, x1) of row y of the window, as far as they are in vis.
	add := func(n *HostNode, text string, x0, x1, y int, vis Rect) *selectCell {
		x0, x1 = clamp(x0, vis.X, vis.Right()), clamp(x1, vis.X, vis.Right())
		cells = append(cells, selectCell{selectPoint{x0 - area.X, y - area.Y}, x1 - x0, text, n, false, para, n.contentRect.X - area.X})
		return &cells[len(cells)-1]
	}
	// line adds a line of n and returns the columns that what is cut off after it has: those of the
	// ellipsis, or none at its end.
	line := func(n *HostNode, ln *textLine, x, y int, vis Rect) (x0, x1 int) {
		cols, shown := ln.columns(), ln.toks
		x0, x1 = x+ln.width, x+ln.width
		if ln.cut {
			last := len(shown) - 1
			x0, x1, shown = x+cols[last], x+cols[last]+1, shown[:last]
		}
		for i := range ln.lead {
			add(n, ln.lead[i].source(), x, x, y, vis).lead = true
		}
		for i := range shown {
			add(n, shown[i].source(), x+cols[i], x+cols[i]+shown[i].w, y, vis)
		}
		for i := range ln.rest {
			add(n, ln.rest[i].source(), x0, x1, y, vis)
		}
		return x0, x1
	}
	var visit func(n *HostNode, clip Rect)
	visit = func(n *HostNode, clip Rect) {
		if n.kind == kindBox {
			if title, x := borderTitle(n.rect, &n.style); title.width > 0 && !n.style.Morph && !n.style.Border.IsZero() &&
				n.rect.Y >= area.Y+top && n.rect.Y <= area.Y+bottom {
				para++
				// The blanks around it belong to the border.
				title.toks[0].text = ""
				if !title.cut {
					title.toks[len(title.toks)-1].text = ""
				}
				line(n, &title, x, n.rect.Y, clip.Intersect(n.rect))
			}
			if n != root && clipsChildren(n) {
				clip = clip.Intersect(n.contentRect)
			}
			for _, ch := range n.children {
				visit(ch, clip)
			}
			return
		}
		cr := n.contentRect
		vis := cr.Intersect(clip).Intersect(Rect{X: clip.X, Y: area.Y + top, W: clip.W, H: bottom - top + 1})
		if n.kind != kindText || n.style.Ornament || vis.Empty() {
			return
		}
		if !n.goesOn {
			para++
		}
		lines := n.textLines()
		x0, x1 := 0, 0
		for i := range lines {
			ln, y := &lines[i], cr.Y+min(i, cr.H-1)
			if i > 0 && slices.ContainsFunc(ln.lead, func(t textTok) bool { return t.r == '\n' }) {
				para++
			}
			switch {
			case y < vis.Y:
			case y >= vis.Bottom():
				return
			case i < cr.H:
				if i == cr.H-1 && len(lines) > cr.H && n.style.TextWrap != WrapNone {
					ln.ellipsize(cr.W)
				}
				x0, x1 = line(n, ln, cr.X+ln.indent(cr.W, n.style.TextAlign), y, vis)
			default: // It is cut off with what follows the last line there is room for.
				for _, toks := range [][]textTok{ln.lead, ln.toks, ln.rest} {
					for j := range toks {
						add(n, toks[j].source(), x0, x1, y, vis)
					}
				}
			}
		}
	}
	visit(root, area)
	return cells
}

// selectedText returns the text in [from, to) of a content w columns wide. The texts of the nodes come in
// the order they begin in, with the blanks and empty rows that are between them on the screen, but
// without the margin that all of them have.
func selectedText(cells []selectCell, from, to selectPoint, w int) string {
	// A selection of all of a row goes past what does not show at its ends.
	if from.x <= 0 {
		from.x = -1
	}
	if to.x >= w {
		to.x = w + 1
	}
	type piece struct {
		*selectCell // The first one.
		text        []byte
		right       int // Where the text in its first row ends.
		bottom      int
	}
	var pieces []piece
	for i := range cells {
		c := &cells[i]
		if !c.less(to) || !from.less(c.end()) {
			continue
		}
		last := len(pieces) - 1
		if last < 0 || pieces[last].node != c.node {
			if c.lead {
				continue // The text before it is not selected.
			}
			pieces = append(pieces, piece{selectCell: c, right: c.x})
			last++
		}
		p := &pieces[last]
		p.text, p.bottom = append(p.text, c.text...), c.y
		if c.y == p.y {
			p.x, p.right = min(p.x, c.x), max(p.right, c.x+c.w)
		}
	}
	slices.SortStableFunc(pieces, func(a, b piece) int { return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x)) })
	margin := w
	for i, p := range pieces {
		if i == 0 || p.y != pieces[i-1].y {
			margin = min(margin, p.left)
		}
	}
	var sb strings.Builder
	bottom := 0
	for i := range pieces {
		p, blanks := &pieces[i], 0
		switch {
		case i == 0:
			blanks = p.left - margin
			if p.y == from.y {
				blanks = p.left - max(margin, from.x)
			}
		case p.y == pieces[i-1].y:
			blanks = p.x - pieces[i-1].right
		case p.node.goesOn && p.left == pieces[i-1].left:
			sb.WriteString(p.node.lead)
		default:
			sb.WriteString(strings.Repeat("\n", max(1, p.y-bottom)))
			blanks = p.left - margin
		}
		sb.WriteString(strings.Repeat(" ", max(0, blanks)))
		sb.Write(p.text)
		bottom = max(bottom, p.bottom)
	}
	return sb.String()
}

// readingOrder returns cells row by row from left to right, and their texts, with an empty one between
// two paragraphs.
func readingOrder(cells []selectCell) (ordered []selectCell, texts []string) {
	slices.SortStableFunc(cells, func(a, b selectCell) int { return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x)) })
	for i, c := range cells {
		if i > 0 && c.para != cells[i-1].para {
			ordered, texts = append(ordered, selectCell{selectPoint: c.selectPoint}), append(texts, "")
		}
		ordered, texts = append(ordered, c), append(texts, c.text)
	}
	return ordered, texts
}

// unitAt returns the unit of n's content that cell p is in. Where there is no text that is the cell alone, or
// an empty range for words and lines.
func unitAt(n *HostNode, p selectPoint, unit selectUnit) (from, to selectPoint) {
	area := selectArea(n)
	if unit == selectByCell {
		for _, c := range selectCells(n, p.y, p.y) {
			if c.w > 0 && c.x <= p.x && p.x < c.x+c.w {
				return c.selectPoint, c.end()
			}
		}
		return p, selectPoint{p.x + 1, p.y}
	}
	cells, texts := readingOrder(selectCells(n, 0, area.H-1))
	if unit == selectByWord {
		i := slices.IndexFunc(cells, func(c selectCell) bool { return c.y == p.y && c.x <= p.x && p.x < c.x+c.w })
		if i < 0 || classifyWordCluster(texts[i]) == wordSpace {
			return p, p
		}
		return cells[prevWordBoundary(texts, i+1)].selectPoint, cells[nextWordBoundary(texts, i)-1].end()
	}
	paras := map[int]bool{}
	for _, c := range cells {
		if c.y == p.y && c.node != nil {
			paras[c.para] = true
		}
	}
	from, to = p, p
	for _, c := range cells {
		if c.node != nil && paras[c.para] {
			from, to = selectPoint{0, min(from.y, c.y)}, selectPoint{area.W, max(to.y, c.y)}
		}
	}
	return from, to
}

// move returns the selection after a key that moves the caret, and extends the selection if it is with Shift.
func (s textSelection) move(n *HostNode, ev KeyEvent) textSelection {
	area := selectArea(n)
	cells, texts := readingOrder(selectCells(n, 0, area.H-1))
	extend := ev.Mod.Has(ModShift)
	ev.Mod &^= ModShift
	from, to := s.span(area.W, area.H)
	at, goal := from, OptInt{}
	if s.anchor.less(s.head) {
		at = to
	}
	// The cells right before and behind the caret.
	before, behind := -1, -1
	rowX, rowEnd := area.W, 0
	for i, c := range cells {
		switch {
		case c.w == 0:
			continue
		case c.less(at):
			before = i
		}
		if behind < 0 && at.less(c.end()) {
			behind = i
		}
		if c.y == at.y {
			rowX, rowEnd = min(rowX, c.x), max(rowEnd, c.x+c.w)
		}
	}
	rows, vertical := rowMotion(ev, max(1, n.clipRect.H-1))
	switch {
	case vertical:
		if goal = s.goal; !goal.Set {
			goal = Int(at.x)
		}
		if y := clamp(at.y+rows, 0, max(0, area.H-1)); y != at.y {
			at = selectPoint{goal.Val, y}
			if at.x < area.W {
				if c, end := unitAt(n, at, selectByCell); end.x > at.x+1 || c.x < at.x {
					at = c
				}
			}
		}
	case ev.Matches("left") && !extend && from != to:
		at = from
	case ev.Matches("right") && !extend && from != to:
		at = to
	case ev.Matches("left") && before >= 0:
		at = cells[before].selectPoint
	case ev.Matches("right") && behind >= 0:
		at = cells[behind].end()
	case ev.Matches("ctrl+left") && before >= 0:
		at = cells[prevWordBoundary(texts, before+1)].selectPoint
	case ev.Matches("ctrl+right") && behind >= 0:
		at = cells[nextWordBoundary(texts, behind)-1].end()
	case ev.Matches("home") && rowEnd > 0:
		at.x = rowX
	case ev.Matches("end") && rowEnd > 0:
		at.x = rowEnd
	case ev.Matches("ctrl+home"):
		at = selectPoint{}
	case ev.Matches("ctrl+end"):
		at = selectPoint{area.W, max(0, area.H-1)}
	default:
		return s
	}
	if !extend {
		s.anchor = at
	}
	next := caretAt(s.anchor)
	next.head, next.goal = at, goal
	return next
}

// selectionOverlays returns what marks the selected cells of n, or the caret if it is to show and nothing
// is selected.
func selectionOverlays(n *HostNode, sel textSelection, caret bool, ink Color) []Node {
	area := selectArea(n)
	if area.Empty() {
		return nil
	}
	dx, dy := area.X-n.rect.X, area.Y-n.rect.Y
	var marks []Node
	mark := func(key string, r Rect, alpha float64) {
		if !r.Empty() {
			marks = append(marks, Box(Props{Key: key, Style: NewStyle().Absolute().IgnorePointer().BGColor(ink.Alpha(alpha)).
				LeftOffset(dx + r.X).TopOffset(dy + r.Y).W(Cells(r.W)).H(Cells(r.H))}))
		}
	}
	const tint = .32
	from, to := sel.span(area.W, area.H)
	switch {
	case from == to:
		if caret {
			mark("__matrix_sel_caret", Rect{X: min(from.x, area.W-1), Y: from.y, W: 1, H: 1}, .6)
		}
	case from.y == to.y:
		mark("__matrix_sel_top", Rect{X: from.x, Y: from.y, W: to.x - from.x, H: 1}, tint)
	default:
		mark("__matrix_sel_top", Rect{X: from.x, Y: from.y, W: area.W - from.x, H: 1}, tint)
		mark("__matrix_sel_mid", Rect{Y: from.y + 1, W: area.W, H: to.y - from.y - 1}, tint)
		mark("__matrix_sel_bot", Rect{Y: to.y, W: to.x, H: 1}, tint)
	}
	return marks
}
