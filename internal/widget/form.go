package widget

import (
	"context"
	"slices"
	"sync"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// changed reports whether a and b are different values, as [state.On] compares them.
func changed(a, b any) bool { return !fiber.Equal(a, b) }

// scope is what a form tells the components in it.
type scope struct {
	form     *form
	host     *element.Host // Nil until it is mounted.
	readOnly bool
	pending  bool
	invalid  bool
	err      error
}

var formScope = state.NewContext(scope{})

// formLink is the part of a scope that controls depend on.
type formLink struct {
	form     *form
	readOnly bool
}

// entry is a control in a form, as of the last commit.
type entry struct {
	host     *element.Host
	wrong    error // What is wrong with the value, whether or not it shows yet.
	disabled bool  // It does not count.
	show     func()
	reset    func()
}

// form is a mounted [Form]. A nil one is no form, and does nothing.
type form struct {
	root  *runtime.Root
	owner *fiber.Fiber

	mu      sync.Mutex // Guards the entries, as an action resets them.
	entries []*entry
	invalid func(bool) // Tells the component whether anything is wrong.

	// These belong to the goroutine of the root. They are those of the last commit.

	host      *element.Host
	wrong     error // What is wrong with the value as a whole.
	show      func()
	action    state.Action // Nil if there is none.
	start     state.Start
	setErr    func(error)
	setEnded  func(int)
	restore   func() // Has the value start over. Nil if the form does not have it.
	runs      int
	running   bool
	resetNext bool // It is to be reset once the action has ended.
}

// add registers e until it is removed.
func (f *form) add(e *entry) (remove func()) {
	if f == nil {
		return nil
	}
	f.update(func() { f.entries = append(f.entries, e) })
	return func() {
		f.update(func() { f.entries = slices.DeleteFunc(f.entries, func(o *entry) bool { return o == e }) })
	}
}

// update runs change, which changes an entry or which ones there are.
func (f *form) update(change func()) {
	if f == nil {
		change()
		return
	}
	f.mu.Lock()
	change()
	invalid := slices.ContainsFunc(f.entries, func(e *entry) bool { return e.wrong != nil && !e.disabled })
	f.mu.Unlock()
	f.invalid(invalid)
}

func (f *form) all() []*entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.entries)
}

// later runs fn once what the current event has changed is in the tree, so that it finds the latest values.
func (f *form) later(fn func()) {
	f.root.Do(func() { f.root.Post(func() { f.root.Fibers().Discrete(f.owner, fn) }) })
}

// submit submits the form, with action in place of its own unless that is nil.
func (f *form) submit(action state.Action) {
	if f == nil {
		return
	}
	f.later(func() {
		if f.running || f.host == nil {
			return
		}
		if n := f.firstWrong(); n != nil {
			for _, e := range f.all() {
				e.show()
			}
			f.root.FocusIn([]*dom.Node{n}, false)
			return
		}
		if f.wrong != nil {
			f.show()
			f.root.FocusIn([]*dom.Node{handle.NodeOf(f.host)}, false)
			return
		}
		if action == nil {
			action = f.action
		}
		if action != nil {
			f.run(action)
		}
	})
}

// firstWrong returns the node of the first control on the screen that something is wrong with, or nil.
func (f *form) firstWrong() (first *dom.Node) {
	wrong := make(map[*dom.Node]bool)
	for _, e := range f.all() {
		n := handle.NodeOf(e.host)
		if e.wrong == nil || n == nil || n.State().Has(style.Disabled) {
			continue
		}
		wrong[n] = true
		if first == nil {
			first = n // For what is in a layer of its own.
		}
	}
	if len(wrong) < 2 {
		return first
	}
	var inOrder *dom.Node
	handle.NodeOf(f.host).Walk(func(n *dom.Node) bool {
		if inOrder == nil && wrong[n] {
			inOrder = n
		}
		return inOrder == nil
	})
	if inOrder != nil {
		return inOrder
	}
	return first
}

func (f *form) run(action state.Action) {
	f.running = true
	f.runs++
	run, setErr, setEnded, restore := f.runs, f.setErr, f.setEnded, f.restore
	setErr(nil)
	f.start.Go(func(ctx context.Context) error {
		// All of this is part of the transition, so it shows together with what the action has set.
		defer setEnded(run)
		err := action(ctx)
		if err == nil && restore != nil {
			restore()
			f.resetEntries()
		}
		setErr(err)
		return nil
	})
}

func (f *form) resetEntries() {
	for _, e := range f.all() {
		e.reset()
	}
}

// reset has the form start over, now or once its action has ended.
func (f *form) reset() {
	if f == nil {
		return
	}
	f.later(func() {
		if f.running {
			f.resetNext = true
			return
		}
		f.resetNow()
	})
}

func (f *form) resetNow() {
	f.setErr(nil)
	if f.restore != nil {
		f.restore()
		f.resetEntries()
	}
}

