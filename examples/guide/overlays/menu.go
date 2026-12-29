package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Order is a menu: a popover around a list.
var Order = component.View(func(c *state.Ctx) element.Node {
	order, setOrder := state.UseState(c, "Name")
	open, setOpen := state.UseState(c, false)

	return component.Row(component.Props{},
		component.Popover(component.PopoverProps{
			Label: "Order", Width: 18,
			Open: state.Bind(open, setOpen),
			Content: component.List(component.ListProps[string]{
				Label: "Order", Items: []string{"Name", "Size", "Date"},
				ItemKey:  func(name string) string { return name },
				Selected: state.Bind(order, setOrder),
				OnActivate: func(component.Entry[string]) {
					setOpen(false)
				},
			}),
		},
			component.Button(component.ButtonProps{
				Label: "Order by " + order,
				Icon:  component.IconChevronDown,
			}),
		),
	)
})
