package drawing

import (
	"image"
	"image/color"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Fits compares Contain, Cover, and Fill scaling on a wide image inside square frames.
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

// sunset builds a procedural image.Image gradient with a yellow disc.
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

// Picture renders an image with configurable Detail and toggles Source to show the Label placeholder.
var Picture = component.View(func(c *state.Ctx) element.Node {
	loaded, setLoaded := state.UseState(c, true)
	detail, setDetail := state.UseState(c, graphics.DetailColor)

	var source image.Image
	if loaded {
		source = pattern
	}
	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Loaded", Value: state.Bind(loaded, setLoaded),
		}),
		component.RadioGroup(component.RadioGroupProps[graphics.Detail]{
			FlexDirection: style.Row, ColumnGap: 1,
			Value: state.Bind(detail, setDetail),
			Options: []component.Choice[graphics.Detail]{
				{Label: "Color", Value: graphics.DetailColor},
				{Label: "Shape", Value: graphics.DetailShape},
				{Label: "ASCII", Value: graphics.DetailASCII},
			},
		}),
		component.Image(component.ImageProps{
			Label:  "A purple and green pattern",
			Source: source, Detail: detail, Height: 6,
		}),
	)
})

// pattern generates a procedural image.NRGBA using only the standard image package.
var pattern = func() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(2 * x), G: uint8(2 * y),
				B: uint8(x ^ y), A: 255,
			})
		}
	}
	return img
}()
