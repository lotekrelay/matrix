package display

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Cells measures greetings, and cuts a sentence to size.
func Cells() element.Node {
	greetings := []string{"Hello", "こんにちは", "שלום", "👋"}
	key := func(s string) string { return s }
	show := func(_ int, s string) element.Node {
		width := fmt.Sprintf("%2d", text.Width(s))
		return component.Row(component.Props{Gap: 1},
			component.Text(width),
			component.Text(s, style.Style{
				Width: 12, Material: style.Panel,
				TextDirection: style.DirAuto,
			}),
		)
	}

	const line = "Measured in cells, not in characters"
	wrapped := text.Wrap(line, 14, style.WrapWord)
	return component.Col(component.Props{Gap: 1},
		component.Col(component.Props{},
			element.Each(greetings, key, show),
		),
		component.Text(strings.Join(wrapped, "\n")),
		component.Text(text.Truncate(line, 14, "…")),
	)
}
