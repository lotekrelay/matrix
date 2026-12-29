package component

import (
	"context"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// FC is a function component that builds an element from props and optional children.
type FC[P any] = func(props P, children ...element.Node) *element.Element

// New creates a component backed by render. Call New once at package level because each call defines a distinct
// component identity. Generic components should use [element.New] instead.
func New[P any](render func(c *state.Ctx, props P) element.Node) FC[P] {
	return widget.New(render)
}

// View creates a props-free component backed by render. It re-renders only when its children or state dependencies
// change.
func View(render func(c *state.Ctx) element.Node) func(children ...element.Node) *element.Element {
	return widget.View(render)
}

// Memo wraps component so every element it creates has [element.Element.Memo] enabled.
func Memo[P any](component FC[P]) FC[P] {
	return widget.Memo(component)
}

// MemoFunc wraps component like [Memo], using equal to determine whether consecutive prop values produce the same
// output.
func MemoFunc[P any](component FC[P], equal func(prev, next P) bool) FC[P] {
	return widget.MemoFunc(component, equal)
}

// Lazy returns a component that invokes load on first render. It suspends until load completes, and propagates any
// returned error to the nearest ErrorBoundary.
func Lazy[P any](load func(ctx context.Context) (FC[P], error)) FC[P] {
	return widget.Lazy(load)
}
