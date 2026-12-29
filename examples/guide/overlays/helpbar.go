package overlays

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Volume has three commands, with a bar that shows them.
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
