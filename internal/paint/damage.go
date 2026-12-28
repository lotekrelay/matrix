package paint

import (
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

const (
	maxDamage   = 24 // Rectangles that are collected before they become one.
	maxRegions  = 12 // Regions that are painted one by one.
	maxAttempts = 8  // Times that a region is painted once more in a larger size.

	// regionCost is how many more cells to paint are worth one region less.
	regionCost = 48
)

// damage is the parts of the screen that have to be painted again.
type damage struct {
	rects []style.Rect
	moved bool // It comes from more than drawings, so text may have moved.
}

func area(r style.Rect) int { return r.W * r.H }

// add adds r, and reports whether there is anything to it.
func (d *damage) add(r style.Rect) bool {
	if r.Empty() {
		return false
	}
	if n := len(d.rects); n > 0 {
		last := &d.rects[n-1]
		if both := last.Union(r); both == *last || area(both) <= area(*last)+area(r) {
			*last = both
			return true
		}
	}
	if len(d.rects) >= maxDamage {
		var all style.Rect
		for _, o := range d.rects {
			all = all.Union(o)
		}
		d.rects = append(d.rects[:0], all)
	}
	d.rects = append(d.rects, r)
	return true
}

// addText is add for what is not a drawing.
func (d *damage) addText(r style.Rect) {
	if d.add(r) {
		d.moved = true
	}
}

// addTree adds what has changed in n since it was painted, and takes note of how it is going to be painted now.
func (p *Painter) addTree(n *dom.Node) {
	note := &n.Paint
	if !note.Pending || !n.Shown() {
		return // What is shown again later has not been painted then.
	}
	state := note.State
	note.State, note.Pending = dom.PaintClean, false
	if note.Stale {
		note.Stale = false
		p.markStale(n)
	}

	full := n.Extent().Intersect(n.Clip())
	var own style.Rect
	if n.DrawsItself() {
		own = full
	}
	damaged := false
	switch {
	case state == dom.PaintFresh:
		damaged = p.damage.add(own)
	case state == dom.PaintChanged:
		damaged = p.damage.add(note.Own)
		damaged = p.damage.add(full) || damaged
	case note.Bounds != n.Bounds() || note.Own != own:
		damaged = p.damage.add(note.Own)
		damaged = p.damage.add(own) || damaged
	}
	if damaged && n.Kind() != dom.Drawing {
		p.damage.moved = true
	}
	note.Bounds, note.Own = n.Bounds(), own

	for _, ch := range n.Children() {
		p.addTree(ch)
	}
	if state == dom.PaintChanged && n.Overflows() {
		for _, ch := range n.Children() {
			p.addOverflow(ch, full)
		}
	}
}

// addOverflow adds what n and the nodes in it draw outside of covered.
func (p *Painter) addOverflow(n *dom.Node, covered style.Rect) {
	if !n.Shown() {
		return
	}
	if own := n.Paint.Own; !own.Empty() && own.Intersect(covered) != own {
		p.damage.addText(own)
	}
	if bounds := n.Bounds(); !n.Overflows() && (bounds.Empty() || bounds.Intersect(covered) == bounds) {
		return
	}
	for _, ch := range n.Children() {
		p.addOverflow(ch, covered)
	}
}

// markStale notes that what n keeps as a layer is out of date, until the frame has been painted.
func (p *Painter) markStale(n *dom.Node) {
	data, ok := n.Paint.Data.(*nodeData)
	if ok && data.layer != nil && !data.layer.stale {
		data.layer.stale = true
		p.stale = append(p.stale, n)
	}
}

// settleStale ends what markStale has begun. A layer has been painted wherever it has changed, unless nothing of it
// shows, in which case it has missed the change.
func (p *Painter) settleStale() {
	for _, n := range p.stale {
		if data, ok := n.Paint.Data.(*nodeData); ok && data.layer != nil {
			data.layer.stale = false
			data.layer.valid = data.layer.valid && !n.Visible().Empty()
		}
	}
	clear(p.stale)
	p.stale = p.stale[:0]
}

// addPlace adds all that n, which has not moved, was painted on, for a reason that the tree does not know of.
func (p *Painter) addPlace(n *dom.Node) {
	own := n.Paint.Own
	p.damage.addText(own)
	if n.Overflows() {
		for _, ch := range n.Children() {
			p.addOverflow(ch, own)
		}
	}
	for up := n; up != nil; up = up.Parent() {
		p.markStale(up)
	}
}

// pulses reports whether n is a placeholder or has a ripple, and moves.
func pulses(n *dom.Node) bool {
	st := n.Style()
	return (st.Material == style.Skeleton || isRippling(st.Pixel.Ripple)) && !isStill(n.Theme())
}

// addPulses adds the placeholders and the ripples that have been painted, if they look different than they did with the
// given pulse and phase.
func (p *Painter) addPulses(pulse, phase float64) {
	kept := p.pulses[:0]
	for _, n := range p.pulses {
		if n.Released() || !n.Shown() || !pulses(n) {
			if data, ok := n.Paint.Data.(*nodeData); ok {
				data.pulses = false
			}
			continue
		}
		kept = append(kept, n)
		changed := p.phase != phase
		if n.Style().Material == style.Skeleton {
			changed = p.pulse != pulse
		}
		if changed {
			p.addPlace(n)
		}
	}
	clear(p.pulses[len(kept):])
	p.pulses = kept
}

// addOverlays adds the overlays that have changed since the last frame, and remembers what they are now. Those that are
// placeholders change if pulsed is true.
func (p *Painter) addOverlays(next []Overlay, pulsed bool) {
	for i := range max(len(p.overlays), len(next)) {
		was, is := i < len(p.overlays), i < len(next)
		if was && is && p.overlays[i].equal(&next[i]) && !(pulsed && next[i].pulses()) {
			continue
		}
		if was {
			p.damage.addText(p.overlays[i].extent())
		}
		if is {
			p.damage.addText(next[i].extent())
		}
	}
	clear(p.overlays)
	p.overlays = append(p.overlays[:0], next...)
}

// merge puts together what is cheaper to paint at once, and returns the regions that are left inside of screen.
func (d *damage) merge(screen style.Rect) []style.Rect {
	out := d.rects[:0]
	for _, r := range d.rects {
		if r = r.Intersect(screen); !r.Empty() {
			out = append(out, r)
		}
	}
	join := func(i, j int) {
		out[i] = out[i].Union(out[j])
		out[j] = out[len(out)-1]
		out = out[:len(out)-1]
	}
	extra := func(i, j int) int { return area(out[i].Union(out[j])) - area(out[i]) - area(out[j]) }
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(out); i++ {
			for j := i + 1; j < len(out); {
				if extra(i, j) <= regionCost {
					join(i, j)
					merged = true
					continue
				}
				j++
			}
		}
	}
	for len(out) > maxRegions {
		a, b := 0, 1
		for i := range out {
			for j := i + 1; j < len(out); j++ {
				if extra(i, j) < extra(a, b) {
					a, b = i, j
				}
			}
		}
		join(a, b)
	}
	d.rects = out
	return out
}
