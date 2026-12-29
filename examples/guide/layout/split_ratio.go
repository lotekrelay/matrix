package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Ratio has the share of the first pane, so it can show
// it and set it back.
var Ratio = component.View(func(c *state.Ctx) element.Node {
	share, setShare := state.UseState(c, 0.5)
	halve := func(*event.MouseEvent) { setShare(0.5) }

	return component.Col(component.Props{
		AlignItems: style.Start,
	},
		component.SplitPane(component.SplitPaneProps{
			Label: "Two halves",
			Width: style.Full, Height: 5,
			Ratio: state.Bind(share, setShare),
		},
			component.Text(percent(share)),
			component.Text(percent(1-share)),
		),
		component.Button(component.ButtonProps{
			Label: "Halve it", OnClick: halve,
		}),
	)
})

func percent(share float64) string {
	return fmt.Sprintf("%.0f%%", share*100)
}
