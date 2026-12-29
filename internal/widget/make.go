package widget

import (
	"context"
	"reflect"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/state"
)

// component implements [fiber.Builder] for a function component element.
type component[P any] struct {
	name   string // Optional display name; defaults to render's function name.
	key    string
	id     any // Distinct component identity when render is shared; defaults to reflect.TypeFor[P]().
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

// identity gives each dynamically constructed component a unique pointer address;
// the non-zero field prevents zero-sized allocation deduplication.
type identity struct{ _ byte }

// New implements component.New.
func New[P any](render func(c *state.Ctx, props P) element.Node) func(P, ...element.Node) *element.Element {
	id, keyOf := new(identity), keyIn[P]()
	return func(props P, children ...element.Node) *element.Element {
		return element.New(nil, component[P]{id: id, key: keyOf(&props), render: render, props: props}, children...)
	}
}

// keyIn returns a getter for the Key field on props structs that embed [Props]
// (or a convertible type such as component.Props), or a constant "" getter otherwise.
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

// View implements component.View.
func View(render func(c *state.Ctx) element.Node) func(children ...element.Node) *element.Element {
	id := new(identity)
	type none struct{}
	return func(children ...element.Node) *element.Element {
		return element.New(nil, component[none]{
			id: id, memo: true, render: func(c *state.Ctx, _ none) element.Node { return render(c) },
		}, children...)
	}
}

// Memo implements component.Memo.
func Memo[P any](of func(P, ...element.Node) *element.Element) func(P, ...element.Node) *element.Element {
	return func(props P, children ...element.Node) *element.Element { return of(props, children...).Memo() }
}

// compared wraps component props with a caller-supplied equality function.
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

// MemoFunc implements component.MemoFunc.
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

// Lazy implements component.Lazy, where F is component.FC[P].
func Lazy[P any, F ~func(P, ...element.Node) *element.Element](
	load func(ctx context.Context) (F, error),
) func(P, ...element.Node) *element.Element {
	type only struct{}
	loaded := state.NewCache(func(ctx context.Context, _ only) (F, error) { return load(ctx) })
	return New(func(c *state.Ctx, props P) element.Node {
		return state.Use(c, loaded.Get(only{}))(props, element.Children(c)...)
	})
}
