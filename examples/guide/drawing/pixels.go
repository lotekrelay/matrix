package drawing

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Hills is drawn in pixels. All sizes go by that of the
// framebuffer, whatever it is.
func Hills() element.Node {
	return component.Canvas(component.CanvasProps{
		Label: "Sun over two hills", Height: 8,
		Pixels: func(fb *graphics.Framebuffer) {
			size := fb.Bounds().Size()
			w, h := float64(size.X), float64(size.Y)
			at := func(x, y float64) graphics.Vec {
				return graphics.Vec{X: x * w, Y: y * h}
			}
			fb.Clear(0x1B2A49)
			sun := graphics.Circle(at(0.7, 0.4), h/4)
			fb.Fill(sun, 0xFFC857)
			fb.Stroke(sun, h/24, 0xE9724C)
			fb.Fill(graphics.Polygon(
				at(0, 1), at(0.35, 0.3), at(0.7, 1),
			), 0x2E8B57)
			// Half of what is behind it shows through.
			fb.Fill(graphics.Polygon(
				at(0.4, 1), at(0.75, 0.5), at(1, 1),
			), style.Color(0x9BC53D).Alpha(0.5))
			fb.Stroke(graphics.Line(at(0, 0.95), at(1, 0.95)),
				h/12, 0x0F1A30)
		},
	})
}
