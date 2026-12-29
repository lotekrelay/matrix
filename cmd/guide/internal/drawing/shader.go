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

// Dawn renders a static diagonal gradient shader.
func Dawn() element.Node {
	return component.Shader(component.ShaderProps{
		Label: "Gradient", Height: 6,
		Sample: func(at graphics.Vec, _ time.Duration) style.Color {
			return style.Gradient((at.X+at.Y)/2,
				0x1B2A49, 0xE9724C, 0xFFE066)
		},
	})
}

// Plasma animates a color shader that pauses and resumes without resetting its clock.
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

// plasma computes an animated wave color at normalized coordinates at and time elapsed.
func plasma(at graphics.Vec, elapsed time.Duration) style.Color {
	t := elapsed.Seconds()
	v := math.Sin(6*at.X+t) + math.Sin(5*at.Y-t) +
		math.Sin(7*(at.X+at.Y)+2*t)
	return style.OKLCH(0.65, 0.15, 220+40*v)
}
