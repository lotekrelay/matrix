package component

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// ImageProps configures an [Image] framebuffer element.
type ImageProps struct {
	Framebuffer *graphics.Framebuffer // Source RGBA pixel buffer.
	Mode        graphics.Mode         // Pixel rendering mode override.
	Fit         graphics.ObjectFit    // Aspect-ratio scaling or cropping mode.
	Style       style.Style           // Container layout overrides.
}

// Image renders a [graphics.Framebuffer] inside a sized container according to Fit.
func Image(props ImageProps) *element.Element {
	panic("not implemented")
}

// ShaderProps configures a procedural [Shader] pixel surface.
type ShaderProps struct {
	Style    style.Style                                           // Container layout overrides.
	Mode     graphics.Mode                                         // Pixel rendering mode override.
	Interval time.Duration                                         // Frame interval; non-positive renders one static frame.
	Sample   func(x, y float64, elapsed time.Duration) style.Color // Per-pixel color callback for normalized (x, y).
}

// Shader renders a static or animated procedural pixel surface driven by Sample.
func Shader(props ShaderProps) *element.Element {
	panic("not implemented")
}

// PlotProps configures an interactive line and area [Plot].
type PlotProps struct {
	Values       []float64     // Ordered series values; NaN and +/-Inf create gaps.
	Color        style.Color   // Line stroke and cursor accent color.
	Fill         style.Color   // Optional gradient area fill beneath the curve.
	Mode         graphics.Mode // Rendering mode override.
	Index        *int          // Controlled selected sample index.
	DefaultIndex int           // Initial uncontrolled sample index.
	OnChange     func(int)     // Called when selection changes via pointer or keyboard.
	ID           string        // Focus and element identifier.
	AutoFocus    bool          // Claim focus automatically on mount.
	Style        style.Style   // Outer container layout overrides.
}

// Plot renders an auto-scaled interactive line chart with hover preview and cursor inspection.
func Plot(props PlotProps) *element.Element {
	panic("not implemented")
}
