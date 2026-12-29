package start

import (
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const (
	aboutDocs   = "https://pkg.go.dev/github.com/lotekrelay/matrix"
	aboutSource = "https://github.com/lotekrelay/matrix"
)

// About renders the guide cover footer with a shaded Matrix title
// and links to the documentation and source repository.
var About = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	name := []rune("Matrix")
	dark := style.Mix(theme.Primary, style.Black, 0.55) // Darkest shade that stays legible.
	letters := make([]text.Span, len(name))
	for i, letter := range name {
		share := float64(i) / float64(len(name)-1)
		letters[i] = text.Span{Text: string(letter), Ink: style.Ink{
			FG: style.Mix(dark, theme.Primary, share), Attrs: style.Bold,
		}}
	}
	link := func(url string) element.Node {
		return component.RichText(component.Props{TextWrap: style.WrapTruncate},
			text.Span{Text: url, Ink: style.Ink{FG: theme.FGSecondary, Link: url}})
	}
	return component.Col(component.Props{
		Gap: 1, FlexGrow: 1,
		AlignItems: style.Center, JustifyContent: style.Center,
	},
		component.RichText(component.Props{TextWrap: style.WrapNone}, letters...),
		component.Col(component.Props{AlignItems: style.Center},
			link(aboutDocs), link(aboutSource)),
	)
})

// Rain renders an interactive digital-rain canvas animation. Click or drag
// to spawn streams, or press Enter or Space to trigger a surge.
var Rain = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	sim := state.UseMemo(c, newRain, state.OnMount)
	tick := state.UseBinding(c, state.Default(0))
	touched := state.UseBinding(c, state.Default(0))
	again := func(n int) int { return n + 1 }

	var every time.Duration
	if theme.Motion != style.MotionReduced {
		every = rainFrame
	}
	state.UseInterval(c, every, func() { tick.Update(again) })

	press := func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			sim.press(ev.Local)
			touched.Update(again) // Redraw immediately even under reduced motion.
		}
	}
	key := func(ev *event.KeyEvent) {
		if ev.Key == event.KeyEnter || ev.Key == event.KeySpace {
			sim.surge()
			touched.Update(again)
			ev.StopPropagation()
		}
	}
	return component.Canvas(component.CanvasProps{
		Label: "Rain", Focusable: true,
		FlexGrow: 1, MinHeight: 10,
		Cells:       func(b *graphics.Buffer) { sim.draw(b, tick.Get()) },
		Deps:        state.On(tick.Get(), touched.Get()),
		OnMouseDown: press, OnMouseMove: press, OnKeyDown: key,
	})
})

const (
	rainFrame  = 33 * time.Millisecond
	surgeEvery = 180 // ~6s between automatic surges at 30 fps.
	frontOdds  = 0.15
	backOdds   = 0.10
)

// Single-cell-width glyphs used for rain streams.
var rainGlyphs = []rune("ｦｧｨｩｪｫｬｭｮｯｰｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜﾝ" +
	"0123456789:.*=+-<>|")

// Green phosphor palette for foreground and background streams.
var (
	rainGround = style.RGB(0x03, 0x08, 0x05)
	rainHead   = style.RGB(0xE8, 0xFF, 0xF4)
	rainNear   = style.RGB(0x66, 0xFF, 0xAA)
	rainBright = style.RGB(0x00, 0xFF, 0x66)
	rainTail   = shades(8, style.RGB(0x00, 0xD8, 0x56),
		style.RGB(0x06, 0x5C, 0x28), style.RGB(0x04, 0x1C, 0x0D))
	rainFar = shades(3, style.RGB(0x0B, 0x42, 0x21),
		style.RGB(0x04, 0x1A, 0x0D))
)

// shades interpolates steps evenly spaced colors across stops.
func shades(steps int, stops ...style.Color) []style.Color {
	all := make([]style.Color, steps)
	for i := range all {
		t := float64(i) / float64(max(steps-1, 1)) * float64(len(stops)-1)
		k := min(int(t), len(stops)-2)
		all[i] = style.Mix(stops[k], stops[k+1], t-float64(k))
	}
	return all
}

// raindrop tracks a single vertical glyph stream in one column.
type raindrop struct {
	falling bool
	head    float64 // Current leading row.
	speed   float64 // Rows advanced per step.
	length  int
	glint   int // Offset behind head for a bright highlight cell.
}

// figure holds animation state for tracing a figure-eight across the canvas.
type figure struct {
	drawing, begun bool
	step           int
	last           style.Point
	phase, tilt    float64
	skew, wobble   float64
	sway           float64
	drift          graphics.Vec
}

// rain simulates two parallax layers (front and back) of falling glyph streams.
type rain struct {
	mu          sync.Mutex
	rng         *rand.Rand
	size        style.Size
	front, back []raindrop
	frontText   []rune
	backText    []rune
	moved       int // Last tick applied to the simulation.
	steps       int
	mark        style.Point // Active figure-eight cursor position.
	marked      int         // Remaining steps to display the cursor marker.
	eight       figure
}

