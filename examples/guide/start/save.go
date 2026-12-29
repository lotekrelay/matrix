package start

import (
	"context"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Saver has a button that is busy while it saves.
var Saver = component.View(func(c *state.Ctx) element.Node {
	saved, setSaved := state.UseState(c, "never")

	save := func(ctx context.Context) error {
		select {
		case <-time.After(1500 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
		setSaved("just now")
		return nil
	}
	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Save", Action: save,
		}),
		component.Text("Saved "+saved),
	)
})
