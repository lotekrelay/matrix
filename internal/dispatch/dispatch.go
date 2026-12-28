// Package dispatch is what happens between an event and the program: it takes events through the tree, does what Matrix
// does with them after the handlers, and keeps the focus.
//
// A [Dispatcher] belongs to one root. The runtime hands it the input, tells it when the tree has changed, and hears by
// way of the [Config] what else is to be done. The states of nodes that only the runtime knows, from style.Hovered to
// style.Dragged, are its to set.
//
// All of it runs on the goroutine that has the tree.
package dispatch

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/style"
)

// Config configures a [Dispatcher]. Tree and Root are required, and any of the functions may be nil. They are called in
// the middle of things, so they should only take note.
type Config struct {
	Tree *dom.Tree   // The nodes on the screen.
	Root *fiber.Root // Runs the handlers, and has the clock.

	// Fiber returns the element that has put n in the tree, for handlers to be run as its.
	Fiber func(n *dom.Node) *fiber.Fiber

	SpatialNavigation bool // Lets Alt and an arrow key move the focus in that direction.

	Invalidate     func()                       // Something has changed that needs a frame.
	FocusChanged   func()                       // Dispatcher.Active returns another node.
	PointerChanged func(shape style.MouseShape) // The mouse pointer is to have another shape.
	TooltipChanged func()                       // Dispatcher.Tooltip returns something else.
}

// Dispatcher takes events to the handlers of one root.
type Dispatcher struct {
	config Config
	tree   *dom.Tree
	root   *fiber.Root

	lastInput time.Time
	path      []*dom.Node // Ways of the events that are being sent, one after the other.

	roots  []*listener // Listeners at the root, those added last first.
	late   []*listener // Listeners added to nodes, in the order in which they were.
	lateOn map[*dom.Node][]*listener
	stale  bool // What is in lateOn may be on other nodes now.

	focus
	mouse
	drag    *drag
	held    keyHold
	tooltip tooltip
}

// New returns a dispatcher for a tree in which nothing has happened yet.
func New(config Config) *Dispatcher {
	d := &Dispatcher{config: config, tree: config.Tree, root: config.Root, lastInput: config.Root.Now()}
	d.focus.init()
	return d
}

// Close stops all timers. After that there must be no more input.
func (d *Dispatcher) Close() {
	d.endKey()
	d.tooltip.stopTimer()
}

// Committed brings everything up to date with the tree. It is to be called after every commit and every layout, when
// both are done, before the frame is drawn. It can send events, scroll, and put nodes into states, so that there may be
// more to render and to lay out, which is to be followed by another call.
func (d *Dispatcher) Committed() {
	d.stale = true
	d.repairFocus()
	d.settleMouse()
	d.settleTooltip()
	d.revealFocus()
}

// LastInput returns when the user has last touched the keyboard or the mouse, or when d was made.
func (d *Dispatcher) LastInput() time.Time { return d.lastInput }

// WindowFocus tells whether the window of the terminal has the focus. While it does not, keys and buttons are let go of
// without the terminal telling, so losing it ends all that is held, and cancels a drag. The same goes for lending the
// terminal to another program.
func (d *Dispatcher) WindowFocus(focused bool) {
	if focused {
		return
	}
	d.endKey()
	d.losePresses()
	d.hushTooltip()
}

// noteInput notes that the user has done something.
func (d *Dispatcher) noteInput() {
	if now := d.root.Now(); now.After(d.lastInput) {
		d.lastInput = now
	}
	d.prior, d.flips = nil, 0
}

func (d *Dispatcher) invalidate() {
	if d.config.Invalidate != nil {
		d.config.Invalidate()
	}
}

// setState puts n into states or takes it out of them.
func (d *Dispatcher) setState(n *dom.Node, states style.State, on bool) {
	if n.SetState(states, on) {
		d.invalidate()
	}
}

func (d *Dispatcher) fiberOf(n *dom.Node) *fiber.Fiber {
	if n == nil || d.config.Fiber == nil {
		return nil
	}
	return d.config.Fiber(n)
}

// isElement reports whether n stands for an element, as opposed to the root and the containers of portals.
func (d *Dispatcher) isElement(n *dom.Node) bool {
	return n != nil && n.Portal() == nil && n != d.tree.Root()
}

// hostOf returns the public form of n, which is nil for nil.
func hostOf(n *dom.Node) *element.Host {
	if n == nil {
		return nil
	}
	h, _ := n.Shell().(*element.Host)
	return h
}

// ancestry returns n and the nodes around it, as events go.
func ancestry(n *dom.Node) (nodes []*dom.Node) {
	for ; n != nil; n = n.LogicalParent() {
		nodes = append(nodes, n)
	}
	return nodes
}

// within reports whether n is around or inside of it in the tree of elements.
func within(around, n *dom.Node) bool {
	for ; n != nil; n = n.LogicalParent() {
		if n == around {
			return true
		}
	}
	return false
}

// surviving returns the first of path, which leads outward, that is still in the tree.
func surviving(path []*dom.Node) *dom.Node {
	for _, n := range path {
		if !n.Released() {
			return n
		}
	}
	return nil
}

func isDisabled(n *dom.Node) bool { return n.State().Has(style.Disabled) }

// middle returns the cell in the middle of what can be seen of n, or else of all of it.
func middle(n *dom.Node) style.Point {
	r := n.Visible()
	if r.Empty() {
		r = n.Bounds()
	}
	return style.Point{X: r.X + max(0, r.W-1)/2, Y: r.Y + max(0, r.H-1)/2}
}

// caretOf returns the cell of the screen with the text caret of n, if it has one that is not scrolled away.
func caretOf(n *dom.Node) (cell style.Point, ok bool) {
	at := n.Attrs().CaretAt
	if at == nil {
		return style.Point{}, false
	}
	scroll := n.Layout().Scroll
	cell = n.Content().Add(*at).Add(style.Point{X: -scroll.X, Y: -scroll.Y}).Point
	return cell, n.Content().Contains(cell)
}

// pointerAt returns what a mouse event is about that no mouse has caused.
func pointerAt(cell style.Point, button event.MouseButton) event.Pointer {
	return event.Pointer{Point: cell, Button: button}
}
