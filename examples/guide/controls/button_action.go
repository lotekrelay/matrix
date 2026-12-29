package controls

import (
	"context"
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Upload is busy for as long as its action runs.
var Upload = component.View(func(c *state.Ctx) element.Node {
	done, setDone := state.UseState(c, 0)
	upload := func(ctx context.Context) error {
		select {
		case <-time.After(2 * time.Second): // The work.
		case <-ctx.Done():
			return ctx.Err()
		}
		setDone(done + 1)
		return nil
	}

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Upload", Material: style.Solid,
			Action: upload,
		}),
		component.Text(fmt.Sprintf("Uploaded: %d", done)),
	)
})
