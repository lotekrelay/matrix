// Rain renders a 60 FPS three-layer parallax digital rain field beneath a
// draggable translucent Glass Morphonic control HUD with live WithFrameStats
// telemetry — all in a single self-contained file using Matrix's public API.
// Click or drag anywhere on the canvas to launch phosphor shockwave streams.
package main

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	m "github.com/nickheyer/matrix"
)

type alphabetDef struct {
	Name   string
	Glyphs []rune
	Strs   []string
}

var alphabets = []alphabetDef{
	{Name: "Katakana", Glyphs: []rune("ｦｧｨｩｪｫｬｭｮｯｰｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜﾝ0123456789:.*=+-<>|")},
	{Name: "Geometric", Glyphs: []rune("+-=*:#|/\\<>[]{}0123456789ABCDEF")},
	{Name: "ASCII", Glyphs: []rune("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ@#$%&*+-=<>:|/")},
	{Name: "Binary", Glyphs: []rune("01")},
}

func init() {
	for i := range alphabets {
		g := alphabets[i].Glyphs
		s := make([]string, len(g))
		for j, r := range g {
			s[j] = string(r)
		}
		alphabets[i].Strs = s
	}
}

type phosphorPalette struct {
	Name        string
	Mode        m.ThemeMode
	Role        m.ColorRole
	Canvas      m.Color
	Head        m.Color
	Glow        m.Color
	Bright      m.Color
	HeadStyle   m.Style
	BrightStyle m.Style
	MidHead     m.Style
	Tail        [16]m.Style
	Mid         [16]m.Style
	Far         [16]m.Style
}

func makePalette(name string, mode m.ThemeMode, role m.ColorRole, canvas, head, bright m.Color) phosphorPalette {
	glow := m.Mix(canvas, bright, 0.14)
	p := phosphorPalette{
		Name:        name,
		Mode:        mode,
		Role:        role,
		Canvas:      canvas,
		Head:        head,
		Glow:        glow,
		Bright:      bright,
		HeadStyle:   m.NewStyle().FGColor(head).BGColor(glow).Bold(),
		BrightStyle: m.NewStyle().FGColor(bright).Bold(),
		MidHead:     m.NewStyle().FGColor(bright),
	}
	for i := range p.Tail {
		t := 1.0 - float64(i)/float64(len(p.Tail))
		p.Tail[i] = m.NewStyle().FGColor(m.Mix(canvas, bright, 0.84*t*t+0.06))
		p.Mid[i] = m.NewStyle().FGColor(m.Mix(canvas, bright, 0.44*t*t+0.04))
		p.Far[i] = m.NewStyle().FGColor(m.Mix(canvas, bright, 0.19*t+0.025))
	}
	return p
}

var palettes = []phosphorPalette{
	makePalette("Emerald", m.ModeDark, m.RoleSuccess, m.Hex("#030C09"), m.Hex("#E8FFF6"), m.Hex("#2DFB92")),
	makePalette("Cyan", m.ModeDark, m.RolePrimary, m.Hex("#040B14"), m.Hex("#E6F8FF"), m.Hex("#38BDF8")),
	makePalette("Violet", m.ModeDark, m.RoleSecondary, m.Hex("#0B0614"), m.Hex("#F5ECFF"), m.Hex("#C084FC")),
	makePalette("Amber", m.ModeDark, m.RoleWarning, m.Hex("#120A03"), m.Hex("#FFF6E0"), m.Hex("#FBBF24")),
	makePalette("Paper", m.ModeLight, m.RoleSuccess, m.Hex("#ECF5F0"), m.Hex("#022417"), m.Hex("#058754")),
}

// --- 3-Layer Parallax Stream Simulation ---

type dropStream struct {
	y, speed float64
	length   int
	seed     uint32
}

type rainField struct {
	width, height      int
	near, mid, far     []dropStream
	rng                *rand.Rand
	traceTime, elapsed time.Duration
}

const traceDuration = 5 * time.Second