func newRain() *rain {
	return &rain{rng: rand.New(rand.NewPCG(0x4E454F, 0x444F53))}
}

func (r *rain) glyph() rune { return rainGlyphs[r.rng.IntN(len(rainGlyphs))] }

// start initializes a stream in column x at row y.
func (r *rain) start(streams []raindrop, chars []rune, x int, y float64, d raindrop) {
	d.falling, d.head = true, y
	streams[x] = d
	if row := int(y); row >= 0 && row < r.size.H {
		chars[row*r.size.W+x] = r.glyph()
	}
}

func (r *rain) startFront(x int, y float64) {
	r.start(r.front, r.frontText, x, y, raindrop{
		speed: 0.55 + r.rng.Float64()*0.80, length: 10 + r.rng.IntN(22),
		glint: 1 + r.rng.IntN(4),
	})
}

func (r *rain) startBack(x int, y float64) {
	r.start(r.back, r.backText, x, y, raindrop{
		speed: 0.25 + r.rng.Float64()*0.30, length: 6 + r.rng.IntN(14),
	})
}

// resize reallocates buffers for a new canvas size and pre-warms
// the simulation so the initial frame is already populated.
func (r *rain) resize(size style.Size) {
	if size == r.size {
		return
	}
	r.size = size
	r.front, r.back = make([]raindrop, size.W), make([]raindrop, size.W)
	r.frontText = make([]rune, size.W*size.H)
	r.backText = make([]rune, size.W*size.H)
	for i := range r.frontText {
		r.frontText[i], r.backText[i] = r.glyph(), r.glyph()
	}
	for range 60 {
		r.step()
	}
}

// fall advances d by one step and randomizes glyphs at newly reached rows.
func (r *rain) fall(d *raindrop, chars []rune, x int) {
	before := int(d.head)
	d.head += d.speed
	now := int(d.head)
	for y := max(before+1, 0); y <= min(now, r.size.H-1); y++ {
		chars[y*r.size.W+x] = r.glyph()
	}
	if now-d.length > r.size.H {
		d.falling = false
	}
}

// step advances the simulation by one frame.
func (r *rain) step() {
	for x := range r.size.W {
		switch f := &r.front[x]; {
		case f.falling:
			r.fall(f, r.frontText, x)
			// Randomly mutate a glyph in the tail for a subtle shimmer.
			y := int(f.head) - 1 - r.rng.IntN(max(min(f.length, r.size.H), 1))
			if r.rng.Float64() < 0.12 && y >= 0 && y < r.size.H {
				r.frontText[y*r.size.W+x] = r.glyph()
			}
		case r.rng.Float64() < frontOdds:
			r.startFront(x, 0)
		}
		switch b := &r.back[x]; {
		case b.falling:
			r.fall(b, r.backText, x)
		case r.rng.Float64() < backOdds:
			r.startBack(x, 0)
		}
	}
	switch {
	case r.eight.drawing:
		r.draw8()
	case r.marked > 0:
		r.marked--
	}
	// Trigger periodic surges, tracing a figure-eight on every second surge.
	if r.steps++; r.steps%surgeEvery == 0 {
		r.pulse()
		if r.steps%(2*surgeEvery) == 0 {
			r.begin8()
		}
	}
}

// burst spawns a foreground stream at at and optionally in neighboring columns.
func (r *rain) burst(at style.Point, speed float64, mark bool) {
	if r.size.W <= 0 || r.size.H <= 0 {
		return
	}
	x, y := min(max(at.X, 0), r.size.W-1), min(max(at.Y, 0), r.size.H-1)
	r.startFront(x, float64(y))
	r.front[x].speed, r.front[x].length = speed, 18+r.rng.IntN(7)
	beside := [...]struct {
		x      int
		odds   float64
		length int
	}{{x + 1, 0.70, 16}, {x - 1, 0.45, 15}}
	for _, n := range beside {
		if n.x < 0 || n.x >= r.size.W || r.rng.Float64() >= n.odds {
			continue
		}
		r.startFront(n.x, float64(max(y-1, 0)))
		r.front[n.x].speed = max(speed-0.06+r.rng.Float64()*0.10, 0.35)
		r.front[n.x].length = n.length + r.rng.IntN(7)
	}
	if mark {
		r.mark, r.marked = style.Point{X: x, Y: y}, 6
	}
}

// press spawns a burst at a clicked or dragged cell.
func (r *rain) press(at style.Point) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.burst(at, 0.85, false)
}

// surge triggers a pulse and starts a figure-eight trace.
func (r *rain) surge() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pulse()
	r.begin8()
}

// pulse spawns fast foreground streams in roughly a third of idle columns.
func (r *rain) pulse() {
	for x := range r.size.W {
		if r.front[x].falling || r.rng.Float64() >= 0.35 {
			continue
		}
		r.startFront(x, float64(r.rng.IntN(max(r.size.H/3, 1))))
		r.front[x].speed = 0.95 + r.rng.Float64()*0.55
	}
}

