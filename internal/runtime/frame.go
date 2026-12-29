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

// maxPasses limits consecutive render-and-layout iterations per frame to break
// infinite update loops.
const maxPasses = 8

// pacing tracks frame timing and animation scheduling.
type pacing struct {
	last   time.Time // Timestamp of the previous frame on r.clock.
	moving bool      // True if any animation was active during the previous frame.
	pulse  func()    // Cancels the scheduled timer for time-driven visuals, or nil.
}

// elapsed returns the delta since the previous frame and advances pacing.last.
// Coming out of an idle period, the delta is clamped to a single frame interval.
func (r *Root) elapsed() time.Duration {
	now := r.clock.Now()
	dt := max(now.Sub(r.last), 0)
	if !r.moving {
		dt = min(dt, r.opts.interval())
	}
	r.last = now
	return dt
}

// animating reports whether any frame callback, view transition, or style
// animation requires continuous frames.
func (r *Root) animating() bool {
	return !r.frames.empty() || len(r.views.all) > 0 || r.tree.Moving()
}

// pending reports whether queued render, layout, effect, paint, or console work
// requires a frame.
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

// draw advances animations by dt, settles rendering and layout, paints and
// transmits changes to the terminal, and flushes effects. Reentrant calls
// while a frame is already in progress are ignored.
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

// move advances active frame callbacks, view transitions, and DOM animations by dt.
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

// settle runs frame-priority rendering and layout passes until the tree
// stabilizes or maxPasses is reached.
func (r *Root) settle() {
	for range maxPasses {
		if r.fibers.Next() >= fiber.PriorityFrame {
			r.fibers.Work(nil)
			if r.fibers.Dead() {
				return
			}
		}
		if r.fibers.Next() == fiber.PriorityUrgent {
			continue // Layout effects scheduled urgent state updates; re-render before notifying watchers.
		}
		r.arrange()
		if r.fibers.Next() < fiber.PriorityFrame && !r.unsettled && !r.tree.NeedsLayout() {
			return
		}
	}
}

// settleUrgent flushes urgent updates and layout so the next input event
// observes up-to-date tree geometry and state.
func (r *Root) settleUrgent() {
	if r.fibers.Next() == fiber.PriorityUrgent || r.unsettled || r.tree.NeedsLayout() {
		r.settle()
	}
}

// layout places portals and computes tree geometry for the current screen mode.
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

// arrange recomputes layout if dirty and notifies OnLayout handlers, the
// event dispatcher, and registered watchers.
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

// Watch registers look to run after any commit or layout pass that can change
// node layout or state, and returns a function to unregister it. Watch must be
// called on r's goroutine.
func (r *Root) Watch(look func()) (stop func()) { return r.watchers.add(look) }

// area returns the drawable dimensions for the current frame.
func (r *Root) area() style.Size {
	size := r.viewport.Get()
	if r.inline {
		size.H = r.rows
	}
	return size
}

// send paints the current frame and writes the encoded diff to the terminal.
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

// paintOptions constructs the [paint.Options] for the current frame.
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

// imagesOf maps the screen graphics protocol to the painter's image layering mode.
func imagesOf(graphics screen.Graphics) paint.ImageKind {
	switch graphics {
	case screen.GraphicsNone:
		return paint.NoImages
	case screen.GraphicsKitty:
		return paint.ImagesUnder
	}
	return paint.ImagesOver
}

// waitForPulse schedules a redraw after d for self-updating visuals such as
// blinking cursors or animated sprites. A non-positive d cancels any pending timer.
func (r *Root) waitForPulse(d time.Duration) {
	if r.pulse != nil {
		r.pulse()
		r.pulse = nil
	}
	if d > 0 {
		r.pulse = r.clock.AfterFunc(d, func() { r.Post(func() { r.redraw = true }) })
	}
}

// Flush processes all pending work and draws the resulting frame without
// advancing the clock. It is intended for [Root.Drive] mode and is a no-op
// when called reentrantly on r's goroutine.
func (r *Root) Flush() { r.Step(0) }

// Redraw forces a full repaint and retransmission of the next frame. Under
// [Root.Drive], the redraw completes before Redraw returns.
func (r *Root) Redraw() {
	r.Do(func() {
		r.writer.Resized()
		r.redraw, r.repaint = true, true
	})
}

// Step advances animations by dt, processes pending work, and draws until the
// root settles. It is intended for [Root.Drive] mode and is a no-op on static
// roots or when called reentrantly on r's goroutine.
func (r *Root) Step(dt time.Duration) {
	if r.mine() || r.static {
		return
	}
	r.mounted()
	r.take(func() {
		// Cap iterations so non-terminating effect chains cannot hang Step.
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

// maxFlushes caps the number of settle iterations performed by [Root.Step].
const maxFlushes = 64

// ending tears down the root if it has been stopped and reports whether it stopped.
func (r *Root) ending() bool {
	if !r.stopped() {
		return false
	}
	r.finish()
	return true
}
