package dispatch

import (
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/style"
)

// keyHoldTime is how long style.Pressed remains active for keyboard clicks on terminals without key-release events.
const keyHoldTime = 120 * time.Millisecond

// keyHold tracks the pressed visual state of a keyboard-activated click (Enter or Space).
type keyHold struct {
	key      event.Key
	nodes    []*dom.Node // Nodes currently in style.Pressed.
	stop     func()      // Cancels the fallback release timer.
	releases bool        // True once the terminal is observed sending key-release events.
}

// Key dispatches a key press, repeat, or release event.
// It reports whether the event was handled (via PreventDefault or a built-in
// default action). When false, the runtime may handle global bindings such as Ctrl+C.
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
	// Show focus when the active node handles a key, unless an ancestor scroll
	// container consumed the key to scroll away from it.
	scrolled := out.stopped && out.stoppedAt != nil && out.stoppedAt != focused &&
		out.stoppedAt.Style().Overflow == style.OverflowScroll
	if focused != nil && focused == d.active && out.answered() && !scrolled {
		d.showFocus()
	}
	return ev.DefaultPrevented() || d.defaultOf(ev, focused)
}

// defaultOf runs built-in keyboard actions (Tab cycling, spatial navigation,
// Enter/Space activation, context menu, PageUp/PageDown) and reports whether one ran.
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

// pressKey activates a click on focused for Enter or Space when an ancestor
// listens for OnClick. Nodes with a text caret or disabled state are ignored.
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

// releaseKey clears the pressed state for key when tracking terminal key releases.
// Timer-backed holds expire on their timer instead.
func (d *Dispatcher) releaseKey(key event.Key) {
	if key == d.held.key && d.held.stop == nil {
		d.endKey()
	}
}

// endKey clears any active keyboard-pressed state and cancels its timer.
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

// LineFeed dispatches a raw \n byte first as Ctrl+J, and falls back to Enter
// if no handler consumes or stops propagation of Ctrl+J.
// It reports whether either event was handled, matching [Dispatcher.Key].
func (d *Dispatcher) LineFeed(l input.LineFeed) (done bool) {
	return d.Key(l.Key) || l.Key.PropagationStopped() || d.Key(l.Enter())
}
