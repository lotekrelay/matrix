package matrix

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// ShaderProps configures a procedural [Shader] surface.
// Sample receives normalized coordinates in [0, 1] and elapsed animation time; a zero Interval draws a static image.
type ShaderProps struct {
	Style    Style                                           // Container layout and appearance overrides.
	Mode     GraphicsMode                                    // Graphics protocol override for pixel rendering.
	Interval time.Duration                                   // Frame step interval; zero renders a static image.
	Sample   func(x, y float64, elapsed time.Duration) Color // Evaluates the color at normalized coordinates (x, y) and elapsed time.
}

// Shader renders a normalized pixel function through the negotiated graphics backend.
func Shader(props ShaderProps) *Element { return shaderComp(props) }

// PlotProps configures an interactive, auto-scaled [Plot] line chart.
// Replace Values on updates; non-finite samples create gaps, and Index controls the cursor position.
type PlotProps struct {
	Values       []float64    // Series samples plotted left to right; NaN and Inf create gaps.
	Color        Color        // Line stroke color (defaults to the theme primary color).
	Fill         Color        // Optional area fill color below the line.
	Mode         GraphicsMode // Graphics protocol override; zero uses automatic protocol selection.
	Index        *int         // Controlled cursor sample index owned by the parent.
	DefaultIndex int          // Initial uncontrolled cursor sample index.
	OnChange     func(int)    // Invoked when the selected sample index changes.
	ID           string       // Focus identifier for the chart.
	AutoFocus    bool         // Focus the chart when mounted.
	Style        Style        // Container layout and appearance overrides.
}

// Plot draws a line chart. Hover previews a sample, click or drag selects it,
// and Left, Right, Home, and End move the cursor when focused.
func Plot(props PlotProps) *Element { return plotComp(props) }

type shaderFrame struct {
	Sample  func(float64, float64, time.Duration) Color
	Elapsed time.Duration
}

var shaderComp = Component(func(c *Ctx, p ShaderProps) Node {
	active := UseTheme(c).Animations && p.Interval > 0 && p.Sample != nil
	tick, advance := UseUpdater(c, 0)
	useAnimationSteps(c, active, p.Interval, advance)
	if !active {
		tick = 0
	}
	data := shaderFrame{p.Sample, time.Duration(tick) * p.Interval}
	return PixelsMode(p.Mode, data, Props{Style: fillStyle(p.Style)}, func(f *Framebuffer, d shaderFrame) {
		if d.Sample == nil {
			return
		}
		dx, dy := 1/float64(max(1, f.Width-1)), 1/float64(max(1, f.Height-1))
		for y := range f.Height {
			for x := range f.Width {
				f.SetPixel(x, y, d.Sample(float64(x)*dx, float64(y)*dy, d.Elapsed))
			}
		}
	})
})

// The series owns its scale and the most recent cell projection. Moving the
// inspector only needs a single sample, even for a very dense series.
type plotSeries struct {
	values []float64
	lo, hi float64
	cols   []plotExtent
	height int
}

type plotExtent struct{ top, bottom int }

func newPlotSeries(values []float64) *plotSeries {
	s := &plotSeries{values: values, lo: math.Inf(1), hi: math.Inf(-1)}
	for _, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			s.lo, s.hi = min(s.lo, v), max(s.hi, v)
		}
	}
	return s
}

func (s *plotSeries) position(i, w, h int) (x, y float64, ok bool) {
	v := s.values[i]
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, 0, false
	}
	x = float64(w-1) * float64(i) / float64(max(1, len(s.values)-1))
	t := .5
	if s.hi > s.lo {
		if math.IsInf(s.hi-s.lo, 1) {
			t = (s.hi*.5 - v*.5) / (s.hi*.5 - s.lo*.5)
		} else {
			t = (s.hi - v) / (s.hi - s.lo)
		}
	}
	return x, float64(h-1) * t, true
}

// Keep the scale in terminal cells even with a native chart. Pick the tick
// positions in cell space, then interpolate the values at those positions.
type plotAxis struct {
	labels        []string
	width, height int
}

func (a plotAxis) row(i int) int {
	return i * (a.height - 1) / (len(a.labels) - 1)
}