func newRainField(w, h int) *rainField {
	f := &rainField{
		width:  w,
		height: h,
		near:   make([]dropStream, w),
		mid:    make([]dropStream, w),
		far:    make([]dropStream, w),
		rng:    rand.New(rand.NewPCG(0x4E454F, 0x4D415452)),
	}
	for _, layer := range [][]dropStream{f.near, f.mid, f.far} {
		for x := range layer {
			layer[x] = f.spawn(float64(f.rng.IntN(h+30) - 12))
		}
	}
	return f
}

func (f *rainField) spawn(y float64) dropStream {
	return dropStream{
		y:      y,
		speed:  15 + f.rng.Float64()*20,
		length: 10 + f.rng.IntN(22),
		seed:   f.rng.Uint32(),
	}
}

func (f *rainField) burst(x, y int) {
	for col := max(0, x-2); col <= min(f.width-1, x+2); col++ {
		dist := abs(col - x)
		f.near[col] = f.spawn(float64(y - dist))
		f.near[col].speed *= 1.35
		if dist <= 1 {
			f.mid[col] = f.spawn(float64(y - 2 - dist))
		}
	}
}

func (f *rainField) pulse() {
	for x := range f.near {
		if f.rng.IntN(3) == 0 {
			f.near[x] = f.spawn(float64(f.rng.IntN(max(1, f.height/3))))
			f.near[x].speed *= 1.7
		}
	}
}

func (f *rainField) advance(dt time.Duration, speed float64, spacing int) {
	f.elapsed += dt
	layers := [3][]dropStream{f.near, f.mid, f.far}
	scales := [3]float64{1.0, 0.62, 0.36}
	for depth, layer := range layers {
		step := dt.Seconds() * speed * scales[depth]
		for x := range layer {
			s := &layer[x]
			s.y += step * s.speed
			if int(s.y) >= f.height+s.length {
				*s = f.spawn(-float64(f.rng.IntN(spacing)))
			}
		}
	}
	if f.traceTime > 0 {
		t := 2 * math.Pi * (1 - f.traceTime.Seconds()/traceDuration.Seconds())
		bx := int(float64(f.width) * (0.5 + 0.38*math.Sin(t)))
		by := int(float64(f.height) * (0.5 + 0.32*math.Sin(2*t)))
		f.burst(bx, by)
		f.traceTime -= dt
	}
}

type rainSnapshot struct {
	near, mid, far []dropStream
	elapsed        time.Duration
}

func (f *rainField) snapshot() rainSnapshot {
	return rainSnapshot{
		near:    slices.Clone(f.near),
		mid:     slices.Clone(f.mid),
		far:     slices.Clone(f.far),
		elapsed: f.elapsed,
	}
}

func (s dropStream) ageAt(y int) (int, bool) {
	age := int(math.Floor(s.y)) - y
	return age, age >= 0 && age < s.length
}

