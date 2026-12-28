package state

import (
	"context"

	"github.com/lotekrelay/matrix/element"
)

// Readable is a typed source consumed via [Use], implemented by [Context] and [Resource].
type Readable[T any] interface {
	readIn(*Ctx) T
}

// Context propagates a typed value down the element tree without explicit prop threading.
type Context[T any] struct{}

// NewContext allocates a uniquely identified [Context] with fallback defaultValue.
func NewContext[T any](defaultValue T) Context[T] {
	panic("not implemented")
}

// DefaultValue returns the fallback value configured on k.
func (k Context[T]) DefaultValue() T {
	panic("not implemented")
}

// Provider returns an element that supplies value to descendant [Use] readers.
func (k Context[T]) Provider(value T, children ...element.Node) *element.Element {
	panic("not implemented")
}

func (k Context[T]) readIn(*Ctx) T {
	panic("not implemented")
}

// Resource is a one-shot concurrent future that suspends rendering until resolved.
type Resource[T any] struct{}

// NewResource starts load in a goroutine and returns a [Resource] tracking its result.
func NewResource[T any](ctx context.Context, load func(context.Context) (T, error)) *Resource[T] {
	panic("not implemented")
}

// Read polls the current result of r without suspending, returning (data, done, err).
func (r *Resource[T]) Read() (T, bool, error) {
	panic("not implemented")
}

func (r *Resource[T]) readIn(*Ctx) T {
	panic("not implemented")
}

// Use reads a [Context] or [Resource] inside a component and may be called conditionally.
func Use[T any](c *Ctx, r Readable[T]) T {
	panic("not implemented")
}