// Reserve half a cell above and below the curve so endpoint ticks
// intersect the centers of the labels on every raster backend.
func (a plotAxis) inset(height int) int {
	if a.height == 0 {
		return 0
	}
	return height / (2 * a.height)
}

func (a plotAxis) scale(ink Color) Node {
	labels := make([]Node, len(a.labels))
	st := NewStyle().Absolute().RightOffset(1).H(1).FGColor(ink).NoWrapText()
	for i, label := range a.labels {
		labels[i] = Text(label, st.TopOffset(a.row(i)))
	}
	return Box(Props{Style: NewStyle().W(a.width).HPct(100).Fixed().Clip()}, labels...)
}

func (s *plotSeries) axis(w, h int) plotAxis {
	if w < 48 || h < 5 || !(s.hi > s.lo) {
		return plotAxis{}
	}
	count := min(5, 1+(h-1)/3)
	labels := make([]string, count)
	width := 0
	for i := range labels {
		f := float64(i*(h-1)/(count-1)) / float64(h-1)
		v := (1-f)*s.hi + f*s.lo
		labels[i] = strconv.FormatFloat(v, 'g', 3, 64)
		if i > 0 && labels[i] == labels[i-1] {
			return plotAxis{}
		}
		width = max(width, len(labels[i]))
	}
	if width > w/6 {
		return plotAxis{}
	}
	return plotAxis{labels, width + 1, h}
}

type plotData struct {
	series       *plotSeries
	FG, BG, Fill Color
	axis         plotAxis
}

var plotComp = Component(func(c *Ctx, p PlotProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	index, change := useControlValue(c, p.Index, p.DefaultIndex, p.OnChange)
	hover, preview := UseState(c, -1)
	last := len(p.Values) - 1
	index = min(last, max(0, index))
	series := UseMemo(c, func() *plotSeries { return newPlotSeries(p.Values) }, p.Values)
	style := fillStyle(p.Style)
	ref, bounds := UseMeasure(c)
	inner := bounds.Inset(style.Padding).Inset(style.borderInsetsAt(bounds.W, bounds.H))
	axis := UseMemo(c, func() plotAxis { return series.axis(inner.W, inner.H) }, series, inner.W, inner.H)
	margin := axis.width
	style.FlexDirection = FlexRow
	style.MouseShape = MouseShapeCrosshair
	at := func(ev *MouseEvent) int {
		w := max(1, ev.CurrentTarget.ContentRect().W-margin-1)
		return int(math.Round(float64(last) * float64(min(w, max(0, ev.LocalX-margin))) / float64(w)))
	}
	selectAt := func(ev *MouseEvent) {
		if last < 0 {
			return
		}
		ev.StopPropagation()
		preview(-1)
		change(at(ev))
	}
	keys := func(ev *KeyEvent) {
		if last < 0 {
			return
		}
		switch ev.Key {
		case KeyLeft:
			change(max(0, index-1))
		case KeyRight:
			change(min(last, index+1))
		case KeyHome:
			change(0)
		case KeyEnd:
			change(last)
		default:
			return
		}
		preview(-1)
		ev.StopPropagation()
		ev.PreventDefault()
	}
	fg, bg := p.Color, p.Style.BG
	if !fg.IsSet() {
		fg = th.Primary
	}
	if !bg.IsSet() {
		bg = th.BG
	}
	cursorIndex := index
	if !focus.Focused {
		cursorIndex = -1
	}
	if hover >= 0 && hover <= last {
		cursorIndex = hover
	}
	data := plotData{series, fg, bg, p.Fill, axis}
	props := Props{Ref: ref, Style: style, ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, OnKeyDown: keys, OnClick: selectAt,
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag {
				selectAt(ev)
			} else if last >= 0 && at(ev) != hover {
				preview(at(ev))
			}
		},
		OnMouseLeave: func(*MouseEvent) { preview(-1) },
	}
	layer := Props{Style: NewStyle().WPct(100).HPct(100)}
	var chart Node
	if p.Mode == GraphicsAuto {
		chart = graphic(data, layer)
	} else {
		chart = PixelsMode(p.Mode, data, layer, drawPlot)
	}
	// Keep the cursor separate so native terminals can reuse the chart image.
	cursor := series.cursor(cursorIndex, inner.W-margin, inner.H, axis.inset(inner.H*4), fg, th.BGInset)
	return Box(props, axis.scale(th.FGSecondary),
		Box(Props{Style: NewStyle().Grow(1).Basis(Cells(0)).HPct(100)}, chart, cursor))
})

