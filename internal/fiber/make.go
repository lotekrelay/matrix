package fiber

import (
	"reflect"
	"time"
)

// Element constructors populate an element.Element via its underlying *Elem and
// outer shell value. Type parameter N represents element.Node, and elemOf
// extracts its *Elem (or nil for empty nodes); elemOf is never called with a nil N.

// Builder produces an [Elem] directly when passed as props to [MakeComponent].
// Higher-level packages implement Builder to construct specialized elements
// such as [KindHost] nodes without needing dedicated element constructors.
type Builder interface {
	// Build returns the constructed element. [Make] populates Children, Slots,
	// Owner, and Shell afterward.
	Build() Elem
}

// Taker is a [Builder] that captures the resulting [*Elem] from an element.Node
// so it can be passed to [Root.Render]:
//
//	var t fiber.Taker
//	element.New[*fiber.Taker](nil, &t, node)
//	root.Render(t.Elem)
type Taker struct {
	Elem *Elem // Fragment containing the children passed to element.New.
}

// Build implements [Builder].
func (*Taker) Build() Elem { return Elem{Kind: KindFragment} }

// ElemOf extracts the [*Elem] from node using elemOf, returning nil if node is nil or empty.
func ElemOf[N any](node N, elemOf func(N) *Elem) *Elem {
	if any(node) == nil {
		return nil
	}
	return elemOf(node)
}

// Make initializes in with el, its shell wrapper, current owner, and unwrapped non-nil children.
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

// MakeComponent initializes in as a component element for render, or delegates
// to props if it implements [Builder]. Type parameter C is *state.Ctx.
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

// MakeEach initializes in as a fragment containing the rendered element for each item, keyed by key(item).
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

// Func adapts a component render function to the [Component] interface.
type Func[C, P, N any] func(c C, props P) N

// Render implements [Component]. The element el must have been initialized by [Make].
func (f Func[C, P, N]) Render(r *Render, el *Elem) *Elem {
	props, _ := el.Props.(P)
	return ElemOf(f(r.Ctx().(C), props), el.unwrap.(func(N) *Elem))
}

// Children returns the child nodes passed to the currently rendering component.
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

// errorInfo matches the structural layout of element.ErrorInfo.
type errorInfo interface {
	~struct {
		ComponentStack string
		OwnerStack     string
		Stack          string
	}
}

// NewBoundary returns [BoundaryProps] wrapping fallback and onError. Either function may be nil.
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

// profile matches the structural layout of element.Profile with phase type P.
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

// NewProfiler returns [ProfilerProps] wrapping onRender, which may be nil.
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
