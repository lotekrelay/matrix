package dom

import (
	"github.com/lotekrelay/matrix/style"
)

// slot is the place that a parent gives to a node, and all else that its layout depends on from outside.
type slot struct {
	box   style.Rect // Where it goes, as the parent is scrolled.
	room  style.Size // Most that the box could have had, which is more than it has if it is as large as its content.
	offer style.Size // What the parent offers, for the conditions in styles.
	clip  style.Rect // What everything around it leaves of the screen.
	runs  bool       // Text in it that is too long for its box goes on outside, since it can be scrolled to there.
}

// pass is a layout on its way.
type pass struct {
	tree *Tree

	// snap has everything go to its place at once, since the screen itself has another size.
	snap bool

	// all has every node laid out, since nodes have begun or ceased to be told more than their size.
	all bool

	// following is how many nodes there are around the current one whose size is on its way to another. What is in them
	// goes along instead of starting on its own.
	following int
}

// Layout lays out what has changed for a screen of the given size.
func (t *Tree) Layout(viewport style.Size) {
	if !t.dirty && t.viewport == viewport && !t.inline {
		return
	}
	p := t.begin(viewport, false)
	screen := style.Rect{Size: viewport}
	p.placeRoot(t.root, screen)
	for _, layer := range t.layers {
		p.placeRoot(layer, screen)
	}
}

// LayoutInline lays out what has changed for a screen of which the tree takes up no more rows than it needs, and
// returns how many those are, which is one at least. Layers have only these rows.
func (t *Tree) LayoutInline(screen style.Size) (rows int) {
	if t.dirty || t.viewport != screen || !t.inline {
		p := t.begin(screen, true)
		p.placeRoot(t.root, style.Rect{Size: screen})
		block := style.Rect{Size: style.Size{W: screen.W, H: t.inlineRows()}}
		for _, layer := range t.layers {
			p.placeRoot(layer, block)
		}
	}
	return t.inlineRows()
}

// inlineRows returns the rows down to the lowest child of the root.
func (t *Tree) inlineRows() (rows int) {
	for _, ch := range t.root.children {
		if ch.laid {
			rows = max(rows, ch.bounds.Bottom()+ch.shown.box.y.after)
		}
	}
	return max(1, min(rows, t.viewport.H))
}

// ContentHeight returns how many rows the tree likes to have at the given width, up to limit. It leaves out layers, and
// lays nothing out.
func (t *Tree) ContentHeight(width, limit int) (rows int) {
	t.generation++
	h, _ := t.root.measureAt(width, limit, 0)
	return max(1, min(h, limit))
}

func (t *Tree) begin(viewport style.Size, inline bool) *pass {
	snap := t.viewport != viewport || t.inline != inline
	t.viewport, t.inline = viewport, inline
	t.dirty = false
	t.generation++
	all := t.roomy > 0 != t.offers
	t.offers = t.roomy > 0
	return &pass{tree: t, snap: snap, all: all}
}

// settle lays out again what has changed since the last layout, if there has been one.
func (t *Tree) settle() {
	switch {
	case !t.dirty || !t.root.laid:
	case t.inline:
		t.LayoutInline(t.viewport)
	default:
		t.Layout(t.viewport)
	}
}

func (p *pass) placeRoot(n *Node, screen style.Rect) {
	p.place(n, slot{box: screen, room: screen.Size, offer: screen.Size, clip: screen})
}

// put places ch in its parent n, at a box that counts from the corner of the content and could have been as large as
// room.
func (p *pass) put(n, ch *Node, at style.Rect, room style.Size, clip style.Rect) {
	s, b := ch.look.style, &ch.look.box
	at = at.Add(n.content.Point).Add(s.Translate).Add(style.Point{X: -n.scroll.X, Y: -n.scroll.Y})
	if !b.sticky {
		at.X += b.x.shift(n.content.W)
		at.Y += b.y.shift(n.content.H)
	}
	p.place(ch, slot{box: at, room: room, offer: n.offered(), clip: clip, runs: n.letsRun()})
}

// letsRun reports whether text in the flow of n goes on outside of its box: what cuts it off first is something that
// scrolls to it.
func (n *Node) letsRun() bool {
	if b := &n.shown.box; b.clips {
		return b.scrolls
	}
	return n.slot.runs
}

