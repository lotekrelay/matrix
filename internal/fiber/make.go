package fiber

import (
	"reflect"
	"time"
)

// The functions that make elements are given the element.Element to fill as a pair: its Elem and itself, as the shell.
// The type N is element.Node, and elemOf leads from one to its Elem, or to nil if it shows nothing. It is not called
// with a nil N.

// Builder is a value that says itself what element it is the props of. If the props given to element.New are one, the
// render function does not matter. That is how packages above element make what it has no function for, such as
// elements on the screen, which have [KindHost].
type Builder interface {
	// Build returns the element. Children, Slots, Owner and Shell are filled in.
	Build() Elem
}

// Taker is a [Builder] for whoever has an element.Node and needs its Elem, such as to give it to [Root.Render]:
//
//	var t fiber.Taker
//	element.New[*fiber.Taker](nil, &t, node)
//	root.Render(t.Elem)
type Taker struct {
	Elem *Elem // A fragment with the children that element.New was called with.
}

// Build implements [Builder].
func (*Taker) Build() Elem { return Elem{Kind: KindFragment} }

// ElemOf returns the Elem of node, or nil if that shows nothing.
func ElemOf[N any](node N, elemOf func(N) *Elem) *Elem {
	if any(node) == nil {
		return nil
	}
	return elemOf(node)
}

// Make fills in with el and children.
func Make[N any](in *Elem, shell any, el Elem, children []N, elemOf func(N) *Elem) {
	*in = el
	in.Shell, in.unwrap = shell, elemOf
	if in.Owner == nil {
		in.Owner = CurrentOwner()
	}
	n := 0
	for _, node := range children {
		if ElemOf(node, elemOf) != nil {
			n++
		}
	}
	if n == 0 {
		return
	}
	in.Children = make([]*Elem, 0, n)
	if n < len(children) {
		in.Slots = make([]int, 0, n)
	}
	for i, node := range children {
		child := ElemOf(node, elemOf)
		if child == nil {
			continue
		}
		in.Children = append(in.Children, child)
		if in.Slots != nil {
			in.Slots = append(in.Slots, i)
		}
	}
}

// MakeComponent fills in with an element of the component that render is, or with what props build. The type C is
// *state.Ctx.
func MakeComponent[C, P, N any](
	in *Elem, shell any, render func(c C, props P) N, props P, children []N, elemOf func(N) *Elem,
) {
	boxed := any(props)
	if b, ok := boxed.(Builder); ok {
		Make(in, shell, b.Build(), children, elemOf)
		if t, ok := b.(*Taker); ok {
			t.Elem = in
		}
		return
	}
	Make(in, shell, Elem{
		Kind: KindComponent, Type: reflect.TypeFor[P](), PC: FuncPC(render), Props: boxed,
		Component: Func[C, P, N](render),
	}, children, elemOf)
}

// MakeEach fills in with a fragment of what render returns for each item, with its key.
func MakeEach[T, N any](
	in *Elem, shell any, items []T, key func(item T) string, render func(i int, item T) N, elemOf func(N) *Elem,
) {
	Make[N](in, shell, Elem{Kind: KindFragment}, nil, elemOf)
	in.Children = make([]*Elem, 0, len(items))
	for i, item := range items {
		child := ElemOf(render(i, item), elemOf)
		if child == nil {
			continue
		}
		if k := key(item); child.Key != k {
			keyed := *child
			keyed.Key = k
			child = &keyed
		}
		in.Children = append(in.Children, child)
	}
}

// Func is a function as a [Component].
type Func[C, P, N any] func(c C, props P) N

// Render implements [Component]. An element of it must have been filled by [Make].
func (f Func[C, P, N]) Render(r *Render, el *Elem) *Elem {
	props, _ := el.Props.(P)
	return ElemOf(f(r.Ctx().(C), props), el.unwrap.(func(N) *Elem))
}

// Children returns the children that the component was given.
func Children[N any](r *Render) []N {
	r.mustRender()
	children := r.work.elem.Children
	if len(children) == 0 {
		return nil
	}
	nodes := make([]N, len(children))
	for i, child := range children {
		nodes[i] = child.Shell.(N)
	}
	return nodes
}

// errorInfo is what element.ErrorInfo looks like.
type errorInfo interface {
	~struct {
		ComponentStack string
		OwnerStack     string
		Stack          string
	}
}

// NewBoundary returns the props of an error boundary. Both functions may be nil.
func NewBoundary[N any, I errorInfo](
	fallback func(err error, info I, reset func()) N, onError func(err error, info I), elemOf func(N) *Elem,
) *BoundaryProps {
	props := new(BoundaryProps)
	if fallback != nil {
		props.Fallback = func(err error, info ErrorInfo, reset func()) *Elem {
			return ElemOf(fallback(err, I(info), reset), elemOf)
		}
	}
	if onError != nil {
		props.OnError = func(err error, info ErrorInfo) { onError(err, I(info)) }
	}
	return props
}

// profile is what element.Profile looks like, with a phase of type P.
type profile[P ~uint8] interface {
	~struct {
		ID         string
		Phase      P
		Actual     time.Duration
		Base       time.Duration
		StartTime  time.Time
		CommitTime time.Time
	}
}

// NewProfiler returns the props of a profiler. The function onRender may be nil.
func NewProfiler[P ~uint8, T profile[P]](id string, onRender func(T)) *ProfilerProps {
	if onRender == nil {
		return &ProfilerProps{}
	}
	return &ProfilerProps{OnRender: func(p Profile) {
		onRender(T(struct {
			ID         string
			Phase      P
			Actual     time.Duration
			Base       time.Duration
			StartTime  time.Time
			CommitTime time.Time
		}{id, P(p.Phase), p.Actual, p.Base, p.StartTime, p.CommitTime}))
	}}
}
