package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// maxPasses is how often in a row a frame renders what has come of laying out, before it is drawn as it is.
const maxPasses = 8

// pacing is when frames are drawn.
type pacing struct {
	last   time.Time // When the last frame was made, on the clock.
	moving bool      // Something was moving in the last frame.
	pulse  func()    // Stops the timer for what changes by itself, or nil.
}

// elapsed returns the time since the last frame for what moves, and begins the next one. After a rest that is the time
// of one frame at the most.
func (r *Root) elapsed() time.Duration {
	now := r.clock.Now()
	dt := max(now.Sub(r.last), 0)
	if !r.moving {
		dt = min(dt, r.opts.interval())
	}
	r.last = now
	return dt
}

// animating reports whether something moves on with every frame.
func (r *Root) animating() bool {
	return !r.frames.empty() || len(r.views.all) > 0 || r.tree.Moving()
}

// pending reports whether there is something to do that belongs into the next frame.
func (r *Root) pending() bool {
	if r.fibers.Next() >= fiber.PriorityFrame || r.fibers.HasEffects() || r.unsettled || r.relayout ||
		r.tree.NeedsLayout() {
		return true
	}
	if r.away {
		return false
	}
	return r.redraw || r.repaint || r.windows.changed || r.tree.NeedsPaint() || r.inline && r.printing()
}

// draw makes a frame: it moves on by dt what is in motion, renders and lays out what has changed, and sends what looks
// different. Called in the middle of another frame it does nothing, as that is still to be sent.
func (r *Root) draw(dt time.Duration) {
	if r.drawing {
		return
	}
	r.drawing = true
	defer func() { r.drawing = false }()

	r.move(dt)
	r.settle()
	if r.stopped() && r.fibers.Dead() {
		return
	}
	r.applyWindows()
	r.settle()
	if !r.away {
		r.send()
	}
	r.fibers.FlushEffects()
	r.moving = r.animating()
}

// move takes what is in motion on by dt.
func (r *Root) move(dt time.Duration) {
	if dt <= 0 {
		return
	}
	for _, f := range r.frames.items {
		f.fn(dt)
	}
	r.views.step(r, dt)
	r.tree.Advance(dt)
	r.events.Arrived(r.tree.Finished())
}

// settle renders and lays out until nothing is left that belongs into the next frame.
func (r *Root) settle() {
	for range maxPasses {
		if r.fibers.Next() >= fiber.PriorityFrame {
			r.fibers.Work(nil)
			if r.fibers.Dead() {
				return
			}
		}
		if r.fibers.Next() == fiber.PriorityUrgent {
			continue // Layout effects have set state. Nobody is told of what was before that.
		}
		r.arrange()
		if r.fibers.Next() < fiber.PriorityFrame && !r.unsettled && !r.tree.NeedsLayout() {
			return
		}
	}
}

// settleUrgent renders and lays out what an event has changed, so that the next one finds it done.
func (r *Root) settleUrgent() {
	if r.fibers.Next() == fiber.PriorityUrgent || r.unsettled || r.tree.NeedsLayout() {
		r.settle()
	}
}

// layout lays out the tree for the screen.
func (r *Root) layout() {
	r.host.placePortals()
	if r.static {
		r.layoutStill()
		return
	}
	size := r.viewport.Get()
	if r.inline {
		r.rows = r.tree.LayoutInline(size)
	} else {
		r.tree.Layout(size)
	}
	r.relayout = false
}

// arrange lays out what has changed, and tells everyone who wants to know.
func (r *Root) arrange() {
	r.host.placePortals()
	if r.relayout || r.tree.NeedsLayout() {
		r.layout()
		r.unsettled = true
	}
	if !r.unsettled {
		return
	}
	r.unsettled = false
	for _, n := range r.tree.Changed() {
		if tell, _ := n.Attrs().OnLayout.(func(element.Layout)); tell != nil {
			layout := element.Layout(n.Layout())
			r.fibers.Guard(r.FiberOf(n), func() { tell(layout) })
		}
	}
	r.events.Committed()
	for _, w := range r.watchers.items {
		w.fn()
	}
}

