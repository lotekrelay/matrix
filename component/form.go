package component

import (
	"context"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// FormProps are the props of a [Form].
type FormProps[T any] struct {
	Field[T]
	Ref    state.Ref[FormHandle]                     // Gets hold of the form while it is mounted.
	Action func(ctx context.Context, value T) error  // Runs as a [state.Action] with the value that is submitted.
	Render func(value state.Binding[T]) element.Node // Returns the content of the form, with controls for the fields of value.
}

// Form edits a value of type T, usually a struct, with a control for each of its fields:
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
// Enter in a control submits it, and so does a [Button] with Submit. If something is wrong with a value, its control
// gets the focus instead. While the Action runs it cannot be submitted again.
//
// An error of the Action does not go to an ErrorBoundary, which would take away what the user has typed. It shows as
// the error of the form, and is part of [FormStatus]. Without an error, a form that keeps its own value starts over from
// its default.
func Form[T any](props FormProps[T]) *element.Element {
	return widget.Form(widget.FormProps[T]{
		Field: widget.Field[T]{
			Props: widget.Props(props.Props), Value: props.Value, Validate: props.Validate, Err: props.Err,
			Hint: props.Hint, Required: props.Required, ReadOnly: props.ReadOnly,
		},
		Handle: widget.HandleRef(props.Ref), Action: props.Action, Render: props.Render,
	})
}

// FormHandle is a mounted [Form]. The zero handle does nothing.
type FormHandle struct {
	*element.Host
}

// Submit submits the form.
func (h FormHandle) Submit() {
	widget.SubmitForm(h.Host)
}

// Reset has a form that keeps its own value start over from its default. While its Action runs, it does so after that.
func (h FormHandle) Reset() {
	widget.ResetForm(h.Host)
}

// FormState is what a component inside of a [Form] can know about it.
type FormState struct {
	FormHandle
	Pending bool  // The Action is running.
	Invalid bool  // Something is wrong with a value.
	Err     error // Error of the last Action.
}

// FormStatus is the state of the form around a component: state.Use(c, component.FormStatus).
var FormStatus state.Usable[FormState] = widget.FormStatus(
	func(host *element.Host, pending, invalid bool, err error) FormState {
		return FormState{FormHandle: FormHandle{host}, Pending: pending, Invalid: invalid, Err: err}
	},
)