// begin8 initializes a randomized figure-eight trace.
func (r *rain) begin8() {
	around := func(spread float64) float64 { return (r.rng.Float64() - 0.5) * spread }
	r.eight = figure{
		drawing: true,
		phase:   -0.35 + around(0.45), tilt: around(0.18), skew: around(0.24),
		wobble: r.rng.Float64() * 2 * math.Pi, sway: r.rng.Float64() * 2 * math.Pi,
		drift: graphics.Vec{X: around(0.10), Y: around(0.12)},
	}
}

// draw8 advances the figure-eight trace by one step, interpolating
// bursts between the previous and current positions.
func (r *rain) draw8() {
	const total = 145
	e := &r.eight
	if e.step++; e.step > total+1 {
		e.drawing, e.begun = false, false
		return
	}
	u := float64(e.step-1) / total
	// Modulate speed slightly to mimic hand-drawn motion.
	pace := u + 0.04*math.Sin(2*math.Pi*u+0.4) - 0.02*math.Sin(4*math.Pi*u+e.wobble)
	th := e.phase + pace*(2*math.Pi*1.06)

	// Perturbed horizontal lemniscate (figure-eight) with subtle asymmetry.
	bx := math.Sin(th) * (1.0 + 0.06*math.Cos(th+e.sway))
	by := math.Sin(2*th) * (1.0 + e.skew*bx)
	nx := bx + 0.055*math.Sin(3*th+e.wobble) + 0.025*math.Cos(5*th+e.sway)
	ny := by + 0.065*math.Cos(3*th+e.sway) + 0.03*math.Sin(4*th+e.wobble)
	cos, sin := math.Cos(e.tilt), math.Sin(e.tilt)
	rx, ry := nx*cos-ny*sin, nx*sin+ny*cos

	w, h := float64(r.size.W), float64(r.size.H)
	now := style.Point{
		X: min(max(int(math.Round(w*(0.50+e.drift.X*(u-0.5)+0.37*rx))), 1), r.size.W-2),
		Y: min(max(int(math.Round(h*(0.48+e.drift.Y*(u-0.5)+0.31*ry))), 1), r.size.H-2),
	}
	if !e.begun {
		r.burst(now, 0.44, true)
	} else {
		dx, dy := now.X-e.last.X, now.Y-e.last.Y
		n := max(abs(dx), abs(dy), 1)
		for i := 1; i <= n; i++ {
			t := float64(i) / float64(n)
			r.burst(style.Point{
				X: e.last.X + int(math.Round(float64(dx)*t)),
				Y: e.last.Y + int(math.Round(float64(dy)*t)),
			}, 0.44, true)
		}
	}
	e.last, e.begun = now, true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// draw catches the simulation up to tick and renders both layers into b.
func (r *rain) draw(b *graphics.Buffer, tick int) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resize(b.Size)
	for range min(tick-r.moved, 6) {
		r.step()
	}
	r.moved = tick

	ground := style.Ink{BG: rainGround}
	b.Fill(style.Rect{Size: b.Size}, graphics.Cell{Ink: ground})
	for x := range r.size.W {
		r.stream(b, x, &r.back[x], r.backText, farInk)
		r.stream(b, x, &r.front[x], r.frontText, nearInk)
	}
	if r.marked > 0 {
		ink := style.Ink{FG: rainHead, BG: rainGround, Attrs: style.Bold}
		b.Set(r.mark, graphics.Cell{Text: "◈", Width: 1, Ink: ink})
	}
}

// stream renders a single column stream into b using ink shaded by distance from the head.
func (r *rain) stream(
	b *graphics.Buffer, x int, d *raindrop, chars []rune,
	ink func(d *raindrop, behind int) style.Ink,
) {
	if !d.falling {
		return
	}
	head := int(d.head)
	for y := max(head-d.length+1, 0); y <= min(head, r.size.H-1); y++ {
		look := ink(d, head-y)
		look.BG = rainGround
		b.Set(style.Point{X: x, Y: y}, graphics.Cell{
			Text: string(chars[y*r.size.W+x]), Width: 1, Ink: look,
		})
	}
}

// farInk returns a dim style for background streams.
func farInk(d *raindrop, behind int) style.Ink {
	t := float64(behind) / float64(max(d.length, 1))
	i := min(int(t*float64(len(rainFar))), len(rainFar)-1)
	return style.Ink{FG: rainFar[i], Attrs: style.Dim}
}

// nearInk styles foreground streams with a bright leading head,
// an optional glint cell, and a fading tail.
func nearInk(d *raindrop, behind int) style.Ink {
	switch {
	case behind == 0:
		return style.Ink{FG: rainHead, Attrs: style.Bold}
	case behind == 1:
		return style.Ink{FG: rainNear, Attrs: style.Bold}
	case behind <= 3:
		return style.Ink{FG: rainBright}
	case behind == d.glint+3:
		return style.Ink{FG: rainNear}
	}
	t := float64(behind-3) / float64(max(d.length-3, 1))
	i := min(int(t*float64(len(rainTail))), len(rainTail)-1)
	ink := style.Ink{FG: rainTail[i]}
	if i >= len(rainTail)-2 {
		ink.Attrs = style.Dim
	}
	return ink
}
