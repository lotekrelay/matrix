package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Prop is what a stateful prop takes. A component passes it to [UseBinding] to read and change it.
//
//	component.Input(component.InputProps{Value: state.Bind(name, setName)}) // controlled: the caller has the state
//	component.Input(component.InputProps{Value: state.Default("Ada")})      // uncontrolled: the component has it
//	component.Input(component.InputProps{})                                 // uncontrolled, and nothing to start from
//
// A [Binding] and an [Initial] are a Prop.
type Prop[T any] interface {
	bind(*Ctx) Binding[T]
}

// Binding is a value together with the way to change it.
//
// [UseBinding] declares state in this form, and [Binding.Field] hands out the parts of a struct:
//
//	user := state.UseBinding(c, state.Default(User{}))
//	name := user.Field(func(u *User) *string { return &u.Name })
//
// Changes through a binding and through others made from it build on each other. A binding of UseBinding or of
// [Store.Binding] always builds on the latest value. One of [Bind] builds on the value it was given, so do not keep it
// for longer than the render it is from.
type Binding[T any] struct {
	b fiber.Binding[T]
}

// Bind returns a binding to a value that the caller has. The results of [UseState] are its arguments, as in
// Bind(UseState(c, "")). Without onChange the value cannot be changed.
func Bind[T any](value T, onChange func(next T)) Binding[T] {
	return Binding[T]{fiber.Bind(value, onChange)}
}

// Get returns the value as of this render.
func (b Binding[T]) Get() T {
	return b.b.Get()
}

// Set changes the value to next, if whoever has it agrees.
func (b Binding[T]) Set(next T) {
	b.b.Update(func(T) T { return next })
}

// Update changes the value to what fn makes of it.
func (b Binding[T]) Update(fn func(prev T) T) {
	b.b.Update(fn)
}

// OnChange returns b with fn called after every change through it.
func (b Binding[T]) OnChange(fn func(next T)) Binding[T] {
	return Binding[T]{b.b.OnChange(fn)}
}

// Field returns a binding to a part of the value. The function at returns the address of the part inside its argument.
// That is a copy, so at must not follow a pointer, a slice or a map in it.
func (b Binding[T]) Field[F any](at func(value *T) *F) Binding[F] {
	return Binding[F]{fiber.Field(b.b, at)}
}

// Map returns a binding to the value in another form, such as a float64 for a slider where the state is an int.
func (b Binding[T]) Map[U any](to func(value T) U, from func(next U) T) Binding[U] {
	return Binding[U]{fiber.MapBinding(b.b, to, from)}
}

func (b Binding[T]) bind(*Ctx) Binding[T] {
	return b
}

// Initial is a value for a component to start from. It is not state yet: that is what [UseBinding] makes of it.
type Initial[T any] struct {
	b fiber.Binding[T]
}

// Default returns a [Prop] for state that the component keeps and that starts at initial.
func Default[T any](initial T) Initial[T] {
	return Initial[T]{fiber.StartAt(initial)}
}

// OnChange returns i with fn called after every change of the state it starts.
func (i Initial[T]) OnChange(fn func(next T)) Initial[T] {
	return Initial[T]{i.b.OnChange(fn)}
}

func (i Initial[T]) bind(*Ctx) Binding[T] {
	return Binding[T](i)
}

// UseBinding returns the binding that prop is, or one to new state of this component that starts at its default. A nil
// prop starts at the zero value.
func UseBinding[T any](c *Ctx, prop Prop[T]) Binding[T] {
	if prop == nil {
		prop = Default(*new(T))
	}
	return Binding[T]{fiber.UseBinding(c.r, prop.bind(c).b)}
}