// shift returns how far the offsets move a box from its place in the flow.
func (a *axis) shift(parent int) int {
	if a.start == style.Auto {
		return -signed(a.end, parent)
	}
	return signed(a.start, parent)
}

// offered returns the room that n offers its children: its content box, or as large as that could have been.
func (n *Node) offered() style.Size {
	if n.tree.roomy == 0 {
		return n.content.Size
	}
	w, h := n.shown.box.insets()
	return style.Size{W: max(n.content.W, n.given.W-w), H: max(n.content.H, n.given.H-h)}
}

// place gives n a slot. It lays n out only if that is needed, and moves it otherwise.
func (p *pass) place(n *Node, s slot) {
	if s.offer != n.fits || n.look != n.shown {
		p.dress(n, s.offer)
	}
	if n.laid && !n.dirty && !n.stale && !p.all && s == n.slot {
		return
	}
	last, scrolled := n.slot.clip, n.scroll
	n.dirty = n.dirty || s.runs != n.slot.runs
	n.slot = s
	box, room := p.glide(n)
	if n.Paint.Bounds != box || !n.laid {
		n.Paint.Pending = true
	}
	flow := n.unstuck()
	if n.laid && !n.dirty && !p.all && box.Size == flow.Size && room == n.given {
		by := style.Point{X: box.X - flow.X, Y: box.Y - flow.Y}
		if by != (style.Point{}) || s.clip != last {
			n.move(by, s.clip)
		}
		if n.stale {
			p.refresh(n)
		}
	} else {
		p.layOut(n, box, room)
	}
	if n.attrs.Kind == Text && n.scroll != scrolled {
		n.markPaint()
	}
	n.dirty, n.stale = false, false
	n.report()
}

// dress gives n the look that it has if its parent offers room.
func (p *pass) dress(n *Node, room style.Size) {
	n.offer(room)
	n.fits = room
	if n.look == n.shown {
		return
	}
	c := n.show(n.appearance())
	n.dirty = n.dirty || c&changesSize != 0
	n.stale = n.stale || c&changesReach != 0
	n.passOn(false)
}

// unstuck returns the bounds of n as they are without its being sticky.
func (n *Node) unstuck() style.Rect {
	return n.bounds.Add(style.Point{X: -n.stuck.X, Y: -n.stuck.Y})
}

// layOut lays n out in box, which could have been as large as room.
func (p *pass) layOut(n *Node, box style.Rect, room style.Size) {
	b := &n.shown.box
	was, ran := n.content.Size, n.run
	n.Paint.Pending, n.Paint.Stale = true, true
	n.laid, n.bounds, n.given, n.stuck = true, box, room, style.Point{}
	n.visible = box.Intersect(n.slot.clip)

	// Insets that are larger than the box leave empty content at its far end, not outside.
	insetW, insetH := b.insets()
	n.content = style.Rect{
		Point: style.Point{
			X: box.X + min(b.border.left+b.padding.left, box.W),
			Y: box.Y + min(b.border.top+b.padding.top, box.H),
		},
		Size: style.Size{W: max(0, box.W-insetW), H: max(0, box.H-insetH)},
	}
	n.flow = n.content.Size
	n.truncated = false
	n.scroll = style.Point{}
	if b.scrolls {
		n.scroll = style.Point{X: max(n.want.X, 0), Y: max(n.want.Y, 0)}
	}
	switch n.attrs.Kind {
	case Text:
		if n.placeText(); n.run != ran {
			n.markPaint()
		}
	case Drawing:
		if n.content.Size != was {
			n.Paint.Redraw = true
			n.markPaint()
		}
	case Box:
		p.placeChildren(n)
	}
	p.finish(n)
}

func (p *pass) placeChildren(n *Node) {
	if len(n.children) == 0 {
		return
	}
	room := n.offered()
	n.offerAll(room)
	clip := n.childClip()
	flows, absolute := false, false
	for _, ch := range n.children {
		switch {
		case ch.gone():
			p.tree.collapse(ch)
		case ch.look.box.absolute:
			absolute = true
		default:
			flows = true
		}
	}
	gliding := n.isResizing()
	if gliding {
		p.following++
	}
	if flows && n.look.box.display == style.DisplayGrid {
		n.flow = p.placeGrid(n, clip)
	} else if flows {
		n.flow = p.placeFlex(n, clip, room)
	}
	if absolute {
		p.placeAbsolute(n)
	}
	if gliding {
		p.following--
	}
}

