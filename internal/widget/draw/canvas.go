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

// blankSize is how many cells a drawing without a size of its own likes to have. It is that of a <canvas>, 300 by 150
// pixels, and shows wherever the parent leaves the size open.
var blankSize = style.Size{W: 30, H: 8}

// filling returns p for a drawing that takes all the room there is, unless its style says how large it is to be. It can
// be made smaller than it likes to be.
func filling(c *state.Ctx, p widget.Props) widget.Props {
	if widget.Fills(&p.Style) {
		p.FlexGrow = 1
	}
	return p.Dress(style.Style{MinHeight: style.Zero})
}

// useRevision returns a number that is another one whenever deps or the theme have changed.
func useRevision(c *state.Ctx, th *style.Theme, deps state.Deps) uint64 {
	// Both only count up, so their sum changes whenever one of them does.
	return widget.UseRevision(c, deps) + widget.UseRevision(c, state.On(*th))
}

// resolved returns c as it is under th, with own in place of the terminal's own color.
func resolved(th *style.Theme, c, own style.Color) style.Color {
	if c = style.Color(pack.ForScheme(uint64(c), th.Scheme != style.Light)); c == style.DefaultColor {
		return own
	}
	return c
}

// CanvasProps are the props of a component.Canvas.
type CanvasProps struct {
	widget.Props
	Cells  func(b *graphics.Buffer)
	Pixels func(fb *graphics.Framebuffer)
	Deps   state.Deps
	Detail graphics.Detail
}

// Canvas is component.Canvas.
func Canvas(p CanvasProps) *element.Element { return widget.Render("Canvas", p.Key, renderCanvas, p) }

func renderCanvas(c *state.Ctx, p CanvasProps) element.Node {
	revision := useRevision(c, widget.UseTheme(c), p.Deps)
	props := filling(c, p.Props)
	if p.Label != "" {
		props = props.As("img")
	}
	return widget.Drawing("Canvas", props, dom.Picture{
		Cells: p.Cells, Pixels: p.Pixels, Size: blankSize, Revision: revision,
		// Its pixels are about square, as those in Pixel Mode are, so a circle is round in both.
		Detail: cmp.Or(p.Detail, graphics.DetailColor),
	})
}

// ShaderProps are the props of a component.Shader.
type ShaderProps struct {
	widget.Props
	Sample func(at graphics.Vec, elapsed time.Duration) style.Color
	Every  time.Duration
	Detail graphics.Detail
}

// Shader is component.Shader.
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

// useElapsed returns how long an animation has been running, and renders again after every step of it. While it is not
// active or has no steps the time stands still, and in what is only printed it does not begin.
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

// shade sets every pixel of fb to what sample returns for its place, from (0, 0) in the first to (1, 1) in the last.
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
