package controls

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Draft shows buttons with different materials, tones, and heights.
var Draft = component.View(func(c *state.Ctx) element.Node {
	last, setLast := state.UseState(c, "nothing yet")
	press := func(what string) func(*event.MouseEvent) {
		return func(*event.MouseEvent) { setLast(what) }
	}
	row := component.Props{
		Gap: 1, FlexWrap: style.On, AlignItems: style.Center,
	}

	return component.Col(component.Props{Gap: 1},
		component.Row(row,
			component.Button(component.ButtonProps{
				Label: "Publish", Material: style.Solid,
				OnClick: press("Publish"),
			}),
			component.Button(component.ButtonProps{
				Label: "Preview", OnClick: press("Preview"),
			}),
			component.Button(component.ButtonProps{
				Label: "Skip", Material: style.Plain,
				OnClick: press("Skip"),
			}),
		),
		component.Row(row,
			component.Button(component.ButtonProps{
				Label: "Delete", Icon: component.IconClose,
				Tone: style.Danger, OnClick: press("Delete"),
			}),
			component.Button(component.ButtonProps{
				Label: "Undo", Disabled: true,
			}),
			component.Button(component.ButtonProps{
				Label: "One row", Height: 1,
				OnClick: press("One row"),
			}),
		),
		component.Text("Pressed: "+last),
	)
})

// Upload demonstrates an async button Action that stays busy while running.
var Upload = component.View(func(c *state.Ctx) element.Node {
	done, setDone := state.UseState(c, 0)
	upload := func(ctx context.Context) error {
		select {
		case <-time.After(2 * time.Second):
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

// Dice binds a Command to both a button and a Ctrl+R shortcut.
var Dice = component.View(func(c *state.Ctx) element.Node {
	rolls, setRolls := state.UseState(c, 0)
	roll := component.Command{
		Label: "Roll", Icon: component.IconReset,
		Keys: []string{"ctrl+r"},
		Run:  func() { setRolls(rolls + 1) },
	}
	component.UseCommands(c, roll)

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{Command: &roll}),
		component.Text("Rolls: "+strconv.Itoa(rolls)),
	)
})
