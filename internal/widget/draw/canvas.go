package draw

import (
	"cmp"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// blankSize is the default intrinsic size in cells for an unsized drawing,
// approximating the 300x150 pixel default of an HTML <canvas>.
var blankSize = style.Size{W: 30, H: 8}

// filling configures p to grow into available space when no explicit size is
// set, while allowing flex layout to shrink it below its intrinsic height.
func filling(c *state.Ctx, p widget.Props) widget.Props {
	if widget.Fills(&p.Style) {
		p.FlexGrow = 1
	}
	return p.Dress(style.Style{MinHeight: style.Zero})
}

// useRevision returns a counter that increments whenever deps or th changes.
func useRevision(c *state.Ctx, th *style.Theme, deps state.Deps) uint64 {
	// Both counters only increment, so their sum changes whenever either does.
	return widget.UseRevision(c, deps) + widget.UseRevision(c, state.On(*th))
}

// resolved selects c's variant for th.Scheme, substituting own for [style.DefaultColor].
func resolved(th *style.Theme, c, own style.Color) style.Color {
	if c = style.Color(pack.ForScheme(uint64(c), th.Scheme != style.Light)); c == style.DefaultColor {
		return own
	}
	return c
}

// CanvasProps configures [Canvas].
type CanvasProps struct {
	widget.Props
	Cells  func(b *graphics.Buffer)
	Pixels func(fb *graphics.Framebuffer)
	Deps   state.Deps
	Detail graphics.Detail
}

// Canvas implements component.Canvas.
func Canvas(p CanvasProps) *element.Element { return widget.Render("Canvas", p.Key, renderCanvas, p) }

func renderCanvas(c *state.Ctx, p CanvasProps) element.Node {
	revision := useRevision(c, widget.UseTheme(c), p.Deps)
	props := filling(c, p.Props)
	if p.Label != "" {
		props = props.As("img")
	}
	return widget.Drawing("Canvas", props, dom.Picture{
		Cells: p.Cells, Pixels: p.Pixels, Size: blankSize, Revision: revision,
		// Default to DetailColor so pixels stay roughly square, matching Pixel Mode aspect ratios.
		Detail: cmp.Or(p.Detail, graphics.DetailColor),
	})
}

// ShaderProps configures [Shader].
type ShaderProps struct {
	widget.Props
	Sample func(at graphics.Vec, elapsed time.Duration) style.Color
	Every  time.Duration
	Detail graphics.Detail
}

// Shader implements component.Shader.
func Shader(p ShaderProps) *element.Element { return widget.Render("Shader", p.Key, renderShader, p) }

func renderShader(c *state.Ctx, p ShaderProps) element.Node {
	th := widget.UseTheme(c)
	elapsed := useElapsed(c, p.Every, p.Sample != nil && th.Motion != style.MotionReduced)
	revision := useRevision(c, th, state.On(p.Sample, elapsed))
	return widget.Drawing("Shader", filling(c, p.Props).As("img"), dom.Picture{
		Pixels: func(fb *graphics.Framebuffer) {
			if p.Sample != nil {
				shade(fb, th, func(at graphics.Vec) style.Color { return p.Sample(at, elapsed) })
			}
		},
		Detail: cmp.Or(p.Detail, graphics.DetailColor), Size: blankSize, Revision: revision,
	})
}

// useElapsed tracks elapsed animation time and triggers a re-render every
// interval. Elapsed time pauses when active is false, every <= 0, or the
// runtime is static.
func useElapsed(c *state.Ctx, every time.Duration, active bool) time.Duration {
	root := runtime.Of(c)
	if !active || root.Static() {
		every = 0
	}
	last := state.UseRef(c, time.Time{})
	elapsed, advance := state.UseReducer(c, func(sum, dt time.Duration) time.Duration { return sum + dt }, 0)
	state.UseLayoutEffect(c, func() state.Cleanup {
		last.Current = root.Clock().Now()
		return nil
	}, state.On(every > 0))
	state.UseInterval(c, max(every, 0), func() {
		now := root.Clock().Now()
		advance(now.Sub(last.Current))
		last.Current = now
	})
	return elapsed
}

// shade fills fb by evaluating sample at normalized pixel coordinates from
// (0, 0) at the top-left to (1, 1) at the bottom-right.
func shade(fb *graphics.Framebuffer, th *style.Theme, sample func(at graphics.Vec) style.Color) {
	size := fb.Rect.Size()
	dx, dy := 1/float64(max(1, size.X-1)), 1/float64(max(1, size.Y-1))
	for y := range size.Y {
		row := fb.Pix[y*fb.Stride:][:size.X*4]
		for x := range size.X {
			c := sample(graphics.Vec{X: float64(x) * dx, Y: float64(y) * dy})
			if c == style.NoColor {
				continue
			}
			n := resolved(th, c, th.BG).NRGBA()
			px := row[x*4:][:4:4]
			px[0], px[1], px[2], px[3] = n.R, n.G, n.B, n.A
		}
	}
}