// ended is called when what the last run has set is in the tree.
func (f *form) ended() {
	f.running = false
	if f.resetNext {
		f.resetNext = false
		f.resetNow()
	}
}

// FormProps are the props of a component.Form.
type FormProps[T any] struct {
	Field[T]
	Handle state.Ref[*element.Host] // The Ref for a component.FormHandle, as of [HandleRef].
	Action func(ctx context.Context, value T) error
	Render func(value state.Binding[T]) element.Node
}

// Form is component.Form.
func Form[T any](p FormProps[T]) *element.Element {
	return Render("Form", p.Key, renderForm[T], p)
}

func renderForm[T any](c *state.Ctx, p FormProps[T]) element.Node {
	root := usable.Render(c)
	f := state.UseMemo(c, func() *form { return &form{root: runtime.Of(c), owner: root.Fiber()} }, state.OnMount)
	pending, start := state.UseTransition(c)
	failed, setErr := state.UseState[error](c, nil)
	invalid, setInvalid := state.UseState(c, false)
	ended, setEnded := state.UseState(c, 0)
	host, setHost := state.UseState[*element.Host](c, nil)
	f.invalid = setInvalid // The same in every render.

	value := state.UseBinding(c, p.Value)
	initial := state.UseRef(c, value.Get())
	bound := IsBound(p.Value)
	field := p.Field
	field.Value = value
	k := useField(c, field, nil)
	if k.Err == nil {
		k.Err = failed
	}

	mount := state.UseMemo(c, func() state.Ref[*element.Host] {
		return state.RefFunc[*element.Host](func(h *element.Host) state.Cleanup {
			f.host = h
			setHost(h)
			return func() { f.host = nil }
		})
	}, state.OnMount)
	state.UseLayoutEffect(c, func() state.Cleanup {
		f.start, f.setErr, f.setEnded = start, setErr, setEnded
		f.wrong, f.show = k.wrong, k.show
		f.action, f.restore = nil, nil
		if p.Action != nil {
			now := value.Get()
			f.action = func(ctx context.Context) error { return p.Action(ctx, now) }
		}
		if !bound {
			f.restore = func() { value.Set(initial.Current) }
		}
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup {
		f.ended()
		return nil
	}, state.On(ended))

	// What the form only tells its content does not need to render all of it again.
	content := state.UseMemo(c, func() element.Node {
		if p.Render == nil {
			return nil
		}
		return p.Render(value)
	}, state.On(p.Render, p.Value, value.Get()))

	props := k.Props.As("form")
	props.State |= style.Busy.If(pending)
	props.Ref = state.JoinRefs[*element.Host](k.Ref, p.Handle, mount)
	// The controls of a form are a row apart at any density. They are not the parts of one thing, and with nothing
	// between them the hint of one would read as the label of the next, and a button be up against the field above it.
	props.Style = Dress(style.Style{Gap: 1}, props.Style)
	var label element.Node
	if p.Label != "" {
		label = Line(p.Label, style.Ink{Attrs: style.Bold, FG: k.Theme.FGHighlight})
	}
	return element.Provide(formScope, scope{
		form: f, host: host, readOnly: k.ReadOnly, pending: pending, invalid: invalid || k.wrong != nil, err: failed,
	}, Host("Form", props, label, content, k.message()))
}

// Apart returns children outside of the form around them: a control among them is not one of the form's, so that the
// form does not check or reset it, and Enter in it submits nothing. It is for a control that belongs to a component and
// not to what the user fills in, such as the field to search a list with.
func Apart(children ...element.Node) *element.Element {
	return element.Provide(formScope, scope{}, children...)
}

// SubmitForm submits the form that h is the element of. A nil h does nothing.
func SubmitForm(h *element.Host) { h.Read(formScope).form.submit(nil) }

// ResetForm resets the form that h is the element of. A nil h does nothing.
func ResetForm(h *element.Host) { h.Read(formScope).form.reset() }

// FormStatus returns the source for component.FormStatus. The function of makes a component.FormState, which is an S.
func FormStatus[S any](of func(host *element.Host, pending, invalid bool, err error) S) state.Usable[S] {
	return state.Select(formScope, func(s scope) S { return of(s.host, s.pending, s.invalid, s.err) })
}

// handleRef gives a ref to a handle what the element of its component is.
type handleRef[H ~struct{ *element.Host }] struct{ ref state.Ref[H] }

// Attach implements [state.Ref].
func (r handleRef[H]) Attach(h *element.Host) state.Cleanup {
	return r.ref.Attach(H(struct{ *element.Host }{h}))
}

// HandleRef returns ref, which wants a handle such as component.FormHandle, as one for the element of the component. It
// is nil if ref is.
func HandleRef[H ~struct{ *element.Host }](ref state.Ref[H]) state.Ref[*element.Host] {
	if ref == nil {
		return nil
	}
	return handleRef[H]{ref}
}
