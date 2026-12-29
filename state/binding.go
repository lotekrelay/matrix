package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Prop represents a stateful component prop passed to [UseBinding] for reading and updating state.
//
//	component.Input(component.InputProps{Value: state.Bind(name, setName)}) // controlled: caller owns state
//	component.Input(component.InputProps{Value: state.Default("Ada")})      // uncontrolled: component owns state
//	component.Input(component.InputProps{})                                 // uncontrolled: starts at zero value
//
// Both [Binding] and [Initial] implement Prop.
type Prop[T any] interface {
	bind(*Ctx) Binding[T]
}

// Binding pairs a value with a way to update it.
//
// [UseBinding] creates a Binding for component state, and [Binding.Field] derives bindings to struct fields:
//
//	user := state.UseBinding(c, state.Default(User{}))
//	name := user.Field(func(u *User) *string { return &u.Name })
//
// Sequential updates through a Binding and its derived bindings compose in order. Bindings from [UseBinding] or
// [Store.Binding] always update against the latest state. Bindings from [Bind] update against the value passed to
// [Bind], so callers should not retain them across renders.
type Binding[T any] struct {
	b fiber.Binding[T]
}

// Bind returns a controlled [Binding] backed by caller-owned state. Its arguments match the return values of
// [UseState], as in Bind(UseState(c, "")). If onChange is nil, writes are ignored.
func Bind[T any](value T, onChange func(next T)) Binding[T] {
	return Binding[T]{fiber.Bind(value, onChange)}
}

// Get returns the bound value for the current render.
func (b Binding[T]) Get() T {
	return b.b.Get()
}

// Set sets the bound value to next. For a controlled binding, the owner's onChange handler decides whether to apply the
// update.
func (b Binding[T]) Set(next T) {
	b.b.Update(func(T) T { return next })
}

// Update applies fn to the current value and sets the result as the next value.
func (b Binding[T]) Update(fn func(prev T) T) {
	b.b.Update(fn)
}

// OnChange returns a copy of b that also invokes fn after each update through the returned binding.
func (b Binding[T]) OnChange(fn func(next T)) Binding[T] {
	return Binding[T]{b.b.OnChange(fn)}
}

// Field returns a [Binding] focused on a field of T. The selector at must return the address of a field inside its
// struct argument. Because at receives a shallow copy, it must not dereference pointers, slices, or maps inside value.
func (b Binding[T]) Field[F any](at func(value *T) *F) Binding[F] {
	return Binding[F]{fiber.Field(b.b, at)}
}

// Map returns a [Binding] that transforms values between T and U using to and from, such as exposing an int as a
// float64 for a slider.
func (b Binding[T]) Map[U any](to func(value T) U, from func(next U) T) Binding[U] {
	return Binding[U]{fiber.MapBinding(b.b, to, from)}
}

func (b Binding[T]) bind(*Ctx) Binding[T] {
	return b
}

// Initial holds an uncontrolled starting value for a stateful prop until [UseBinding] initializes component state.
type Initial[T any] struct {
	b fiber.Binding[T]
}

// Default returns an uncontrolled [Prop] that initializes component-owned state to initial.
func Default[T any](initial T) Initial[T] {
	return Initial[T]{fiber.StartAt(initial)}
}

// OnChange returns a copy of i that invokes fn after each change to the initialized state.
func (i Initial[T]) OnChange(fn func(next T)) Initial[T] {
	return Initial[T]{i.b.OnChange(fn)}
}

func (i Initial[T]) bind(*Ctx) Binding[T] {
	return Binding[T](i)
}

// UseBinding resolves prop into a [Binding]. If prop is a [Binding], UseBinding returns it directly; if prop is an
// [Initial], UseBinding creates component-owned state starting at that value. A nil prop initializes state to T's
// zero value.
func UseBinding[T any](c *Ctx, prop Prop[T]) Binding[T] {
	if prop == nil {
		prop = Default(*new(T))
	}
	return Binding[T]{fiber.UseBinding(c.r, prop.bind(c).b)}
}
