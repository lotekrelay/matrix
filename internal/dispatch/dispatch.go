// Package dispatch routes input events through a DOM tree, runs default
// behaviors after handlers return, and manages focus, hover, drag, and tooltip state.
//
// Each [Dispatcher] owns one [fiber.Root]. The runtime feeds input events into it,
// calls [Dispatcher.Committed] after commits and layouts, and receives callbacks
// through [Config]. Dispatcher maintains runtime-driven node states such as
// [style.Hovered] and [style.Dragged].
//
// All methods must be called on the goroutine that owns the tree.
package dispatch

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/style"
)

// Config configures a [Dispatcher]. Tree and Root are required; all callback
// fields are optional. Callbacks run synchronously during dispatch and should
// avoid re-entering the dispatcher.
type Config struct {
	Tree *dom.Tree
	Root *fiber.Root

	// Fiber returns the fiber that created n so event handlers execute under its ownership.
	Fiber func(n *dom.Node) *fiber.Fiber

	SpatialNavigation bool // Enable Alt+Arrow directional focus movement.

	Invalidate     func()                       // Called when visual state changes and a new frame is needed.
	FocusChanged   func()                       // Called when [Dispatcher.Active] changes.
	PointerChanged func(shape style.MouseShape) // Called when the active mouse cursor shape changes.
	TooltipChanged func()                       // Called when [Dispatcher.Tooltip] changes.
}

// Dispatcher routes input events and manages interaction state for a single [fiber.Root].
type Dispatcher struct {
	config Config
	tree   *dom.Tree
	root   *fiber.Root

	lastInput time.Time
	path      []*dom.Node // Scratch stack of propagation paths for nested event dispatches.

	roots  []*listener // Root-level listeners in reverse registration order (LIFO).
	late   []*listener // Dynamic node listeners in registration order.
	lateOn map[*dom.Node][]*listener
	stale  bool // True when lateOn needs rebuilding after tree or listener changes.

	focus
	mouse
	drag    *drag
	held    keyHold
	tooltip tooltip
}

// New creates a [Dispatcher] initialized from config.
func New(config Config) *Dispatcher {
	d := &Dispatcher{config: config, tree: config.Tree, root: config.Root, lastInput: config.Root.Now()}
	d.focus.init()
	return d
}

// Close cancels all active timers. No further input may be dispatched after Close returns.
func (d *Dispatcher) Close() {
	d.endKey()
	d.tooltip.stopTimer()
}

// Committed synchronizes dispatch state with the committed, laid-out tree.
// Call Committed after commit and layout finish, before painting the frame.
// Because it may emit events, scroll nodes, or update node states, callers
// should re-render and call Committed again if additional work is scheduled.
func (d *Dispatcher) Committed() {
	d.stale = true
	d.repairFocus()
	d.settleMouse()
	d.settleTooltip()
	d.revealFocus()
}

// LastInput returns the timestamp of the most recent user input event,
// or the time d was created if no input has occurred.
func (d *Dispatcher) LastInput() time.Time { return d.lastInput }

// WindowFocus notifies d whether the terminal window has OS focus.
// Losing focus (or suspending to a child process) releases all held keys and
// mouse buttons, cancels any active drag, and hides tooltips because the
// terminal will not report release events while unfocused.
func (d *Dispatcher) WindowFocus(focused bool) {
	if focused {
		return
	}
	d.endKey()
	d.losePresses()
	d.hushTooltip()
}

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

// isElement reports whether n is a user element rather than the tree root or a portal container.
func (d *Dispatcher) isElement(n *dom.Node) bool {
	return n != nil && n.Portal() == nil && n != d.tree.Root()
}

func hostOf(n *dom.Node) *element.Host {
	if n == nil {
		return nil
	}
	h, _ := n.Shell().(*element.Host)
	return h
}

// ancestry returns n followed by its logical ancestors up to the root.
func ancestry(n *dom.Node) (nodes []*dom.Node) {
	for ; n != nil; n = n.LogicalParent() {
		nodes = append(nodes, n)
	}
	return nodes
}

// within reports whether n is equal to or a logical descendant of around.
func within(around, n *dom.Node) bool {
	for ; n != nil; n = n.LogicalParent() {
		if n == around {
			return true
		}
	}
	return false
}

// surviving returns the first node in an inner-to-outer path that has not been released.
func surviving(path []*dom.Node) *dom.Node {
	for _, n := range path {
		if !n.Released() {
			return n
		}
	}
	return nil
}

func isDisabled(n *dom.Node) bool { return n.State().Has(style.Disabled) }

// middle returns the center cell of n's visible rect, falling back to its full bounds.
func middle(n *dom.Node) style.Point {
	r := n.Visible()
	if r.Empty() {
		r = n.Bounds()
	}
	return style.Point{X: r.X + max(0, r.W-1)/2, Y: r.Y + max(0, r.H-1)/2}
}

// caretOf returns the screen coordinates of n's text caret if set and within n's content area.
func caretOf(n *dom.Node) (cell style.Point, ok bool) {
	at := n.Attrs().CaretAt
	if at == nil {
		return style.Point{}, false
	}
	scroll := n.Layout().Scroll
	cell = n.Content().Add(*at).Add(style.Point{X: -scroll.X, Y: -scroll.Y}).Point
	return cell, n.Content().Contains(cell)
}

func pointerAt(cell style.Point, button event.MouseButton) event.Pointer {
	return event.Pointer{Point: cell, Button: button}
}
