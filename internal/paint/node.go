package paint

import (
	"image"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// brush holds per-frame state and reusable scratch buffers for painting onto a canvas.
type brush struct {
	canvas

	pulse float64 // Current skeleton pulse intensity in [0, 1].
	phase float64 // Current ripple phase in [0, 1).

	cell      image.Point // Cell dimensions in pixels.
	colorless bool        // True when the terminal does not display colors.
	rejected  func(img *screen.Image) bool
	probe     screen.Image // Scratch image passed to rejected.
	pageNow   style.Color  // Effective backdrop behind unfilled elements.
	behind    graphics.Buffer

	// keeps is true during stateful [Painter.Paint] calls, enabling layer caching
	// and pulse tracking across frames.
	keeps  bool
	pulses []*dom.Node // Active animated skeleton and ripple nodes.
	epoch  uint64      // Incremented on full repaints to invalidate cached layers.

	frames map[style.Frame]*frameLines
	strip  graphics.Buffer
	orders [][]*dom.Node // Reusable stacked child order slices indexed by tree depth.
}

// nodeData stores per-node paint caches in [dom.Node.Paint].Data.
type nodeData struct {
	colors  *nodeColors
	top     *topLine
	text    *textData
	picture *pictureData
	layer   *layer
	rise    *rise
	pulses  bool // True when the node is registered in brush.pulses.
	refused bool // True when the terminal rejected this surface's Pixel Mode image.
}

// nodeColors caches resolved theme surface colors for a style, theme, and state.
type nodeColors struct {
	style  *style.Style
	theme  *style.Theme
	state  style.State
	colors dom.Colors
}

// dataOf returns n's [nodeData], allocating it on first use.
func dataOf(n *dom.Node) *nodeData {
	data, ok := n.Paint.Data.(*nodeData)
	if !ok {
		data = new(nodeData)
		n.Paint.Data = data
	}
	return data
}

// begin initializes per-frame rendering state from o and theme.
func (b *brush) begin(o *Options, theme *style.Theme) {
	b.fg, b.bg = o.tones(theme)
	b.pulse, b.phase = pulseAt(o.Now), rippleAt(o.Now)
	b.kind, b.cell, b.rejected, b.colorless = o.Images, o.Cell, o.Rejected, o.Colorless
	if b.cell.X <= 0 || b.cell.Y <= 0 {
		b.cell = image.Pt(10, 20)
	}
}

// tones resolves the assumed terminal foreground and background colors for alpha blending.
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

// Default themes used when neither Options nor the root theme provides terminal colors.
var (
	darkTones  = style.NewTheme(style.Seed{Settings: style.Settings{Scheme: style.Dark}})
	lightTones = style.NewTheme(style.Seed{Settings: style.Settings{Scheme: style.Light}})
)

// paintTree paints the tree root, portal layers, and overlays into the active canvas region.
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

// paintNode paints n and its descendants within the active canvas region.
func (b *brush) paintNode(n *dom.Node, in around, depth int) {
	if !n.Shown() {
		return
	}
	reach := n.Clip().Intersect(b.region)
	// Without overflowing children, n cannot affect cells outside its own extent.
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
			data.layer = nil // Drop stale layer cache when layer caching is inactive.
		}
	}
	b.paintParts(n, &s, inside, depth)
}

// paintParts draws n's surface followed by its text, drawing, or children.
func (b *brush) paintParts(n *dom.Node, s *surface, inside around, depth int) {
	if s.style != nil {
		b.clipTo(n.Clip())
		if s.pictured && isRippling(s.style.Pixel.Ripple) {
			b.notePulse(n) // Track ripple even if this frame's image is rejected; future frames may accept it.
		}
		b.drawSurface(s)
		if s.style.Material == style.Skeleton {
			b.notePulse(n)
			return // Skeleton placeholders replace their children.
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

// surfaceOf resolves n's surface colors and transition state into s.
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

// rise tracks an in-progress elevation transition for a surface.
type rise struct {
	from, now float64
	to        style.Elevation
	at        float64 // Last observed transition progress in [0, 1].
}

// levelOf computes n's interpolated elevation at transition progress at.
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
		r.from, r.to = r.now, to // Restart transition from the current interpolated elevation.
	}
	r.at, r.now = at, r.from+(float64(to)-r.from)*at
	return r.now
}

// notePulse registers n for periodic repaints while its skeleton or ripple animates.
func (b *brush) notePulse(n *dom.Node) {
	if !b.keeps || isStill(n.Theme()) {
		return
	}
	if data := dataOf(n); !data.pulses {
		data.pulses = true
		b.pulses = append(b.pulses, n)
	}
}

// isStill reports whether theme enables reduced motion.
func isStill(theme *style.Theme) bool { return theme != nil && theme.Motion == style.MotionReduced }

// Skeleton pulse animation parameters.
const (
	pulseCycle = 3 * time.Second
	pulseSteps = 30
	pulseStep  = pulseCycle / pulseSteps
	pulseDepth = 0.5
)

// pulseAt returns the skeleton opacity multiplier at now (fade out, fade in, then hold).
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

// smooth applies cubic smoothstep easing to t in [0, 1].
func smooth(t float64) float64 { return t * t * (3 - 2*t) }

// untilPulse returns the duration until pulseAt changes value.
func untilPulse(now time.Duration) time.Duration {
	at := pulseAt(now)
	next := pulseStep - (now%pulseStep+pulseStep)%pulseStep
	for pulseAt(now+next) == at && next < pulseCycle {
		next += pulseStep
	}
	return next
}
