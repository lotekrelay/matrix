package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Letters has a list and a letter beside each other.
// Neither gets narrower than its minimum.
func Letters() element.Node {
	return component.SplitPane(component.SplitPaneProps{
		Label: "List and letter", Height: 7,
		MinFirst: 6, MinSecond: 12,
	},
		component.Col(component.Props{},
			component.Text("Ada", style.Style{
				Attrs: style.Bold,
			}),
			component.Text("Grace"),
			component.Text("Edsger"),
		),
		component.Text("The engine is nearly done. "+
			"Come and see it on Thursday."),
	)
}
