package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ratios holds the initial pane ratios; an application
// can load these from disk.
var ratios = map[string]float64{"side": 0.3, "low": 0.65}

// Editor tracks two nested split panes in a single
// Dock ratio map.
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
