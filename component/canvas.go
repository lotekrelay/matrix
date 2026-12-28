package component

import (
	"image"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/draw"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// CanvasProps are the props of a [Canvas].
type CanvasProps struct {
	Props
	Cells  func(b *graphics.Buffer)       // Draws it in Text Mode.
	Pixels func(fb *graphics.Framebuffer) // Draws it in Pixel Mode. Without Cells, Text Mode shows this as characters.
	Deps   state.Deps                     // When to draw it again, other than for a new size or theme.
	Detail graphics.Detail                // What to favor when Text Mode shows Pixels.
}

// Canvas is an element to draw on by hand. Start with Cells: Text Mode is what most users see.
func Canvas(props CanvasProps) *element.Element {
	return draw.Canvas(draw.CanvasProps{
		Props: widget.Props(props.Props), Cells: props.Cells, Pixels: props.Pixels, Deps: props.Deps, Detail: props.Detail,
	})
}

// ImageProps are the props of an [Image]. The Label describes it to those who cannot see it.
type ImageProps struct {
	Props
	Source image.Image     // The image.
	Fit    graphics.Fit    // How to fit it into a space of another shape.
	Detail graphics.Detail // What Text Mode favors.
}

// Image shows an image.
func Image(props ImageProps) *element.Element {
	return draw.Image(draw.ImageProps{
		Props: widget.Props(props.Props), Source: props.Source, Fit: props.Fit, Detail: props.Detail,
	})
}

// ShaderProps are the props of a [Shader].
type ShaderProps struct {
	Props
	Sample func(at graphics.Vec, elapsed time.Duration) style.Color // Returns the color at a point between (0, 0) and (1, 1).
	Every  time.Duration                                            // Time between frames; zero draws a single one.
	Detail graphics.Detail                                          // What Text Mode favors.
}

// Shader is an image computed point by point.
func Shader(props ShaderProps) *element.Element {
	return draw.Shader(draw.ShaderProps{
		Props: widget.Props(props.Props), Sample: props.Sample, Every: props.Every, Detail: props.Detail,
	})
}

// PlotProps are the props of a [Plot].
type PlotProps struct {
	Props
	Values   []float64       // Values from left to right. NaN and infinities leave gaps.
	Color    style.Color     // Color of the line; unset goes by the Tone.
	Fill     style.Color     // Color of the area below the line; unset leaves it empty.
	Selected state.Prop[int] // Index of the value under the cursor.
	Detail   graphics.Detail // What Text Mode favors.
}

// Plot is a line chart with a cursor to read values with, which the mouse and the arrow keys move.
func Plot(props PlotProps) *element.Element {
	return draw.Plot(draw.PlotProps{
		Props: widget.Props(props.Props), Values: props.Values, Color: props.Color, Fill: props.Fill,
		Selected: props.Selected, Detail: props.Detail,
	})
}
