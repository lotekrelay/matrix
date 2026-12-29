package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Report has its colors from the theme. Its lines share a
// style, and lay their own over it.
var Report = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	line := style.Style{
		FG:       theme.FGSecondary,
		TextWrap: style.WrapTruncate,
	}
	failed := style.Merge(line, style.Style{
		FG: theme.Danger, Attrs: style.Bold,
	})
	return component.Box(component.Props{
		Padding: style.XY(1, 0),
		Border: style.Border{
			Frame: style.FrameRounded, Color: theme.Primary,
			Title: "Report",
		},
	},
		component.Text("12 tests passed", line),
		component.Text("1 test failed", failed),
		component.Text("3 tests skipped", line, style.Style{
			Attrs: style.Italic,
		}),
	)
})
