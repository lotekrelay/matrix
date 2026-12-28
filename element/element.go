package element

import (
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
)

// Node is anything that a component can return or take as a child. A nil Node shows nothing.
type Node interface {
	node() *fiber.Elem
}

// Element describes something to show: a component and its props. It never changes once it is made.
type Element struct {
	e fiber.Elem
}

// Key returns e with an identity among its siblings, so that its state stays with it when they are reordered.
func (e *Element) Key(key string) *Element {
	if e == nil {
		return nil
	}
	k := new(Element)
	fiber.Make[Node](&k.e, k, e.e, nil, Node.node)
	k.e.Key = key
	return k
}

// Memo returns e such that it renders again only if its props or its children differ from those of the last time, or if
// something it uses has changed.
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

// New returns an element of the component that render is. Two elements are of the same component if both the function
// and the type of its props are the same.
//
// It is for components with type parameters, which cannot be kept in a variable. For all others there is component.New.
//
//	func Picker[T comparable](props PickerProps[T]) *element.Element {
//		return element.New(renderPicker[T], props)
//	}
func New[P any](render func(c *state.Ctx, props P) Node, props P, children ...Node) *Element {
	e := new(Element)
	fiber.MakeComponent(&e.e, e, render, props, children, Node.node)
	return e
}

// Children returns the children that the component was given.
func Children(c *state.Ctx) []Node {
	return fiber.Children[Node](usable.Render(c))
}

// Each returns what render makes of each item, with its key as the key.
func Each[T any](items []T, key func(item T) string, render func(i int, item T) Node) *Element {
	e := new(Element)
	fiber.MakeEach(&e.e, e, items, key, render, Node.node)
	return e
}

// Provide sets the value of context for children.
func Provide[T any](context *state.Context[T], value T, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindProvider, Type: context, Props: value}, children, Node.node)
	return e
}

// Fragment joins children into one element without a box around them.
func Fragment(children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindFragment}, children, Node.node)
	return e
}

// FragmentWithRef is [Fragment] with a handle on the elements that children put on the screen.
func FragmentWithRef(ref state.Ref[FragmentHandle], children ...Node) *Element {
	attach := fiber.Attacher(ref, func(f *fiber.Fiber) FragmentHandle { return FragmentHandle{f} })
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindFragment, Ref: ref, Attach: attach}, children, Node.node)
	return e
}
