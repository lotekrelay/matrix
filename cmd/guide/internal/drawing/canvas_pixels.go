package drawing

import (
	"strings"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Hills draws a vector scene onto a pixel framebuffer, scaling all coordinates
// relative to the framebuffer bounds.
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
			// Draw the foreground hill at 50% opacity to blend with the scene behind it.
			fb.Fill(graphics.Polygon(
				at(0.4, 1), at(0.75, 0.5), at(1, 1),
			), style.Color(0x9BC53D).Alpha(0.5))
			fb.Stroke(graphics.Line(at(0, 0.95), at(1, 0.95)),
				h/12, 0x0F1A30)
		},
	})
}

// Details renders the same drawing at every graphics.Detail setting.
func Details() element.Node {
	show := func(name string, d graphics.Detail) element.Node {
		return component.Col(component.Props{},
			component.Text(name),
			component.Canvas(component.CanvasProps{
				Label: name, Width: 9, Height: 5,
				Pixels: gem, Detail: d,
			}),
		)
	}
	return component.Row(component.Props{
		ColumnGap: 1, RowGap: 1, FlexWrap: style.On,
	},
		show("Color", graphics.DetailColor),
		show("Balanced", graphics.DetailBalanced),
		show("Shape", graphics.DetailShape),
		show("ASCII", graphics.DetailASCII),
	)
}

// gem draws a stroked outer diamond and a filled inner diamond.
func gem(fb *graphics.Framebuffer) {
	size := fb.Bounds().Size()
	w, h := float64(size.X), float64(size.Y)
	diamond := func(share float64) graphics.Shape {
		x, y := w/2*share, h/2*share
		return graphics.Polygon(
			graphics.Vec{X: w / 2, Y: h/2 - y},
			graphics.Vec{X: w/2 + x, Y: h / 2},
			graphics.Vec{X: w / 2, Y: h/2 + y},
			graphics.Vec{X: w/2 - x, Y: h / 2},
		)
	}
	fb.Stroke(diamond(0.9), h/12, 0x3FA7D6)
	fb.Fill(diamond(0.5), 0xE9724C)
}

// Signal draws a five-bar signal meter with separate Cells and Pixels
// rendering functions for Text Mode and Pixel Mode.
var Signal = component.View(func(c *state.Ctx) element.Node {
	th := state.Use(c, app.Theme)
	color := func(bar int) style.Color {
		if bar < 3 {
			return th.Success
		}
		return th.Border
	}
	cells := func(b *graphics.Buffer) {
		for bar := range 5 {
			for y := b.H - 1 - bar; y < b.H; y++ {
				b.Write(style.Point{X: 3 * bar, Y: y}, text.Span{
					Text: strings.Repeat("█", 2), FG: color(bar),
				})
			}
		}
	}
	pixels := func(fb *graphics.Framebuffer) {
		size := fb.Bounds().Size()
		w, h := float64(size.X)/14, float64(size.Y)/5
		for bar := range 5 {
			x := 3 * float64(bar) * w
			fb.Fill(graphics.Rect(
				graphics.Vec{X: x, Y: h * float64(4-bar)},
				graphics.Vec{X: x + 2*w, Y: 5 * h},
			), color(bar))
		}
	}
	return component.Canvas(component.CanvasProps{
		Label: "Signal: 3 of 5", Width: 14, Height: 5,
		Cells: cells, Pixels: pixels,
	})
})
