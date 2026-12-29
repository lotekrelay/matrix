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

// Focus moves focus to n. Focus must be called on r's goroutine.
func (r *Root) Focus(n *dom.Node) { r.events.Focus(n) }

// FocusIn focuses the first focusable node in nodes, or the last when last is
// true. FocusIn must be called on r's goroutine.
func (r *Root) FocusIn(nodes []*dom.Node, last bool) { r.events.FocusIn(nodes, last) }

// Blur removes focus from n if it is currently focused. Blur must be called on
// r's goroutine.
func (r *Root) Blur(n *dom.Node) { r.events.Blur(n) }

// BlurIn removes focus from whichever node in nodes currently holds it. BlurIn
// must be called on r's goroutine.
func (r *Root) BlurIn(nodes []*dom.Node) { r.events.BlurIn(nodes) }

// Click dispatches a click on n. Click must be called on r's goroutine.
func (r *Root) Click(n *dom.Node) { r.events.Click(n) }

// Listen attaches listeners (an *event.Listeners) to the nodes returned by
// nodes and returns a function to remove them.
func (r *Root) Listen(nodes func() []*dom.Node, listeners any) (remove func()) {
	if r.static {
		return func() {}
	}
	return r.events.Listen(nodes, listeners.(*event.Listeners))
}

// MoveFocus moves focus to the nearest focusable element in the direction
// toward and reports whether focus moved.
func (r *Root) MoveFocus(toward style.Side) (moved bool) {
	if r.static {
		return false
	}
	r.mounted()
	r.Do(func() { moved = r.events.MoveFocus(toward) })
	return moved
}

// Dispatch delivers ev as if it arrived from the terminal. Under [Root.Drive],
// Dispatch flushes resulting updates and draws the frame before returning.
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

// sent wraps an event injected via [Root.Dispatch] rather than read from the terminal.
type sent struct{ event.Event }

// handleAll drains the message queue. Urgent updates caused by one message
// settle before the next message runs; changes from the final message wait for
// the frame.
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

// filter passes ev through the configured input filter, if any.
func (r *Root) filter(ev event.Event) event.Event {
	if r.opts.Filter == nil {
		return ev
	}
	return r.opts.Filter(ev)
}

// receive runs ev through the input filter and dispatches it by type.
func (r *Root) receive(ev event.Event) {
	if size, ok := ev.(*event.ResizeEvent); ok && size.Resumed {
		r.resume() // Always restore terminal state even if the filter suppresses the resize event.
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

// key dispatches ev through the tree and applies default Ctrl+C / Ctrl+Z
// handling if unhandled and propagation was not stopped. It reports whether
// the key was handled.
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

// resize updates the viewport size and schedules a full relayout and repaint.
func (r *Root) resize(size style.Size) {
	if size.Empty() || size == r.viewport.Get() {
		return
	}
	r.viewport.Set(size)
	r.writer.Resized()
	r.relayout, r.repaint = true, true
}

// resume restores rendering state after returning from a suspended or lent
// terminal session and notifies [UseResume] listeners.
func (r *Root) resume() {
	r.away, r.moving = false, false
	r.terminal.Resumed()
	r.writer.Invalidate()
	r.relayout, r.repaint = true, true
	for _, w := range r.resumes.items {
		w.fn()
	}
}

// repairImages schedules a full repaint after the writer's retry backoff when
// the terminal reports a lost or rejected image. Images that remain rejected
// render as cells on the retry.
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

// Copy dispatches OnCopy handlers for n and writes the resulting text to the
// clipboard if allowed. Copy must be called on r's goroutine. Terminal write
// errors are ignored because the session retains the clipboard buffer locally.
func (r *Root) Copy(n *dom.Node, text string) {
	if text, ok := r.events.Copy(n, text); ok {
		_ = Clipboard{Root: r}.Write(text)
	}
}

// Cut dispatches OnCut handlers for n, writes the resulting text to the
// clipboard, and reports whether the caller should remove the cut text.
func (r *Root) Cut(n *dom.Node, text string) (ok bool) {
	if text, ok = r.events.Cut(n, text); ok {
		_ = Clipboard{Root: r}.Write(text)
	}
	return ok
}
