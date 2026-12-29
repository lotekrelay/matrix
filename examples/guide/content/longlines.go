package content

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// LongLines shows code that is wider than its place.
var LongLines = component.View(func(c *state.Ctx) element.Node {
	mode, setMode := state.UseState(c, "cut")

	props := component.CodeBlockProps{
		Code: query, Language: "sql", LineNumbers: true,
	}
	switch mode {
	case "wrap":
		props.TextWrap = style.WrapWord
	case "scroll":
		props.Overflow = style.OverflowScroll
		props.Focusable = true // For the arrow keys.
	}
	return component.Col(component.Props{Gap: 1},
		component.RadioGroup(component.RadioGroupProps[string]{
			FlexDirection: style.Row, Gap: 2,
			Value: state.Bind(mode, setMode),
			Options: []component.Choice[string]{
				{Label: "Cut", Value: "cut"},
				{Label: "Wrap", Value: "wrap"},
				{Label: "Scroll", Value: "scroll"},
			},
		}),
		component.CodeBlock(props),
	)
})

const query = `SELECT name, email, created_at FROM users WHERE active = true AND country = 'PT'
ORDER BY created_at DESC, name ASC
LIMIT 20;`
