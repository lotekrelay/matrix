package paint

import (
	"image"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// brush paints nodes on a canvas.
type brush struct {
	canvas

	pulse float64 // How strong a placeholder is right now,
	phase float64 // and how far the waves of a ripple have got.

	cell      image.Point // Size of a cell in pixels.
	colorless bool        // The terminal shows no colors.
	rejected  func(img *screen.Image) bool
	probe     screen.Image // The image that rejected is asked about.
	pageNow   style.Color  // What is behind all that has no fill behind it.
	behind    graphics.Buffer

	// keeps says that the canvas has the last frame, and that nodes are told what has changed since. Without it nothing
	// is remembered about them but what they look like.
	keeps  bool
	pulses []*dom.Node // Placeholders and ripples that have been painted.
	epoch  uint64      // Number of the page that layers are painted on.

	frames map[style.Frame]*frameLines
	strip  graphics.Buffer
	orders [][]*dom.Node // Children in the order in which they are painted, by depth.
}

// nodeData is what is kept about a node between frames, as its Paint.Data.
type nodeData struct {
	colors  *nodeColors
	top     *topLine
	text    *textData
	picture *pictureData
	layer   *layer
	rise    *rise
	pulses  bool // The node is in brush.pulses.
	refused bool // The terminal does not take the picture of its surface.
}

// nodeColors are the colors that the theme has for a surface.
type nodeColors struct {
	style  *style.Style
	theme  *style.Theme
	state  style.State
	colors dom.Colors
}

// dataOf returns what is kept about n.
func dataOf(n *dom.Node) *nodeData {
	data, ok := n.Paint.Data.(*nodeData)
	if !ok {
		data = new(nodeData)
		n.Paint.Data = data
	}
	return data
}

// begin sets what holds for all that is painted in a frame.
func (b *brush) begin(o *Options, theme *style.Theme) {
	b.fg, b.bg = o.tones(theme)
	b.pulse, b.phase = pulseAt(o.Now), rippleAt(o.Now)
	b.kind, b.cell, b.rejected, b.colorless = o.Images, o.Cell, o.Rejected, o.Colorless
	if b.cell.X <= 0 || b.cell.Y <= 0 {
		b.cell = image.Pt(10, 20)
	}
}

// tones returns what the terminal's own colors count as.
func (o *Options) tones(theme *style.Theme) (fg, bg style.Color) {
	known := func(colors ...style.Color) style.Color {
		for _, c := range colors {
			if n := c.NRGBA(); isOpaque(c) && c != style.DefaultColor {
				return style.RGB(n.R, n.G, n.B)
			}
		}
		return style.NoColor
	}
	if fg, bg = known(o.FG), known(o.BG); fg != style.NoColor && bg != style.NoColor {
		return fg, bg
	}
	builtin := &darkTones
	if !isDark(theme) {
		builtin = &lightTones
	}
	if theme != nil {
		fg, bg = known(fg, theme.FG), known(bg, theme.BG)
	}
	return known(fg, builtin.FG), known(bg, builtin.BG)
}

// What the terminal's own colors count as if nothing is known about them.
var (
	darkTones  = style.NewTheme(style.Seed{Settings: style.Settings{Scheme: style.Dark}})
	lightTones = style.NewTheme(style.Seed{Settings: style.Settings{Scheme: style.Light}})
)

// paintTree paints the region of the canvas: the nodes below the root of t, the layers, and what is above them.
func (b *brush) paintTree(t *dom.Tree, o *Options) {
	in := around{onPage: true}
	b.pageNow = b.ground(o.Page, isDark(t.Root().Theme()))
	b.paintNode(t.Root(), in, 0)
	for _, layer := range t.Layers() {
		b.paintNode(layer, in, 0)
	}
	for i := range o.Overlays {
		b.paintOverlay(&o.Overlays[i], in)
	}
}

// paintNode paints n and what is in it, as far as it is in the region.
func (b *brush) paintNode(n *dom.Node, in around, depth int) {
	if !n.Shown() {
		return
	}
	reach := n.Clip().Intersect(b.region)
	// Only what is in n can be outside of its extent.
	alone := !n.Overflows() || len(n.Children()) == 0
	if reach.Empty() || alone && n.Extent().Intersect(reach).Empty() {
		return
	}
	var s surface
	inside := in
	if n.DrawsItself() || n.Style().FG != style.NoColor {
		s.bounds, s.clip = n.Bounds(), n.Clip()
		inside = b.surfaceOf(&s, n, in)
	}
	if b.keeps {
		if n.Style().Layer == style.On && !n.Overflows() {
			b.paintLayer(n, &s, inside, depth)
			return
		}
		if data, ok := n.Paint.Data.(*nodeData); ok {
			data.layer = nil // It would miss what is painted now.
		}
	}
	b.paintParts(n, &s, inside, depth)
}

// paintParts paints the surface s of n, and what is in n.
func (b *brush) paintParts(n *dom.Node, s *surface, inside around, depth int) {
	if s.style != nil {
		b.clipTo(n.Clip())
		if s.pictured && isRippling(s.style.Pixel.Ripple) {
			b.notePulse(n) // Also if the terminal does not take the picture, since it may take the next one.
		}
		b.drawSurface(s)
		if s.style.Material == style.Skeleton {
			b.notePulse(n)
			return // It stands in for what is in it.
		}
	}
	switch n.Kind() {
	case dom.Text:
		b.drawText(n, inside)
	case dom.Drawing:
		b.drawPicture(n, inside)
	default:
		b.paintChildren(n, inside, depth+1)
	}
}

func (b *brush) paintChildren(n *dom.Node, inside around, depth int) {
	if len(n.Children()) == 0 {
		return
	}
	for len(b.orders) <= depth {
		b.orders = append(b.orders, nil)
	}
	children := n.Stacked(b.orders[depth])
	for _, ch := range children {
		b.paintNode(ch, inside, depth)
	}
	if &children[0] != &n.Children()[0] {
		clear(children)
		b.orders[depth] = children[:0]
	}
}

// surfaceOf settles the surface of n as it is right now, on its way through a transition.
func (b *brush) surfaceOf(s *surface, n *dom.Node, in around) (inside around) {
	p := paints{style: n.Style(), theme: n.Theme(), state: n.State()}
	if hasMaterial(p.style) {
		data := dataOf(n)
		if data.colors == nil {
			data.colors = new(nodeColors)
		}
		known := data.colors
		if known.style != p.style || known.theme != p.theme || known.state != p.state {
			*known = nodeColors{style: p.style, theme: p.theme, state: p.state, colors: n.Colors()}
		}
		p.colors = known.colors
	} else {
		p.colors = n.Colors()
	}
	p.at = 1
	if from, at, ok := n.Fade(); ok {
		p.from, p.at = from, at
	}
	if p.style.Border.Title != "" {
		s.data = dataOf(n)
	}
	inside = b.settle(s, &p, in)
	if s.pictured {
		s.data, s.level = dataOf(n), levelOf(n, p.at)
	}
	return inside
}

// rise is how a surface gets from one elevation to another.
type rise struct {
	from, now float64
	to        style.Elevation
	at        float64 // How far it has got, from 0 to 1.
}

// levelOf returns the elevation of n, a share at of the way through its transition.
func levelOf(n *dom.Node, at float64) float64 {
	to := n.Style().Elevation
	if to == style.Flat {
		to = 0
	}
	data := dataOf(n)
	r := data.rise
	if r == nil {
		r = &rise{from: float64(to), to: to}
		data.rise = r
	} else if r.to != to || at < r.at {
		r.from, r.to = r.now, to // It sets off again from wherever it is.
	}
	r.at, r.now = at, r.from+(float64(to)-r.from)*at
	return r.now
}

// notePulse has n painted again whenever placeholders, or ripples if it has one, look different.
func (b *brush) notePulse(n *dom.Node) {
	if !b.keeps || isStill(n.Theme()) {
		return
	}
	if data := dataOf(n); !data.pulses {
		data.pulses = true
		b.pulses = append(b.pulses, n)
	}
}

// isStill reports whether nothing moves under theme.
func isStill(theme *style.Theme) bool { return theme != nil && theme.Motion == style.MotionReduced }

// The pulse of a placeholder: how long it takes, in how many steps, and how far it fades.
const (
	pulseCycle = 3 * time.Second
	pulseSteps = 30
	pulseStep  = pulseCycle / pulseSteps
	pulseDepth = 0.5
)

// pulseAt returns how strong a placeholder is at a time. It fades, comes back, and then rests for a while.
func pulseAt(now time.Duration) float64 {
	const fades, returns = pulseSteps * 4 / 10, pulseSteps * 8 / 10
	step := int(now / pulseStep % pulseSteps)
	if step < 0 {
		step += pulseSteps
	}
	switch {
	case step < fades:
		return 1 - pulseDepth*smooth(float64(step)/fades)
	case step < returns:
		return 1 - pulseDepth + pulseDepth*smooth(float64(step-fades)/(returns-fades))
	}
	return 1
}

// smooth eases t in [0, 1] in and out.
func smooth(t float64) float64 { return t * t * (3 - 2*t) }

// untilPulse returns how long it takes until a placeholder looks different.
func untilPulse(now time.Duration) time.Duration {
	at := pulseAt(now)
	next := pulseStep - (now%pulseStep+pulseStep)%pulseStep
	for pulseAt(now+next) == at && next < pulseCycle {
		next += pulseStep
	}
	return next
}
