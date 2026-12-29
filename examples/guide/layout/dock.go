package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ratios is what the editor starts with. A program could
// read it from a file.
var ratios = map[string]float64{"side": 0.3, "low": 0.65}

// Editor has files and a terminal around its text. The
// dock has the places of both lines in one value.
var Editor = component.View(func(c *state.Ctx) element.Node {
	saved, save := state.UseState(c, ratios)
	reset := func(*event.MouseEvent) { save(ratios) }

	return component.Col(component.Props{},
		component.Dock(component.DockProps{
			Height: 7,
			Ratios: state.Bind(saved, save),
		},
			component.SplitPane(component.SplitPaneProps{
				ID: "side", Label: "Files",
			},
				component.Text("Files"),
				component.SplitPane(component.SplitPaneProps{
					ID: "low", Label: "Terminal",
					FlexDirection: style.Column,
				},
					component.Text("Text"),
					component.Text("Terminal"),
				),
			),
		),
		component.Row(component.Props{
			Gap: 2, AlignItems: style.Center,
		},
			component.Button(component.ButtonProps{
				Label: "Reset", OnClick: reset,
			}),
			component.Text(fmt.Sprintf("side %.2f, low %.2f",
				saved["side"], saved["low"])),
		),
	)
})
