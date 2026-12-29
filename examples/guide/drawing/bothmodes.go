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

// Signal is five bars, three of them lit. Each mode has a
// drawing of its own.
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
