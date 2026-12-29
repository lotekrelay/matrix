package display

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Spans come from different places, and are shown alike.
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
