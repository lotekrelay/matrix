package controls

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Dice has a command, which a button and a key run.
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
