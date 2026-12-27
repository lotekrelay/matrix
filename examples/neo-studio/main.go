package main

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	m "github.com/lotekrelay/matrix"
)

// Just exploring some of the capabilities of even locked down terminal renderers like vscode's xterm (no kitty graphics protocol)

type paletteSeed struct {
	Name  string
	Dark  m.Color
	Light m.Color
}

var seeds = []paletteSeed{
	{Name: "Obsidian Slate", Dark: m.Hex("#181C24"), Light: m.Hex("#E8EDF5")},
	{Name: "Deep Cobalt", Dark: m.OKLCH(0.22, 0.045, 255), Light: m.OKLCH(0.92, 0.025, 255)},
	{Name: "Emerald Pine", Dark: m.OKLCH(0.22, 0.042, 160), Light: m.OKLCH(0.93, 0.022, 160)},
	{Name: "Ultraviolet", Dark: m.OKLCH(0.22, 0.052, 298), Light: m.OKLCH(0.92, 0.028, 298)},
	{Name: "Warm Amber", Dark: m.OKLCH(0.23, 0.042, 72), Light: m.OKLCH(0.94, 0.024, 72)},
	{Name: "Rose Quartz", Dark: m.OKLCH(0.23, 0.048, 355), Light: m.OKLCH(0.93, 0.024, 355)},
}

var roleChoices = []m.Choice[m.ColorRole]{
	{Label: "Green", Value: m.RolePrimary},
	{Label: "Violet", Value: m.RoleSecondary},
	{Label: "Emerald", Value: m.RoleSuccess},
	{Label: "Amber", Value: m.RoleWarning},
	{Label: "Red", Value: m.RoleDanger},
}

type elevSpec struct {
	ID    string
	Name  string
	Depth int
}

var defaultDeck = []elevSpec{
	{ID: "deep", Name: "Deep", Depth: -4},
	{ID: "inset", Name: "Inset", Depth: -2},
	{ID: "flat", Name: "Flat", Depth: 0},
	{ID: "raised", Name: "Raised", Depth: 2},
	{ID: "high", Name: "High", Depth: 4},
}

const sampleSnippet = `card := m.Card(m.CardProps{
    Title:     "OKLCH Morph",
    Elevation: 3,
    Shadow:    true,
    Glass:     glass,
}, children...)`

// scopedIsland renders an independent nested ThemeProvider island in the
type islandProps struct {
	role   m.ColorRole
	shadow bool
}

var scopedIsland = m.Component(func(c *m.Ctx, p islandProps) m.Node {
	th := m.UseTheme(c)
	enabled, setEnabled := m.UseState(c, true)
	val, setVal := m.UseState(c, 0.72)
	toast := m.UseToast(c)
	bgL, bgC, bgH, _ := th.BG.ToOKLCH()

	title := "Light Island"
	if th.Mode == m.ModeDark {
		title = "Dark Island"
	}

	return m.Card(m.CardProps{
		Title:     title,
		Subtitle:  fmt.Sprintf("OKLCH(%.2f, %.3f, %.0f°)", bgL, bgC, bgH),
		Elevation: 3,
		Shadow:    p.shadow,
		Rounded:   m.RadiusMD,
		Role:      p.role,
		Style:     m.NewStyle().W(m.Pct(100)).Flex(1).Pad(m.XY(2, 0)).GapAll(1),
	},
		m.Switch(m.SwitchProps{
			ID:       "island-sw",
			Label:    "Enabled",
			Checked:  &enabled,
			Role:     p.role,
			OnChange: setEnabled,
		}),
		m.Slider(m.SliderProps{
			ID:        "island-sl",
			Label:     "Contrast",
			Min:       0,
			Max:       1,
			Step:      0.05,
			Value:     &val,
			ShowValue: true,
			Role:      p.role,
			OnChange:  setVal,
		}),
		m.Progress(m.ProgressProps{Value: val, ShowPercent: true, Role: p.role}),
		m.Row(m.Props{Style: m.NewStyle().GapAll(1)},
			m.Button(m.ButtonProps{
				ID:      "island-btn",
				Label:   "Notify",
				Variant: m.ButtonSolid,
				Rounded: m.RadiusSM,
				Role:    p.role,
				OnClick: func() {
					toast.Push(m.ToastItem{
						ID:      "island",
						Title:   title,
						Message: fmt.Sprintf("%.0f%%", val*100),
						Level:   m.ToastSuccess,
					})
				},
			}),
			m.Button(m.ButtonProps{
				ID:      "island-flat",
				Label:   "Reset",
				Variant: m.ButtonRaised,
				Rounded: m.RadiusSM,
				OnClick: func() { setVal(0.72) },
			}),
		),
	)
})

func tokenSwatch(th m.Theme, name string, col m.Color, wide bool) m.Node {
	l, ch, h, _ := col.ToOKLCH()
	comp := col.BlendOver(th.BG)
	swatchFG := comp
	swatchCh := "██"
	if comp.HexString() == th.BG.HexString() {
		swatchFG = th.Border
		swatchCh = "▒▒"
	}
	var lch m.Node
	if wide {
		lch = m.Text(fmt.Sprintf("L=%.2f C=%.2f H=%3.0f°", l, ch, h), m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone))
	} else {
		lch = m.Text(fmt.Sprintf("L=%.2f", l), m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone))
	}
	return m.Row(m.Props{Style: m.NewStyle().W(m.Pct(100)).H(m.Cells(1)).Shrink(0).GapAll(1)},
		m.Text(swatchCh, m.NewStyle().FGColor(swatchFG).Shrink(0)),
		m.Text(fmt.Sprintf("%-11s", name), m.NewStyle().Bold().Shrink(0)),
		m.Text(comp.HexString(), m.NewStyle().FGColor(th.FGSecondary).Shrink(0)),
		m.Spacer(),
		lch,
	)
}

// --- Tab 4: 60 FPS 3-Layer Parallax Digital Rain ---

var rainGlyphs = func() []string {
	runes := []rune("ｦｧｨｩｪｫｬｭｮｯｰｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜﾝ0123456789:.*=+-<>|")
	out := make([]string, len(runes))
	for i, r := range runes {
		out[i] = string(r)
	}
	return out
}()

type rainPalette struct {
	canvas      m.Color
	head        m.Color
	headStyle   m.Style
	brightStyle m.Style
	midHead     m.Style
	tail        [16]m.Style
	mid         [16]m.Style
	far         [16]m.Style
}

func makeRainPalette(th m.Theme, role m.ColorRole) rainPalette {
	bright := th.RoleColor(role)
	if role == m.RoleDefault {
		bright = th.Success
	}
	canvas := m.Mix(th.BGInset, m.NeoBlack, 0.35)
	head := m.Mix(bright, m.NeoWhite, 0.82)
	if th.Mode == m.ModeLight {
		canvas = m.Mix(th.BG, m.NeoWhite, 0.35)
		head = m.Mix(bright, m.NeoBlack, 0.72)
	}
	glow := m.Mix(canvas, bright, 0.14)
	p := rainPalette{
		canvas:      canvas,
		head:        head,
		headStyle:   m.NewStyle().FGColor(head).BGColor(glow).Bold(),
		brightStyle: m.NewStyle().FGColor(bright).Bold(),
		midHead:     m.NewStyle().FGColor(bright),
	}
	for i := range p.tail {
		t := 1.0 - float64(i)/float64(len(p.tail))
		p.tail[i] = m.NewStyle().FGColor(m.Mix(canvas, bright, 0.84*t*t+0.06))
		p.mid[i] = m.NewStyle().FGColor(m.Mix(canvas, bright, 0.44*t*t+0.04))
		p.far[i] = m.NewStyle().FGColor(m.Mix(canvas, bright, 0.19*t+0.025))
	}
	return p
}

type dropStream struct {
	y, speed float64
	length   int
	seed     uint32
}

type rainField struct {
	width, height  int
	near, mid, far []dropStream
	rng            *rand.Rand
	elapsed        time.Duration
}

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
		dist := x - col
		if dist < 0 {
			dist = -dist
		}
		f.near[col] = f.spawn(float64(y - dist))
		f.near[col].speed *= 1.35
		if dist <= 1 {
			f.mid[col] = f.spawn(float64(y - 2 - dist))
		}
	}
}

