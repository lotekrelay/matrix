package overlays

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Beside renders a Popover whose preferred Side can be
// selected with a RadioGroup.
var Beside = component.View(func(c *state.Ctx) element.Node {
	side, setSide := state.UseState(c, style.Bottom)
	option := func(
		label string, side style.Side,
	) component.Choice[style.Side] {
		return component.Choice[style.Side]{
			Label: label, Value: side,
		}
	}

	return component.Row(component.Props{
		Gap: 4, AlignItems: style.Center,
	},
		component.RadioGroup(component.RadioGroupProps[style.Side]{
			Label: "Side", Value: state.Bind(side, setSide),
			Options: []component.Choice[style.Side]{
				option("Left", style.Left),
				option("Top", style.Top),
				option("Right", style.Right),
				option("Bottom", style.Bottom),
			},
		}),
		component.Popover(component.PopoverProps{
			Label: "Weather", Side: side, Width: 22,
			Content: component.Text("Sunny, with a light wind."),
		},
			component.Button(component.ButtonProps{
				Label: "Weather",
			}),
		),
	)
})

// Order renders a dropdown menu by placing a List inside a
// Popover.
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

// Password displays a non-modal validation hint in a
// Popover while the user types.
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
