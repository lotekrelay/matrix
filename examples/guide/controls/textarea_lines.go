package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

const settings = `# What the server says
motd = "Welcome to the machine, please wipe your feet"
port = 8080`

// Settings numbers its lines, and wraps them or not.
var Settings = component.View(func(c *state.Ctx) element.Node {
	wrap, setWrap := state.UseState(c, false)
	how := style.WrapNone
	if wrap {
		how = style.WrapWord
	}

	return component.Col(component.Props{Gap: 1},
		component.Switch(component.ToggleProps{
			Label: "Wrap", Value: state.Bind(wrap, setWrap),
		}),
		component.TextArea(component.TextAreaProps{
			Label: "Settings", Value: state.Default(settings),
			Rows: 5, LineNumbers: true, TextWrap: how,
		}),
	)
})