func (f *rainField) advance(dt time.Duration) {
	const spacing = 22
	f.elapsed += dt
	layers := [3][]dropStream{f.near, f.mid, f.far}
	scales := [3]float64{1.0, 0.62, 0.36}
	for depth, layer := range layers {
		step := dt.Seconds() * scales[depth]
		for x := range layer {
			s := &layer[x]
			s.y += step * s.speed
			if int(s.y) >= f.height+s.length {
				*s = f.spawn(-float64(f.rng.IntN(spacing)))
			}
		}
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

func (snap rainSnapshot) renderRows(height int, p *rainPalette) []m.Node {
	rows := make([]m.Node, height)
	lineStyle := m.NewStyle().W(m.Pct(100)).H(m.Cells(1)).Shrink(0).WrapMode(m.WrapNone).IgnorePointer()
	spaces := strings.Repeat(" ", len(snap.near))
	spans := make([]m.Span, 0, len(snap.near))
	nGlyphs := uint32(len(rainGlyphs))
	tick := uint32(snap.elapsed / (140 * time.Millisecond))

	for y := range rows {
		spans = spans[:0]
		next := 0
		for x := range snap.near {
			layer := 0
			s := snap.near[x]
			age, ok := s.ageAt(y)
			if !ok {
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
			glyph := rainGlyphs[(code^(code>>16))*2246822519%nGlyphs]
			idx := min(age*len(p.tail)/max(1, s.length), len(p.tail)-1)
			var st m.Style
			switch {
			case layer == 2:
				st = p.far[idx]
			case layer == 1:
				if age == 0 {
					st = p.midHead
				} else {
					st = p.mid[idx]
				}
			case age == 0:
				st = p.headStyle
			case age <= 2:
				st = p.brightStyle
			default:
				st = p.tail[idx]
			}
			spans = append(spans, m.S(glyph, st))
		}
		rows[y] = m.RichText(m.Props{Style: lineStyle}, spans...)
	}
	return rows
}

type rainCanvasProps struct {
	field   *rainField
	palette *rainPalette
	running bool
	onPause func()
}

// rainCanvas isolates 60fps ticks so the rest of Neo Studio never reconciles on animation frames.
var rainCanvas = m.Component(func(c *m.Ctx, p rainCanvasProps) m.Node {
	snap, setSnap := m.UseState(c, rainSnapshot{}, p.field.snapshot)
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
		for accum.Current >= step {
			p.field.advance(step)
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
		Style:     m.NewStyle().W(m.Pct(100)).H(m.Pct(100)).Clip().BGColor(p.palette.canvas),
		OnKeyDown: func(ev *m.KeyEvent) {
			if ev.Key == m.KeySpace && p.onPause != nil {
				ev.StopPropagation()
				p.onPause()
			}
		},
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
	}, snap.renderRows(p.field.height, p.palette)...)
})

type sceneKind int

const (
	sceneTorus sceneKind = iota
	sceneCrystal
	scenePlasma
	sceneJulia
	sceneRain
)

var sceneChoices = []m.Choice[sceneKind]{
	{Label: "Phong Torus", Value: sceneTorus},
	{Label: "Crystal & Orbits", Value: sceneCrystal},
	{Label: "OKLCH Plasma", Value: scenePlasma},
	{Label: "Julia Fractal", Value: sceneJulia},
	{Label: "Matrix Rain", Value: sceneRain},
}

type blitterOption struct {
	Name string
	Mode m.GraphicsMode
}

var blitters = []blitterOption{
	{Name: "Auto", Mode: m.GraphicsAuto},
	{Name: "Sextant 2×3", Mode: m.GraphicsSextant},
	{Name: "Quadrant 2×2", Mode: m.GraphicsQuadrant},
	{Name: "Half-Block 1×2", Mode: m.GraphicsHalfBlock},
	{Name: "Braille 2×4", Mode: m.GraphicsBraille},
	{Name: "ASCII", Mode: m.GraphicsASCII},
}

var blitterChoices = func() []m.Choice[int] {
	out := make([]m.Choice[int], len(blitters))
	for i, b := range blitters {
		out[i] = m.Choice[int]{Label: b.Name, Value: i}
	}
	return out
}()

const (
	lutBands       = 32
	lutHues        = 64
	trigN          = 1024
	sqrtLUTSize    = 4096
	sqrtMaxR2      = 64.0
	glowLUTSize    = 2048
	glowMaxD       = 2.0
	torusRestPitch = 0.58
)

var (
	plasmaLUT      [lutBands][lutHues][3]uint8
	juliaLUT       [256][3]uint8
	sinLUT         [trigN]float32
	sqrtTrigLUT    [sqrtLUTSize]uint16
	glowLUT        [glowLUTSize]float32
	torusBounceCfg = m.SpringConfig{Stiffness: 230, Damping: 9.5, Mass: 1, Precision: 0.0015}
)

func init() {
	for i := range trigN {
		sinLUT[i] = float32(math.Sin(float64(i) * 2 * math.Pi / trigN))
	}
	for li := range lutBands {
		l := 0.20 + 0.42*float64(li)/float64(lutBands-1)
		for hi := range lutHues {
			hue := float64(hi) * (360.0 / float64(lutHues))
			col := m.OKLCH(l, 0.14, hue)
			plasmaLUT[li][hi] = [3]uint8{col.R, col.G, col.B}
		}
	}
	for i := range juliaLUT {
		t := float64(i) / 255.0
		l := 0.16 + 0.68*math.Pow(t, 0.72)
		c := 0.08 + 0.12*math.Sin(t*math.Pi)
		h := math.Mod(220+260*t, 360)
		col := m.OKLCH(l, c, h)
		juliaLUT[i] = [3]uint8{col.R, col.G, col.B}
	}
	const trigScale = float64(trigN) / (2 * math.Pi)
	for i := range sqrtLUTSize {
		r2 := float64(i) * (sqrtMaxR2 / float64(sqrtLUTSize-1))
		sqrtTrigLUT[i] = uint16(int(math.Sqrt(r2)*2.6*trigScale) & (trigN - 1))
	}
	for i := range glowLUTSize {
		d := float64(i) * (glowMaxD / float64(glowLUTSize-1))
		glowLUT[i] = float32(0.018 / (d + 0.012))
	}
}

func fastSin(x float64) float64 {
	const scale = float64(trigN) / (2 * math.Pi)
	idx := int(x*scale) & (trigN - 1)
	return float64(sinLUT[idx])
}

func fastCos(x float64) float64 {
	const scale = float64(trigN) / (2 * math.Pi)
	idx := (int(x*scale) + trigN/4) & (trigN - 1)
	return float64(sinLUT[idx])
}

func parallelRows(h, minRows int, fn func(y0, y1 int)) {
	workers := min(8, runtime.GOMAXPROCS(0))
	if workers <= 1 || h < minRows {
		fn(0, h)
		return
	}
	if bands := h / 24; bands < workers {
		workers = max(1, bands)
	}
	if workers <= 1 {
		fn(0, h)
		return
	}
	var wg sync.WaitGroup
	wg.Add(workers - 1)
	for worker := 1; worker < workers; worker++ {
		y0 := worker * h / workers
		y1 := (worker + 1) * h / workers
		go func(a, b int) {
			defer wg.Done()
			fn(a, b)
		}(y0, y1)
	}
	fn(0, h/workers)
	wg.Wait()
}

type vec3 struct{ x, y, z float32 }
type triIdx struct{ a, b, c int32 }

type mesh3D struct {
	verts    []vec3
	norms    []vec3
	tris     []triIdx
	projX    []float32
	projY    []float32
	projInvZ []float32
	rotN     []vec3
	vertCol  [][3]float32
	colFrame []uint32
	frameSeq uint32
	zbuf     []float32
}

func newTorusMesh() *mesh3D {
	const segU, segV = 64, 32
	const majorR, minorR = 1.15, 0.44
	nVerts := segU * segV
	mesh := &mesh3D{
		verts:    make([]vec3, nVerts),
		norms:    make([]vec3, nVerts),
		tris:     make([]triIdx, 0, nVerts*2),
		projX:    make([]float32, nVerts),
		projY:    make([]float32, nVerts),
		projInvZ: make([]float32, nVerts),
		rotN:     make([]vec3, nVerts),
		vertCol:  make([][3]float32, nVerts),
		colFrame: make([]uint32, nVerts),
	}
	for iu := range segU {
		u := float64(iu) * 2 * math.Pi / segU
		cu, su := math.Cos(u), math.Sin(u)
		for iv := range segV {
			v := float64(iv) * 2 * math.Pi / segV
			cv, sv := math.Cos(v), math.Sin(v)
			idx := iu*segV + iv
			r := majorR + minorR*cv
			mesh.verts[idx] = vec3{float32(r * cu), float32(minorR * sv), float32(r * su)}
			mesh.norms[idx] = vec3{float32(cv * cu), float32(sv), float32(cv * su)}
		}
	}
	// Outward CCW winding so (v1-v0) x (v2-v0) = dv x du = +(r * minorR) * N.
	for iu := range segU {
		nu := (iu + 1) % segU
		for iv := range segV {
			nv := (iv + 1) % segV
			a := int32(iu*segV + iv)
			b := int32(nu*segV + iv)
			c := int32(nu*segV + nv)
			d := int32(iu*segV + nv)
			mesh.tris = append(mesh.tris, triIdx{a, c, b}, triIdx{a, d, c})
		}
	}
	return mesh
}

func newCrystalMesh() *mesh3D {
	phi := float32((1 + math.Sqrt(5)) / 2)
	raw := []vec3{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm := func(v vec3) vec3 {
		l := float32(math.Sqrt(float64(v.x*v.x + v.y*v.y + v.z*v.z)))
		if l == 0 {
			return v
		}
		return vec3{v.x / l, v.y / l, v.z / l}
	}
	for i := range raw {
		raw[i] = norm(raw[i])
	}
	faces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	var verts []vec3
	var tris []triIdx
	addTri := func(a, b, c vec3) {
		base := int32(len(verts))
		verts = append(verts, a, b, c)
		tris = append(tris, triIdx{base, base + 1, base + 2})
	}
	for _, f := range faces {
		v0, v1, v2 := raw[f[0]], raw[f[1]], raw[f[2]]
		m01 := norm(vec3{v0.x + v1.x, v0.y + v1.y, v0.z + v1.z})
		m12 := norm(vec3{v1.x + v2.x, v1.y + v2.y, v1.z + v2.z})
		m20 := norm(vec3{v2.x + v0.x, v2.y + v0.y, v2.z + v0.z})
		addTri(v0, m01, m20)
		addTri(v1, m12, m01)
		addTri(v2, m20, m12)
		addTri(m01, m12, m20)
	}
	norms := make([]vec3, len(verts))
	for i, v := range verts {
		norms[i] = norm(v)
	}
	return &mesh3D{
		verts:    verts,
		norms:    norms,
		tris:     tris,
		projX:    make([]float32, len(verts)),
		projY:    make([]float32, len(verts)),
		projInvZ: make([]float32, len(verts)),
		rotN:     make([]vec3, len(verts)),
		vertCol:  make([][3]float32, len(verts)),
		colFrame: make([]uint32, len(verts)),
	}
}

func (mesh *mesh3D) ensureZBuf(n int) {
	if cap(mesh.zbuf) < n {
		mesh.zbuf = make([]float32, n)
	} else {
		mesh.zbuf = mesh.zbuf[:n]
		clear(mesh.zbuf)
	}
}

func fillBackdropGradient(fb *m.Framebuffer, topRGB, botRGB [3]uint8) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	topR, topG, topB := float64(topRGB[0]), float64(topRGB[1]), float64(topRGB[2])
	botR, botG, botB := float64(botRGB[0]), float64(botRGB[1]), float64(botRGB[2])
	pix := fb.Pix
	rowBytes := w * 4
	for y := range h {
		fy := float64(y) / float64(max(1, h-1))
		r := clampU8(topR + (botR-topR)*fy)
		g := clampU8(topG + (botG-topG)*fy)
		b := clampU8(topB + (botB-topB)*fy)
		base := y * rowBytes
		pix[base+0], pix[base+1], pix[base+2], pix[base+3] = r, g, b, 255
		for step := 4; step < rowBytes; step *= 2 {
			copy(pix[base+step:base+min(step*2, rowBytes)], pix[base:base+step])
		}
	}
}

func defaultBackdropStops(dark bool) ([3]uint8, [3]uint8) {
	if !dark {
		return [3]uint8{240, 244, 252}, [3]uint8{222, 230, 244}
	}
	return [3]uint8{18, 22, 34}, [3]uint8{10, 13, 21}
}

func themeBackdropStops(th m.Theme) ([3]uint8, [3]uint8) {
	var topC, botC m.Color
	if th.Mode == m.ModeLight {
		topC = m.Mix(th.BG, m.NeoWhite, 0.45)
		botC = m.Mix(th.BGInset, m.NeoBlack, 0.04)
	} else {
		topC = m.Mix(th.BGInset, m.NeoBlack, 0.25)
		botC = m.Mix(th.BGInset, m.NeoBlack, 0.52)
	}
	return [3]uint8{topC.R, topC.G, topC.B}, [3]uint8{botC.R, botC.G, botC.B}
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func clampU8F32(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func shadeNormalRGB(nx, ny, nz float32, hueBias, t float64, dark bool) [3]float32 {
	const lx, ly, lz = -0.52, -0.58, -0.62
	const rxL, ryL, rzL = 0.65, 0.30, -0.70
	const hx, hy, hz = -0.28102, -0.31345, -0.90707

	diff := max(float32(0), nx*lx+ny*ly+nz*lz)
	rim := max(float32(0), nx*rxL+ny*ryL+nz*rzL)
	specDot := max(float32(0), nx*hx+ny*hy+nz*hz)
	spec2 := specDot * specDot
	spec := spec2 * spec2 * spec2 * 0.72

	huePhase := float64(nx)*1.3 + float64(ny)*1.1 + t*0.55 + hueBias
	baseR := float32(0.52 + 0.44*fastSin(huePhase))
	baseG := float32(0.54 + 0.42*fastSin(huePhase+2.094))
	baseB := float32(0.62 + 0.36*fastSin(huePhase+4.188))

	amb := float32(0.22)
	if !dark {
		amb = 0.28
	}
	shade := amb + diff*0.88
	return [3]float32{
		(baseR*shade + rim*0.24 + spec*1.05) * 255,
		(baseG*shade + rim*0.34 + spec*1.05) * 255,
		(baseB*shade + rim*0.54 + spec*1.10) * 255,
	}
}

// render rasterizes mesh into fb with 1/Z depth testing. When cameraYaw is true (used for
// radially symmetric meshes like the torus), pitch is applied around local X first and yaw
// swivels around camera Y second so horizontal mouse dragging tilts the donut in 3D space.
func (mesh *mesh3D) render(fb *m.Framebuffer, yaw, pitch, zoom float64, dark, faceted, cameraYaw bool, t float64, topRGB, botRGB [3]uint8) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	fillBackdropGradient(fb, topRGB, botRGB)
	mesh.ensureZBuf(w * h)
	mesh.frameSeq++
	if mesh.frameSeq == 0 {
		clear(mesh.colFrame)
		mesh.frameSeq = 1
	}
	curFrame := mesh.frameSeq

	cy, sy := float32(math.Cos(yaw)), float32(math.Sin(yaw))
	cp, sp := float32(math.Cos(pitch)), float32(math.Sin(pitch))
	cx := float32(w) * 0.5
	cyScr := float32(h) * 0.5
	scale := float32(min(w, h)) * 0.42 * float32(zoom)

	for i, v := range mesh.verts {
		var rx, ry, rz2 float32
		var nx, ny, nz2 float32
		n := mesh.norms[i]
		if cameraYaw {
			y1 := v.y*cp - v.z*sp
			z1 := v.y*sp + v.z*cp
			rx = v.x*cy - z1*sy
			ry = y1
			rz2 = v.x*sy + z1*cy

			ny1 := n.y*cp - n.z*sp
			nz1 := n.y*sp + n.z*cp
			nx = n.x*cy - nz1*sy
			ny = ny1
			nz2 = n.x*sy + nz1*cy
		} else {
			rx = v.x*cy - v.z*sy
			rz := v.x*sy + v.z*cy
			ry = v.y*cp - rz*sp
			rz2 = v.y*sp + rz*cp

			nx = n.x*cy - n.z*sy
			nz := n.x*sy + n.z*cy
			ny = n.y*cp - nz*sp
			nz2 = n.y*sp + nz*cp
		}

		dist := float32(3.4) + rz2
		if dist < 0.35 {
			dist = 0.35
		}
		invZ := 1.0 / dist
		proj := 2.6 * scale * invZ
		mesh.projX[i] = cx + rx*proj
		mesh.projY[i] = cyScr + ry*proj
		mesh.projInvZ[i] = invZ
		mesh.rotN[i] = vec3{nx, ny, nz2}
	}

	vertexColor := func(vi int32) [3]float32 {
		if mesh.colFrame[vi] == curFrame {
			return mesh.vertCol[vi]
		}
		n := mesh.rotN[vi]
		c := shadeNormalRGB(n.x, n.y, n.z, 0, t, dark)
		mesh.vertCol[vi] = c
		mesh.colFrame[vi] = curFrame
		return c
	}

	pix := fb.Pix
	zbuf := mesh.zbuf

	for idx, tr := range mesh.tris {
		x0, y0, iz0 := mesh.projX[tr.a], mesh.projY[tr.a], mesh.projInvZ[tr.a]
		x1, y1, iz1 := mesh.projX[tr.b], mesh.projY[tr.b], mesh.projInvZ[tr.b]
		x2, y2, iz2 := mesh.projX[tr.c], mesh.projY[tr.c], mesh.projInvZ[tr.c]

		area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
		if area >= 0 {
			continue
		}
		invArea := 1.0 / area

		minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
		maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
		minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
		maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
		if minX > maxX || minY > maxY {
			continue
		}

		var flatR, flatG, flatB uint8
		var c0, c1, c2 [3]float32
		if faceted {
			na, nb, nc := mesh.rotN[tr.a], mesh.rotN[tr.b], mesh.rotN[tr.c]
			nx := (na.x + nb.x + nc.x) * (1.0 / 3.0)
			ny := (na.y + nb.y + nc.y) * (1.0 / 3.0)
			nz := (na.z + nb.z + nc.z) * (1.0 / 3.0)
			nl := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz)))
			if nl > 0 {
				invL := 1.0 / nl
				nx, ny, nz = nx*invL, ny*invL, nz*invL
			}
			fc := shadeNormalRGB(nx, ny, nz, float64(idx%7)*0.28, t, dark)
			flatR, flatG, flatB = clampU8F32(fc[0]), clampU8F32(fc[1]), clampU8F32(fc[2])
		} else {
			c0 = vertexColor(tr.a)
			c1 = vertexColor(tr.b)
			c2 = vertexColor(tr.c)
		}

		dx21, dy21 := x2-x1, y2-y1
		dx02, dy02 := x0-x2, y0-y2
		startX := float32(minX) + 0.5

		for py := minY; py <= maxY; py++ {
			fy := float32(py) + 0.5
			row := py * w
			e0 := dx21*(fy-y1) - dy21*(startX-x1)
			e1 := dx02*(fy-y2) - dy02*(startX-x2)
			for px := minX; px <= maxX; px++ {
				if e0 <= 0 && e1 <= 0 {
					w0 := e0 * invArea
					w1 := e1 * invArea
					w2 := 1 - w0 - w1
					if w2 >= 0 {
						iz := w0*iz0 + w1*iz1 + w2*iz2
						zi := row + px
						if iz > zbuf[zi] {
							zbuf[zi] = iz
							off := zi * 4
							if faceted {
								pix[off+0] = flatR
								pix[off+1] = flatG
								pix[off+2] = flatB
								pix[off+3] = 255
							} else {
								pix[off+0] = clampU8F32(w0*c0[0]+w1*c1[0]+w2*c2[0]) & 0xFE
								pix[off+1] = clampU8F32(w0*c0[1]+w1*c1[1]+w2*c2[1]) & 0xFE
								pix[off+2] = clampU8F32(w0*c0[2]+w1*c1[2]+w2*c2[2]) & 0xFE
								pix[off+3] = 255
							}
						}
					}
				}
				e0 -= dy21
				e1 -= dy02
			}
		}
	}
}

