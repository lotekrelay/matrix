package overlays

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Robot demonstrates a grouped CommandPalette with custom
// commands.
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
			Filter: component.Filter{Placeholder: "Search commands"},
		}),
	)
})

// Volume registers keyboard shortcuts with UseCommands and
// displays them in a HelpBar.
var Volume = component.View(func(c *state.Ctx) element.Node {
	level, setLevel := state.UseState(c, 5)
	commands := []component.Command{
		{Label: "Louder", Keys: []string{"ctrl+l"},
			Disabled: level == 10,
			Run:      func() { setLevel(level + 1) }},
		{Label: "Softer", Keys: []string{"ctrl+s"},
			Disabled: level == 0,
			Run:      func() { setLevel(level - 1) }},
		{Label: "Mute", Keys: []string{"ctrl+x"},
			Run: func() { setLevel(0) }},
	}
	component.UseCommands(c, commands...)

	return component.Col(component.Props{Gap: 1},
		component.Progress(component.ProgressProps{
			Label: "Volume " + strconv.Itoa(level),
			Value: float64(level), Max: 10,
		}),
		component.HelpBar(component.HelpBarProps{
			Commands: commands, Separator: " · ",
		}),
	)
})
