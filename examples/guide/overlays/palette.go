package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Robot does what is chosen in a palette of its commands.
var Robot = component.View(func(c *state.Ctx) element.Node {
	open, setOpen := state.UseState(c, false)
	doing, do := state.UseState(c, "Stand still")
	show := func(*event.MouseEvent) { setOpen(true) }
	command := func(group, label, hint string) component.Command {
		return component.Command{
			Label: label, Group: group, Description: hint,
			Run: func() { do(label) },
		}
	}

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Order", OnClick: show,
		}),
		component.Text(doing),
		component.CommandPalette(component.CommandPaletteProps{
			Open: state.Bind(open, setOpen), Grouped: true,
			Commands: []component.Command{
				command("Move", "Walk", "one step ahead"),
				command("Move", "Turn", "to the left"),
				command("Move", "Jump", "as high as it can"),
				command("Speak", "Greet", "whoever is there"),
				command("Speak", "Sing", "a song it knows"),
			},
			Filter: component.Filter{Placeholder: "What is it to do?"},
		}),
	)
})
