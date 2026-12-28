// Package handle is behind the handles on what is mounted: element.Host and element.FragmentHandle. It is a package of
// its own because package runtime, which has the tree, builds on package element.
//
// Its functions take a host as it is, and do nothing for a nil one. They can be called from any goroutine: what they do
// happens on the one that has the tree.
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

// NodeOf returns the node behind an *element.Host, or nil if that is nil. Package element sets it, as nothing else can
// look inside of one.
var NodeOf func(host any) *dom.Node

// FiberOf returns the fiber behind an element.FragmentHandle, or nil for anything else. Package element sets it.
var FiberOf func(target any) *fiber.Fiber

// Runner is the Owner of a [dom.Tree] that a program runs on.
type Runner interface {
	// Look runs fn on the goroutine that has the tree, and waits for it. If the program has ended meanwhile, fn does
	// not run.
	Look(fn func())

	// Do is Look for what changes something.
	Do(fn func())

	FiberOf(n *dom.Node) *fiber.Fiber // Returns the element that has put n in the tree.

	Focus(n *dom.Node)                    // Moves the focus to n.
	FocusIn(nodes []*dom.Node, last bool) // Moves it to the first node in nodes that can have it, or to the last.
	Blur(n *dom.Node)                     // Takes it away from n, if it has it.
	BlurIn(nodes []*dom.Node)             // Takes it away from whatever has it in nodes.
	Click(n *dom.Node)                    // Does what a click on n does.

	// Watch calls look after everything that can change the layout or the state of a node, until stop is called.
	Watch(look func()) (stop func())
}

func runnerOf(n *dom.Node) Runner {
	r, _ := n.Tree().Owner.(Runner)
	return r
}

// look returns what read does for the node of h.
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

// do runs fn with the node of h.
func do(h any, fn func(r Runner, n *dom.Node)) {
	n := NodeOf(h)
	if n == nil {
		return
	}
	if r := runnerOf(n); r != nil {
		r.Do(func() { fn(r, n) })
	}
}

// ID is element.Host.ID.
func ID(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().ID }) }

// Tag is element.Host.Tag.
func Tag(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().Tag }) }

// Role is element.Host.Role.
func Role(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().Role }) }

// Label is element.Host.Label.
func Label(h any) string { return look(h, func(n *dom.Node) string { return n.Attrs().Label }) }

// Text is element.Host.Text.
func Text(h any) string { return look(h, (*dom.Node).TextContent) }

// State is element.Host.State.
func State(h any) style.State { return look(h, (*dom.Node).State) }

// Layout is element.Host.Layout.
func Layout(h any) dom.Layout { return look(h, (*dom.Node).Layout) }

// Parent is element.Host.Parent.
func Parent[H any](h H) H {
	return look(h, func(n *dom.Node) (parent H) {
		up := n.LogicalParent()
		if up == nil || up.Portal() != nil || up == n.Tree().Root() {
			return parent
		}
		return up.Shell().(H)
	})
}

// Contains is element.Host.Contains.
func Contains(h, other any) bool {
	o := NodeOf(other)
	return look(h, func(n *dom.Node) bool { return o != nil && n.Contains(o) })
}

// Focus is element.Host.Focus.
func Focus(h any) { do(h, func(r Runner, n *dom.Node) { r.Focus(n) }) }

// Blur is element.Host.Blur.
func Blur(h any) { do(h, func(r Runner, n *dom.Node) { r.Blur(n) }) }

// Click is element.Host.Click.
func Click(h any) { do(h, func(r Runner, n *dom.Node) { r.Click(n) }) }

// ScrollTo is element.Host.ScrollTo.
func ScrollTo(h any, offset style.Point) {
	do(h, func(_ Runner, n *dom.Node) { n.Tree().ScrollTo(n, offset) })
}

// ScrollIntoView is element.Host.ScrollIntoView.
func ScrollIntoView(h any, align style.Align) {
	do(h, func(_ Runner, n *dom.Node) { n.Tree().ScrollIntoView(n, align) })
}

// Read is element.Host.Read.
func Read[T any](h any, source state.Usable[T]) (value T) {
	do(h, func(r Runner, n *dom.Node) {
		if f := r.FiberOf(n); f != nil {
			value = usable.Read(f.Root().Peek(f), source)
		}
	})
	return value
}

// Hosts returns h alone, or nothing if it is nil.
func Hosts[H any](h H) []H {
	if NodeOf(h) == nil {
		return nil
	}
	return []H{h}
}

// AtEnd reports whether something is scrolled all the way down.
func AtEnd(scroll, most style.Point) bool { return scroll.Y >= most.Y }

// watched is what [Watch] is the source of, for a component to stay subscribed to it.
type watched struct {
	ref  any
	what reflect.Type
}

// Watch returns what read finds in ref as a source. It is zero while ref holds nothing.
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

// inside runs fn with the outermost nodes in the fragment f, if there are any.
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

// HostsIn is element.FragmentHandle.Hosts.
func HostsIn[H any](f *fiber.Fiber) (hosts []H) {
	inside(f, false, func(_ Runner, nodes []*dom.Node) {
		for _, n := range nodes {
			hosts = append(hosts, n.Shell().(H))
		}
	})
	return hosts
}

// LayoutOf is element.FragmentHandle.Layout.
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

// StateOf is element.FragmentHandle.State.
func StateOf(f *fiber.Fiber) (all style.State) {
	inside(f, false, func(_ Runner, nodes []*dom.Node) {
		for _, n := range nodes {
			all |= n.State()
		}
	})
	return all
}

// FocusIn is element.FragmentHandle.Focus, or FocusLast if last is true.
func FocusIn(f *fiber.Fiber, last bool) {
	inside(f, true, func(r Runner, nodes []*dom.Node) { r.FocusIn(nodes, last) })
}

// BlurIn is element.FragmentHandle.Blur.
func BlurIn(f *fiber.Fiber) { inside(f, true, func(r Runner, nodes []*dom.Node) { r.BlurIn(nodes) }) }

// ScrollInto is element.FragmentHandle.ScrollIntoView. If there is not enough room for all of f, its start shows, or
// its end if that is where align has it.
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
