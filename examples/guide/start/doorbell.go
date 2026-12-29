package start

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/utility"
)

// Doorbell says for three seconds who has rung.
var Doorbell = component.View(func(c *state.Ctx) element.Node {
	name := state.UseBinding(c, state.Default(""))
	guest, setGuest := state.UseState(c, "")

	show := time.Duration(-1)
	if guest != "" {
		show = 3 * time.Second
	}
	state.UseTimeout(c, show, func() { setGuest("") })

	ring := func(*event.MouseEvent) { setGuest(name.Get()) }
	message := "Nobody is at the door"
	if guest != "" {
		message = guest + " is at the door"
	}
	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Your name", Value: name,
		}),
		component.Button(component.ButtonProps{
			Label: "Ring", OnClick: ring,
			AlignSelf: style.Start,
		}),
		component.Text(message),
	)
})

// CheckDoorbell is a test. In a file of tests it is
// TestDoorbell, and takes a *testing.T.
func CheckDoorbell(t utility.TB) {
	h := utility.Render(t, Doorbell(), nil)

	h.Click(h.Get(utility.Query{
		Role: "textbox", Label: "Your name",
	}))
	h.Type("Ada")
	h.Click(h.Get(utility.Query{Role: "button", Label: "Ring"}))
	h.ExpectText("Ada is at the door")

	h.Advance(3 * time.Second)
	h.ExpectText("Nobody is at the door")
}
