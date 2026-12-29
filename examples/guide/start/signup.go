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

// Account is what the form edits.
type Account struct {
	Email string
	Terms bool
}

// SignUp checks its values, and shows how far it is.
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

// Progress tells what the form around it is doing.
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
