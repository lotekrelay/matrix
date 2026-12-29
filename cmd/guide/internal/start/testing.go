package start

import (
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/utility"
)

// Doorbell displays the caller's name for three seconds after the button is clicked.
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

// CheckDoorbell exercises [Doorbell] in a headless test harness
// (named TestDoorbell taking *testing.T in a real test file).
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

// CheckLive tests [Doorbell] end-to-end by sending raw terminal input bytes.
func CheckLive(t utility.TB) {
	live := utility.Run(t, Doorbell(), nil)
	live.WaitText("Nobody is at the door")

	live.Input("Ada\t\r") // Type name, Tab to Ring, and press Enter.
	live.WaitText("Ada is at the door")

	live.Input("\x03") // Ctrl+C
	if err := live.Wait(time.Second); err != app.ErrInterrupted {
		t.Fatalf("the program ended with %v", err)
	}
}

// CheckLook verifies rendered output against a golden file.
// Run with UPDATE_GOLDEN=1 to regenerate the file.
func CheckLook(t utility.TB) {
	h := utility.Render(t, Doorbell(), &utility.Options{
		Size: style.Size{W: 30, H: 8},
	})
	utility.AssertGoldenText(t, "testdata/doorbell.txt",
		h.Screen().String())
}
