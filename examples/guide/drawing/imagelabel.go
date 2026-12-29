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

// Picture shows an image, or its label while it has none.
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

// pattern is made with the image package alone.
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
