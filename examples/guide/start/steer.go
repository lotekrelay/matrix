package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Steer moves a star by the arrow keys and to a click.
var Steer = component.View(func(c *state.Ctx) element.Node {
	const w, h = 26, 7
	at, setAt := state.UseState(c, style.Point{X: 12, Y: 3})

	onKey := func(ev *event.KeyEvent) {
		to := at
		switch {
		case ev.Matches("left"):
			to.X = max(at.X-1, 0)
		case ev.Matches("right"):
			to.X = min(at.X+1, w-1)
		case ev.Matches("up"):
			to.Y = max(at.Y-1, 0)
		case ev.Matches("down"):
			to.Y = min(at.Y+1, h-1)
		default:
			return
		}
		setAt(to)
		ev.StopPropagation() // Nothing around it scrolls.
	}
	return component.Box(component.Props{
		Label: "Sky", Focusable: true, Material: style.Panel,
		Width: w, Height: h,
		OnKeyDown: onKey,
		OnMouseDown: func(ev *event.MouseEvent) {
			setAt(ev.Local)
		},
		When: style.When{
			style.Focused: {Material: style.Tint},
		},
	}, component.Text("★", style.Style{
		Position: style.PositionAbsolute,
		Left:     style.Cells(at.X), Top: style.Cells(at.Y),
	}))
})
