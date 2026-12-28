package fiber

// Source is something that a component can read with state.Use. A state.Usable of another package is one as well, which
// is how [Read] knows it.
type Source[T any] interface {
	// Read returns the value for r. With the methods of that it finds it, and has the component render again when it
	// changes.
	Read(r *Render) T
}

// SourceFunc is a function as a [Source].
type SourceFunc[T any] func(r *Render) T

// Read calls f.
func (f SourceFunc[T]) Read(r *Render) T { return f(r) }

// Read returns the value of source for r. That is a state.Usable[T], and hidden is its method that is not exported,
// which takes the *state.Ctx C.
func Read[C, U, T any](r *Render, source U, hidden func(source U, c C) T) T {
	if r.mode == modeOver {
		panic(errOver)
	}
	if s, ok := any(source).(Source[T]); ok {
		return s.Read(r)
	}
	return hidden(source, r.Ctx().(C))
}

// Select returns the source that state.Select does. The arguments source and hidden are as for [Read].
func Select[C, U, T, R any](source U, hidden func(source U, c C) T, selector func(value T) R) Source[R] {
	read := func(r *Render) R { return selector(Read(r, source, hidden)) }
	return SourceFunc[R](func(r *Render) R {
		mark := r.BeginSelect()
		value := read(r)
		r.EndSelect(mark, func(again *Render) bool { return !Equal(value, read(again)) })
		return value
	})
}

// Map returns a source for the value of another in another form.
func Map[T, R any](source Source[T], to func(value T) R) Source[R] {
	return SourceFunc[R](func(r *Render) R { return to(source.Read(r)) })
}

// Context is behind state.Context.
type Context[T any] struct {
	ID      any // Identity of the context, which is the Type of an element of [KindProvider].
	Initial T   // The value where there is no provider.
}

// Read implements [Source].
func (x *Context[T]) Read(r *Render) T {
	if value, ok := r.Context(x.ID); ok {
		return as[T](value)
	}
	return x.Initial
}