func drawLineAA3D(fb *m.Framebuffer, zbuf []float32, x0, y0 float64, iz0 float32, x1, y1 float64, iz1, bias float32, col m.Color) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 || len(zbuf) < w*h {
		return
	}
	sr, sg, sb := col.R, col.G, col.B
	baseA := float64(col.A)
	if baseA <= 0 {
		return
	}
	pix := fb.Pix
	plot := func(px, py int, cov float64, iz float32) {
		if px < 0 || px >= w || py < 0 || py >= h || cov <= 0 {
			return
		}
		zi := py*w + px
		if iz+bias < zbuf[zi] {
			return
		}
		a := uint32(min(255.0, math.Round(baseA*cov)))
		if a == 0 {
			return
		}
		inv := 255 - a
		off := zi * 4
		pix[off+0] = uint8((uint32(sr)*a + uint32(pix[off+0])*inv + 127) / 255)
		pix[off+1] = uint8((uint32(sg)*a + uint32(pix[off+1])*inv + 127) / 255)
		pix[off+2] = uint8((uint32(sb)*a + uint32(pix[off+2])*inv + 127) / 255)
		pix[off+3] = 255
	}

	steep := math.Abs(y1-y0) > math.Abs(x1-x0)
	if steep {
		x0, y0 = y0, x0
		x1, y1 = y1, x1
	}
	if x0 > x1 {
		x0, x1 = x1, x0
		y0, y1 = y1, y0
		iz0, iz1 = iz1, iz0
	}
	dx := x1 - x0
	if dx < 1e-6 {
		ix, iy := int(math.Round(x0)), int(math.Round(y0))
		if steep {
			plot(iy, ix, 1, max(iz0, iz1))
		} else {
			plot(ix, iy, 1, max(iz0, iz1))
		}
		return
	}
	grad := (y1 - y0) / dx
	ix0 := int(math.Round(x0))
	ix1 := int(math.Round(x1))
	invSpan := float32(1.0 / max(1, float64(ix1-ix0)))
	for ix := ix0; ix <= ix1; ix++ {
		t := float32(ix-ix0) * invSpan
		iz := iz0 + (iz1-iz0)*t
		yf := y0 + grad*(float64(ix)-x0)
		iy := int(math.Floor(yf))
		frac := yf - float64(iy)
		if steep {
			plot(iy, ix, 1-frac, iz)
			plot(iy+1, ix, frac, iz)
		} else {
			plot(ix, iy, 1-frac, iz)
			plot(ix, iy+1, frac, iz)
		}
	}
}

func fillSphere3D(fb *m.Framebuffer, zbuf []float32, cx, cy, rad int, iz float32, col m.Color) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 || rad < 0 || len(zbuf) < w*h {
		return
	}
	sr, sg, sb := col.R, col.G, col.B
	r2 := rad * rad
	y0 := max(0, cy-rad)
	y1 := min(h-1, cy+rad)
	x0 := max(0, cx-rad)
	x1 := min(w-1, cx+rad)
	pix := fb.Pix
	for py := y0; py <= y1; py++ {
		dy := py - cy
		dy2 := dy * dy
		row := py * w
		for px := x0; px <= x1; px++ {
			dx := px - cx
			if dx*dx+dy2 > r2 {
				continue
			}
			zi := row + px
			if iz >= zbuf[zi] {
				zbuf[zi] = iz
				off := zi * 4
				pix[off+0], pix[off+1], pix[off+2], pix[off+3] = sr, sg, sb, 255
			}
		}
	}
}

func drawCrystalOrbits(fb *m.Framebuffer, zbuf []float32, yaw, pitch, zoom, t float64, dark bool) {
	w, h := fb.Width, fb.Height
	cx, cy := float64(w)*0.5, float64(h)*0.5
	scale := float64(min(w, h)) * 0.42 * zoom
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	cosP, sinP := math.Cos(pitch), math.Sin(pitch)

	project := func(ox, oy, oz float64) (sx, sy float64, iz float32) {
		rx := ox*cosY - oz*sinY
		rz := ox*sinY + oz*cosY
		ry := oy*cosP - rz*sinP
		rz2 := oy*sinP + rz*cosP
		dist := max(0.4, 3.4+rz2)
		inv := 2.6 / dist
		return cx + rx*scale*inv, cy + ry*scale*inv, float32(1.0 / dist)
	}

	for ring := range 3 {
		tilt := float64(ring)*1.05 + 0.35
		hue := math.Mod(185+float64(ring)*65+t*30, 360)
		sa := t*(1.4+float64(ring)*0.45) + float64(ring)*2.1
		rad := 1.48 + float64(ring)*0.16
		sinA := math.Sin(sa) * rad
		sx, sy, iz := project(math.Cos(sa)*rad, sinA*math.Sin(tilt), sinA*math.Cos(tilt))
		sphRad := max(2, min(w, h)/130)
		fillSphere3D(fb, zbuf, int(math.Round(sx)), int(math.Round(sy)), sphRad, iz, m.OKLCH(0.88, 0.17, hue))
	}

	for ring := range 3 {
		tilt := float64(ring)*1.05 + 0.35
		sinT, cosT := math.Sin(tilt), math.Cos(tilt)
		hue := math.Mod(185+float64(ring)*65+t*30, 360)
		col := m.OKLCHA(0.78, 0.16, hue, 0.65)
		if !dark {
			col = m.OKLCHA(0.45, 0.16, hue, 0.65)
		}
		const steps = 48
		rad := 1.48 + float64(ring)*0.16
		var prevX, prevY float64
		var prevIZ float32
		for i := 0; i <= steps; i++ {
			a := float64(i) * 2 * math.Pi / steps
			sinA := math.Sin(a) * rad
			sx, sy, iz := project(math.Cos(a)*rad, sinA*sinT, sinA*cosT)
			if i > 0 {
				drawLineAA3D(fb, zbuf, prevX, prevY, prevIZ, sx, sy, iz, 0, col)
			}
			prevX, prevY, prevIZ = sx, sy, iz
		}
	}
}

