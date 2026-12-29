package content

import (
	"strings"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Code renders a syntax-highlighted Go function with line numbers.
func Code() element.Node {
	return component.CodeBlock(component.CodeBlockProps{
		Code: fizz, Language: "go", LineNumbers: true,
	})
}

const fizz = `// Fizz names a number.
func Fizz(n int) string {
	if n%3 == 0 {
		return "fizz"
	}
	return strconv.Itoa(n)
}
`

// Breakpoint renders a clickable gutter for toggling a breakpoint
// and highlights every occurrence of "result".
var Breakpoint = component.View(func(c *state.Ctx) element.Node {
	th := state.Use(c, app.Theme)
	stop, setStop := state.UseState(c, 3)

	gutter := func(line int) element.Node {
		dot := "·"
		if line == stop {
			dot = "●"
		}
		return component.Box(component.Props{
			FG:      th.Danger,
			OnClick: func(*event.MouseEvent) { setStop(line) },
		}, component.Text(dot))
	}
	mark := func(_ int, line string) []text.Range {
		at := strings.Index(line, "result")
		if at < 0 {
			return nil
		}
		return []text.Range{{
			Start: at, End: at + len("result"),
			BG:    style.Mix(th.BG, th.Warning, 0.35),
			Attrs: style.Bold,
		}}
	}
	return component.CodeBlock(component.CodeBlockProps{
		Code: sum, Language: "python", LineNumbers: true,
		Gutter: gutter, Highlights: mark,
	})
})

const sum = `def total(prices):
    result = 0
    for price in prices:
        result += price
    return result
`

// LongLines compares clipping, wrapping, and horizontal scrolling for wide lines.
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
		props.Focusable = true // Enable arrow-key scrolling.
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
