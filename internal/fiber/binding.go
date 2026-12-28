package fiber

import "sync"

// Binding is behind state.Binding, and behind state.Initial if it only has a value for state to start from.
type Binding[T any] struct {
	value  T
	change func(fn func(prev T) T) (next T) // Nil for a value that cannot be changed.
	starts bool                             // State starts from it, and told is called with every change of that.
	told   func(next T)
}

// Bind is state.Bind.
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

// StartAt returns a binding for [UseBinding] to make state of.
func StartAt[T any](initial T) Binding[T] { return Binding[T]{value: initial, starts: true} }

// variable is a value that is changed from any goroutine.
type variable[T any] struct {
	mu    sync.Mutex
	value T
}

// update changes the value to what fn makes of it. It calls set with that, unless it is nil, before any other change.
func (v *variable[T]) update(fn func(prev T) T, set func(next T)) T {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.value = fn(v.value)
	if set != nil {
		set(v.value)
	}
	return v.value
}

// UseBinding is state.UseBinding. It returns b, or a binding to state of the component if b is from [StartAt].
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

// Get returns the value as of the render that b is from.
func (b Binding[T]) Get() T { return b.value }

// Update changes the value to what fn makes of it.
func (b Binding[T]) Update(fn func(prev T) T) {
	if b.change != nil {
		b.change(fn)
	}
}

// OnChange returns b with fn called after every change through it.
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

// Field returns a binding to the part of the value whose address at returns.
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

// MapBinding returns a binding to the value in another form.
func MapBinding[T, U any](b Binding[T], to func(value T) U, from func(next U) T) Binding[U] {
	form := Binding[U]{value: to(b.value)}
	if b.change != nil {
		form.change = func(fn func(prev U) U) U {
			return to(b.change(func(value T) T { return from(fn(to(value))) }))
		}
	}
	return form
}
