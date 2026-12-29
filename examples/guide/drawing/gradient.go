package drawing

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Dawn is a still shader: a gradient from corner to corner.
func Dawn() element.Node {
	return component.Shader(component.ShaderProps{
		Label: "Gradient", Height: 6,
		Sample: func(at graphics.Vec, _ time.Duration) style.Color {
			return style.Gradient((at.X+at.Y)/2,
				0x1B2A49, 0xE9724C, 0xFFE066)
		},
	})
}
