package runtime

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dispatch"
	"github.com/lotekrelay/matrix/internal/dispatch/late"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

var (
	_ handle.Runner = (*Root)(nil)
	_ late.Owner    = (*Root)(nil)
)

func (r *Root) newDispatcher(fibers *fiber.Root) *dispatch.Dispatcher {
	return dispatch.New(dispatch.Config{
		Tree: r.tree, Root: fibers, Fiber: r.FiberOf, SpatialNavigation: r.opts.SpatialNavigation,
		Invalidate:   func() { r.unsettled = true },
		FocusChanged: func() { r.active.Set(hostOf(r.events.Active())) },
		PointerChanged: func(shape style.MouseShape) {
			if r.terminal != nil {
				r.terminal.SetPointer(shape)
			}
		},
		TooltipChanged: func() { r.redraw = true },
	})
}

// Focus moves the focus to n. Like the methods below, it belongs to the goroutine of r.
func (r *Root) Focus(n *dom.Node) { r.events.Focus(n) }

// FocusIn moves the focus to the first node in nodes that can have it, or with last to the last one.
func (r *Root) FocusIn(nodes []*dom.Node, last bool) { r.events.FocusIn(nodes, last) }

// Blur takes the focus away from n, if it has it.
func (r *Root) Blur(n *dom.Node) { r.events.Blur(n) }

// BlurIn takes the focus away from whatever has it in nodes.
func (r *Root) BlurIn(nodes []*dom.Node) { r.events.BlurIn(nodes) }

// Click does what a click on n does.
func (r *Root) Click(n *dom.Node) { r.events.Click(n) }

// Listen has listeners, an *event.Listeners, hear the events of whatever nodes returns, until remove is called.
func (r *Root) Listen(nodes func() []*dom.Node, listeners any) (remove func()) {
	if r.static {
		return func() {}
	}
	return r.events.Listen(nodes, listeners.(*event.Listeners))
}

// MoveFocus moves the focus to the nearest element toward a side, and reports whether there is one.
func (r *Root) MoveFocus(toward style.Side) (moved bool) {
	if r.static {
		return false
	}
	r.mounted()
	r.Do(func() { moved = r.events.MoveFocus(toward) })
	return moved
}

// Dispatch handles ev as if it came from the terminal. In a root that is driven by hand all that comes of it is on the
// screen when this returns.
func (r *Root) Dispatch(ev event.Event) {
	if ev == nil || r.static {
		return
	}
	if !r.driven() {
		r.queue.push(sent{ev})
		return
	}
	r.Do(func() { r.handle(sent{ev}) })
}

// sent is an event that did not come from the terminal.
type sent struct{ event.Event }

// handleAll handles what is waiting. The last of what it changes is left to be rendered with the frame.
func (r *Root) handleAll() {
	for !r.stopped() {
		msg, ok := r.queue.pop()
		if !ok {
			return
		}
		r.settleUrgent()
		if r.fibers.Dead() {
			return
		}
		r.handle(msg)
	}
}

// handle handles one message.
func (r *Root) handle(msg any) {
	switch msg := msg.(type) {
	case call:
		msg()
	case sent:
		if size, ok := msg.Event.(*event.ResizeEvent); ok && r.terminal != nil {
			r.terminal.SetSize(size.Size)
		}
		r.receive(msg.Event)
	case *event.WheelEvent:
		dispatch.Notches(msg)
		r.receive(msg)
	case event.Event:
		r.receive(msg)
	case input.LineFeed:
		if key, _ := r.filter(msg.Key).(*event.KeyEvent); key != nil && !r.key(key) && !key.PropagationStopped() {
			if enter, _ := r.filter(msg.Enter()).(*event.KeyEvent); enter != nil {
				r.key(enter)
			}
		}
	case input.WindowFocus:
		r.focused.Set(msg.Focused)
		r.events.WindowFocus(msg.Focused)
	case input.GraphicsReply:
		if !msg.OK {
			r.repairImages(msg.Image)
		}
	case session.CapsFound:
		r.terminal.Adopt()
		r.capsChanged()
		r.repaint = true
	case session.SuspendAsked:
		_ = r.lend((*session.Session).SuspendAsked)
	case session.InputEnded:
		if msg.Signaled {
			r.interrupted.Store(true)
		}
		r.stop()
	}
}

