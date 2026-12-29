package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Mailbox renders a controlled Tabs component where panels
// use their labels as IDs.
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

// Drafts demonstrates how KeepMounted preserves input state
// across tab switches.
var Drafts = component.View(func(c *state.Ctx) element.Node {
	keep, setKeep := state.UseState(c, false)
	field := func(label string) element.Node {
		return component.Input(component.InputProps{
			Label: label, Placeholder: "Type something",
		})
	}

	return component.Col(component.Props{Gap: 1},
		component.Switch(component.ToggleProps{
			Label: "KeepMounted", Value: state.Bind(keep, setKeep),
		}),
		component.Tabs(component.TabsProps{
			Label: "Drafts", KeepMounted: keep,
			Panels: []component.Panel{
				{Label: "Letter", Content: field("Letter")},
				{Label: "Postcard", Content: field("Postcard")},
			},
		}),
	)
})
