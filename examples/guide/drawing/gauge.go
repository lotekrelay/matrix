package drawing

import (
	"fmt"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Tank draws how full a tank is, in a frame.
var Tank = component.View(func(c *state.Ctx) element.Node {
	th := state.Use(c, app.Theme)
	level, setLevel := state.UseState(c, 4)

	draw := func(b *graphics.Buffer) {
		all := style.Rect{Size: b.Size}
		b.Border(all, style.Border{
			Frame: style.FrameRounded, Color: th.Border,
		})
		in := all.Inset(style.All(1))
		full := in
		full.W = in.W * level / 10
		b.Fill(full, graphics.Cell{BG: th.Primary})
		b.Write(style.Point{X: 2}, text.Span{
			Text: fmt.Sprintf(" %d of 10 ", level),
			FG:   th.FGHighlight,
		})
	}
	return component.Col(component.Props{Gap: 1},
		component.Canvas(component.CanvasProps{
			Label: "Tank", Height: 4,
			Cells: draw, Deps: state.On(level),
		}),
		component.Row(component.Props{Gap: 2},
			component.Button(component.ButtonProps{
				Label:    "Drain",
				Disabled: level == 0,
				OnClick:  func(*event.MouseEvent) { setLevel(level - 1) },
			}),
			component.Button(component.ButtonProps{
				Label:    "Fill",
				Disabled: level == 10,
				OnClick:  func(*event.MouseEvent) { setLevel(level + 1) },
			}),
		),
	)
})