// filter returns the event to go on with in place of ev, or nil.
func (r *Root) filter(ev event.Event) event.Event {
	if r.opts.Filter == nil {
		return ev
	}
	return r.opts.Filter(ev)
}

// receive takes an event through the filter and to where it is for.
func (r *Root) receive(ev event.Event) {
	if size, ok := ev.(*event.ResizeEvent); ok && size.Resumed {
		r.resume() // That has happened, whatever the filter makes of it.
	}
	switch ev := r.filter(ev).(type) {
	case *event.KeyEvent:
		r.key(ev)
	case *event.MouseEvent:
		r.noteInput()
		r.events.Mouse(ev)
	case *event.WheelEvent:
		r.noteInput()
		r.events.Wheel(ev)
	case *event.ClipboardEvent:
		r.noteInput()
		if files := droppedFiles(ev.Text); files != nil {
			r.events.Files(files, nil, ev.Text)
		} else {
			r.events.Paste(ev)
		}
	case *event.DragEvent:
		r.noteInput()
		if len(ev.Files) > 0 {
			r.events.Files(ev.Files, &ev.Point, "")
		}
	case *event.ResizeEvent:
		r.resize(ev.Size)
	}
}

// key takes a key through the tree, and does what it does if nothing there has a use for it. It reports whether it has
// done anything.
func (r *Root) key(ev *event.KeyEvent) (done bool) {
	r.noteInput()
	if r.events.Key(ev) {
		return true
	}
	switch {
	case ev.PropagationStopped():
		return false
	case ev.Matches("ctrl+c"):
		r.interrupt()
	case ev.Matches("ctrl+z"):
		_ = r.lend((*session.Session).Suspend)
	default:
		return false
	}
	return true
}

// resize has the tree drawn at another size.
func (r *Root) resize(size style.Size) {
	if size.Empty() || size == r.viewport.Get() {
		return
	}
	r.viewport.Set(size)
	r.writer.Resized()
	r.relayout, r.repaint = true, true
}

// resume draws everything anew, as the terminal is back from another program.
func (r *Root) resume() {
	r.away, r.moving = false, false
	r.terminal.Resumed()
	r.writer.Invalidate()
	r.relayout, r.repaint = true, true
	for _, w := range r.resumes.items {
		w.fn()
	}
}

// repairImages sends images again that the terminal has lost or rejected, once it is time for that. All is painted
// anew for it, as what the terminal keeps rejecting is drawn with cells then.
func (r *Root) repairImages(id uint32) {
	wait, missing := r.writer.GraphicsError(id)
	if !missing || r.repairs {
		return
	}
	r.repairs = true
	r.clock.AfterFunc(wait, func() {
		r.Post(func() { r.repairs, r.redraw, r.repaint = false, true, true })
	})
}

// Copy puts text on the clipboard for the node n that shows it, once the handlers around n for OnCopy have had their
// say. It belongs to the goroutine of r. An error of the terminal does not matter, as the program can still paste it.
func (r *Root) Copy(n *dom.Node, text string) {
	if text, ok := r.events.Copy(n, text); ok {
		_ = Clipboard{Root: r}.Write(text)
	}
}

// Cut is [Root.Copy] for text that is about to be cut. It reports whether that is to go on.
func (r *Root) Cut(n *dom.Node, text string) (ok bool) {
	if text, ok = r.events.Cut(n, text); ok {
		_ = Clipboard{Root: r}.Write(text)
	}
	return ok
}
