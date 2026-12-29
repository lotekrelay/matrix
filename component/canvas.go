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

// CanvasProps configures a [Canvas].
type CanvasProps struct {
	Props
	Cells  func(b *graphics.Buffer)       // Draws into the cell buffer in Text Mode.
	Pixels func(fb *graphics.Framebuffer) // Draws into the framebuffer in Pixel Mode. When Cells is nil, Text Mode renders this output as characters.
	Deps   state.Deps                     // Extra dependencies that trigger a redraw in addition to size and theme changes.
	Detail graphics.Detail                // Detail mode used when converting Pixels output for Text Mode.
}

// Canvas renders custom graphics drawn by caller-supplied callbacks. Implement Cells first, since most users view Text
// Mode.
func Canvas(props CanvasProps) *element.Element {
	return draw.Canvas(draw.CanvasProps{
		Props: widget.Props(props.Props), Cells: props.Cells, Pixels: props.Pixels, Deps: props.Deps, Detail: props.Detail,
	})
}

// ImageProps configures an [Image]. Use Label to provide alternative text for accessibility.
type ImageProps struct {
	Props
	Source image.Image     // Image to display.
	Fit    graphics.Fit    // Scaling and cropping mode when aspect ratios differ.
	Detail graphics.Detail // Detail mode used in Text Mode.
}

// Image renders an [image.Image].
func Image(props ImageProps) *element.Element {
	return draw.Image(draw.ImageProps{
		Props: widget.Props(props.Props), Source: props.Source, Fit: props.Fit, Detail: props.Detail,
	})
}

// ShaderProps configures a [Shader].
type ShaderProps struct {
	Props
	Sample func(at graphics.Vec, elapsed time.Duration) style.Color // Computes the color at normalized coordinates in [0, 1] x [0, 1].
	Every  time.Duration                                            // Frame interval; zero renders a single static frame.
	Detail graphics.Detail                                          // Detail mode used in Text Mode.
}

// Shader renders a procedural image evaluated per pixel by Sample.
func Shader(props ShaderProps) *element.Element {
	return draw.Shader(draw.ShaderProps{
		Props: widget.Props(props.Props), Sample: props.Sample, Every: props.Every, Detail: props.Detail,
	})
}

// PlotProps configures a [Plot].
type PlotProps struct {
	Props
	Values   []float64       // Data points ordered left to right; NaN and infinite values produce gaps.
	Color    style.Color     // Line color; defaults to the active Tone.
	Fill     style.Color     // Fill color beneath the line; unset leaves the area unfilled.
	Selected state.Prop[int] // Index of the highlighted data point under the cursor.
	Detail   graphics.Detail // Detail mode used in Text Mode.
}

// Plot renders a line chart with an interactive cursor controlled by the mouse and arrow keys.
func Plot(props PlotProps) *element.Element {
	return draw.Plot(draw.PlotProps{
		Props: widget.Props(props.Props), Values: props.Values, Color: props.Color, Fill: props.Fill,
		Selected: props.Selected, Detail: props.Detail,
	})
}
