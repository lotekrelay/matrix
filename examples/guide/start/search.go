package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Kitchen opens a palette of what can be done in it.
var Kitchen = component.View(func(c *state.Ctx) element.Node {
	open := state.UseBinding(c, state.Default(false))
	done, setDone := state.UseState(c, "Nothing done yet")

	do := func(label, hint, key string) component.Command {
		return component.Command{
			Label: label, Description: hint, Keys: []string{key},
			Run: func() { setDone("Done: " + label) },
		}
	}
	commands := []component.Command{
		do("Boil water", "For tea or pasta", "1"),
		do("Bake bread", "Takes an hour", "2"),
		do("Wash up", "Has to be done", "3"),
	}
	component.UseCommands(c, commands...)

	show := func(*event.MouseEvent) { open.Set(true) }
	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Text(done),
		component.Button(component.ButtonProps{
			Label: "Find a command", OnClick: show,
		}),
		component.CommandPalette(component.CommandPaletteProps{
			Open: open, Commands: commands,
		}),
	)
})