// Watch calls look after everything that can change the layout or the state of a node, until stop is called. It
// belongs to the goroutine of r.
func (r *Root) Watch(look func()) (stop func()) { return r.watchers.add(look) }

// area returns the size of what the tree is drawn in.
func (r *Root) area() style.Size {
	size := r.viewport.Get()
	if r.inline {
		size.H = r.rows
	}
	return size
}

// send paints what has changed and sends it to the terminal.
func (r *Root) send() {
	if r.terminal == nil || !r.output.wait(outputPatience) {
		return
	}
	full := r.repaint
	r.redraw, r.repaint, r.more = false, false, false
	if r.inline {
		r.printAbove()
	}
	result := r.painter.Paint(r.tree, r.area(), &r.frame, r.paintOptions(full))
	r.views.show(&r.painter)
	r.waitForPulse(result.Next)

	if r.output == nil {
		var out []byte
		out, r.more = r.writer.Encode(nil, &r.frame)
		r.wrote(r.terminal.WriteFrame(out))
		return
	}
	var out []byte
	out, r.more = r.writer.Encode((<-r.output.slot)[:0], &r.frame)
	if len(out) == 0 {
		r.output.slot <- out
		return
	}
	r.output.frames <- out
}

// paintOptions returns what the painter has to know beside the tree.
func (r *Root) paintOptions(full bool) *paint.Options {
	caps := r.shownCaps()
	o := &paint.Options{
		FG: caps.Foreground, BG: caps.Background, Full: full, Now: r.clock.Now().Sub(r.start),
		Images: imagesOf(r.writer.Graphics()), Cell: caps.Cell, Rejected: r.rejects,
		Colorless: caps.ColorProfile >= session.ProfileNone,
	}
	if !r.inline && !r.static {
		o.Page = r.tree.Root().Theme().BG
	}
	if r.events != nil {
		o.Caret = r.events.Active()
		o.Overlays = r.overlays()
	}
	return o
}

// imagesOf returns where the painter can put images on a terminal that shows them in a way.
func imagesOf(graphics screen.Graphics) paint.ImageKind {
	switch graphics {
	case screen.GraphicsNone:
		return paint.NoImages
	case screen.GraphicsKitty:
		return paint.ImagesUnder
	}
	return paint.ImagesOver
}

// waitForPulse has another frame drawn after d, for what looks different by then without any change.
func (r *Root) waitForPulse(d time.Duration) {
	if r.pulse != nil {
		r.pulse()
		r.pulse = nil
	}
	if d > 0 {
		r.pulse = r.clock.AfterFunc(d, func() { r.Post(func() { r.redraw = true }) })
	}
}

// Flush does all that there is to do right now, and draws it. Time does not pass. It is for a root that is driven by
// hand. Called from inside of what the root is doing, it does nothing.
func (r *Root) Flush() { r.Step(0) }

// Redraw has all of the next frame painted and sent again, as after a change of the size, when nobody knows what the
// terminal shows. In a root that is driven by hand that is done when it returns.
func (r *Root) Redraw() {
	r.Do(func() {
		r.writer.Resized()
		r.redraw, r.repaint = true, true
	})
}

// Step is [Root.Flush] for the frame after a time dt has passed on the clock. What is in motion moves on by that.
func (r *Root) Step(dt time.Duration) {
	if r.mine() || r.static {
		return
	}
	r.mounted()
	r.take(func() {
		// A program that never comes to rest, such as one with an effect that sets off another one, is left at that.
		for range maxFlushes {
			r.handleAll()
			if r.ending() {
				return
			}
			r.draw(dt)
			dt = 0
			r.fibers.Work(nil)
			if r.ending() || r.queue.empty() && !r.pending() && r.fibers.Next() == fiber.PriorityNone {
				return
			}
		}
	})
}

// maxFlushes is how many frames [Root.Step] draws at the most.
const maxFlushes = 64

// ending takes down a root that is driven by hand once it is to end, and reports whether it is.
func (r *Root) ending() bool {
	if !r.stopped() {
		return false
	}
	r.finish()
	return true
}
