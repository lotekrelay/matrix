package content

import (
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Selecting demonstrates text selection across multiple elements,
// marking decorative arrows as ornaments so they are excluded.
var Selecting = component.View(func(c *state.Ctx) element.Node {
	selected, setSelected := state.UseState(c, "")

	step := func(sign, what string) element.Node {
		return component.Row(component.Props{Gap: 1},
			component.Text(sign, style.Style{
				Ornament: style.On,
			}),
			component.Text(what),
		)
	}
	return component.Col(component.Props{Gap: 1},
		component.Selectable(component.SelectableProps{
			Label: "Recipe", Focusable: true,
			CopyOnRelease: true,
			OnSelect:      setSelected,
		},
			component.Text("To make tea:", style.Style{
				Attrs: style.Bold,
			}),
			step("→", "Boil the water"),
			step("→", "Wait four minutes"),
		),
		component.Text("Selected: "+strconv.Quote(selected)),
	)
})

// Copying intercepts clipboard writes via OnCopy to format
// the selected text as a blockquote.
var Copying = component.View(func(c *state.Ctx) element.Node {
	copied, setCopied := state.UseState(c, "")

	quote := func(ev *event.ClipboardEvent) {
		ev.Text = "> " +
			strings.ReplaceAll(ev.Text, "\n", "\n> ")
		setCopied(ev.Text)
	}
	return component.Col(component.Props{Gap: 1},
		component.Selectable(component.SelectableProps{
			Label: "Proverb", Focusable: true,
			OnCopy: quote,
		},
			component.Text("The owl knows."),
			component.Text("It does not tell."),
		),
		component.Text("Copied:\n"+copied),
	)
})
