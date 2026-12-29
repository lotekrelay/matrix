package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Mailbox has the ID of the tab that shows. A panel without
// an ID goes by its label.
var Mailbox = component.View(func(c *state.Ctx) element.Node {
	selected, choose := state.UseState(c, "Inbox")
	inbox := func(*event.MouseEvent) { choose("Inbox") }

	return component.Tabs(component.TabsProps{
		Label: "Mailbox", Selected: state.Bind(selected, choose),
		Panels: []component.Panel{
			{Label: "Inbox", Icon: "●", Badge: "3",
				Content: component.Text("Three new letters")},
			{Label: "Sent", Icon: component.IconCheck,
				Content: component.Col(component.Props{
					Gap: 1, AlignItems: style.Start,
				},
					component.Text("Nothing was sent today"),
					component.Button(component.ButtonProps{
						Label: "Back to the inbox", OnClick: inbox,
					}),
				)},
			{Label: "Trash", Disabled: true},
		},
	})
})
