package drawing

import (
	"math"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Plasma moves until it is paused, and then goes on from
// where it was.
var Plasma = component.View(func(c *state.Ctx) element.Node {
	moving, setMoving := state.UseState(c, true)

	var every time.Duration
	if moving {
		every = 100 * time.Millisecond
	}
	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Moving", Value: state.Bind(moving, setMoving),
		}),
		component.Shader(component.ShaderProps{
			Label: "Plasma", Height: 6,
			Sample: plasma, Every: every,
		}),
	)
})

// plasma returns the color of a point at a moment.
func plasma(at graphics.Vec, elapsed time.Duration) style.Color {
	t := elapsed.Seconds()
	v := math.Sin(6*at.X+t) + math.Sin(5*at.Y-t) +
		math.Sin(7*(at.X+at.Y)+2*t)
	return style.OKLCH(0.65, 0.15, 220+40*v)
}
