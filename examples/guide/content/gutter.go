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

// Breakpoint has a gutter to click on, and marks a word
// wherever it occurs.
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