type plasmaColScratch struct {
	sinX  []float32
	nx2   []float32
	dx0   []float32
	dx1   []float32
	idxXY []int
}

func (s *plasmaColScratch) ensure(w int) {
	if cap(s.sinX) < w {
		s.sinX = make([]float32, w)
		s.nx2 = make([]float32, w)
		s.dx0 = make([]float32, w)
		s.dx1 = make([]float32, w)
		s.idxXY = make([]int, w)
	} else {
		s.sinX = s.sinX[:w]
		s.nx2 = s.nx2[:w]
		s.dx0 = s.dx0[:w]
		s.dx1 = s.dx1[:w]
		s.idxXY = s.idxXY[:w]
	}
}

func drawPlasmaScene(fb *m.Framebuffer, scratch *plasmaColScratch, t, zoom float64) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	scratch.ensure(w)
	sinX := scratch.sinX
	nx2 := scratch.nx2
	dx0 := scratch.dx0
	dx1 := scratch.dx1
	idxXY := scratch.idxXY

	pix := fb.Pix
	scale := 4.2 / max(0.3, zoom)
	ox0, oy0 := 0.5+0.28*fastCos(t*0.9), 0.5+0.24*fastSin(t*1.1)
	ox1, oy1 := 0.5+0.30*fastSin(t*0.7+1.8), 0.5+0.26*fastCos(t*0.85+0.6)
	invW := 1.0 / float64(max(1, w-1))
	invH := 1.0 / float64(max(1, h-1))

	const trigScale = float64(trigN) / (2 * math.Pi)
	for x := range w {
		fx := float64(x) * invW
		nx := (fx - 0.5) * scale * 1.4
		sinX[x] = sinLUT[int((nx*1.6+t*1.3)*trigScale)&(trigN-1)]
		idxXY[x] = int(nx * 1.2 * trigScale)
		nx2[x] = float32(nx * nx)
		d0x := fx - ox0
		d1x := fx - ox1
		dx0[x] = float32(d0x * d0x)
		dx1[x] = float32(d1x * d1x)
	}

	const r2ToIdx = float32(sqrtLUTSize-1) / float32(sqrtMaxR2)
	const glowToIdx = float32(glowLUTSize-1) / float32(glowMaxD)
	const hueScale = float32(lutHues) / 360.0
	tRadIdx := int(t * 1.9 * trigScale)
	tXYPhase := t * 0.8 * trigScale
	hueShift := float32(200.0+t*36.0+720.0) * hueScale
	vHueMul := float32(46.0) * hueScale
	gHueMul := float32(65.0) * hueScale
	bandMax := float32(lutBands - 1)

	parallelRows(h, 48, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			fy := float64(y) * invH
			ny := (fy - 0.5) * scale
			ny2 := float32(ny * ny)
			cy := sinLUT[(int((ny*1.9-t*1.1)*trigScale)+trigN/4)&(trigN-1)]
			xyY := int(ny*1.2*trigScale + tXYPhase)
			dy0 := float32((fy - oy0) * (fy - oy0))
			dy1 := float32((fy - oy1) * (fy - oy1))
			row := y * w * 4
			rowPix := pix[row : row+w*4]

			for x := range w {
				r2i := int((nx2[x] + ny2) * r2ToIdx)
				if r2i >= sqrtLUTSize {
					r2i = sqrtLUTSize - 1
				}
				radCos := sinLUT[(int(sqrtTrigLUT[r2i])-tRadIdx+trigN/4)&(trigN-1)]
				v := sinX[x] + cy + sinLUT[(idxXY[x]+xyY)&(trigN-1)] + radCos

				g0i := int((dx0[x] + dy0) * glowToIdx)
				if g0i >= glowLUTSize {
					g0i = glowLUTSize - 1
				}
				g1i := int((dx1[x] + dy1) * glowToIdx)
				if g1i >= glowLUTSize {
					g1i = glowLUTSize - 1
				}
				glow := glowLUT[g0i] + glowLUT[g1i]

				norm := (v+4.0)*0.125 + glow*0.42
				if norm < 0 {
					norm = 0
				} else if norm > 1 {
					norm = 1
				}
				li := int(norm * bandMax)
				hi := int(hueShift+v*vHueMul+glow*gHueMul) % lutHues
				if hi < 0 {
					hi += lutHues
				}
				rgb := plasmaLUT[li][hi]
				off := x * 4
				rowPix[off+0] = rgb[0]
				rowPix[off+1] = rgb[1]
				rowPix[off+2] = rgb[2]
				rowPix[off+3] = 255
			}
		}
	})
}

func drawJuliaScene(fb *m.Framebuffer, zxScratch *[]float32, t, zoom float64) {
	w, h := fb.Width, fb.Height
	if w <= 0 || h <= 0 {
		return
	}
	var zx0 []float32
	if cap(*zxScratch) < w {
		zx0 = make([]float32, w)
		*zxScratch = zx0
	} else {
		zx0 = (*zxScratch)[:w]
	}

	cr := float32(0.7885 * fastCos(t*0.42))
	ci := float32(0.7885 * fastSin(t*0.42))
	span := float32(1.55 / max(0.35, zoom))
	aspect := float32(w) / float32(max(1, h))
	const maxIter = 32
	pix := fb.Pix
	invW := float32(2.0) / float32(max(1, w-1))
	invH := float32(2.0) / float32(max(1, h-1))
	tShift := int(t * 22)
	spanX := span * aspect
	for x := range w {
		zx0[x] = (float32(x)*invW - 1) * spanX
	}

	parallelRows(h, 32, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			zy0 := (float32(y)*invH - 1) * span
			row := y * w * 4
			rowPix := pix[row : row+w*4]
			for x := range w {
				zx := zx0[x]
				zy := zy0
				zx2 := zx * zx
				zy2 := zy * zy
				ox, oy := zx, zy
				period, check := 0, 4
				iter := 0
				for iter < maxIter && zx2+zy2 <= 4.0 {
					zy = 2*zx*zy + ci
					zx = zx2 - zy2 + cr
					iter++
					dx := zx - ox
					dy := zy - oy
					if dx*dx+dy*dy < 1e-9 {
						iter = maxIter
						break
					}
					period++
					if period >= check {
						ox, oy = zx, zy
						period = 0
						check <<= 1
					}
					zx2 = zx * zx
					zy2 = zy * zy
				}
				off := x * 4
				if iter == maxIter {
					rowPix[off+0], rowPix[off+1], rowPix[off+2], rowPix[off+3] = 10, 12, 20, 255
					continue
				}
				rgb := juliaLUT[(iter*8+tShift)&255]
				rowPix[off+0], rowPix[off+1], rowPix[off+2], rowPix[off+3] = rgb[0], rgb[1], rgb[2], 255
			}
		}
	})
}

type sceneMeshes struct {
	mu      sync.Mutex
	torus   *mesh3D
	crystal *mesh3D
	plasma  plasmaColScratch
	juliaZX []float32
}

type renderReq struct {
	Scene  sceneKind
	Yaw    float64
	Pitch  float64
	Zoom   float64
	Time   float64
	Dark   bool
	TopRGB [3]uint8
	BotRGB [3]uint8
	Meshes *sceneMeshes
}

func drawGalleryFrame(fb *m.Framebuffer, r renderReq) {
	r.Meshes.mu.Lock()
	defer r.Meshes.mu.Unlock()
	switch r.Scene {
	case sceneTorus:
		r.Meshes.torus.render(fb, r.Yaw, r.Pitch, r.Zoom, r.Dark, false, true, r.Time, r.TopRGB, r.BotRGB)
	case sceneCrystal:
		r.Meshes.crystal.render(fb, r.Yaw, r.Pitch, r.Zoom, r.Dark, true, false, r.Time, r.TopRGB, r.BotRGB)
		drawCrystalOrbits(fb, r.Meshes.crystal.zbuf, r.Yaw, r.Pitch, r.Zoom, r.Time, r.Dark)
	case scenePlasma:
		drawPlasmaScene(fb, &r.Meshes.plasma, r.Time, r.Zoom)
	case sceneJulia:
		drawJuliaScene(fb, &r.Meshes.juliaZX, r.Time, r.Zoom)
	}
}

