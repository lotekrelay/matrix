package overlays

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Password shows advice beside its field while it is being
// typed. The panel does not take the focus.
var Password = component.View(func(c *state.Ctx) element.Node {
	word, setWord := state.UseState(c, "")
	left := 8 - len([]rune(word))

	return component.Col(component.Props{Width: 24},
		component.Popover(component.PopoverProps{
			Label: "Advice", NonModal: true, Side: style.Bottom,
			Open: state.Bind(word != "" && left > 0, nil),
			Content: component.Text(
				strconv.Itoa(left) + " more characters"),
		},
			component.Input(component.InputProps{
				Label: "New password", Mask: '•',
				Value: state.Bind(word, setWord),
			}),
		),
	)
})