func (s *plotSeries) cursor(index, w, h, inset int, ink, bg Color) Node {
	if index < 0 || w <= 0 || h <= 0 {
		return nil
	}
	px, py, ok := s.position(index, w*2, h*4-2*inset)
	if !ok {
		return nil
	}
	x, y := int(math.Round(px))/2, (int(math.Round(py))+inset)/4
	st := NewStyle().Absolute().IgnorePointer().H(1).NoWrapText()
	guide := Text(strings.Repeat("│", h), st.LeftOffset(x).W(1).HPct(100).WrapMode(WrapChar).FGColor(ink.Alpha(.58)))
	point := Text("●", st.LeftOffset(x).TopOffset(y).FGColor(ink).BGColor(bg))
	label := " " + strconv.FormatFloat(s.values[index], 'g', 5, 64) + " "
	if len(label) > (w+1)/2 || h < 2 {
		return Fragment(guide, point)
	}
	left := max(0, min(x-len(label)/2, w-len(label)))
	cy := y - 1
	if cy < 0 {
		cy = y + 1
	}
	return Fragment(guide, point, Text(label, st.LeftOffset(left).TopOffset(cy).FGColor(contrastInk(ink)).BGColor(ink).Bold()))
}

func (d plotData) paintNative(f *Framebuffer, th *Theme, _ Capabilities) {
	d.BG = th.BG
	drawPlot(f, d)
}

func (s *plotSeries) project(w, h int, point func(x, y float64, start bool)) {
	// Interpolate between widely spaced samples with monotone cubic
	// Hermite segments. A change of direction has zero slope, so extrema
	// stay at the data points. Never interpolate across a missing sample.
	slope := func(a, b float64) float64 {
		if a*b <= 0 {
			return 0
		}
		return 2 * a * b / (a + b)
	}
	var x0, y0, previous float64
	run := 0
	for i := range s.values {
		x, y, ok := s.position(i, w, h)
		if !ok {
			run = 0
			continue
		}
		if run > 0 && x-x0 > 2 {
			delta := y - y0
			a, b := delta, delta
			if run > 1 {
				a = slope(previous, delta)
			}
			if i+1 < len(s.values) {
				if _, next, finite := s.position(i+1, w, h); finite {
					b = slope(delta, next-y)
				}
			}
			steps := int(math.Ceil((x - x0) / 2))
			for k := 1; k < steps; k++ {
				t := float64(k) / float64(steps)
				v := y0 + t*(a+t*(3*delta-2*a-b+t*(a+b-2*delta)))
				point(x0+t*(x-x0), v, false)
			}
		}
		point(x, y, run == 0)
		previous, x0, y0 = y-y0, x, y
		run++
	}
}

func (s *plotSeries) columns(w, h int) []plotExtent {
	if len(s.cols) == w && s.height == h {
		return s.cols
	}
	cols := make([]plotExtent, w)
	for i := range cols {
		cols[i] = plotExtent{h, -1}
	}
	mark := func(x, y int) {
		c := &cols[x]
		c.top, c.bottom = min(c.top, y), max(c.bottom, y)
	}
	var x0, y0 int
	s.project(w, h, func(x, y float64, start bool) {
		x1, y1 := int(math.Round(x)), int(math.Round(y))
		if start || x0 == x1 {
			mark(x1, y1)
		} else {
			steps := max(x1-x0, absInt(y1-y0))
			for i := 1; i <= steps; i++ {
				mark(x0+((x1-x0)*i+steps/2)/steps, y0+int(math.Round(float64((y1-y0)*i)/float64(steps))))
			}
		}
		x0, y0 = x1, y1
	})
	s.cols, s.height = cols, h
	return cols
}