func ternary[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

type galleryViewportProps struct {
	Active   bool
	Scene    sceneKind
	Mode     m.GraphicsMode
	Zoom     float64
	Speed    float64
	Paused   bool
	Dark     bool
	TopRGB   [3]uint8
	BotRGB   [3]uint8
	OnWheelZ func(float64)
}

// galleryViewport isolates 60fps shader/mesh updates to the Pixels leaf.
// Phong Torus stays stationary at rest, tracks mouse drag in camera space, and bounces back
// to center via an underdamped harmonic spring on release; Plasma & Julia omit drag handlers
// completely so mouse movement/clicks never stall or interrupt shader animation.
var galleryViewport = m.Component(func(c *m.Ctx, p galleryViewportProps) m.Node {
	focus := m.UseFocus(c, m.FocusOpts{ID: "gallery-viewport"})
	prevActive := m.UseRef(c, false)
	m.UseLayoutEffect(c, func() m.Cleanup {
		if p.Active && !prevActive.Current {
			focus.Focus()
		}
		prevActive.Current = p.Active
		return nil
	}, p.Active)

	// Crystal & animated shader state
	crystalYaw, setCrystalYaw := m.UseState(c, 0.55)
	crystalPitch, setCrystalPitch := m.UseState(c, 0.48)
	elapsed, setElapsed := m.UseState(c, 0.0)

	// Elastic spring-back Torus state (stationary at rest, zero idle CPU)
	torusOff, setTorusOff := m.UseState(c, [2]float64{0, 0})
	torusDragging, setTorusDragging := m.UseState(c, false)
	torusBouncing, setTorusBouncing := m.UseState(c, false)
	torusSprings := m.UseRef(c, [2]m.Spring{
		m.NewSpring(0, torusBounceCfg),
		m.NewSpring(0, torusBounceCfg),
	})

	crystalDragging, setCrystalDragging := m.UseState(c, false)
	dragPrev := m.UseRef(c, [2]int{-1, -1})
	meshes := m.UseMemo(c, func() *sceneMeshes {
		return &sceneMeshes{torus: newTorusMesh(), crystal: newCrystalMesh()}
	}, m.OnMount)

	// Clean up active drag state if the user switches tabs or scenes mid-drag.
	m.UseLayoutEffect(c, func() m.Cleanup {
		if (!p.Active || p.Scene != sceneTorus) && torusDragging {
			dragPrev.Current = [2]int{-1, -1}
			setTorusDragging(false)
			torusSprings.Current[0].Target = 0
			torusSprings.Current[1].Target = 0
			setTorusBouncing(true)
		}
		if (!p.Active || p.Scene != sceneCrystal) && crystalDragging {
			dragPrev.Current = [2]int{-1, -1}
			setCrystalDragging(false)
		}
		return nil
	}, p.Active, p.Scene, torusDragging, torusBouncing, crystalDragging)

	// Animated scenes (Crystal, Plasma, Julia) advance only when active and unpaused.
	animRunning := p.Active && !p.Paused && (p.Scene == sceneCrystal || p.Scene == scenePlasma || p.Scene == sceneJulia)
	m.UseFrame(c, animRunning, func(dt time.Duration) {
		sec := min(0.05, dt.Seconds()) * p.Speed
		if p.Scene == sceneCrystal && !crystalDragging {
			setCrystalYaw(crystalYaw + sec*0.85)
		}
		setElapsed(elapsed + sec)
	})

	// Underdamped spring-back for Phong Torus after mouse release; parks at 0% CPU once settled.
	m.UseFrame(c, p.Active && p.Scene == sceneTorus && !torusDragging && torusBouncing, func(dt time.Duration) {
		ny, restY := torusSprings.Current[0].Step(dt)
		np, restP := torusSprings.Current[1].Step(dt)
		if restY && restP {
			setTorusOff([2]float64{0, 0})
			setTorusBouncing(false)
			return
		}
		setTorusOff([2]float64{ny, np})
	})

	yaw, pitch, sceneTime := crystalYaw, crystalPitch, elapsed
	if p.Scene == sceneTorus {
		yaw = torusOff[0]
		pitch = torusRestPitch + torusOff[1]
		sceneTime = 0
	}

	req := renderReq{
		Scene:  p.Scene,
		Yaw:    yaw,
		Pitch:  pitch,
		Zoom:   p.Zoom,
		Time:   sceneTime,
		Dark:   p.Dark,
		TopRGB: p.TopRGB,
		BotRGB: p.BotRGB,
		Meshes: meshes,
	}

	isDraggable3D := p.Scene == sceneTorus || p.Scene == sceneCrystal
	st := m.NewStyle().W(m.Pct(100)).H(m.Pct(100))
	var onDown, onMove, onUp func(*m.MouseEvent)

	if isDraggable3D {
		if torusDragging || crystalDragging {
			st = st.CursorShape(m.MouseShapeGrabbing)
		} else {
			st = st.CursorShape(m.MouseShapeGrab)
		}
		onDown = func(ev *m.MouseEvent) {
			if ev.Button != m.MouseLeft {
				return
			}
			dragPrev.Current = [2]int{ev.X, ev.Y}
			if p.Scene == sceneTorus {
				torusSprings.Current[0].Velocity = 0
				torusSprings.Current[1].Velocity = 0
				setTorusDragging(true)
				setTorusBouncing(false)
			} else {
				setCrystalDragging(true)
			}
		}
		onMove = func(ev *m.MouseEvent) {
			if ev.Action != m.MouseDrag || dragPrev.Current[0] < 0 {
				return
			}
			dx := float64(ev.X - dragPrev.Current[0])
			dy := float64(ev.Y - dragPrev.Current[1])
			dragPrev.Current = [2]int{ev.X, ev.Y}
			if p.Scene == sceneTorus {
				ny := max(-1.45, min(1.45, torusOff[0]+dx*0.055))
				np := max(-1.35, min(1.35, torusOff[1]+dy*0.10))
				torusSprings.Current[0].Value = ny
				torusSprings.Current[0].Target = 0
				torusSprings.Current[0].Velocity = 0
				torusSprings.Current[1].Value = np
				torusSprings.Current[1].Target = 0
				torusSprings.Current[1].Velocity = 0
				setTorusOff([2]float64{ny, np})
			} else {
				setCrystalYaw(crystalYaw + dx*0.08)
				setCrystalPitch(max(-1.4, min(1.4, crystalPitch+dy*0.08)))
			}
		}
		onUp = func(ev *m.MouseEvent) {
			if ev.Button != m.MouseLeft && ev.Button != m.MouseNone {
				return
			}
			dragPrev.Current = [2]int{-1, -1}
			if p.Scene == sceneTorus {
				setTorusDragging(false)
				if math.Abs(torusSprings.Current[0].Value) > torusBounceCfg.Precision ||
					math.Abs(torusSprings.Current[1].Value) > torusBounceCfg.Precision {
					torusSprings.Current[0].Target = 0
					torusSprings.Current[1].Target = 0
					setTorusBouncing(true)
				} else {
					setTorusOff([2]float64{0, 0})
				}
			} else {
				setCrystalDragging(false)
			}
		}
	}

	return m.Pixels(p.Mode, req, m.Props{
		ID:          focus.ID,
		Focusable:   true,
		Style:       st,
		OnMouseDown: onDown,
		OnMouseMove: onMove,
		OnMouseUp:   onUp,
		OnWheel: func(ev *m.MouseEvent) {
			switch ev.Action {
			case m.MouseWheelUp:
				p.OnWheelZ(0.15)
			case m.MouseWheelDown:
				p.OnWheelZ(-0.15)
			}
		},
	}, drawGalleryFrame)
})

type settingsDockProps struct {
	Open          bool
	OnToggle      func()
	Scene         sceneKind
	SetScene      func(sceneKind)
	BlitterIdx    int
	SetBlitter    func(int)
	Speed         float64
	SetSpeed      func(float64)
	TargetZoom    float64
	SetTargetZoom func(float64)
	Paused        bool
	SetPaused     func(bool)
	Glass         bool
	Role          m.ColorRole
	Bounds        m.Rect
	Win           m.Rect
}

var settingsDock = m.Component(func(c *m.Ctx, p settingsDockProps) m.Node {
	th := m.UseTheme(c)
	tabHovered, setTabHovered := m.UseState(c, false)
	hdrHovered, setHdrHovered := m.UseState(c, false)

	area := p.Bounds
	if area.W <= 0 || area.H <= 0 {
		area = m.Rect{X: 2, Y: 11, W: max(40, p.Win.W-4), H: max(12, p.Win.H-12)}
	}
	if area.W < 20 || area.H < 4 {
		return nil
	}

	accent := th.RoleColor(p.Role)
	if p.Role == m.RoleDefault {
		accent = th.Primary
	}
	bottomEdge := area.Y + area.H
	rightEdge := area.X + area.W - 2

	if !p.Open {
		const tabW = 16
		const tabH = 2
		x := max(area.X+1, rightEdge-tabW)
		y := max(area.Y, bottomEdge-tabH)
		lblFG := th.FG
		if tabHovered {
			lblFG = th.FGHighlight
		}
		return m.Portal(m.PortalProps{ZIndex: 80},
			m.Box(m.Props{
				Style: m.NewStyle().Absolute().LeftOffset(x).TopOffset(y).W(m.Cells(tabW)).H(m.Cells(tabH)).Clip(),
			},
				m.Surface(m.SurfaceProps{
					ID:        "btn-gallery-settings",
					Elevation: 3,
					Hover:     1,
					Hovered:   tabHovered,
					Opaque:    !p.Glass,
					Glass:     p.Glass,
					Rounded:   m.RadiusLG,
					Role:      p.Role,
					Style: m.NewStyle().W(m.Pct(100)).H(m.Cells(tabH + 1)).Shrink(0).Row().
						Justify(m.JustifyCenter).Align(m.AlignCenter).GapAll(1).
						CursorShape(m.MouseShapePointer),
					OnMouseEnter: func(*m.MouseEvent) { setTabHovered(true) },
					OnMouseLeave: func(*m.MouseEvent) { setTabHovered(false) },
					OnClick: func(ev *m.MouseEvent) {
						ev.StopPropagation()
						setTabHovered(false)
						p.OnToggle()
					},
				},
					m.Text("▲", m.NewStyle().Bold().FGColor(accent).WrapMode(m.WrapNone).Shrink(0)),
					m.Text("Settings", m.NewStyle().Bold().FGColor(lblFG).WrapMode(m.WrapNone).Shrink(0)),
				).Key("gallery-tab-collapsed"),
			),
		)
	}

	panelW := min(42, max(36, area.W-4))
	compact := area.H < 13
	bodyGap := 1
	bottomPad := 1
	if compact {
		bodyGap = 0
		bottomPad = 0
	}
	// 1 top lip + 1 header + 1 divider + 4 control rows + 3 gaps + bottom breathing room.
	panelH := 7 + 3*bodyGap + bottomPad
	if panelH > area.H {
		panelH = area.H
	}
	x := max(area.X+1, rightEdge-panelW)
	y := max(area.Y, bottomEdge-panelH)

	isRain := p.Scene == sceneRain
	labelSt := m.NewStyle().W(m.Cells(7)).FGColor(th.FGSecondary).WrapMode(m.WrapNone).Shrink(0)
	dimLabelSt := m.NewStyle().W(m.Cells(7)).FGColor(th.FGSecondary).Dim().WrapMode(m.WrapNone).Shrink(0)

	var paramLabel, paramVal, hintText string
	var paramSlider, actionBtn m.Node
	if p.Scene == sceneTorus {
		paramLabel = "Zoom"
		paramVal = fmt.Sprintf("%.2f×", p.TargetZoom)
		hintText = "Drag · Scroll"
		paramSlider = m.Slider(m.SliderProps{
			ID:       "sl-gallery-zoom",
			Min:      0.45,
			Max:      2.4,
			Step:     0.05,
			Value:    &p.TargetZoom,
			Role:     p.Role,
			Style:    m.NewStyle().Flex(1),
			OnChange: p.SetTargetZoom,
		}).Key("gallery-zoom")
		actionBtn = m.Button(m.ButtonProps{
			ID:       "btn-gallery-reset",
			Label:    "Reset",
			Variant:  m.ButtonRaised,
			Rounded:  m.RadiusPill,
			Role:     p.Role,
			Compact:  true,
			Disabled: math.Abs(p.TargetZoom-1.0) < 0.01,
			OnClick:  func() { p.SetTargetZoom(1.0) },
		}).Key("gallery-reset")
	} else {
		paramLabel = "Speed"
		paramVal = fmt.Sprintf("%.1f×", p.Speed)
		hintText = ternary(isRain, "Click to burst", "[ / ] scenes")
		paramSlider = m.Slider(m.SliderProps{
			ID:       "sl-gallery-speed",
			Min:      0.2,
			Max:      2.5,
			Step:     0.1,
			Value:    &p.Speed,
			Disabled: isRain,
			Role:     p.Role,
			Style:    m.NewStyle().Flex(1),
			OnChange: p.SetSpeed,
		}).Key("gallery-speed")
		actionBtn = m.Button(m.ButtonProps{
			ID:      "btn-gallery-pause",
			Label:   ternary(p.Paused, "Resume", "Pause"),
			Variant: m.ButtonSolid,
			Rounded: m.RadiusPill,
			Role:    p.Role,
			Compact: true,
			OnClick: func() { p.SetPaused(!p.Paused) },
		}).Key("gallery-pause")
	}

	valSt := m.NewStyle().W(m.Cells(5)).AlignText(m.TextRight).Bold().FGColor(accent).WrapMode(m.WrapNone).Shrink(0)
	blitterLbl := labelSt
	paramLbl := labelSt
	if isRain {
		blitterLbl = dimLabelSt
		paramLbl = dimLabelSt
		valSt = m.NewStyle().W(m.Cells(5)).AlignText(m.TextRight).FGColor(th.FGSecondary).Dim().WrapMode(m.WrapNone).Shrink(0)
	}

	hdrChevron := m.NewStyle().Bold().FGColor(th.FGSecondary).WrapMode(m.WrapNone).Shrink(0)
	if hdrHovered {
		hdrChevron = m.NewStyle().Bold().FGColor(accent).WrapMode(m.WrapNone).Shrink(0)
	}

	header := m.Box(m.Props{
		ID: "btn-gallery-settings-close",
		Style: m.NewStyle().W(m.Pct(100)).H(m.Cells(1)).Shrink(0).Row().
			Justify(m.JustifySpaceBetween).Align(m.AlignCenter).
			CursorShape(m.MouseShapePointer),
		OnMouseEnter: func(*m.MouseEvent) { setHdrHovered(true) },
		OnMouseLeave: func(*m.MouseEvent) { setHdrHovered(false) },
		OnClick: func(ev *m.MouseEvent) {
			ev.StopPropagation()
			setHdrHovered(false)
			p.OnToggle()
		},
	},
		m.Text("Settings", m.NewStyle().Bold().FGColor(th.FGHighlight).WrapMode(m.WrapNone)),
		m.Text("▼", hdrChevron),
	)

	rowStyle := m.NewStyle().W(m.Pct(100)).H(m.Cells(1)).Shrink(0).Align(m.AlignCenter)
	sceneRow := m.Row(m.Props{Style: rowStyle.GapAll(1)},
		m.Text("Scene", labelSt),
		m.Select(m.SelectProps[sceneKind]{
			ID:       "sel-scene",
			Compact:  true,
			Role:     p.Role,
			Style:    m.NewStyle().Flex(1),
			Options:  sceneChoices,
			Value:    &p.Scene,
			OnChange: p.SetScene,
		}),
	)

	blitterRow := m.Row(m.Props{Style: rowStyle.GapAll(1)},
		m.Text("Blitter", blitterLbl),
		m.Select(m.SelectProps[int]{
			ID:       "sel-blitter",
			Compact:  true,
			Disabled: isRain,
			Role:     p.Role,
			Style:    m.NewStyle().Flex(1),
			Options:  blitterChoices,
			Value:    &p.BlitterIdx,
			OnChange: p.SetBlitter,
		}),
	)

	paramRow := m.Row(m.Props{Style: rowStyle.GapAll(1)},
		m.Text(paramLabel, paramLbl),
		paramSlider,
		m.Text(paramVal, valSt),
	)

	footerRow := m.Row(m.Props{Style: rowStyle.GapAll(1)},
		m.Text(hintText, m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone).WrapMode(m.WrapTruncate)),
		m.Spacer(),
		actionBtn,
	)

	body := m.Col(m.Props{
		Style: m.NewStyle().W(m.Pct(100)).GapAll(bodyGap),
	}, sceneRow, blitterRow, paramRow, footerRow)

	return m.Portal(m.PortalProps{ZIndex: 80},
		m.Box(m.Props{
			Style: m.NewStyle().Absolute().LeftOffset(x).TopOffset(y).W(m.Cells(panelW)).H(m.Cells(panelH)).Clip(),
		},
			m.Surface(m.SurfaceProps{
				ID:        "gallery-settings-sheet",
				Elevation: 3,
				Opaque:    !p.Glass,
				Glass:     p.Glass,
				Rounded:   m.RadiusLG,
				Role:      p.Role,
				Style:     m.NewStyle().W(m.Pct(100)).H(m.Cells(panelH + 2)).Shrink(0).Col().Pad(m.XY(2, 0)).GapAll(0),
			},
				header,
				m.Divider(),
				body,
			).Key("gallery-tab-expanded"),
		),
	)
})

