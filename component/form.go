package component

import (
	"context"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// FormProps configures a [Form].
type FormProps[T any] struct {
	Field[T]
	Ref    state.Ref[FormHandle]                     // Receives a [FormHandle] while the form is mounted.
	Action func(ctx context.Context, value T) error  // Runs as a [state.Action] with the submitted value.
	Render func(value state.Binding[T]) element.Node // Builds the form body, binding child controls to fields of value.
}

// Form manages editing, validation, and submission for a value of type T (typically a struct):
//
//	component.Form(component.FormProps[Login]{
//		Action: logIn,
//		Render: func(login state.Binding[Login]) element.Node {
//			return component.Col(component.Props{Gap: 1},
//				component.Input(component.InputProps{
//					Label: "Name", Required: true, Value: login.Field(func(l *Login) *string { return &l.Name }),
//				}),
//				component.Button(component.ButtonProps{Label: "Log in", Submit: true}),
//			)
//		},
//	})
//
// Pressing Enter in a control or clicking a [Button] with Submit set triggers submission. If validation fails, focus
// moves to the first invalid control. Duplicate submissions are ignored while Action is running.
//
// Errors returned by Action are surfaced as the form's error and exposed via [FormStatus] rather than propagating to an
// ErrorBoundary, preserving user input. On a successful submission, a form managing its own value resets to its initial
// value.
func Form[T any](props FormProps[T]) *element.Element {
	return widget.Form(widget.FormProps[T]{
		Field: widget.Field[T]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Handle: widget.HandleRef(props.Ref), Action: props.Action, Render: props.Render,
	})
}

// FormHandle provides programmatic control over a mounted [Form]. Its zero value is a no-op.
type FormHandle struct {
	*element.Host
}

// Submit triggers validation and submission of the form.
func (h FormHandle) Submit() {
	widget.SubmitForm(h.Host)
}

// Reset restores a form managing its own value to its initial value. If Action is currently running, the reset runs
// once it completes.
func (h FormHandle) Reset() {
	widget.ResetForm(h.Host)
}

// FormState reports the current state of an enclosing [Form].
type FormState struct {
	FormHandle
	Pending bool  // Action is currently running.
	Invalid bool  // One or more fields failed validation.
	Err     error // Error returned by the most recent Action.
}

// FormStatus yields the [FormState] of the enclosing [Form] via state.Use(c, component.FormStatus).
var FormStatus state.Usable[FormState] = widget.FormStatus(
	func(host *element.Host, pending, invalid bool, err error) FormState {
		return FormState{FormHandle: FormHandle{host}, Pending: pending, Invalid: invalid, Err: err}
	},
)
