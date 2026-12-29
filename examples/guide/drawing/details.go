package drawing

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Details shows the same drawing at each detail.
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

// gem draws a square on its corner in a frame.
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