type galleryTabProps struct {
	active bool
	role   m.ColorRole
	glass  bool
}

var galleryTab = m.Component(func(c *m.Ctx, p galleryTabProps) m.Node {
	th := m.UseTheme(c)
	win := m.UseWindowSize(c)
	ref, bounds := m.UseMeasure(c)

	scene, setScene := m.UseState(c, sceneTorus)
	blitterIdx, setBlitterIdx := m.UseState(c, 0)
	paused, setPaused := m.UseState(c, false)
	settingsOpen, setSettingsOpen := m.UseState(c, false)
	speed, setSpeed := m.UseState(c, 1.0)
	targetZoom, setTargetZoom := m.UseState(c, 1.0)

	zoom := m.UseSpring(c, targetZoom, m.SpringBouncy)

	m.UseCommands(c,
		m.CommandItem{ID: "gallery-next-scene", Title: "Next Scene", Keys: []string{"]"}, Disabled: !p.active, Action: func() {
			setScene(sceneKind((int(scene) + 1) % len(sceneChoices)))
		}},
		m.CommandItem{ID: "gallery-prev-scene", Title: "Previous Scene", Keys: []string{"["}, Disabled: !p.active, Action: func() {
			setScene(sceneKind((int(scene) + len(sceneChoices) - 1) % len(sceneChoices)))
		}},
		m.CommandItem{ID: "gallery-blitter", Title: "Cycle Blitter", Keys: []string{"b"}, Disabled: !p.active || scene == sceneRain, Action: func() {
			setBlitterIdx((blitterIdx + 1) % len(blitters))
		}},
		m.CommandItem{ID: "gallery-settings", Title: "Toggle Settings", Keys: []string{"h"}, Disabled: !p.active, Action: func() {
			setSettingsOpen(!settingsOpen)
		}},
		m.CommandItem{ID: "gallery-pause", Title: "Pause / Resume Scene", Keys: []string{"space"}, Disabled: !p.active || scene == sceneTorus, Action: func() {
			setPaused(!paused)
		}},
		m.CommandItem{ID: "gallery-zin", Title: "Zoom In", Keys: []string{"+", "="}, Shortcut: "+", Disabled: !p.active || scene == sceneRain, Action: func() {
			setTargetZoom(min(2.4, targetZoom+0.2))
		}},
		m.CommandItem{ID: "gallery-zout", Title: "Zoom Out", Keys: []string{"-"}, Disabled: !p.active || scene == sceneRain, Action: func() {
			setTargetZoom(max(0.45, targetZoom-0.2))
		}},
	)

	rainPal := m.UseMemo(c, func() rainPalette {
		return makeRainPalette(th, p.role)
	}, th.Mode, th.BG, th.RoleColor(p.role))
	rainData := m.UseMemo(c, func() *rainField {
		if bounds.W <= 0 || bounds.H <= 0 {
			return nil
		}
		return newRainField(bounds.W, bounds.H)
	}, bounds.W, bounds.H)

	topRGB, botRGB := themeBackdropStops(th)

	var stage m.Node
	if scene == sceneRain {
		if rainData != nil {
			stage = rainCanvas(rainCanvasProps{
				field:   rainData,
				palette: &rainPal,
				running: p.active && !paused,
				onPause: func() { setPaused(!paused) },
			})
		}
	} else {
		stage = galleryViewport(galleryViewportProps{
			Active: p.active,
			Scene:  scene,
			Mode:   blitters[blitterIdx].Mode,
			Zoom:   zoom,
			Speed:  speed,
			Paused: paused,
			Dark:   th.Mode == m.ModeDark,
			TopRGB: topRGB,
			BotRGB: botRGB,
			OnWheelZ: func(delta float64) {
				setTargetZoom(max(0.45, min(2.4, targetZoom+delta)))
			},
		})
	}

	var dockNode m.Node
	if p.active {
		dockNode = settingsDock(settingsDockProps{
			Open:          settingsOpen,
			OnToggle:      func() { setSettingsOpen(!settingsOpen) },
			Scene:         scene,
			SetScene:      setScene,
			BlitterIdx:    blitterIdx,
			SetBlitter:    setBlitterIdx,
			Speed:         speed,
			SetSpeed:      setSpeed,
			TargetZoom:    targetZoom,
			SetTargetZoom: setTargetZoom,
			Paused:        paused,
			SetPaused:     setPaused,
			Glass:         p.glass,
			Role:          p.role,
			Bounds:        bounds,
			Win:           win,
		})
	}

	stageBG := m.RGB(topRGB[0], topRGB[1], topRGB[2])
	if scene == sceneRain {
		stageBG = rainPal.canvas
	}
	return m.Box(m.Props{
		Ref:   ref,
		Style: m.NewStyle().W(m.Pct(100)).H(m.Pct(100)).Clip().BGColor(stageBG),
	}, stage, dockNode)
})

func roleTile(label string, role m.ColorRole, glass bool) m.Node {
	return m.Surface(m.SurfaceProps{
		Elevation: 1,
		Tinted:    true,
		Glass:     glass,
		Rounded:   m.RadiusSM,
		Role:      role,
		Style:     m.NewStyle().W(m.Pct(100)).H(m.Cells(3)).Justify(m.JustifyCenter).Align(m.AlignCenter),
	}, m.Text(label, m.NewStyle().Bold().WrapMode(m.WrapNone)))
}

var (
	studioDark  = m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, Background: seeds[0].Dark, Primary: m.OKLCH(0.72, 0.17, 152)})
	studioLight = m.BuildTheme(m.ThemeOpts{Mode: m.ModeLight, Background: seeds[0].Light, Primary: m.OKLCH(0.72, 0.17, 152)})
)

