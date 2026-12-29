// Package handle implements the operations backing element.Host and
// element.FragmentHandle. It exists as a separate package to break the import
// cycle between package element and package runtime.
//
// All functions accept a nil host as a no-op and are safe to call from any
// goroutine; tree reads and mutations are scheduled on the owning [Runner]'s
// goroutine.
package handle

import (
	"reflect"
	"slices"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// NodeOf extracts the underlying [*dom.Node] from an *element.Host, returning
// nil for a nil host. Package element initializes this function during init.
var NodeOf func(host any) *dom.Node

// FiberOf extracts the underlying [*fiber.Fiber] from an element.FragmentHandle,
// or returns nil for other values. Package element initializes this function during init.
var FiberOf func(target any) *fiber.Fiber

// Runner is the runtime interface implemented by a [dom.Tree] owner.
type Runner interface {
	// Look runs fn on the tree's owning goroutine and waits for it to finish.
	// If the program exits before fn starts, fn is not called.
	Look(fn func())

	// Do runs a mutating fn on the tree's owning goroutine and marks the tree
	// unsettled.
	Do(fn func())

	FiberOf(n *dom.Node) *fiber.Fiber // Returns the fiber that created n, or nil.

	Focus(n *dom.Node)                    // Moves focus to n.
	FocusIn(nodes []*dom.Node, last bool) // Focuses the first focusable node in nodes, or the last when last is true.
	Blur(n *dom.Node)                     // Removes focus from n if it is focused.
	BlurIn(nodes []*dom.Node)             // Removes focus from whichever node in nodes is focused.
	Click(n *dom.Node)                    // Dispatches a click on n.

	// Watch registers look to run after commits or layout passes that can
	// change node layout or state, returning a function to unregister it.
	Watch(look func()) (stop func())
}

func runnerOf(n *dom.Node) Runner {
	r, _ := n.Tree().Owner.(Runner)
	return r
}

// look runs read on h's node via its owning Runner.
func look[T any](h any, read func(n *dom.Node) T) (value T) {
	n := NodeOf(h)
	if n == nil {
		return value
	}
	if r := runnerOf(n); r != nil {
		r.Look(func() { value = read(n) })
	}
	return value
}

// do runs fn on h's node via its owning Runner.
func do(h any, fn func(r Runner, n *dom.Node)) {
	n := NodeOf(h)
	if n == nil {
		return
	}
	if r := runnerOf(n); r != nil {
		r.Do(func() { fn(r, n) })
	}
}

// ID implements element.Host.ID.
func ID(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().ID }) }

// Tag implements element.Host.Tag.
func Tag(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().Tag }) }

// Role implements element.Host.Role.
func Role(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().Role }) }

// Label implements element.Host.Label.
func Label(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().Label }) }

// Text implements element.Host.Text.
func Text(h any) string { return look(h, (*dom.Node).TextContent) }

// State implements element.Host.State.
func State(h any) style.State { return look(h, (*dom.Node).State) }

// Layout implements element.Host.Layout.
func Layout(h any) dom.Layout { return look(h, (*dom.Node).Layout) }

// Parent implements element.Host.Parent.
func Parent[H any](h H) H {
	return look(h, func(n *dom.Node) (parent H) {
		up := n.LogicalParent()
		if up == nil || up.Portal() != nil || up == n.Tree().Root() {
			return parent
		}
		return up.Shell().(H)
	})
}

// Contains implements element.Host.Contains.
func Contains(h, other any) bool {
	o := NodeOf(other)
	return look(h, func(n *dom.Node) bool { return o != nil && n.Contains(o) })
}

// Focus implements element.Host.Focus.
func Focus(h any) { do(h, func(r Runner, n *dom.Node) { r.Focus(n) }) }

// Blur implements element.Host.Blur.
func Blur(h any) { do(h, func(r Runner, n *dom.Node) { r.Blur(n) }) }

// Click implements element.Host.Click.
func Click(h any) { do(h, func(r Runner, n *dom.Node) { r.Click(n) }) }

// ScrollTo implements element.Host.ScrollTo.
func ScrollTo(h any, offset style.Point) {
	do(h, func(_ Runner, n *dom.Node) { n.Tree().ScrollTo(n, offset) })
}

// ScrollIntoView implements element.Host.ScrollIntoView.
func ScrollIntoView(h any, align style.Align) {
	do(h, func(_ Runner, n *dom.Node) { n.Tree().ScrollIntoView(n, align) })
}

