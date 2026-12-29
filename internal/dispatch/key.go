package dispatch

import (
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/style"
)

// keyHoldTime is how long a key is taken to be held down on a terminal that does not report when it comes up.
const keyHoldTime = 120 * time.Millisecond

// keyHold is a key that clicks something and holds it down.
type keyHold struct {
	key      event.Key
	nodes    []*dom.Node // The nodes that are in style.Pressed.
	stop     func()      // Stops the timer that ends it.
	releases bool        // The terminal reports releases.
}

// Key deals with a key going down, repeating or coming up. It reports whether there is nothing more to do, because a
// handler has prevented the default or because the key has done something. If not, the runtime may have a use for it,
// such as Ctrl+C.
func (d *Dispatcher) Key(ev *event.KeyEvent) (done bool) {
	d.noteInput()
	if !ev.Repeat && (ev.Release || ev.Key == d.held.key) {
		d.releaseKey(ev.Key)
	}
	if ev.Release {
		d.held.releases = true
		send(d, d.active, ev, &ev.Propagation, nil, onKeyUp, urgent|user)
		return true
	}
	if ev.Key != event.KeyUnknown {
		d.keyboard = true
		d.hushTooltip()
	}
	if ev.Key == event.KeyEscape && d.cancelDrag() {
		return true
	}

	focused := d.active
	out := send(d, focused, ev, &ev.Propagation, nil, onKeyDown, urgent|user)
	// A key that the active node has acted on is use of the keyboard there. Those that nothing has taken are for the
	// program, and one that has scrolled something around the node must not bring it back into view.
	scrolled := out.stopped && out.stoppedAt != nil && out.stoppedAt != focused &&
		out.stoppedAt.Style().Overflow == style.OverflowScroll
	if focused != nil && focused == d.active && out.answered() && !scrolled {
		d.showFocus()
	}
	return ev.DefaultPrevented() || d.defaultOf(ev, focused)
}

// defaultOf does what a key does by itself, for the node that had the focus when it was pressed. It reports whether
// that is anything.
func (d *Dispatcher) defaultOf(ev *event.KeyEvent, focused *dom.Node) bool {
	switch {
	case ev.Key == event.KeyTab && ev.Mod == 0:
		return d.Cycle(false)
	case ev.Key == event.KeyTab && ev.Mod == event.ModShift,
		ev.Key == event.KeyBackTab && ev.Mod&^event.ModShift == 0:
		return d.Cycle(true)
	case ev.Mod == event.ModAlt && d.config.SpatialNavigation:
		if toward := sideOf(ev.Key); toward != 0 {
			return d.MoveFocus(toward)
		}
		return false
	case ev.Mod != 0 || focused == nil || focused != d.active:
		return false
	}
	switch ev.Key {
	case event.KeyEnter, event.KeySpace:
		return d.pressKey(ev, focused)
	case event.KeyMenu:
		at, ok := caretOf(focused)
		if !ok {
			at = middle(focused)
		}
		menu := &event.MouseEvent{Pointer: pointerAt(at, event.MouseRight), Action: event.MousePress, Clicks: 1}
		menu.TimeStamp = ev.TimeStamp
		return d.sendMouse(focused, menu, onContextMenu, urgent).ran
	case event.KeyPageUp:
		return d.scrollAround(focused, urgent, func(n *dom.Node) style.Point { return style.Point{Y: -page(n)} })
	case event.KeyPageDown:
		return d.scrollAround(focused, urgent, func(n *dom.Node) style.Point { return style.Point{Y: page(n)} })
	}
	return false
}

func sideOf(key event.Key) style.Side {
	switch key {
	case event.KeyUp:
		return style.Top
	case event.KeyRight:
		return style.Right
	case event.KeyDown:
		return style.Bottom
	case event.KeyLeft:
		return style.Left
	}
	return 0
}

// pressKey has Enter or Space click the active node, if something around it listens for clicks. Where the keys are
// text, they are not for what is around the text, and those on something disabled are for nobody.
func (d *Dispatcher) pressKey(ev *event.KeyEvent, focused *dom.Node) bool {
	if focused.Attrs().CaretAt != nil || isDisabled(focused) {
		return false
	}
	path := ancestry(focused)
	listens := 0
	for listens < len(path) && (!d.isElement(path[listens]) || !hears(d, path[listens], onClick)) {
		listens++
	}
	if listens == len(path) {
		return false
	}
	d.endKey()
	d.held.key, d.held.nodes = ev.Key, path[:listens+1]
	for _, n := range d.held.nodes {
		d.setState(n, style.Pressed, true)
	}
	if !d.held.releases {
		d.held.stop = d.root.After(nil, keyHoldTime, d.endKey)
	}
	at := pointerAt(middle(focused), event.MouseLeft)
	at.TimeStamp = ev.TimeStamp
	d.click(focused, at, 1)
	return true
}

// releaseKey ends the hold of key. One that is held for a time only goes on until that is over.
func (d *Dispatcher) releaseKey(key event.Key) {
	if key == d.held.key && d.held.stop == nil {
		d.endKey()
	}
}

// endKey ends the hold of whatever key it is.
func (d *Dispatcher) endKey() {
	h := &d.held
	if h.stop != nil {
		h.stop()
	}
	for _, n := range h.nodes {
		d.setState(n, style.Pressed, false)
	}
	h.key, h.nodes, h.stop = event.KeyUnknown, nil, nil
}

// LineFeed deals with a \n byte: as the Ctrl+J that it is, and if no handler has an answer to that, as Enter. It
// reports what [Dispatcher.Key] does.
func (d *Dispatcher) LineFeed(l input.LineFeed) (done bool) {
	return d.Key(l.Key) || l.Key.PropagationStopped() || d.Key(l.Enter())
}
