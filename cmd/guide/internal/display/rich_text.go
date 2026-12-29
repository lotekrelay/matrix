package display

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Spans renders rich text built from manual spans,
// text.Mark, ANSI parsing, and syntax highlighting.
var Spans = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	bold := style.Ink{Attrs: style.Bold}

	byHand := []text.Span{
		{Text: "Tests: "},
		{Text: "41 passed", FG: theme.Success},
		{Text: ", "},
		{Text: "1 failed", FG: theme.Danger},
	}
	marked := text.Mark("First word in bold",
		style.Ink{}, text.Range{End: 5, Ink: bold})
	parsed := text.Parse("On branch \x1b[36mmain\x1b[0m")
	code := text.Highlight(
		`const answer = 42 // Of course.`, "go", theme)

	return component.Col(component.Props{Gap: 1},
		component.RichText(component.Props{}, byHand...),
		component.RichText(component.Props{}, marked...),
		component.RichText(component.Props{}, parsed...),
		component.RichText(component.Props{}, code[0]...),
	)
})

var rivers = []string{
	"Amazon", "Danube", "Ganges",
	"Mekong", "Rhine", "Volga",
}

// Rivers filters a list with text.Match and highlights
// the matched characters.
var Rivers = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	query, setQuery := state.UseState(c, "ne")
	hit := style.Ink{FG: theme.Primary, Attrs: style.Bold}

	var found []element.Node
	for _, river := range rivers {
		_, parts, ok := text.Match(query, river)
		if !ok {
			continue
		}
		for i := range parts {
			parts[i].Ink = hit
		}
		found = append(found, component.RichText(
			component.Props{Key: river},
			text.Mark(river, style.Ink{}, parts...)...))
	}
	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "River",
			Value: state.Bind(query, setQuery),
		}),
		component.Col(component.Props{}, found...),
	)
})

// Cells measures display widths across scripts and
// demonstrates cell-aware wrapping and truncation.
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
