package fiber

// Source is a reactive value that a component reads during render (via state.Use).
// Types implementing state.Usable also satisfy Source so [Read] can dispatch to them directly.
type Source[T any] interface {
	// Read returns the current value for r and registers any context or
	// subscription dependencies needed to re-render when the value changes.
	Read(r *Render) T
}

// SourceFunc adapts a function to the [Source] interface.
type SourceFunc[T any] func(r *Render) T

// Read implements [Source] by calling f(r).
func (f SourceFunc[T]) Read(r *Render) T { return f(r) }

// Read reads a state.Usable[T] source for r. If source implements [Source], Read
// calls its Read method directly; otherwise it calls hidden with r's *state.Ctx (C).
func Read[C, U, T any](r *Render, source U, hidden func(source U, c C) T) T {
	if r.mode == modeOver {
		panic(errOver)
	}
	if s, ok := any(source).(Source[T]); ok {
		return s.Read(r)
	}
	return hidden(source, r.Ctx().(C))
}

// Select returns a [Source] that derives a value via selector and only triggers
// re-renders when the selected result changes. Parameters source and hidden match [Read].
func Select[C, U, T, R any](source U, hidden func(source U, c C) T, selector func(value T) R) Source[R] {
	read := func(r *Render) R { return selector(Read(r, source, hidden)) }
	return SourceFunc[R](func(r *Render) R {
		mark := r.BeginSelect()
		value := read(r)
		r.EndSelect(mark, func(again *Render) bool { return !Equal(value, read(again)) })
		return value
	})
}

// Map returns a [Source] that transforms values read from source with to.
func Map[T, R any](source Source[T], to func(value T) R) Source[R] {
	return SourceFunc[R](func(r *Render) R { return to(source.Read(r)) })
}

// Context backs state.Context, providing a typed context key and default value.
type Context[T any] struct {
	ID      any // Unique context identifier matching the Type of [KindProvider] elements.
	Initial T   // Default value returned when no enclosing provider exists.
}

// Read implements [Source].
func (x *Context[T]) Read(r *Render) T {
	if value, ok := r.Context(x.ID); ok {
		return as[T](value)
	}
	return x.Initial
}
