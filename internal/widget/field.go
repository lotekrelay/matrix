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

// Field is component.Field[T].
type Field[T any] struct {
	Props
	Value    state.Prop[T]
	Validate func(value T) error
	Err      error
	Hint     string
	Required bool
	ReadOnly bool
}

// leastCells is what a control can be made to do with where nothing says how narrow it may get.
const leastCells = 6

// Control is a form control in one render.
type Control[T any] struct {
	// Props are for the element that is the control, the one that has the focus: with its states, with handlers that
	// keep up with the user, and with the part of the style that is not for [Control.Frame]. The keys that the control
	// has a use for are laid under the handler of the user with [Control.Keys].
	Props

	Value    state.Binding[T] // The value to show and to change. Changes of one that is read-only do nothing.
	Err      error            // What is wrong with it and shows by now.
	ReadOnly bool             // The value cannot be changed, because the control says so or the form around it.
	Theme    *style.Theme

	outer style.Style
	label string
	hint  string
	must  bool
	host  *state.RefObject[*element.Host]
	form  *form                    // The one around, or nil.
	keyed func(ev *event.KeyEvent) // The handler of the user.
	wrong error                    // What Required and Validate say about the value, whether or not it shows.
	show  func()
}

// UseField is what form controls have in common. It binds the value, finds out what is wrong with it and when to say
// so, and registers the control with the [Form] around. The function missing reports whether a value is no answer where
// one is Required.
//
// Enter submits the form, unless the control has a use for it by its [Control.Keys].
func UseField[T any](c *state.Ctx, f Field[T], missing func(value T) bool) Control[T] {
	k := useField(c, f, missing)
	k.outer, k.Style = SplitOuter(k.Style)
	if height := k.Style.Height; isShare(height) {
		k.outer.Height, k.Style.Height, k.Style.FlexGrow = height, style.Auto, 1
	}
	k.Keys(nil)
	return k
}

// Keys has own deal with the keys that are pressed on the control. It comes after the handler of the user and before
// the form, which Enter submits if own has left it alone.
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

// InForm reports whether there is a form for the control to submit.
func (k *Control[T]) InForm() bool { return k.form != nil }

// Submit submits the form around the control, if there is one.
func (k *Control[T]) Submit() { k.form.submit(nil) }

// Reveal shows what is wrong with the value from now on, as leaving the control does.
func (k *Control[T]) Reveal() { k.show() }

// isShare reports whether d depends on the length of the parent.
func isShare(d style.Dimension) bool {
	small, ok := d.Resolve(0)
	large, _ := d.Resolve(1000)
	return ok && small != large
}

// useField is [UseField] without what is for a control and not for a form in another one.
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
	// The value that Err is about. Once the user has changed it, only a new Err keeps the form from trying it.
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

// IsBound reports whether the caller has the state of prop, so that it is not for the component to start it over.
func IsBound[T any](prop state.Prop[T]) bool {
	_, bound := prop.(state.Binding[T])
	return bound
}

// HasLabel reports whether the control has a label above it.
func (k *Control[T]) HasLabel() bool { return k.label != "" }

// HasMessage reports whether the control has a line below it, which says what is wrong with it or gives a hint.
func (k *Control[T]) HasMessage() bool { return k.Err != nil || k.hint != "" }

// Frame returns control, which is the element with the Props of k, with its label above it, and below it what is wrong
// with it or else its hint. It is the same element whether or not it has any of them.
func (k *Control[T]) Frame(control element.Node) *element.Element {
	var label element.Node
	if k.label != "" {
		label = k.heading()
	}
	outer := k.outer
	if outer.MinWidth == style.Auto {
		outer.MinWidth = leastCells // Or the width that the control likes to have would keep it from giving way.
	}
	return Host("Field", Props{Style: outer}, label, control, k.message())
}

// FrameBare is [Control.Frame] for a control that shows its label by itself, such as beside a checkbox.
func (k *Control[T]) FrameBare(control element.Node) *element.Element {
	return Host("Field", Props{Style: k.outer}, nil, control, k.message())
}

// heading returns the label. A click on it is one on the control as far as the focus is concerned.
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

// focusIn moves the focus to h, or to the first thing in it that can have it.
func focusIn(h *element.Host) {
	n := handle.NodeOf(h)
	if n == nil {
		return
	}
	if r, ok := n.Tree().Owner.(handle.Runner); ok {
		r.Do(func() { r.FocusIn([]*dom.Node{n}, false) })
	}
}

// message returns the line below the control: what is wrong, or else the hint, or nil if there is neither.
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
