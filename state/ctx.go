package state

import "github.com/lotekrelay/matrix/element"

// OnMount is a dependency sentinel that runs an effect or memo only on mount.
var OnMount any = onMountKey{}

// Cleanup is a teardown or unsubscribe callback returned by effects, timers, and stores.
type Cleanup = func()

// Ref stores a mutable value across renders without triggering re-renders.
type Ref[T any] struct {
	Current T // Mutable value preserved across renders.
}

// Ctx carries render-phase hook state passed to functional components.
type Ctx struct{}

// Children returns the normalized child nodes passed to the current component.
func (c *Ctx) Children() []element.Node {
	panic("not implemented")
}

// FlushSync executes fn on the urgent update lane without waiting for paint.
func FlushSync(c *Ctx, fn func()) {
	panic("not implemented")
}

// Component registers a component identity for fn and returns a typed element constructor.
func Component[P any](fn func(c *Ctx, props P) element.Node) func(props P, children ...element.Node) *element.Element {
	panic("not implemented")
}

// View registers a props-free component for fn and returns an element constructor.
func View(fn func(c *Ctx) element.Node) func(children ...element.Node) *element.Element {
	panic("not implemented")
}

// Memo registers a component that skips re-renders when props and children are equal.
func Memo[P any](fn func(c *Ctx, props P) element.Node, compare ...func(prev, next P) bool) func(props P, children ...element.Node) *element.Element {
	panic("not implemented")
}

// Generic creates a functional component element for generic helpers keyed by P's type.
func Generic[P any](props P, fn func(c *Ctx, props P) element.Node, children ...element.Node) *element.Element {
	panic("not implemented")
}

type onMountKey struct{}