var studioBody = m.View(func(c *m.Ctx) m.Node {
	app := m.UseApp(c)
	th, updateTheme := m.UseThemeControls(c)
	win := m.UseWindowSize(c)
	toast := m.UseToast(c)

	seedIdx, setSeedIdx := m.UseState(c, 0)
	activeTab, setActiveTab := m.UseState(c, "controls")
	glass, setGlass := m.UseState(c, false)
	convex, setConvex := m.UseState(c, false)
	shadow, setShadow := m.UseState(c, true)
	syncWin, setSyncWin := m.UseState(c, true)
	role, setRole := m.UseState(c, m.RolePrimary)
	load, setLoad := m.UseState(c, 0.65)
	smoothLoad := m.UseSpring(c, load, m.SpringSnappy)
	sampleInput, setSampleInput := m.UseState(c, "Hello, Matrix")
	codeText, setCodeText := m.UseState(c, sampleSnippet)
	deck, setDeck := m.UseState(c, defaultDeck)
	showPopover, setShowPopover := m.UseState(c, false)
	showKeys, setShowKeys := m.UseState(c, false)
	showPalette, setShowPalette := m.UseState(c, false)
	pulseBtn, setPulseBtn := m.UseState(c, false)

	applySeed := func(i int, mode m.ThemeMode) {
		i = (i + len(seeds)) % len(seeds)
		setSeedIdx(i)
		bg := seeds[i].Dark
		if mode == m.ModeLight {
			bg = seeds[i].Light
		}
		updateTheme(func(o *m.Override) {
			o.Background = bg
			if mode != th.Mode {
				o.Mode = mode
			}
		})
	}

	shuffleDeck := func() {
		next := slices.Clone(deck)
		first := next[0]
		copy(next, next[1:])
		next[len(next)-1] = first
		setDeck(next)
	}

	modeCmd := m.Command("mode", "Toggle Dark / Light", func() {
		applySeed(seedIdx, th.Mode.Toggle())
	}, "m")
	lightCmd := m.Command("light", "Rotate Light Source", func() {
		updateTheme(func(o *m.Override) { o.Light = m.Some(th.Light.Next()) })
	}, "l")
	shaderCmd := m.Command("shader", "Cycle Render Mode", func() {
		updateTheme(func(o *m.Override) { o.RenderMode = m.Some(th.RenderMode.Next()) })
	}, "p")
	seedCmd := m.Command("seed", "Next Palette Seed", func() { applySeed(seedIdx+1, th.Mode) }, "c")
	glassCmd := m.Command("glass", "Toggle Glass", func() { setGlass(!glass) }, "g")
	orderCmd := m.Command("shuffle", "Reorder Elevation Deck", shuffleDeck, "o")
	paletteCmd := m.Command("palette", "Commands", func() { setShowPalette(true) }, "ctrl+k")
	quitCmd := m.Command("quit", "Quit", app.Quit, "q")

	paletteCommands := []m.CommandItem{
		modeCmd, lightCmd, shaderCmd, seedCmd, glassCmd, orderCmd,
		m.Command("convex", "Toggle Convex Bevel", func() { setConvex(!convex) }, "v"),
		m.Command("shadow", "Toggle Drop Shadow", func() { setShadow(!shadow) }, "s"),
		m.Command("notifications", "Notifications", toast.ToggleCenter, "n"),
		m.Command("tab-controls", "Controls Tab", func() { setActiveTab("controls") }, "1"),
		m.Command("tab-tokens", "Palette & Island Tab", func() { setActiveTab("tokens") }, "2"),
		m.Command("tab-surfaces", "Forms Tab", func() { setActiveTab("surfaces") }, "3"),
		m.Command("tab-gallery", "Gallery Tab", func() { setActiveTab("gallery") }, "4"),
		quitCmd,
	}
	m.UseCommands(c, paletteCmd,
		m.Command("keys", "Shortcuts", func() { setShowKeys(!showKeys) }, "?"),
	)
	m.UseCommands(c, paletteCommands...)

	seedChoices := make([]m.Choice[int], len(seeds))
	for i, s := range seeds {
		seedChoices[i] = m.Choice[int]{Label: s.Name, Value: i}
	}

	keyRow := func(k, desc string) m.Node {
		return m.Row(m.Props{},
			m.Text(k, m.NewStyle().W(m.Cells(8)).Bold().FGColor(th.RoleColor(role)).WrapMode(m.WrapNone).Shrink(0)),
			m.Text(desc, m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone)),
		)
	}
	keysPopover := m.Popover(m.PopoverProps{
		Open:    showKeys,
		OnClose: func() { setShowKeys(false) },
		Content: m.Col(m.Props{},
			m.Text("Shortcuts", m.NewStyle().Bold().WrapMode(m.WrapTruncate)),
			keyRow("M / L", "Theme / Light angle"),
			keyRow("C / P", "Palette / Render mode"),
			keyRow("G / V", "Glass / Convex"),
			keyRow("S / O", "Shadow / Reorder deck"),
			keyRow("1 – 4", "Switch tabs (4 = Gallery)"),
			keyRow("[/] B H", "Scene / Blitter / Settings"),
			keyRow("N", "Notifications"),
			keyRow("Ctrl+K", "Command palette"),
			keyRow("Q", "Quit"),
		),
	}, m.Button(m.ButtonProps{
		ID:      "btn-keys",
		Label:   "?",
		Variant: m.ButtonFlat,
		Rounded: m.RadiusSM,
		OnClick: func() { setShowKeys(!showKeys) },
	}))

	header := m.Row(m.Props{Style: m.NewStyle().W(m.Pct(100)).H(m.Cells(3)).Shrink(0).Align(m.AlignCenter).GapAll(1)},
		m.Text("Neo Studio", m.NewStyle().Bold().Gradient(th.Primary, m.Mix(th.Primary, th.FGHighlight, 0.55)).Shrink(0)),
		m.Text("·", m.NewStyle().FGColor(th.FGSecondary).Shrink(0)),
		m.Text(fmt.Sprintf("%s · %s · %s", seeds[seedIdx].Name, th.Mode, th.Light),
			m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone).WrapMode(m.WrapTruncate)),
		m.Spacer(),
		paletteCmd.Button(m.ButtonProps{Label: "Ctrl+K", Variant: m.ButtonFlat, Rounded: m.RadiusSM}),
		m.ToastTrigger(m.ToastTriggerProps{ID: "btn-notifs"}),
		keysPopover,
	)

	// 5-tile Elevation Deck with FLIP Spring Motion and accurate OKLCH surface readouts.
	elevColor := func(depth int, tinted bool) m.Color {
		accent := th.RoleColor(role)
		if role == m.RoleDefault {
			accent = th.Primary
		}
		if glass {
			var veil m.Color
			switch {
			case depth < 0:
				veil = th.ShadowDark.Alpha(0.45)
			case tinted:
				_, _, _, a := th.GlassBGTinted.ToOKLCH()
				veil = accent.Alpha(a)
			default:
				veil = th.GlassBG
			}
			return veil.BlendOver(th.BG)
		}
		bg := th.BG
		switch {
		case depth < 0:
			bg = m.Mix(th.BGInset, th.ShadowDark, 0.14*float64(-depth))
		case depth > 0:
			bg = m.Mix(bg, th.ShadowLight, 0.10*float64(depth))
		}
		if tinted {
			bg = m.Mix(bg, accent, 0.12)
		}
		return bg
	}
	tiles := make([]m.Node, len(deck))
	const tileH = 4
	for i, spec := range deck {
		depth := spec.Depth
		tinted := depth == 4
		tileL, _, _, _ := elevColor(depth, tinted).ToOKLCH()
		readout := fmt.Sprintf("%+d · L=%.2f", depth, tileL)
		if glass {
			readout = fmt.Sprintf("%+d · Glass %.2f", depth, tileL)
		} else if tinted {
			readout = fmt.Sprintf("%+d · Tint %.2f", depth, tileL)
		}
		detail := m.Text(readout, m.NewStyle().FGColor(th.FGSecondary).WrapMode(m.WrapNone).WrapMode(m.WrapTruncate))
		tile := m.Surface(m.SurfaceProps{
			Elevation: depth,
			Glass:     glass,
			Convex:    convex && depth > 0,
			Shadow:    shadow && depth > 0,
			Rounded:   m.RadiusMD,
			Role:      role,
			Tinted:    tinted,
			Style: m.NewStyle().W(m.Pct(100)).H(m.Pct(100)).Col().
				Justify(m.JustifyCenter).Align(m.AlignCenter),
		},
			m.Text(spec.Name, m.NewStyle().Bold().WrapMode(m.WrapTruncate)),
			detail,
		)
		tiles[i] = m.Motion(m.MotionProps{
			Spring: m.SpringBouncy,
			Style:  m.NewStyle().W(m.Pct(100)).H(m.Pct(100)),
		}, tile).Key("elev-" + spec.ID)
	}
	elevStyle := m.NewStyle().W(m.Pct(100)).Shrink(0).
		Grid(m.AutoFit(m.MinMax(m.Track(m.Cells(12)), m.Fr(1)))).
		GridRows(m.Track(m.Cells(tileH))).GapXY(2, 1)
	elevStyle.GridAutoRows = m.Track(m.Cells(tileH))
	elevDeck := m.Grid(m.Props{Style: elevStyle}, tiles...)

	// Tab 1: Interactive Controls & Theme Surface Controls.
	popoverTrigger := m.Button(m.ButtonProps{
		ID:      "btn-popover",
		Label:   "Popover ▾",
		Variant: m.ButtonRaised,
		Rounded: m.RadiusSM,
		Role:    role,
		OnClick: func() { setShowPopover(!showPopover) },
	})
	popoverNode := m.Popover(m.PopoverProps{
		Open:    showPopover,
		Width:   34,
		OnClose: func() { setShowPopover(false) },
		Content: m.Col(m.Props{Style: m.NewStyle().GapAll(1)},
			m.Text("Anchored Popover", m.NewStyle().Bold().WrapMode(m.WrapTruncate)),
			m.Text("Flips at viewport edges, traps focus, and closes on Escape.",
				m.NewStyle().FGColor(th.FGSecondary)),
			m.Button(m.ButtonProps{
				Label:   "Close",
				Variant: m.ButtonSolid,
				Rounded: m.RadiusSM,
				Role:    role,
				OnClick: func() { setShowPopover(false) },
			}),
		),
	}, popoverTrigger)

	cardGap := 1
	if th.Density == m.DensityCompact {
		cardGap = 0
	}
	ctrlCardStyle := m.NewStyle().W(m.Pct(100)).Pad(m.XY(2, 0)).GapAll(cardGap)

	// Shared responsive 2-column AutoFit grid inside a ScrollView
	tabGridStyle := m.NewStyle().W(m.Pct(100)).
		Grid(m.AutoFit(m.MinMax(m.Track(m.Cells(46)), m.Fr(1)))).
		GapXY(2, 1).Pad(m.XY(1, 1))
	tabGridStyle.MinHeight = m.Clamp(m.Auto(), m.Pct(100), m.Cells(22))
	responsiveTab := func(cards ...m.Node) m.Node {
		return m.ScrollView(m.ScrollViewProps{Style: m.NewStyle().W(m.Pct(100)).Flex(1)},
			m.Grid(m.Props{Style: tabGridStyle}, cards...),
		)
	}

	controlsLeft := m.Card(m.CardProps{
		Title:     "Controls",
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow,
		Rounded:   m.RadiusMD,
		Style:     ctrlCardStyle,
	},
		m.Row(m.Props{Style: m.NewStyle().W(m.Pct(100)).WrapItems().GapXY(2, 0).Align(m.AlignCenter)},
			m.Switch(m.SwitchProps{ID: "sw-glass", Label: "Glass", Checked: &glass, AutoFocus: true, Role: role, OnChange: setGlass}),
			m.Switch(m.SwitchProps{ID: "sw-convex", Label: "Convex", Checked: &convex, Role: role, OnChange: setConvex}),
			m.Switch(m.SwitchProps{ID: "sw-shadow", Label: "Shadow", Checked: &shadow, Role: role, OnChange: setShadow}),
			m.Checkbox(m.CheckboxProps{ID: "cb-osc", Label: "Tab progress", Checked: &syncWin, Role: role, OnChange: setSyncWin}),
		),
		m.Grid(m.Props{
			Style: m.NewStyle().W(m.Pct(100)).Grid(m.Fr(5), m.Fr(2)).GapXY(2, 0),
		},
			m.Col(m.Props{Style: m.NewStyle().W(m.Pct(100)).Justify(m.JustifyCenter).GapAll(1)},
				m.Slider(m.SliderProps{
					ID:        "sl-load",
					Label:     "Load",
					Min:       0,
					Max:       1,
					Step:      0.05,
					Ticks:     5,
					Value:     &load,
					ShowValue: true,
					Role:      role,
					OnChange:  setLoad,
				}),
				m.Progress(m.ProgressProps{
					Value:       smoothLoad,
					Buffer:      min(1, smoothLoad+0.12),
					ShowPercent: true,
					SyncWindow:  syncWin,
					Role:        role,
				}),
			),
			m.RadioGroup(m.RadioGroupProps[m.Density]{
				ID:    "rg-density",
				Value: &th.Density,
				Role:  role,
				OnChange: func(d m.Density) {
					updateTheme(func(o *m.Override) { o.Density = m.Some(d) })
				},
				Options: []m.Choice[m.Density]{
					{Label: "Compact", Value: m.DensityCompact},
					{Label: "Comfy", Value: m.DensityComfortable},
					{Label: "Spacious", Value: m.DensitySpacious},
				},
			}),
		),
		m.Input(m.InputProps{
			ID:          "in-sample",
			Framed:      true,
			Rounded:     m.RadiusSM,
			Value:       &sampleInput,
			Placeholder: "Type anything…",
			Role:        role,
			OnChange:    setSampleInput,
		}),
		m.Row(m.Props{Style: m.NewStyle().WrapItems().GapXY(1, 0).Align(m.AlignCenter)},
			m.Button(m.ButtonProps{ID: "v-solid", Label: "Solid", Variant: m.ButtonSolid, Rounded: m.RadiusSM, Role: role, Pulse: pulseBtn,
				OnClick: func() {
					next := !pulseBtn
					setPulseBtn(next)
					state := "off"
					if next {
						state = "on"
					}
					toast.Push(m.ToastItem{ID: "pulse", Title: "Pulse", Message: state})
				}}),
			m.Button(m.ButtonProps{ID: "v-raised", Label: "Raised", Variant: m.ButtonRaised, Rounded: m.RadiusSM, Convex: convex, Role: role,
				OnClick: func() {
					toast.Success("Sample Success", "Example confirmation toast")
				}}),
			m.Button(m.ButtonProps{ID: "v-flat", Label: "Flat", Variant: m.ButtonFlat, Rounded: m.RadiusSM,
				OnClick: func() {
					toast.Warning("Sample Warning", "Example warning notification with word wrapping")
				}}),
			m.Button(m.ButtonProps{ID: "v-filled", Label: "Filled", Variant: m.ButtonFilled, Rounded: m.RadiusSM,
				OnClick: func() {
					toast.Push(m.ToastItem{
						Title:   "Sample Error",
						Message: "Example multi-line error notification demonstrating word wrapping and expandable details in the notification center.",
						Detail:  "Sample diagnostic line 1\nSample diagnostic line 2 (long text wraps cleanly)\nSample diagnostic line 3 — use Copy below to copy full text",
						Level:   m.ToastError,
					})
				}}),
			popoverNode,
		),
	)

	bgL, bgC, bgH, _ := th.BG.ToOKLCH()
	controlsRight := m.Card(m.CardProps{
		Title:     "Theme",
		Subtitle:  fmt.Sprintf("OKLCH(%.2f, %.3f, %.0f°)", bgL, bgC, bgH),
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow,
		Rounded:   m.RadiusMD,
		Style:     ctrlCardStyle,
	},
		m.Grid(m.Props{
			Style: m.NewStyle().W(m.Pct(100)).Grid(m.Fr(3), m.Fr(2)).GapXY(1, 0),
		},
			m.Select(m.SelectProps[int]{
				ID:         "sel-seed",
				Filterable: true,
				Style:      m.NewStyle().W(m.Pct(100)).Rounded(m.RadiusSM),
				Role:       role,
				Options:    seedChoices,
				Value:      &seedIdx,
				OnChange: func(i int) {
					applySeed(i, th.Mode)
					toast.Push(m.ToastItem{ID: "palette", Title: "Palette", Message: seeds[i].Name, Level: m.ToastSuccess})
				},
			}),
			m.Select(m.SelectProps[m.ColorRole]{
				ID:       "sel-role",
				Style:    m.NewStyle().W(m.Pct(100)).Rounded(m.RadiusSM),
				Role:     role,
				Options:  roleChoices,
				Value:    &role,
				OnChange: setRole,
			}),
		),
		m.Grid(m.Props{
			Style: m.NewStyle().W(m.Pct(100)).Grid(m.AutoFit(m.MinMax(m.Track(m.Cells(14)), m.Fr(1)))).GapXY(1, 1),
		},
			modeCmd.Button(m.ButtonProps{
				VectorIcon: m.IconTheme,
				Label:      th.Mode.String(),
				Variant:    m.ButtonRaised,
				Rounded:    m.RadiusSM,
				Role:       role,
				Style:      m.NewStyle().W(m.Pct(100)),
			}),
			lightCmd.Button(m.ButtonProps{
				Label:   th.Light.String(),
				Variant: m.ButtonRaised,
				Rounded: m.RadiusSM,
				Style:   m.NewStyle().W(m.Pct(100)),
			}),
		),
		m.Grid(m.Props{
			Style: m.NewStyle().W(m.Pct(100)).Grid(m.AutoFit(m.MinMax(m.Track(m.Cells(14)), m.Fr(1)))).GapXY(1, 1),
		},
			shaderCmd.Button(m.ButtonProps{
				Label:   "Render: " + th.RenderMode.String(),
				Variant: m.ButtonFlat,
				Rounded: m.RadiusSM,
				Style:   m.NewStyle().W(m.Pct(100)),
			}),
			orderCmd.Button(m.ButtonProps{
				Label:   "Reorder",
				Variant: m.ButtonSolid,
				Rounded: m.RadiusSM,
				Role:    role,
				Style:   m.NewStyle().W(m.Pct(100)),
			}),
		),
	)

	controlsTab := responsiveTab(controlsLeft, controlsRight)

	// Tab 2: Derived OKLCH Palette + Nested Scoped Theme Island.
	islandMode := th.Mode.Toggle()
	islandSeed := seeds[(seedIdx+1)%len(seeds)]
	islandBG := islandSeed.Dark
	if islandMode == m.ModeLight {
		islandBG = islandSeed.Light
	}
	wideSwatches := win.W >= 112

	tokensCard := m.Card(m.CardProps{
		Title:     "Derived Palette",
		Subtitle:  fmt.Sprintf("%s (%s)", seeds[seedIdx].Name, th.BG.HexString()),
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow,
		Rounded:   m.RadiusMD,
		Style:     m.NewStyle().W(m.Pct(100)).Pad(m.XY(2, 0)).GapAll(0),
	},
		tokenSwatch(th, "BG", th.BG, wideSwatches),
		tokenSwatch(th, "BGInset", th.BGInset, wideSwatches),
		tokenSwatch(th, "BGSecondary", th.BGSecondary, wideSwatches),
		tokenSwatch(th, "ShadowLight", th.ShadowLight, wideSwatches),
		tokenSwatch(th, "ShadowDark", th.ShadowDark, wideSwatches),
		tokenSwatch(th, "FG", th.FG, wideSwatches),
		tokenSwatch(th, "Primary", th.Primary, wideSwatches),
		tokenSwatch(th, "Secondary", th.Secondary, wideSwatches),
		tokenSwatch(th, "Success", th.Success, wideSwatches),
		tokenSwatch(th, "Warning", th.Warning, wideSwatches),
		tokenSwatch(th, "Error", th.Error, wideSwatches),
	)

	islandPanel := m.Box(m.Props{Style: m.NewStyle().W(m.Pct(100))},
		m.ThemeProvider(m.ThemeProviderProps{
			Override: &m.Override{Mode: islandMode, Background: islandBG},
			Style:    m.NewStyle().W(m.Pct(100)).H(m.Pct(100)).Pad(m.All(1)),
		}, scopedIsland(islandProps{role: role, shadow: shadow})),
	)

	tokensTab := responsiveTab(tokensCard, islandPanel)

	// Tab 3: Editor & Disclosures.
	editorCard := m.Card(m.CardProps{
		ID:        "card-editor",
		Title:     "Editor",
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow,
		Rounded:   m.RadiusMD,
		Style:     m.NewStyle().W(m.Pct(100)).Pad(m.XY(2, 0)).GapAll(1),
	},
		m.TextArea(m.TextAreaProps{
			ID:              "studio-code",
			Value:           &codeText,
			Rows:            6,
			ShowLineNumbers: true,
			SoftWrap:        true,
			Role:            role,
			Style:           m.NewStyle().Flex(1),
			OnChange:        setCodeText,
		}),
		m.Row(m.Props{Style: m.NewStyle().Align(m.AlignCenter).Shrink(0)},
			m.LoadingMatrix(m.LoadingMatrixProps{Label: "Loading", Role: role}),
			m.Spacer(),
			m.Text(fmt.Sprintf("%d chars", len(codeText)), m.NewStyle().Bold().FGColor(th.Success).WrapMode(m.WrapNone)),
		),
	)

	disclosureCard := m.Card(m.CardProps{
		ID:        "card-disclosures",
		Title:     "Disclosures",
		Elevation: 2,
		Glass:     glass,
		Shadow:    shadow,
		Rounded:   m.RadiusMD,
		Style:     m.NewStyle().W(m.Pct(100)).Pad(m.XY(2, 0)).GapAll(1),
	},
		m.Accordion(m.AccordionProps{
			ID:       "studio-acc",
			Multiple: true,
			Items: []m.AccordionItem{
				{
					ID:       "acc-roles",
					Title:    "Semantic Surfaces",
					Expanded: true,
					Content: m.Grid(m.Props{
						Style: m.NewStyle().W(m.Pct(100)).
							Grid(m.AutoFit(m.MinMax(m.Track(m.Cells(9)), m.Fr(1)))).
							GapXY(1, 1),
					},
						roleTile("Primary", m.RolePrimary, glass),
						roleTile("Success", m.RoleSuccess, glass),
						roleTile("Warning", m.RoleWarning, glass),
						roleTile("Danger", m.RoleDanger, glass),
					),
				},
				{
					ID:       "acc-skel",
					Title:    "Skeleton Placeholder",
					Expanded: true,
					Content: m.Surface(m.SurfaceProps{
						Skeleton: true,
						Glass:    glass,
						Rounded:  m.RadiusSM,
						Style:    m.NewStyle().W(m.Pct(100)).H(m.Cells(3)),
					}),
				},
			},
		}),
	)

	surfacesTab := responsiveTab(editorCard, disclosureCard)
	galleryPanel := galleryTab(galleryTabProps{
		active: activeTab == "gallery",
		role:   role,
		glass:  glass,
	})

	tabs := m.Tabs(m.TabsProps{
		ID:          "studio-tabs",
		ActiveID:    &activeTab,
		KeepMounted: true,
		Glass:       glass,
		Rounded:     m.RadiusSM,
		Role:        role,
		OnChange:    setActiveTab,
		Style:       m.NewStyle().W(m.Pct(100)).Flex(1),
		Items: []m.TabItem{
			{ID: "controls", Label: "Controls", Content: controlsTab},
			{ID: "tokens", Label: "Palette & Island", Content: tokensTab},
			{ID: "surfaces", Label: "Forms", Content: surfacesTab},
			{ID: "gallery", Label: "Gallery", Content: galleryPanel},
		},
	})

	rootPadY := 1
	if win.H < 38 {
		rootPadY = 0
	}
	return m.Col(m.Props{Style: m.NewStyle().W(m.Pct(100)).H(m.Pct(100)).Pad(m.XY(2, rootPadY)).GapAll(1)},
		m.Window(m.WindowProps{
			Title: fmt.Sprintf("Neo Studio · %s (%s)", seeds[seedIdx].Name, th.Mode),
		}),
		header,
		elevDeck,
		tabs,
		m.CommandPalette(m.CommandPaletteProps{
			ID:       "studio-palette",
			Open:     showPalette,
			Glass:    glass,
			Commands: paletteCommands,
			OnClose:  func() { setShowPalette(false) },
		}),
	)
})

var studio = m.View(func(*m.Ctx) m.Node {
	return m.ToastProvider(m.ToastProviderProps{}, studioBody())
})

func main() {
	if err := m.Run(studio(), m.WithFPS(60), m.WithAutoTheme(studioDark, studioLight)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
