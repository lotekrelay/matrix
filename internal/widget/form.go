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

// changed reports whether a and b differ according to [fiber.Equal].
func changed(a, b any) bool { return !fiber.Equal(a, b) }

// scope is the context value provided by [Form] to its descendants.
type scope struct {
	form     *form
	host     *element.Host // Nil until mounted.
	readOnly bool
	pending  bool
	invalid  bool
	err      error
}

var formScope = state.NewContext(scope{})

// formLink selects the subset of scope fields that form controls subscribe to.
type formLink struct {
	form     *form
	readOnly bool
}

// entry tracks a registered control's state as of the last commit.
type entry struct {
	host     *element.Host
	wrong    error // Current validation error, even if not yet revealed.
	disabled bool  // Disabled controls are excluded from form validation.
	show     func()
	reset    func()
}

// form holds the runtime state for a mounted [Form]. Methods on a nil *form are no-ops.
type form struct {
	root  *runtime.Root
	owner *fiber.Fiber

	mu      sync.Mutex // Protects entries, which may be read from action goroutines during reset.
	entries []*entry
	invalid func(bool) // Updates the form's invalid state.

	// Fields below are accessed only on the root's goroutine and reflect the last commit.

	host      *element.Host
	wrong     error // Form-level validation error.
	show      func()
	action    state.Action
	start     state.Start
	setErr    func(error)
	setEnded  func(int)
	restore   func() // Resets uncontrolled form value to its initial value; nil if controlled.
	runs      int
	running   bool
	resetNext bool // Defers reset until the in-flight action completes.
}

// add registers e with the form and returns a cleanup function to unregister it.
func (f *form) add(e *entry) (remove func()) {
	if f == nil {
		return nil
	}
	f.update(func() { f.entries = append(f.entries, e) })
	return func() {
		f.update(func() { f.entries = slices.DeleteFunc(f.entries, func(o *entry) bool { return o == e }) })
	}
}

// update runs change under mu and recomputes the form's invalid flag.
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

// later schedules fn after pending event updates commit so it reads up-to-date values.
func (f *form) later(fn func()) {
	f.root.Do(func() { f.root.Post(func() { f.root.Fibers().Discrete(f.owner, fn) }) })
}

// submit validates and submits the form, overriding f.action when action is non-nil.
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

// firstWrong returns the first enabled invalid control in DOM order, or nil if all controls are valid.
func (f *form) firstWrong() (first *dom.Node) {
	wrong := make(map[*dom.Node]bool)
	for _, e := range f.all() {
		n := handle.NodeOf(e.host)
		if e.wrong == nil || n == nil || n.State().Has(style.Disabled) {
			continue
		}
		wrong[n] = true
		if first == nil {
			first = n // Retain the first match for controls mounted in a separate layer.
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
		// Run error and reset updates inside the transition so they commit atomically with the action's state changes.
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

// reset restores the form immediately, or defers reset until the active action finishes.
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

// ended clears the running flag once the last submission's state commits and flushes any deferred reset.
func (f *form) ended() {
	f.running = false
	if f.resetNext {
		f.resetNext = false
		f.resetNow()
	}
}

// FormProps holds the props for component.Form.
type FormProps[T any] struct {
	Field[T]
	Handle state.Ref[*element.Host] // Ref for component.FormHandle, adapted via [HandleRef].
	Action func(ctx context.Context, value T) error
	Render func(value state.Binding[T]) element.Node
}

// Form implements component.Form.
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
	f.invalid = setInvalid // Stable state setter across renders.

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

	// Memoize rendered content so form-status updates do not re-render unaffected children.
	content := state.UseMemo(c, func() element.Node {
		if p.Render == nil {
			return nil
		}
		return p.Render(value)
	}, state.On(p.Render, p.Value, value.Get()))

	props := k.Props.As("form")
	props.State |= style.Busy.If(pending)
	props.Ref = state.JoinRefs[*element.Host](k.Ref, p.Handle, mount)
	// Keep a 1-row gap between form controls regardless of theme density so field
	// hints do not run into the next label or collide with submit buttons.
	props.Style = Dress(style.Style{Gap: 1}, props.Style)
	var label element.Node
	if p.Label != "" {
		label = Line(p.Label, style.Ink{Attrs: style.Bold, FG: k.Theme.FGHighlight})
	}
	return element.Provide(formScope, scope{
		form: f, host: host, readOnly: k.ReadOnly, pending: pending, invalid: invalid || k.wrong != nil, err: failed,
	}, Host("Form", props, label, content, k.message()))
}

// Apart isolates children from any enclosing [Form] so controls inside them are
// not validated, reset, or submitted by that form. Use it for internal UI controls
// such as list filter inputs.
func Apart(children ...element.Node) *element.Element {
	return element.Provide(formScope, scope{}, children...)
}

// SubmitForm submits the [Form] associated with host element h. It is a no-op if h is nil.
func SubmitForm(h *element.Host) { h.Read(formScope).form.submit(nil) }

// ResetForm resets the [Form] associated with host element h. It is a no-op if h is nil.
func ResetForm(h *element.Host) { h.Read(formScope).form.reset() }

// FormStatus returns a [state.Usable] for component.FormStatus, constructing the state value with of.
func FormStatus[S any](of func(host *element.Host, pending, invalid bool, err error) S) state.Usable[S] {
	return state.Select(formScope, func(s scope) S { return of(s.host, s.pending, s.invalid, s.err) })
}

// handleRef wraps a handle ref so it receives the component's *[element.Host].
type handleRef[H ~struct{ *element.Host }] struct{ ref state.Ref[H] }

// Attach implements [state.Ref].
func (r handleRef[H]) Attach(h *element.Host) state.Cleanup {
	return r.ref.Attach(H(struct{ *element.Host }{h}))
}

// HandleRef adapts a handle ref (such as component.FormHandle) to a
// [state.Ref] for *[element.Host]. It returns nil if ref is nil.
func HandleRef[H ~struct{ *element.Host }](ref state.Ref[H]) state.Ref[*element.Host] {
	if ref == nil {
		return nil
	}
	return handleRef[H]{ref}
}