func (snap rainSnapshot) renderRows(height int, glyphStrs []string, p *phosphorPalette, parallax bool, hudRect m.Rect) []m.Node {
	rows := make([]m.Node, height)
	lineStyle := m.NewStyle().WPct(100).H(1).Fixed().NoWrapText().IgnorePointer()
	spaces := strings.Repeat(" ", len(snap.near))
	spans := make([]m.Span, 0, len(snap.near))
	nGlyphs := uint32(len(glyphStrs))
	tick := uint32(snap.elapsed / (140 * time.Millisecond))

	for y := range rows {
		spans = spans[:0]
		next := 0
		inHUDRow := !hudRect.Empty() && y >= hudRect.Y && y < hudRect.Y+hudRect.H
		for x := range snap.near {
			if inHUDRow && x >= hudRect.X && x < hudRect.X+hudRect.W {
				continue
			}
			layer := 0
			s := snap.near[x]
			age, ok := s.ageAt(y)
			if !ok && parallax {
				layer = 1
				s = snap.mid[x]
				age, ok = s.ageAt(y)
				if !ok {
					layer = 2
					s = snap.far[x]
					age, ok = s.ageAt(y)
				}
			}
			if !ok {
				continue
			}
			if x > next {
				spans = append(spans, m.S(spaces[:x-next]))
			}
			next = x + 1

			code := s.seed + uint32(y)*2654435761
			if code%7 == 0 {
				code += tick
			}
			glyph := glyphStrs[(code^(code>>16))*2246822519%nGlyphs]
			idx := age * len(p.Tail) / max(1, s.length)
			if idx >= len(p.Tail) {
				idx = len(p.Tail) - 1
			}
			var st m.Style
			switch {
			case layer == 2:
				st = p.Far[idx]
			case layer == 1:
				if age == 0 {
					st = p.MidHead
				} else {
					st = p.Mid[idx]
				}
			case age == 0:
				st = p.HeadStyle
			case age <= 2:
				st = p.BrightStyle
			default:
				st = p.Tail[idx]
			}
			spans = append(spans, m.S(glyph, st))
		}
		rows[y] = m.RichText(m.Props{Style: lineStyle}, spans...)
	}
	return rows
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// --- Live FrameStats Collector ---

type rainStats struct {
	Stats  m.FrameStats
	FPS    float64
	Frames uint64
}

type rainPerf struct {
	mu          sync.Mutex
	store       *m.Store[rainStats]
	frames      uint64
	winStart    time.Time
	winFrames   int
	fps         float64
	lastPublish time.Time
}

var perf = &rainPerf{store: m.NewStore(rainStats{})}

func (rp *rainPerf) Record(st m.FrameStats) {
	now := time.Now()
	rp.mu.Lock()
	rp.frames++
	if rp.winStart.IsZero() {
		rp.winStart = now
	} else {
		rp.winFrames++
		if el := now.Sub(rp.winStart); el >= 250*time.Millisecond {
			inst := float64(rp.winFrames) / el.Seconds()
			if rp.fps == 0 {
				rp.fps = inst
			} else {
				rp.fps = rp.fps*0.6 + inst*0.4
			}
			rp.winStart = now
			rp.winFrames = 0
		}
	}
	pub := rp.lastPublish.IsZero() || now.Sub(rp.lastPublish) >= 250*time.Millisecond
	var snap rainStats
	if pub {
		rp.lastPublish = now
		snap = rainStats{Stats: st, FPS: rp.fps, Frames: rp.frames}
	}
	rp.mu.Unlock()
	if pub {
		rp.store.Set(snap)
	}
}

// --- Components ---

type rainCanvasProps struct {
	field    *rainField
	palette  *phosphorPalette
	running  bool
	parallax bool
	speed    float64
	alphabet int
	density  int
	hudRect  m.Rect
}

// rainCanvas isolates 60fps animation state so controls never re-reconcile on ticks.
var rainCanvas = m.Component(func(c *m.Ctx, p rainCanvasProps) m.Node {
	snap, setSnap := m.UseStateInit(c, p.field.snapshot)
	accum := m.UseRef(c, time.Duration(0))
	prevField := m.UseRef(c, p.field)
	if prevField.Current != p.field {
		prevField.Current = p.field
		snap = p.field.snapshot()
		setSnap(snap)
	}

	m.UseFrame(c, p.running, func(dt time.Duration) {
		const step = time.Second / 60
		accum.Current += min(dt, 4*step)
		if accum.Current < step {
			return
		}
		spacings := [...]int{78, 22, 3}
		for accum.Current >= step {
			p.field.advance(step, p.speed, spacings[p.density])
			accum.Current -= step
		}
		setSnap(p.field.snapshot())
	})

	burst := func(ev *m.MouseEvent) {
		p.field.burst(ev.LocalX, ev.LocalY)
		setSnap(p.field.snapshot())
	}

	return m.Col(m.Props{
		ID:        "rain-canvas",
		Focusable: true,
		AutoFocus: true,
		Style:     m.NewStyle().WPct(100).HPct(100).Clip().BGColor(p.palette.Canvas),
		OnMouseDown: func(ev *m.MouseEvent) {
			if ev.Button == m.MouseLeft {
				burst(ev)
			}
		},
		OnMouseMove: func(ev *m.MouseEvent) {
			if ev.Action == m.MouseDrag {
				burst(ev)
			}
		},
	}, snap.renderRows(p.field.height, alphabets[p.alphabet].Strs, p.palette, p.parallax, p.hudRect)...)
})

var perfStrip = m.View(func(c *m.Ctx) m.Node {
	th := m.UseTheme(c)
	snap := m.UseStore(c, perf.store)
	st := snap.Stats
	paintUs := float64(st.PaintDuration) / float64(time.Microsecond)
	diffUs := float64(st.DiffDuration) / float64(time.Microsecond)
	return m.RichText(m.Props{Style: m.NewStyle().WPct(100).H(1).Fixed().NoWrapText().Truncate()},
		m.S(fmt.Sprintf("%.0f FPS", snap.FPS), m.NewStyle().Bold().FGColor(th.FG)),
		m.S(fmt.Sprintf(" · Paint %.0fµs · Diff %.0fµs", paintUs, diffUs),
			m.NewStyle().FGColor(th.FGSecondary)),
	)
})

const (
	minSpeed = 0.25
	maxSpeed = 3.00
	stepSize = 0.25
)

type pageProps struct {
	paletteIdx int
	setPalette func(int)
}

var page = m.Component(func(c *m.Ctx, props pageProps) m.Node {
	win, tc := m.UseWindowSize(c), m.UseThemeControls(c)
	sim := m.UseMemo(c, func() *rainField { return newRainField(win.W, win.H) }, win.W, win.H)

	running, setRunning := m.UseState(c, true)
	visible, setVisible := m.UseState(c, true)
	showKeys, setShowKeys := m.UseState(c, false)
	parallax, setParallax := m.UseState(c, true)
	speed, setSpeed := m.UseState(c, 1.0)
	alphabet, setAlphabet := m.UseState(c, 0)
	density, setDensity := m.UseState(c, 1)
	panelPos, setPanelPos := m.UseState(c, [2]int{-1, -1})
	dragOff := m.UseRef(c, [2]int{0, 0})

	pal := &palettes[props.paletteIdx]
	stateText, stateRole, toggleText := "LIVE", pal.Role, "Pause"
	if !running {
		stateText, stateRole, toggleText = "PAUSED", m.RoleWarning, "Resume"
	}

	pauseCmd := m.Command("pause", toggleText, func() { setRunning(!running) }, "space")
	pulseCmd := m.Command("pulse", "Pulse", func() {
		sim.pulse()
		setRunning(true)
	}, "r")
	traceCmd := m.Command("trace", "Trace", func() {
		sim.traceTime = traceDuration
		setRunning(true)
	}, "x")
	panelCmd := m.Command("panel", "Controls", func() { setVisible(!visible) }, "o")
	paletteCmd := m.Command("palette", "Palette", func() {
		props.setPalette((props.paletteIdx + 1) % len(palettes))
	}, "t")

	m.UseCommands(c,
		panelCmd, pauseCmd, pulseCmd, traceCmd, paletteCmd,
		m.Command("keys", "Shortcuts", func() { setShowKeys(!showKeys) }, "?"),
		m.Command("glyphs", "Glyphs", func() { setAlphabet((alphabet + 1) % len(alphabets)) }, "c"),
		m.Command("density", "Density", func() { setDensity((density + 1) % 3) }, "d"),
		m.Command("parallax", "Parallax", func() { setParallax(!parallax) }, "p"),
		m.Command("faster", "Faster", func() { setSpeed(min(maxSpeed, speed+stepSize)) }, "+", "="),
		m.Command("slower", "Slower", func() { setSpeed(max(minSpeed, speed-stepSize)) }, "-"),
		m.Command("quit", "Quit", m.UseApp(c).Quit, "q"),
	)

	var panel, pill m.Node
	var hudInner m.Rect
	th := tc.Theme
	if visible && win.W >= 44 && win.H >= 20 {
		pw := min(46, win.W-2)
		const ph = 17
		px := max(1, win.W-pw-4)
		py := max(1, (win.H-ph)/2)
		if panelPos[0] >= 0 {
			px = max(1, min(max(1, win.W-pw-1), panelPos[0]))
			py = max(1, min(max(1, win.H-ph-1), panelPos[1]))
		}
		hudInner = m.Rect{X: px + 2, Y: py + 2, W: max(0, pw-4), H: max(0, ph-4)}

		keyRow := func(k, desc string) m.Node {
			return m.HStack(
				m.Text(k, m.NewStyle().W(8).Bold().FGColor(th.RoleColor(pal.Role)).NoWrapText().Fixed()),
				m.Text(desc, m.NewStyle().FGColor(th.FGSecondary).NoWrapText()),
			)
		}
		keysPopover := m.Popover(m.PopoverProps{
			Open:    showKeys,
			Width:   32,
			Height:  9,
			OnClose: func() { setShowKeys(false) },
			Content: m.VStack(
				m.Heading("Shortcuts"),
				keyRow("Space", "Pause / Resume"),
				keyRow("R / X", "Pulse / Trace"),
				keyRow("T / C", "Palette / Alphabet"),
				keyRow("D / P", "Density / Parallax"),
				keyRow("+ / -", "Speed"),
				keyRow("O / Q", "Hide panel / Quit"),
			),
		}, m.Button(m.ButtonProps{
			Label:   "?",
			Variant: m.ButtonFlat,
			Compact: true,
			OnClick: func() { setShowKeys(!showKeys) },
		}))

		dragHeader := m.Box(m.Props{
			Style: m.NewStyle().WPct(100).Row().Justify(m.JustifySpaceBetween).Align(m.AlignCenter).CursorShape(m.MouseShapeMove),
			OnMouseDown: func(ev *m.MouseEvent) {
				ev.StopPropagation()
				dragOff.Current = [2]int{ev.X - px, ev.Y - py}
			},
			OnMouseMove: func(ev *m.MouseEvent) {
				if ev.Action == m.MouseDrag {
					ev.StopPropagation()
					nx := max(1, min(max(1, win.W-pw-1), ev.X-dragOff.Current[0]))
					ny := max(1, min(max(1, win.H-ph-1), ev.Y-dragOff.Current[1]))
					setPanelPos([2]int{nx, ny})
				}
			},
		},
			m.Heading("Digital Rain"),
			m.HStack(
				keysPopover,
				m.Badge(m.BadgeProps{Label: stateText, Role: stateRole, Filled: true}),
			).Gap(1).Style(m.NewStyle().Align(m.AlignCenter)),
		)

		alphaChoices := make([]m.Choice[int], len(alphabets))
		for i, a := range alphabets {
			alphaChoices[i] = m.Choice[int]{Label: a.Name, Value: i}
		}
		palChoices := make([]m.Choice[int], len(palettes))
		for i, p := range palettes {
			palChoices[i] = m.Choice[int]{Label: p.Name, Value: i}
		}

		muted := m.NewStyle().FGColor(th.FGSecondary)
		btnBase := m.ButtonProps{Variant: m.ButtonFlat, Compact: true, Style: m.NewStyle().Grow(1).Basis(m.Cells(0))}

		panel = m.Card(m.CardProps{
			ID:        "rain-controls",
			Header:    dragHeader,
			Elevation: 4,
			Glass:     true,
			Shadow:    true,
			Rounded:   m.RadiusLG,
			Role:      pal.Role,
			Style:     m.NewStyle().Absolute().LeftOffset(px).TopOffset(py).W(pw).H(ph).PadXY(2, 0).GapAll(0),
		},
			perfStrip(),
			m.Divider(),
			m.HStack(
				m.Text("Palette", muted),
				m.Spacer(),
				m.Select(m.SelectProps[int]{
					ID: "sel-palette", Compact: true, Style: m.NewStyle().W(20), Role: pal.Role,
					Value: &props.paletteIdx, OnChange: props.setPalette, Options: palChoices,
				}),
			).Style(m.NewStyle().Align(m.AlignCenter)),
			m.HStack(
				m.Text("Alphabet", muted),
				m.Spacer(),
				m.Select(m.SelectProps[int]{
					ID: "sel-alpha", Compact: true, Style: m.NewStyle().W(20), Role: pal.Role,
					Value: &alphabet, OnChange: setAlphabet, Options: alphaChoices,
				}),
			).Style(m.NewStyle().Align(m.AlignCenter)),
			m.Slider(m.SliderProps{
				ID: "sl-speed", Label: "Speed", Role: pal.Role,
				Min: minSpeed, Max: maxSpeed, Step: stepSize, ShowValue: true,
				Value: &speed, OnChange: setSpeed,
			}),
			m.Box(m.Props{Style: m.NewStyle().H(1)}),
			m.RadioGroup(m.RadioGroupProps[int]{
				ID: "rg-density", Horizontal: true, Role: pal.Role, Value: &density, OnChange: setDensity,
				Options: []m.Choice[int]{
					{Label: "Sparse", Value: 0},
					{Label: "Steady", Value: 1},
					{Label: "Dense", Value: 2},
				},
			}),
			m.Box(m.Props{Style: m.NewStyle().H(1)}),
			m.Switch(m.SwitchProps{
				ID: "sw-parallax", Label: "Parallax", Role: pal.Role,
				Checked: &parallax, OnChange: setParallax,
			}),
			m.Box(m.Props{Style: m.NewStyle().H(1)}),
			m.HStack(
				m.Button(m.ButtonProps{
					Label: toggleText, Variant: m.ButtonSolid, Compact: true, Role: pal.Role, Style: btnBase.Style,
					OnClick: pauseCmd.Action,
				}),
				m.Button(m.ButtonProps{
					Label: "Pulse", Variant: m.ButtonFlat, Compact: true, Style: btnBase.Style,
					OnClick: pulseCmd.Action,
				}),
				m.Button(m.ButtonProps{
					Label: "Trace", Variant: m.ButtonFlat, Compact: true, Style: btnBase.Style,
					OnClick: traceCmd.Action,
				}),
			).Gap(1),
		)
	} else if !visible && win.W >= 24 && win.H >= 6 {
		pill = m.Button(m.ButtonProps{
			Label:   "Controls",
			Variant: m.ButtonFlat,
			Glass:   true,
			Compact: true,
			Role:    pal.Role,
			Style:   m.NewStyle().Absolute().RightOffset(2).BottomOffset(1),
			OnClick: panelCmd.Action,
		})
	}

	return m.Box(m.Props{Style: m.NewStyle().WPct(100).HPct(100)},
		m.Window(m.WindowProps{Title: "Digital Rain · " + pal.Name, HasTitle: true}),
		rainCanvas(rainCanvasProps{
			field:    sim,
			palette:  pal,
			running:  running,
			parallax: parallax,
			speed:    speed,
			alphabet: alphabet,
			density:  density,
			hudRect:  hudInner,
		}),
		panel,
		pill,
	)
})

var app = m.View(func(c *m.Ctx) m.Node {
	palIdx, setPalIdx := m.UseState(c, 0)
	pal := palettes[palIdx]
	mode := pal.Mode
	return m.ThemeProvider(m.ThemeProviderProps{
		Mode:       &mode,
		Background: pal.Canvas,
	}, page(pageProps{paletteIdx: palIdx, setPalette: setPalIdx}))
})

func main() {
	if err := m.Run(app(), m.WithFPS(60), m.WithFrameStats(perf.Record)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
