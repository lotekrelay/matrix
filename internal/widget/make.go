package widget

import (
	"context"
	"reflect"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/state"
)

// component is an element of a component as its props.
type component[P any] struct {
	name   string // Empty for the name of render.
	key    string
	id     any // Tells apart components that share the code of render. Nil goes by the type of the props.
	memo   bool
	render func(c *state.Ctx, props P) element.Node
	props  P
}

// Build implements [fiber.Builder].
func (e component[P]) Build() fiber.Elem {
	id := e.id
	if id == nil {
		id = reflect.TypeFor[P]()
	}
	return fiber.Elem{
		Kind: fiber.KindComponent, Type: id, PC: fiber.FuncPC(e.render), Name: e.name, Key: e.key, Props: e.props,
		Memo: e.memo, Component: fiber.Func[*state.Ctx, P, element.Node](e.render),
	}
}

// identity is the Type of a component that was made by a function. It has a size, so that no two share an address.
type identity struct{ _ byte }

// New is component.New.
func New[P any](render func(c *state.Ctx, props P) element.Node) func(P, ...element.Node) *element.Element {
	id, keyOf := new(identity), keyIn[P]()
	return func(props P, children ...element.Node) *element.Element {
		return element.New(nil, component[P]{id: id, key: keyOf(&props), render: render, props: props}, children...)
	}
}

// keyIn returns a function for the Key in props that embed component.Props, which is what tells an element from its
// siblings whatever component it is of. Of other props it returns "".
func keyIn[P any]() func(props *P) string {
	t, shared := reflect.TypeFor[P](), reflect.TypeFor[Props]()
	if t.Kind() == reflect.Struct {
		if f, ok := t.FieldByName("Key"); ok && f.Type.Kind() == reflect.String {
			around := t
			if n := len(f.Index); n > 1 {
				around = t.FieldByIndex(f.Index[:n-1]).Type
			}
			if around.Kind() == reflect.Struct && around.ConvertibleTo(shared) {
				return func(props *P) string { return reflect.ValueOf(props).Elem().FieldByIndex(f.Index).String() }
			}
		}
	}
	return func(*P) string { return "" }
}

// View is component.View.
func View(render func(c *state.Ctx) element.Node) func(children ...element.Node) *element.Element {
	id := new(identity)
	type none struct{}
	return func(children ...element.Node) *element.Element {
		return element.New(nil, component[none]{
			id: id, memo: true, render: func(c *state.Ctx, _ none) element.Node { return render(c) },
		}, children...)
	}
}

// Memo is component.Memo.
func Memo[P any](of func(P, ...element.Node) *element.Element) func(P, ...element.Node) *element.Element {
	return func(props P, children ...element.Node) *element.Element { return of(props, children...).Memo() }
}

// compared is props that a function of the user compares.
type compared[P any] struct {
	props P
	equal func(prev, next P) bool
	shown *element.Element
}

// EqualTo implements [fiber.Equaler].
func (m compared[P]) EqualTo(other any) bool {
	o, ok := other.(compared[P])
	return ok && m.equal(m.props, o.props)
}

// MemoFunc is component.MemoFunc.
func MemoFunc[P any](
	of func(P, ...element.Node) *element.Element, equal func(prev, next P) bool,
) func(P, ...element.Node) *element.Element {
	id, keyOf := new(identity), keyIn[P]()
	render := func(_ *state.Ctx, m compared[P]) element.Node { return m.shown }
	return func(props P, children ...element.Node) *element.Element {
		return element.New(nil, component[compared[P]]{
			name: "Memo", id: id, key: keyOf(&props), memo: true, render: render,
			props: compared[P]{props, equal, of(props, children...)},
		}, children...)
	}
}

// Lazy is component.Lazy. The type F is component.FC[P].
func Lazy[P any, F ~func(P, ...element.Node) *element.Element](
	load func(ctx context.Context) (F, error),
) func(P, ...element.Node) *element.Element {
	type only struct{}
	loaded := state.NewCache(func(ctx context.Context, _ only) (F, error) { return load(ctx) })
	return New(func(c *state.Ctx, props P) element.Node {
		return state.Use(c, loaded.Get(only{}))(props, element.Children(c)...)
	})
}