// Stroke and fill have independent coverage. Keep both extrema of every
// subcolumn so a spike narrower than a cell still reaches its full height.
func (d plotData) paintCells(buf *Buffer, r Rect, th *Theme) {
	w, h := 2*r.W, 4*r.H
	inset := d.axis.inset(h)
	cols := d.series.columns(w, h-2*inset)
	stroke := 0
	if r.H >= 5 {
		stroke = 1
	}
	guide := th.FG.toCellColor().Alpha(.23)
	vis := r.Intersect(buf.clipRect())
	for y := vis.Y; y < vis.Y+vis.H; y++ {
		sy := (y-r.Y)*4 - inset
		shade := d.shade(sy, h).toCellColor()
		tick := false
		for i := range d.axis.labels {
			if y-r.Y == d.axis.row(i) {
				tick = true
				break
			}
		}
		for x := vis.X; x < vis.X+vis.W; x++ {
			sx := (x - r.X) * 2
			var mask uint8
			coverage := 0
			for j, c := range cols[sx : sx+2] {
				if c.bottom < 0 {
					continue
				}
				coverage += min(4, max(0, sy+4-c.top))
				for k := max(sy, c.top); k <= min(sy+3, c.bottom+stroke); k++ {
					mask |= brailleBit[k-sy][j]
				}
			}
			ch, bg, ink := ' ', NoColor, d.FG
			if d.Fill.IsSet() && coverage > 0 {
				bg = shade
				if coverage < 8 {
					bg = shade.Alpha(shade.FloatAlpha() * float64(coverage) / 8)
				}
			}
			if mask != 0 {
				ch = rune(0x2800 + int(mask))
			} else if tick && (x-r.X)%2 == 0 && max(cols[sx].bottom, cols[sx+1].bottom) >= 0 {
				ch, ink = '·', guide
			}
			if ch != ' ' || bg.IsSet() {
				buf.setRune(x, y, ch, ink, bg)
			}
		}
	}
}

func (d plotData) shade(y, height int) Color {
	return d.Fill.Alpha(d.Fill.FloatAlpha() * (1 - .68*float64(y)/float64(height)))
}

func drawPlot(f *Framebuffer, d plotData) {
	f.Clear(d.BG)
	// Resolve the gradient once per scanline instead of blending every pixel.
	var area [][4]uint8
	if d.Fill.IsSet() {
		area = make([][4]uint8, f.Height)
		for y := range area {
			c := d.shade(y, f.Height).BlendOver(d.BG)
			r, g, b := c.ResolveRGB()
			area[y] = [4]uint8{r, g, b, c.A}
		}
	}
	fill := func(x, top int) {
		for y := max(0, top); y < len(area); y++ {
			p := area[y]
			f.SetRGBA(x, y, p[0], p[1], p[2], p[3])
		}
	}
	var x0, y0 float64
	inset := d.axis.inset(f.Height)
	d.series.project(f.Width, f.Height-2*inset, func(x, y float64, start bool) {
		y += float64(inset)
		if start {
			fill(int(x), int(math.Ceil(y)))
			f.SetPixel(int(math.Round(x)), int(math.Round(y)), d.FG)
		} else {
			if d.Fill.IsSet() {
				for col := int(x0) + 1; col <= int(x); col++ {
					top := int(math.Ceil(y0 + (y-y0)*(float64(col)-x0)/(x-x0)))
					fill(col, top)
				}
			}
			// Center the stroke on the series even on near-vertical segments.
			dx, dy := x-x0, y-y0
			if length := math.Hypot(dx, dy); length > 0 && f.Height >= 80 {
				u, v := .48*dy/length, -.48*dx/length
				f.DrawLineAA(x0-u, y0-v, x-u, y-v, d.FG)
				f.DrawLineAA(x0+u, y0+v, x+u, y+v, d.FG)
			} else {
				f.DrawLineAA(x0, y0, x, y, d.FG)
			}
		}
		x0, y0 = x, y
	})
	// Faint dotted guides use the same scale as the terminal labels.
	if n := len(d.axis.labels); n > 1 {
		ink := d.FG.Alpha(.18)
		for i := range n {
			y := int((float64(d.axis.row(i)) + .5) * float64(f.Height) / float64(d.axis.height))
			for x := 0; x < f.Width; x += 6 {
				f.SetPixel(x, y, ink)
			}
		}
	}
}
