package element

import (
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
)

// Node represents any renderable value returned by a component or passed as a
// child. A nil Node renders nothing.
type Node interface {
	node() *fiber.Elem
}

// Element is an immutable description of a component, its props, and its
// children.
type Element struct {
	e fiber.Elem
}

// Key returns a copy of e tagged with key so reconciliation preserves component
// state across sibling reorders.
func (e *Element) Key(key string) *Element {
	if e == nil {
		return nil
	}
	k := new(Element)
	fiber.Make[Node](&k.e, k, e.e, nil, Node.node)
	k.e.Key = key
	return k
}

// Memo returns a copy of e that skips re-rendering unless its props, children,
// or subscribed state sources change.
func (e *Element) Memo() *Element {
	if e == nil {
		return nil
	}
	m := new(Element)
	fiber.Make[Node](&m.e, m, e.e, nil, Node.node)
	m.e.Memo = true
	return m
}

func (e *Element) node() *fiber.Elem {
	if e == nil {
		return nil
	}
	return &e.e
}

// New constructs an [Element] for the component function render with props and
// optional children. Two elements share component identity when both render and
// the concrete type P match.
//
// Use New for generic components whose functions cannot be stored in a package
// variable. For non-generic components, use component.New.
//
//	func Picker[T comparable](props PickerProps[T]) *element.Element {
//		return element.New(renderPicker[T], props)
//	}
func New[P any](render func(c *state.Ctx, props P) Node, props P, children ...Node) *Element {
	e := new(Element)
	fiber.MakeComponent(&e.e, e, render, props, children, Node.node)
	return e
}

// Children returns the child nodes passed to the currently rendering component.
func Children(c *state.Ctx) []Node {
	return fiber.Children[Node](usable.Render(c))
}

// Each maps items through render, keying each resulting element with key(item).
func Each[T any](items []T, key func(item T) string, render func(i int, item T) Node) *Element {
	e := new(Element)
	fiber.MakeEach(&e.e, e, items, key, render, Node.node)
	return e
}

// Provide supplies value for context to all descendants in children.
func Provide[T any](context *state.Context[T], value T, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindProvider, Type: context, Props: value}, children, Node.node)
	return e
}

// Fragment groups children into a single [Element] without introducing a
// container node.
func Fragment(children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindFragment}, children, Node.node)
	return e
}

// FragmentWithRef creates a [Fragment] and attaches ref to a [FragmentHandle]
// covering its mounted host elements.
func FragmentWithRef(ref state.Ref[FragmentHandle], children ...Node) *Element {
	attach := fiber.Attacher(ref, func(f *fiber.Fiber) FragmentHandle { return FragmentHandle{f} })
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindFragment, Ref: ref, Attach: attach}, children, Node.node)
	return e
}