// childClip returns what n, and what is around it, leave of the screen for the children in its flow.
func (n *Node) childClip() style.Rect {
	if n.shown.box.clips {
		return n.content.Intersect(n.slot.clip)
	}
	return n.slot.clip
}

// frame returns the box inside of the border of n. It is what absolute children are placed in, and what cuts them off.
func (n *Node) frame() style.Rect {
	b := &n.shown.box.border
	return style.Rect{
		Point: style.Point{X: n.bounds.X + min(b.left, n.bounds.W), Y: n.bounds.Y + min(b.top, n.bounds.H)},
		Size:  style.Size{W: max(0, n.bounds.W-b.across()), H: max(0, n.bounds.H-b.down())},
	}
}

// absoluteSize returns the length of an absolute child in a box of length cells: its own, or the one between its two
// offsets.
func (a *axis) absoluteSize(length int) (int, bool) {
	if v, ok := whole(a.size, length); ok {
		return a.clamp(v, length), true
	}
	if a.start != style.Auto && a.end != style.Auto {
		return a.clamp(max(0, length-signed(a.start, length)-signed(a.end, length)-a.margins()), length), true
	}
	return 0, false
}

// absoluteOffset returns where an absolute child of size cells goes in a box of length cells.
func (a *axis) absoluteOffset(size, length int) int {
	if a.start == style.Auto && a.end != style.Auto {
		return length - size - signed(a.end, length) - a.after
	}
	return signed(a.start, length) + a.before
}

// placeAbsolute places the absolute children of n against the sides of its frame. They do not scroll with the others.
func (p *pass) placeAbsolute(n *Node) {
	frame, clip := n.frame(), n.slot.clip
	if n.shown.box.clips {
		clip = frame.Intersect(clip)
	}
	for _, ch := range n.children {
		b := &ch.look.box
		if !b.absolute || ch.gone() {
			continue
		}
		var room style.Size
		w, hasW := b.x.absoluteSize(frame.W)
		h, hasH := b.y.absoluteSize(frame.H)
		if !hasW || !hasH {
			availW, availH := max(0, frame.W-b.x.margins()), max(0, frame.H-b.y.margins())
			if hasW {
				availW = w
			} else {
				room.W = b.x.clamp(availW, frame.W)
			}
			var in measurement
			w, in = ch.fitWidth(frame.W, availW, availW, availH, hasW, 0)
			if !hasH {
				h, room.H = b.y.clamp(in.h, frame.H), b.y.clamp(availH, frame.H)
			}
		}
		at := style.Rect{
			Point: style.Point{
				X: frame.X + b.x.absoluteOffset(w, frame.W), Y: frame.Y + b.y.absoluteOffset(h, frame.H),
			},
			Size: style.Size{W: w, H: h},
		}
		at = at.Add(ch.look.style.Translate)
		p.place(ch, slot{box: at, room: roomFor(n, at.Size, room), offer: n.offered(), clip: clip})
	}
}

// refresh places again those children of n that have changed, while n itself stays as it is.
func (p *pass) refresh(n *Node) {
	if b := &n.shown.box; b.scrolls {
		p.scrollBy(n, style.Point{X: max(n.want.X, 0) - n.scroll.X, Y: max(n.want.Y, 0) - n.scroll.Y})
	}
	for _, ch := range n.children {
		if ch.laid && (ch.dirty || ch.stale) {
			p.place(ch, ch.slot)
		}
	}
	p.finish(n)
}

// scrollBy scrolls the children in the flow of n by the given cells.
func (p *pass) scrollBy(n *Node, by style.Point) {
	if by == (style.Point{}) {
		return
	}
	n.scroll = n.scroll.Add(by)
	n.Paint.Stale = true
	back := style.Point{X: -by.X, Y: -by.Y}
	for _, ch := range n.children {
		if ch.laid && !ch.shown.box.absolute {
			ch.slot.box = ch.slot.box.Add(back)
			ch.move(back, ch.slot.clip)
		}
	}
}