// Read implements element.Host.Read.
func Read[T any](h any, source state.Usable[T]) (value T) {
	do(h, func(r Runner, n *dom.Node) {
		if f := r.FiberOf(n); f != nil {
			value = usable.Read(f.Root().Peek(f), source)
		}
	})
	return value
}

// Hosts returns a single-element slice containing h, or nil if h has no node.
func Hosts[H any](h H) []H {
	if NodeOf(h) == nil {
		return nil
	}
	return []H{h}
}

// AtEnd reports whether scroll has reached or passed the vertical maximum most.
func AtEnd(scroll, most style.Point) bool { return scroll.Y >= most.Y }

// watched keys a [Watch] subscription by ref pointer and result type.
type watched struct {
	ref  any
	what reflect.Type
}

// Watch returns a [state.Usable] that derives a value from ref via read and
// re-renders subscribers when the result changes. It yields the zero value of T
// while ref is nil or unset.
func Watch[M any, T comparable](ref *state.RefObject[M], read func(handle M) T) state.Usable[T] {
	now := func() (value T) {
		if ref == nil || reflect.ValueOf(&ref.Current).Elem().IsZero() {
			return value
		}
		return read(ref.Current)
	}
	return usable.Func(func(r *fiber.Render) T {
		value := now()
		runner, _ := r.Root().Owner().(Runner)
		if runner == nil {
			return value
		}
		r.Subscribe(fiber.Subscription{
			Key: watched{ref, reflect.TypeFor[T]()},
			Start: func(notify func()) func() {
				last := value
				return runner.Watch(func() {
					if next := now(); next != last {
						last = next
						notify()
					}
				})
			},
			Changed: func() bool { return now() != value },
		})
		return value
	})
}

// inside resolves the host nodes mounted under fragment f and passes them to fn
// on f's owning Runner.
func inside(f *fiber.Fiber, change bool, fn func(r Runner, nodes []*dom.Node)) {
	if f == nil {
		return
	}
	r, _ := f.Root().Owner().(Runner)
	if r == nil {
		return
	}
	run := r.Look
	if change {
		run = r.Do
	}
	run(func() {
		var nodes []*dom.Node
		for _, instance := range f.Instances() {
			nodes = append(nodes, instance.(*dom.Node))
		}
		if len(nodes) > 0 {
			fn(r, nodes)
		}
	})
}

// HostsIn implements element.FragmentHandle.Hosts.
func HostsIn[H any](f *fiber.Fiber) (hosts []H) {
	inside(f, false, func(_ Runner, nodes []*dom.Node) {
		for _, n := range nodes {
			hosts = append(hosts, n.Shell().(H))
		}
	})
	return hosts
}

// LayoutOf implements element.FragmentHandle.Layout.
func LayoutOf(f *fiber.Fiber) (all dom.Layout) {
	inside(f, false, func(_ Runner, nodes []*dom.Node) {
		for _, n := range nodes {
			l := n.Layout()
			all.Bounds = all.Bounds.Union(l.Bounds)
			all.Content = all.Content.Union(l.Content)
			all.Visible = all.Visible.Union(l.Visible)
			all.Truncated = all.Truncated || l.Truncated
		}
	})
	return all
}

// StateOf implements element.FragmentHandle.State.
func StateOf(f *fiber.Fiber) (all style.State) {
	inside(f, false, func(_ Runner, nodes []*dom.Node) {
		for _, n := range nodes {
			all |= n.State()
		}
	})
	return all
}

// FocusIn implements element.FragmentHandle.Focus, or FocusLast when last is true.
func FocusIn(f *fiber.Fiber, last bool) {
	inside(f, true, func(r Runner, nodes []*dom.Node) { r.FocusIn(nodes, last) })
}

// BlurIn implements element.FragmentHandle.Blur.
func BlurIn(f *fiber.Fiber) { inside(f, true, func(r Runner, nodes []*dom.Node) { r.BlurIn(nodes) }) }

// ScrollInto implements element.FragmentHandle.ScrollIntoView. When the
// fragment exceeds the viewport, it prioritizes the start of f, or the end
// when align is [style.End].
func ScrollInto(f *fiber.Fiber, align style.Align) {
	inside(f, true, func(_ Runner, nodes []*dom.Node) {
		if align != style.End {
			slices.Reverse(nodes)
		}
		for _, n := range nodes {
			n.Tree().ScrollIntoView(n, align)
		}
	})
}
