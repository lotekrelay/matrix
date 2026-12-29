package fiber

import "sync"

// Binding backs state.Binding (a readable and optionally writable value) and
// state.Initial (an initial value for component-owned state).
type Binding[T any] struct {
	value  T
	change func(fn func(prev T) T) (next T) // Nil for read-only bindings.
	starts bool                             // True for StartAt bindings; told runs on every state change.
	told   func(next T)
}

// Bind creates a [Binding] holding value. If onChange is nil, the binding is read-only.
func Bind[T any](value T, onChange func(next T)) Binding[T] {
	if onChange == nil {
		return Binding[T]{value: value}
	}
	latest := &variable[T]{value: value}
	return Binding[T]{value: value, change: func(fn func(prev T) T) T {
		next := latest.update(fn, nil)
		onChange(next)
		return next
	}}
}

// StartAt returns an initial-value [Binding] that [UseBinding] turns into component-owned state.
func StartAt[T any](initial T) Binding[T] { return Binding[T]{value: initial, starts: true} }

// variable guards a value updated concurrently from any goroutine.
type variable[T any] struct {
	mu    sync.Mutex
	value T
}

// update applies fn to v.value and invokes set (if non-nil) while holding v.mu.
func (v *variable[T]) update(fn func(prev T) T, set func(next T)) T {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.value = fn(v.value)
	if set != nil {
		set(v.value)
	}
	return v.value
}

// UseBinding returns b directly, or creates component-owned state initialized from b when b comes from [StartAt].
func UseBinding[T any](r *Render, b Binding[T]) Binding[T] {
	value, set := UseState(r, b.value)
	change := UseOnce(r, func() func(fn func(prev T) T) T {
		latest := &variable[T]{value: b.value}
		return func(fn func(prev T) T) T { return latest.update(fn, set) }
	})
	if !b.starts {
		return b
	}
	return Binding[T]{value: value, change: change}.OnChange(b.told)
}

// Get returns the binding's value from the render that created b.
func (b Binding[T]) Get() T { return b.value }

// Update transforms the binding's value with fn. It is a no-op on read-only bindings.
func (b Binding[T]) Update(fn func(prev T) T) {
	if b.change != nil {
		b.change(fn)
	}
}

// OnChange returns a copy of b that calls fn after each update.
func (b Binding[T]) OnChange(fn func(next T)) Binding[T] {
	switch {
	case fn == nil:
	case b.starts && b.told != nil:
		told := b.told
		b.told = func(next T) {
			told(next)
			fn(next)
		}
	case b.starts:
		b.told = fn
	case b.change != nil:
		change := b.change
		b.change = func(update func(prev T) T) T {
			next := change(update)
			fn(next)
			return next
		}
	}
	return b
}

// Field returns a [Binding] focused on the field whose address at returns.
func Field[T, F any](b Binding[T], at func(value *T) *F) Binding[F] {
	part := Binding[F]{value: *at(&b.value)}
	if b.change != nil {
		part.change = func(fn func(prev F) F) F {
			next := b.change(func(value T) T {
				field := at(&value)
				*field = fn(*field)
				return value
			})
			return *at(&next)
		}
	}
	return part
}

// MapBinding adapts b to type U using the conversion functions to and from.
func MapBinding[T, U any](b Binding[T], to func(value T) U, from func(next U) T) Binding[U] {
	form := Binding[U]{value: to(b.value)}
	if b.change != nil {
		form.change = func(fn func(prev U) U) U {
			return to(b.change(func(value T) T { return from(fn(to(value))) }))
		}
	}
	return form
}
