package start

import (
	"context"
	"errors"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Login is what the form edits.
type Login struct{ Name, Password string }

// LoginForm logs in whoever knows the password.
var LoginForm = component.View(func(c *state.Ctx) element.Node {
	user, setUser := state.UseState(c, "nobody")

	logIn := func(ctx context.Context, login Login) error {
		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
		if login.Password != "matrix" {
			return errors.New("the password is matrix")
		}
		setUser(login.Name)
		return nil
	}
	return component.Col(component.Props{Gap: 1},
		component.Text("Logged in: "+user),
		component.Form(component.FormProps[Login]{
			Action: logIn, Render: loginFields,
		}),
	)
})

func loginFields(login state.Binding[Login]) element.Node {
	name := login.Field(func(l *Login) *string { return &l.Name })
	password := login.Field(func(l *Login) *string {
		return &l.Password
	})
	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Name", Value: name, Required: true,
		}),
		component.Input(component.InputProps{
			Label: "Password", Value: password, Mask: '•',
		}),
		component.Button(component.ButtonProps{
			Label: "Log in", Submit: true,
			AlignSelf: style.Start,
		}),
	)
}