// finish settles what the children of n decide once they have their place: how far it scrolls, where what is sticky
// goes, and whether something sticks out.
func (p *pass) finish(n *Node) {
	b := &n.shown.box
	n.full = n.flow
	if b.clips {
		n.addOverflow()
	}
	if b.scrolls {
		most := n.scrollMax()
		to := style.Point{X: min(max(n.want.X, 0), most.X), Y: min(max(n.want.Y, 0), most.Y)}
		p.scrollBy(n, style.Point{X: to.X - n.scroll.X, Y: to.Y - n.scroll.Y})
		if n.attrs.Scroll == nil {
			n.want = to
		}
	}
	if p.tree.sticky {
		if n.clipped && !b.clips {
			unstick(n, n)
		}
		if b.clips {
			n.stick()
		}
	}
	n.clipped = b.clips
	n.findOverflow()
	if n.attrs.Kind == Box {
		n.truncated = false
		for _, ch := range n.children {
			n.truncated = n.truncated || ch.truncated
		}
	}
}

// move moves n and all that is in it by the given cells, with clip as what is left of the screen for it.
func (n *Node) move(by style.Point, clip style.Rect) {
	n.bounds, n.content = n.bounds.Add(by), n.content.Add(by)
	n.slot.clip = clip
	n.visible = n.bounds.Intersect(clip)
	n.Paint.Pending = true
	n.report()
	if len(n.children) == 0 {
		return
	}
	clip = n.childClip()
	framed := n.slot.clip
	if n.shown.box.clips {
		framed = n.frame().Intersect(framed)
	}
	for _, ch := range n.children {
		if !ch.laid {
			continue
		}
		ch.slot.box = ch.slot.box.Add(by)
		if ch.shown.box.absolute {
			ch.move(by, framed)
		} else {
			ch.move(by, clip)
		}
	}
}

// addOverflow adds to what can be scrolled to in n that which sticks out of the lines or the tracks of its children, or
// of the children themselves, in so far as it is in the flow and nothing in between cuts it off.
func (n *Node) addOverflow() {
	origin := style.Point{X: n.content.X - n.scroll.X, Y: n.content.Y - n.scroll.Y}
	for _, ch := range n.children {
		if !ch.laid || ch.shown.box.absolute {
			continue
		}
		if reach := ch.reach(style.Point{}); !reach.Empty() {
			n.full.W = max(n.full.W, reach.Right()-origin.X)
			n.full.H = max(n.full.H, reach.Bottom()-origin.Y)
		}
	}
}

// mayReachOut reports whether something in n may stick out of it where it is without being sticky. What it is known to
// overflow counts what is sticky where that is held.
func (n *Node) mayReachOut() bool { return !n.shown.box.clips && (n.overflows || n.tree.sticky) }

// reach returns the box around n and what is in its flow and not cut off by it, all where they are without being
// sticky. What is around n is moved by stuck for that already.
func (n *Node) reach(stuck style.Point) style.Rect {
	stuck = stuck.Add(n.stuck)
	r := n.bounds.Union(n.running()).Add(style.Point{X: -stuck.X, Y: -stuck.Y})
	if !n.mayReachOut() {
		return r
	}
	for _, ch := range n.children {
		if ch.laid && !ch.shown.box.absolute {
			r = r.Union(ch.reach(stuck))
		}
	}
	return r
}

// findOverflow finds out whether anything in n paints outside of its bounds.
func (n *Node) findOverflow() {
	n.overflows = !n.run.Empty()
	if n.shown.box.clips {
		return
	}
	for _, ch := range n.children {
		if !ch.laid {
			continue
		}
		extent := ch.Extent()
		if ch.overflows && ch.attrs.Kind == Box || !extent.Empty() && extent.Intersect(n.bounds) != extent {
			n.overflows = true
			return
		}
	}
}

// collapse takes n and all that is in it off the screen.
func (t *Tree) collapse(n *Node) {
	if !n.laid && n.Paint.Own.Empty() {
		return
	}
	t.orphans = n.forget(t.orphans)
	n.placement = placement{}
	n.scroll = style.Point{}
	n.dirty = true
	n.halt()
	n.report()
	for _, ch := range n.children {
		t.collapse(ch)
	}
}

// origin returns the corner of the parent of n, as if that were not scrolled. Places that a transition moves n between
// count from there, so that it does not follow what happens around it.
func (n *Node) origin() style.Point {
	up := n.parent
	if up == nil {
		return style.Point{}
	}
	if n.shown.box.absolute {
		return up.bounds.Point
	}
	return style.Point{X: up.bounds.X - up.scroll.X, Y: up.bounds.Y - up.scroll.Y}
}
