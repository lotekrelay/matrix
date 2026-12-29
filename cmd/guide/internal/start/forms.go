package start

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Login holds the credentials edited by [LoginForm].
type Login struct{ Name, Password string }

// LoginForm demonstrates form submission, required fields, and action error handling.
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

// Account holds the registration fields edited by [SignUp].
type Account struct {
	Email string
	Terms bool
}

// SignUp demonstrates field validation and live form status reporting.
func SignUp() element.Node {
	return component.Form(component.FormProps[Account]{
		Action: signUp, Render: accountFields,
	})
}

func signUp(ctx context.Context, _ Account) error {
	select {
	case <-time.After(time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func isEmail(s string) error {
	if s != "" && !strings.Contains(s, "@") {
		return errors.New("an address has an @ in it")
	}
	return nil
}

func accountFields(account state.Binding[Account]) element.Node {
	email := account.Field(func(a *Account) *string {
		return &a.Email
	})
	terms := account.Field(func(a *Account) *bool {
		return &a.Terms
	})
	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Email", Value: email, Required: true,
			Validate: isEmail, Hint: "We never write",
		}),
		component.Checkbox(component.ToggleProps{
			Label: "I accept the terms", Value: terms,
			Required: true,
		}),
		component.Row(component.Props{
			Gap: 2, AlignItems: style.Center,
		},
			component.Button(component.ButtonProps{
				Label: "Sign up", Submit: true,
			}),
			Progress(),
		),
	)
}

// Progress displays the enclosing form's pending or validation state.
var Progress = component.View(func(c *state.Ctx) element.Node {
	form := state.Use(c, component.FormStatus)
	switch {
	case form.Pending:
		return component.Text("Signing you up …")
	case form.Invalid:
		return component.Text("Not complete yet")
	default:
		return component.Text("Ready to send")
	}
})
