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

// Tank draws a bordered fill gauge on a cell canvas.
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

// Board renders a checkerboard whose active piece moves via arrow keys or clicks.
// Each square is two cells wide to approximate a 1:1 aspect ratio.
var Board = component.View(func(c *state.Ctx) element.Node {
	th := state.Use(c, app.Theme)
	at, setAt := state.UseState(c, style.Point{X: 3, Y: 2})

	move := func(to style.Point) {
		setAt(style.Point{
			X: min(max(to.X, 0), 7), Y: min(max(to.Y, 0), 4),
		})
	}
	key := func(ev *event.KeyEvent) {
		step := map[event.Key]style.Point{
			event.KeyUp: {Y: -1}, event.KeyDown: {Y: 1},
			event.KeyLeft: {X: -1}, event.KeyRight: {X: 1},
		}[ev.Key]
		if step != (style.Point{}) {
			move(at.Add(step))
			ev.StopPropagation()
		}
	}
	click := func(ev *event.MouseEvent) {
		move(style.Point{X: ev.Local.X / 2, Y: ev.Local.Y})
	}
	draw := func(b *graphics.Buffer) {
		for y := range b.H {
			for x := range b.W / 2 {
				cell := graphics.Cell{BG: th.BGInset}
				if (x+y)%2 == 0 {
					cell.BG = th.Border
				}
				if x == at.X && y == at.Y {
					cell.BG = th.Primary
				}
				b.Fill(style.Rect{
					Point: style.Point{X: 2 * x, Y: y},
					Size:  style.Size{W: 2, H: 1},
				}, cell)
			}
		}
	}
	return component.Canvas(component.CanvasProps{
		Label: "Board", Width: 16, Height: 5, Focusable: true,
		Cells: draw, Deps: state.On(at),
		OnKeyDown: key, OnMouseDown: click,
	})
})
