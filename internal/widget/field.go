package widget

import (
	"errors"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Field mirrors component.Field[T].
type Field[T any] struct {
	Props
	Value    state.Prop[T]
	Validate func(value T) error
	Err      error
	Hint     string
	Required bool
	ReadOnly bool
}

// leastCells is the default minimum width in cells for a framed form control.
const leastCells = 6

// Control holds the per-render state and props for a form control.
type Control[T any] struct {
	// Props are applied to the focusable control element, including validation and
	// read-only states, focus handlers, and inner styles split out from [Control.Frame].
	// Register control-specific key handling via [Control.Keys] so it runs after the
	// caller's OnKeyDown handler.
	Props

	Value    state.Binding[T] // Bound field value; writes are no-ops when ReadOnly is true.
	Err      error            // Current visible validation or caller error, if any.
	ReadOnly bool             // True if either the field or its enclosing form is read-only.
	Theme    *style.Theme

	outer style.Style
	label string
	hint  string
	must  bool
	host  *state.RefObject[*element.Host]
	form  *form                    // Enclosing form, or nil.
	keyed func(ev *event.KeyEvent) // Caller's OnKeyDown handler.
	wrong error                    // Current Required/Validate error, even before reveal.
	show  func()
}

// UseField implements shared form-control behavior: it binds the value, runs
// validation, tracks when errors should appear, and registers the control with
// any enclosing [Form]. When f.Required is true, missing reports whether a value
// counts as empty.
//
// Pressing Enter submits the enclosing form unless handled via [Control.Keys].
func UseField[T any](c *state.Ctx, f Field[T], missing func(value T) bool) Control[T] {
	k := useField(c, f, missing)
	k.outer, k.Style = SplitOuter(k.Style)
	if height := k.Style.Height; isShare(height) {
		k.outer.Height, k.Style.Height, k.Style.FlexGrow = height, style.Auto, 1
	}
	k.Keys(nil)
	return k
}

// Keys installs own as the control's key-down handler. It runs after the caller's
// OnKeyDown handler and before the default Enter-to-submit handler.
func (k *Control[T]) Keys(own func(ev *event.KeyEvent)) {
	k.OnKeyDown = Then(k.keyed, Then(own, func(ev *event.KeyEvent) {
		if IsKey(ev, event.KeyEnter) && k.InForm() {
			Take(ev)
			if !ev.Repeat {
				k.Submit()
			}
		}
	}))
}

// InForm reports whether the control is inside a [Form].
func (k *Control[T]) InForm() bool { return k.form != nil }

// Submit submits the enclosing [Form], if any.
func (k *Control[T]) Submit() { k.form.submit(nil) }

// Reveal marks the control as touched so validation errors display immediately.
func (k *Control[T]) Reveal() { k.show() }

// isShare reports whether d is a relative dimension that depends on parent size.
func isShare(d style.Dimension) bool {
	small, ok := d.Resolve(0)
	large, _ := d.Resolve(1000)
	return ok && small != large
}

// useField implements [UseField] without outer-style splitting or Enter-to-submit handling, so nested forms can reuse it.
func useField[T any](c *state.Ctx, f Field[T], missing func(value T) bool) Control[T] {
	around := state.Use(c, state.Select(formScope, func(s scope) formLink { return formLink{s.form, s.readOnly} }))
	value := state.UseBinding(c, f.Value)
	start := state.UseRef(c, value.Get())
	host := state.UseRef[*element.Host](c, nil)
	left, setLeft := state.UseState(c, false)

	k := Control[T]{
		Props: f.Props, Value: value, ReadOnly: f.ReadOnly || around.readOnly, Theme: UseTheme(c),
		label: f.Label, hint: f.Hint, must: f.Required, host: host, form: around.form, keyed: f.OnKeyDown,
	}

	said := ""
	if f.Err != nil {
		said = f.Err.Error()
	}
	// Snapshot the value associated with f.Err; once the user edits past it, stale caller errors stop blocking submission.
	about := state.UseMemo(c, value.Get, state.On(said))
	var wrong error
	switch {
	case f.Required && missing != nil && missing(value.Get()):
		wrong = errors.New(UseWords(c).Required)
	case f.Validate != nil:
		wrong = f.Validate(value.Get())
	}
	switch {
	case f.Err != nil:
		k.Err = f.Err
	case left:
		k.Err = wrong
	}
	k.wrong, k.show = wrong, func() { setLeft(true) }
	if wrong == nil && f.Err != nil && !changed(about, value.Get()) {
		wrong = f.Err
	}

	bound := IsBound(f.Value)
	entry := state.UseMemo(c, func() *entry { return new(entry) }, state.OnMount)
	state.UseLayoutEffect(c, func() state.Cleanup {
		around.form.update(func() {
			entry.host, entry.wrong, entry.show = host.Current, wrong, k.show
			entry.disabled = f.Disabled || f.State.Has(style.Disabled)
			entry.reset = func() {
				setLeft(false)
				if !bound {
					value.Set(start.Current)
				}
			}
		})
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup { return around.form.add(entry) }, state.On(around.form))

	k.State |= style.Invalid.If(k.Err != nil) | style.ReadOnly.If(k.ReadOnly)
	if k.ReadOnly {
		k.Value = state.Bind(value.Get(), nil)
	}
	k.Ref = state.JoinRefs[*element.Host](f.Ref, host)
	k.OnBlur = Then(f.OnBlur, func(ev *event.FocusEvent) {
		if !IsWithin(handle.NodeOf(ev.RelatedTarget), handle.NodeOf(ev.CurrentTarget)) {
			setLeft(true)
		}
	})
	return k
}

// IsBound reports whether prop is a controlled [state.Binding] owned by the caller.
func IsBound[T any](prop state.Prop[T]) bool {
	_, bound := prop.(state.Binding[T])
	return bound
}

// HasLabel reports whether the control has a non-empty label.
func (k *Control[T]) HasLabel() bool { return k.label != "" }

// HasMessage reports whether the control has an error or hint message to display.
func (k *Control[T]) HasMessage() bool { return k.Err != nil || k.hint != "" }

// Frame wraps control in a Field container with its optional label above and
// error or hint message below, preserving a stable wrapper element in either case.
func (k *Control[T]) Frame(control element.Node) *element.Element {
	var label element.Node
	if k.label != "" {
		label = k.heading()
	}
	outer := k.outer
	if outer.MinWidth == style.Auto {
		outer.MinWidth = leastCells // Allow the field to shrink below its intrinsic width.
	}
	return Host("Field", Props{Style: outer}, label, control, k.message())
}

// FrameBare wraps control like [Control.Frame] without rendering an outer label,
// for controls that render their own label inline (such as checkboxes).
func (k *Control[T]) FrameBare(control element.Node) *element.Element {
	return Host("Field", Props{Style: k.outer}, nil, control, k.message())
}

// heading renders the field label and forwards clicks to focus the control.
func (k *Control[T]) heading() *element.Element {
	host := k.host
	dimmed := style.When{style.Disabled: {Ink: style.Ink{FG: k.Theme.FGDisabled}}}
	var must element.Node
	if k.must {
		must = Text("*", style.Style{Ink: style.Ink{FG: k.Theme.Danger}, FlexShrink: style.Off, When: dimmed})
	}
	p := Props{
		State: k.State & style.Disabled, Disabled: k.Disabled,
		Style: style.Style{FlexDirection: style.Row, Gap: 1, FlexShrink: style.Off, When: dimmed},
	}
	p.OnMouseDown = func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			ev.PreventDefault()
			focusIn(host.Current)
		}
	}
	return Host("Label", p, Line(k.label, style.Ink{}), must)
}

// focusIn moves keyboard focus to h or its first focusable descendant.
func focusIn(h *element.Host) {
	n := handle.NodeOf(h)
	if n == nil {
		return
	}
	if r, ok := n.Tree().Owner.(handle.Runner); ok {
		r.Do(func() { r.FocusIn([]*dom.Node{n}, false) })
	}
}

// message renders the validation error or hint line below the control, or nil if neither is set.
func (k *Control[T]) message() element.Node {
	p := Props{Style: style.Style{FlexShrink: style.Off}}
	content := k.hint
	switch {
	case k.Err != nil:
		content, p.Role, p.FG = k.Err.Error(), "alert", k.Theme.Danger
	case content != "":
		p.FG = k.Theme.FGSecondary
	default:
		return nil
	}
	return RichText(p, text.Span{Text: content})
}
