package component

import (
	"context"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// FC is a component: a function that makes an element of props and children. Those in this package that take children
// are one.
type FC[P any] = func(props P, children ...element.Node) *element.Element

// New returns a component that shows what render returns. Call it once and keep the result in a package variable, as
// every call makes another component. A component with type parameters calls [element.New] instead.
func New[P any](render func(c *state.Ctx, props P) element.Node) FC[P] {
	return widget.New(render)
}

// View is [New] for a component without props. It renders again only when its children or something it uses have
// changed.
func View(render func(c *state.Ctx) element.Node) func(children ...element.Node) *element.Element {
	return widget.View(render)
}

// Memo returns component with [element.Element.Memo] called on each of its elements.
func Memo[P any](component FC[P]) FC[P] {
	return widget.Memo(component)
}

// MemoFunc is [Memo] for props that equal compares. It reports whether both lead to the same result.
func MemoFunc[P any](component FC[P], equal func(prev, next P) bool) FC[P] {
	return widget.MemoFunc(component, equal)
}

// Lazy returns a component that load is called for when it is shown for the first time. Until it is there it suspends,
// and an error goes to the nearest ErrorBoundary.
func Lazy[P any](load func(ctx context.Context) (FC[P], error)) FC[P] {
	return widget.Lazy(load)
}
