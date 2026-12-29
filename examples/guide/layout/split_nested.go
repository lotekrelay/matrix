package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Nested has a split pane in the second pane of another.
func Nested() element.Node {
	return component.SplitPane(component.SplitPaneProps{
		Label: "Left and right", Height: 9,
		Ratio: state.Default(0.4),
	},
		component.Text("Left"),
		component.SplitPane(component.SplitPaneProps{
			Label:         "Above and below",
			FlexDirection: style.Column,
		},
			component.Text("Above"),
			component.Text("Below"),
		),
	)
}
