package start

import (
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/utility"
)

// CheckLive runs the program as a terminal does: bytes go in,
// and what comes out is on a screen.
func CheckLive(t utility.TB) {
	live := utility.Run(t, Doorbell(), nil)
	live.WaitText("Nobody is at the door")

	live.Input("Ada\t\r") // Tab goes to the button.
	live.WaitText("Ada is at the door")

	live.Input("\x03") // Ctrl+C
	if err := live.Wait(time.Second); err != app.ErrInterrupted {
		t.Fatalf("the program ended with %v", err)
	}
}

// CheckLook compares the screen with a file. To write the
// file, run the test with UPDATE_GOLDEN=1.
func CheckLook(t utility.TB) {
	h := utility.Render(t, Doorbell(), &utility.Options{
		Size: style.Size{W: 30, H: 8},
	})
	utility.AssertGoldenText(t, "testdata/doorbell.txt",
		h.Screen().String())
}
