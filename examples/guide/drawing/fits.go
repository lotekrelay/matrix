package drawing

import (
	"image"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Fits shows a wide image in square places.
func Fits() element.Node {
	show := func(name string, fit graphics.Fit) element.Node {
		return component.Col(component.Props{},
			component.Text(name),
			component.Image(component.ImageProps{
				Label: "A disc on a sunset", Source: sunset,
				Fit: fit, Width: 12, Height: 6,
				BG: 0x808080,
			}),
		)
	}
	return component.Row(component.Props{
		ColumnGap: 2, RowGap: 1, FlexWrap: style.On,
	},
		show("Contain", graphics.FitContain),
		show("Cover", graphics.FitCover),
		show("Fill", graphics.FitFill),
	)
}

// sunset is any image.Image: here one that is made in code.
var sunset image.Image = func() image.Image {
	fb := graphics.NewFramebuffer(160, 80)
	for y := range 80 {
		c := style.Gradient(float64(y)/79, 0x2B2D6E, 0xF25F5C)
		for x := range 160 {
			fb.Set(x, y, c)
		}
	}
	disc := graphics.Circle(graphics.Vec{X: 80, Y: 40}, 30)
	fb.Fill(disc, 0xFFE066)
	return fb
}()
