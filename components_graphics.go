package matrix

import (
	"math"
	"math/bits"
	"strconv"
	"strings"
	"time"
)

// ObjectFit controls how an [Image] scales and crops its [Framebuffer] inside its container.
type ObjectFit uint8

// ObjectFit constants select scaling and cropping modes for [Image].
const (
	FitContain ObjectFit = iota // Scale to fit inside the container while preserving aspect ratio (default).
	FitFill                     // Stretch to fill the container without preserving aspect ratio.
	FitCover                    // Center-crop and scale to fill the container without distortion.
)

// ImageProps configures an [Image].
type ImageProps struct {
	Framebuffer *Framebuffer // Source RGBA pixel buffer to display.
	Mode        GraphicsMode // Graphics protocol override; zero uses automatic protocol selection.
	Fit         ObjectFit    // Scaling and cropping strategy ([FitContain], [FitFill], or [FitCover]).
	Style       Style        // Container layout and appearance overrides.
}

// Image renders a [*Framebuffer] inside a sized container according to [ImageProps.Fit],
// through the graphics protocol the terminal supports or the one [ImageProps.Mode] forces.
func Image(props ImageProps) *Element { return imageComp(props) }

// AspectFitCells computes terminal cell dimensions (w, h) within [1..maxW] x [1..maxH] that
// preserve fb's true pixel aspect ratio using the cell pixel geometry in caps (a cell twice as
// tall as wide when unspecified). It returns (0, 0) when fb is empty or bounds are non-positive.
func AspectFitCells(fb *Framebuffer, maxW, maxH int, caps Capabilities) (w, h int) {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	cellW, cellH := cellPixels(caps)
	imgW, imgH := float64(fb.Width), float64(fb.Height)
	boxPxW, boxPxH := float64(maxW*cellW), float64(maxH*cellH)
	scale := min(boxPxW/imgW, boxPxH/imgH)
	w = int(math.Round((imgW * scale) / float64(cellW)))
	h = int(math.Round((imgH * scale) / float64(cellH)))
	return min(maxW, max(1, w)), min(maxH, max(1, h))
}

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

func cropFramebufferForCover(fb *Framebuffer, cellsW, cellsH int, caps Capabilities) *Framebuffer {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || cellsW <= 0 || cellsH <= 0 {
		return fb
	}
	cellW, cellH := cellPixels(caps)
	targetRatio := float64(cellsW*cellW) / float64(cellsH*cellH)
	srcRatio := float64(fb.Width) / float64(fb.Height)

	cropX, cropY, cropW, cropH := 0, 0, fb.Width, fb.Height
	if srcRatio > targetRatio {
		cropW = min(fb.Width, max(1, int(math.Round(float64(fb.Height)*targetRatio))))
		cropX = (fb.Width - cropW) / 2
	} else if srcRatio < targetRatio {
		cropH = min(fb.Height, max(1, int(math.Round(float64(fb.Width)/targetRatio))))
		cropY = (fb.Height - cropH) / 2
	}
	if cropX == 0 && cropY == 0 && cropW == fb.Width && cropH == fb.Height {
		return fb
	}
	return fb.SubImage(cropX, cropY, cropW, cropH)
}

var imageComp = Component(func(c *Ctx, p ImageProps) Node {
	app := UseApp(c)
	caps := app.Capabilities()
	ref, bounds := UseMeasure(c)
	style := boundStyle(fillStyle(p.Style))
	inner := bounds.Inset(style.Padding).Inset(style.borderInsetsAt(bounds.W, bounds.H))
	cellW, cellH := cellPixels(caps)

	var fbHash uint64
	if p.Framebuffer != nil {
		fbHash = p.Framebuffer.ContentHash()
	}
	coverFB := UseMemo(c, func() *Framebuffer {
		if p.Fit != FitCover || p.Framebuffer == nil || inner.W <= 0 || inner.H <= 0 {
			return nil
		}
		return cropFramebufferForCover(p.Framebuffer, inner.W, inner.H, caps)
	}, p.Fit == FitCover, p.Framebuffer, fbHash, inner.W, inner.H, cellW, cellH)

	switch p.Fit {
	case FitFill:
		return stretchedImage(p.Framebuffer, p.Mode, Props{Ref: ref, Style: style})
	case FitCover:
		var child Node
		if coverFB != nil && inner.W > 0 && inner.H > 0 {
			child = stretchedImage(coverFB, p.Mode, Props{Style: NewStyle().W(Pct(100)).H(Pct(100))})
		}
		return Box(Props{Ref: ref, Style: style}, child)
	default: // FitContain
		var child Node
		if p.Framebuffer != nil && inner.W > 0 && inner.H > 0 {
			w, h := AspectFitCells(p.Framebuffer, inner.W, inner.H, caps)
			if w > 0 && h > 0 {
				child = stretchedImage(p.Framebuffer, p.Mode, Props{Style: NewStyle().W(Cells(w)).H(Cells(h))})
			}
		}
		boxStyle := style
		boxStyle.Display = DisplayFlex
		boxStyle.JustifyContent = JustifyCenter
		boxStyle.AlignItems = AlignCenter
		return Box(Props{Ref: ref, Style: boxStyle}, child)
	}
})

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
	return Pixels(p.Mode, data, Props{Style: fillStyle(p.Style)}, func(f *Framebuffer, d shaderFrame) {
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

const plotSampleBlock = 64

type plotSampleStats struct {
	first, last, minIdx, maxIdx int
	count                       int
}

type plotIndex struct {
	values []float64
	tree   []plotSampleStats
	base   int
}

func indexPlotValues(samples []float64) *plotIndex {
	idx := &plotIndex{values: samples}
	if len(samples) <= plotSampleBlock {
		return idx
	}
	n := (len(samples)-1)/plotSampleBlock + 1
	idx.base = 1 << bits.Len(uint(n-1))
	idx.tree = make([]plotSampleStats, idx.base*2)
	for i := range n {
		idx.tree[idx.base+i] = idx.scan(i*plotSampleBlock, min(len(samples), (i+1)*plotSampleBlock))
	}
	for i := idx.base - 1; i > 0; i-- {
		idx.tree[i] = idx.merge(idx.tree[2*i], idx.tree[2*i+1])
	}
	return idx
}

func (idx *plotIndex) scan(first, end int) plotSampleStats {
	out := plotSampleStats{first: -1, last: -1, minIdx: -1, maxIdx: -1}
	for i := first; i < end; i++ {
		v := idx.values[i]
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if out.count == 0 {
			out.first, out.minIdx, out.maxIdx = i, i, i
		}
		if v < idx.values[out.minIdx] {
			out.minIdx = i
		}
		if v > idx.values[out.maxIdx] {
			out.maxIdx = i
		}
		out.last = i
		out.count++
	}
	return out
}

func (idx *plotIndex) merge(l, r plotSampleStats) plotSampleStats {
	if r.count == 0 {
		return l
	}
	if l.count == 0 {
		return r
	}
	if idx.values[r.minIdx] < idx.values[l.minIdx] {
		l.minIdx = r.minIdx
	}
	if idx.values[r.maxIdx] > idx.values[l.maxIdx] {
		l.maxIdx = r.maxIdx
	}
	l.last = r.last
	l.count += r.count
	return l
}

func (idx *plotIndex) stats(first, size int) plotSampleStats {
	lo := max(0, first)
	if size <= 0 || lo >= len(idx.values) {
		return plotSampleStats{first: -1, last: -1, minIdx: -1, maxIdx: -1}
	}
	end := len(idx.values)
	if first <= 0 || size < end-first {
		end = min(end, first+size)
	}
	if end-lo <= plotSampleBlock || idx.base == 0 {
		return idx.scan(lo, end)
	}
	if lo == 0 && end == len(idx.values) && idx.tree[1].count > 0 {
		return idx.tree[1]
	}
	i, j := (lo+plotSampleBlock-1)/plotSampleBlock, end/plotSampleBlock
	l, r := idx.scan(lo, i*plotSampleBlock), idx.scan(j*plotSampleBlock, end)
	for i, j = i+idx.base, j+idx.base; i < j; i, j = i/2, j/2 {
		if i&1 != 0 {
			l = idx.merge(l, idx.tree[i])
			i++
		}
		if j&1 != 0 {
			j--
			r = idx.merge(idx.tree[j], r)
		}
	}
	return idx.merge(l, r)
}

func sampleMulDiv(a, b, divisor int, ceil bool) int {
	hi, lo := bits.Mul(uint(a), uint(b))
	q, r := bits.Div(hi, lo, uint(divisor))
	if ceil && r != 0 {
		q++
	}
	return int(q)
}

// The series owns its scale, range index, and most recent cell projection.
// Moving the inspector only needs a single sample, even for a very dense series.
type plotSeries struct {
	index  *plotIndex
	values []float64
	lo, hi float64
	cols   []plotExtent
	height int
}

type plotSpan struct{ top, bottom int }

type plotExtent struct {
	plotSpan
	// Preserve separate strokes when a gap occurs within one subcolumn.
	breaks []plotSpan
}

func newPlotSeries(values []float64) *plotSeries {
	idx := indexPlotValues(values)
	summary := idx.stats(0, len(values))
	s := &plotSeries{index: idx, values: values, lo: math.Inf(1), hi: math.Inf(-1)}
	if summary.count > 0 {
		s.lo, s.hi = values[summary.minIdx], values[summary.maxIdx]
	}
	return s
}

func (s *plotSeries) position(i, w, h int) (x, y float64, ok bool) {
	x = float64(w-1) * float64(i) / float64(max(1, len(s.values)-1))
	v := s.values[i]
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return x, 0, false
	}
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
	st := NewStyle().Absolute().RightOffset(1).H(Cells(1)).FGColor(ink).WrapMode(WrapNone)
	for i, label := range a.labels {
		labels[i] = Text(label, st.TopOffset(a.row(i)))
	}
	return Box(Props{Style: NewStyle().W(Cells(a.width)).H(Pct(100)).Shrink(0).Clip()}, labels...)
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

type plotHoverKey struct {
	series  *plotSeries
	index   int
	height  int
	focused bool
}

type plotHover struct {
	key   plotHoverKey
	index int
	valid bool
}

var plotComp = Component(func(c *Ctx, p PlotProps) Node {
	th := UseTheme(c)
	words := UseWords(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	index, change := useControlValue(c, p.Index, p.DefaultIndex, p.OnChange)
	last := len(p.Values) - 1
	index = min(last, max(0, index))
	series := UseMemo(c, func() *plotSeries { return newPlotSeries(p.Values) }, p.Values)
	style := fillStyle(p.Style)
	ref, bounds := UseMeasure(c)
	inner := bounds.Inset(style.Padding).Inset(style.borderInsetsAt(bounds.W, bounds.H))
	axis := UseMemo(c, func() plotAxis { return series.axis(inner.W, inner.H) }, series, inner.W, inner.H)
	margin := axis.width
	viewKey := plotHoverKey{series: series, index: index, height: inner.H, focused: focus.Focused}
	peek, setPeek := UseState(c, plotHover{})
	hover := -1
	if peek.valid && peek.key == viewKey {
		hover = peek.index
	}
	preview := func(i int) {
		if i < 0 {
			setPeek(plotHover{})
		} else {
			setPeek(plotHover{key: viewKey, index: i, valid: true})
		}
	}
	dragInChart := UseRef(c, false)
	inChart := func(ev *MouseEvent) bool {
		content := ev.CurrentTarget.ContentRect()
		return ev.LocalX >= margin && ev.LocalX < content.W && ev.LocalY >= 0 && ev.LocalY < content.H
	}
	style.FlexDirection = FlexRow
	style.MouseShape = MouseShapeCrosshair
	at := func(ev *MouseEvent) int {
		content := ev.CurrentTarget.ContentRect()
		w := max(1, content.W-margin)
		if !(ev.Action == MouseDrag && dragInChart.Current) && !inChart(ev) {
			return -1
		}
		x := min(w-1, max(0, ev.LocalX-margin))
		// The cursor rounds to one of two horizontal subcells per cell.
		// Invert at the cell center, preserving exact endpoint clicks.
		if x == 0 {
			return 0
		}
		if x == w-1 {
			return last
		}
		t := (float64(x)*2 + .5) / float64(w*2-1)
		return int(math.Round(t * float64(last)))
	}
	selectAt := func(ev *MouseEvent) {
		if last < 0 {
			return
		}
		i := at(ev)
		if i < 0 {
			return
		}
		ev.StopPropagation()
		preview(-1)
		change(i)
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
	defaults := Use(c, defaultColorsContext)
	fg, bg, fill := p.Color.drawnAs(defaults.fg), p.Style.BG.drawnAs(defaults.bg), p.Fill.drawnAs(defaults.bg)
	if !fg.IsSet() {
		fg = th.Primary
	}
	if !bg.IsSet() {
		bg = th.BG
	}
	cursorIndex := index
	if !focus.Focused && p.Index == nil {
		cursorIndex = -1
	}
	if hover >= 0 && hover <= last {
		cursorIndex = hover
	}
	data := plotData{series, fg, bg, fill, axis}
	props := Props{
		Ref: ref, Style: style, ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus,
		OnKeyDown: keys, OnClick: selectAt,
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button == MouseLeft {
				dragInChart.Current = inChart(ev)
			}
		},
		OnMouseUp: func(ev *MouseEvent) {
			if ev.releasesLeft() {
				dragInChart.Current = false
			}
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag {
				selectAt(ev)
			} else if last >= 0 {
				if i := at(ev); i != hover {
					preview(i)
				}
			}
		},
		OnMouseLeave: func(*MouseEvent) { preview(-1) },
	}
	layer := Props{Style: NewStyle().W(Pct(100)).H(Pct(100))}
	var chart Node
	if p.Mode == GraphicsAuto {
		chart = graphic(data, layer)
	} else {
		chart = Pixels(p.Mode, data, layer, drawPlot)
	}
	// Keep the cursor separate so native terminals can reuse the chart image.
	cursor := series.cursor(cursorIndex, inner.W-margin, inner.H, axis.inset(inner.H*4), fg, th.BGInset, th.Warning, words.Gap)
	return Box(props, axis.scale(th.FGSecondary),
		Box(Props{Style: NewStyle().Grow(1).Basis(Cells(0)).H(Pct(100)).Clip()}, chart, cursor))
})

func (s *plotSeries) cursor(index, w, h, inset int, ink, bg, warn Color, gap string) Node {
	if index < 0 || w <= 0 || h <= 0 {
		return nil
	}
	px, py, ok := s.position(index, w*2, h*4-2*inset)
	x, y := int(math.Round(px))/2, (int(math.Round(py))+inset)/4
	st := NewStyle().Absolute().IgnorePointer().H(Cells(1)).WrapMode(WrapNone)
	guide := Text(strings.Repeat("│", h), st.LeftOffset(x).W(Cells(1)).H(Pct(100)).WrapMode(WrapChar).FGColor(ink.Alpha(.58)))
	if !ok {
		label := gap
		if w < StringWidth(label) {
			label = "?"
		}
		left := min(w-StringWidth(label), max(0, x-StringWidth(label)/2))
		return Fragment(guide, Text(label, st.LeftOffset(left).TopOffset(h/2).FGColor(warn).BGColor(bg)))
	}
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

// dense projects the first, minimum, maximum, and last sample per half-pixel
// partitioned subcolumn in time order (M4), checking continuity across skipped
// intervals so internal NaN/Inf gaps are never bridged.
func (s *plotSeries) dense(w, h int, point func(float64, float64, bool)) {
	n := len(s.values)
	previous := -1
	emit := func(first, size int) {
		stats := s.index.stats(first, size)
		lo, hi := min(stats.minIdx, stats.maxIdx), max(stats.minIdx, stats.maxIdx)
		for _, id := range [...]int{stats.first, lo, hi, stats.last} {
			if id <= previous {
				continue
			}
			start := previous < 0
			if !start && id > previous+1 {
				betweenLen := id - previous - 1
				start = s.index.stats(previous+1, betweenLen).count != betweenLen
			}
			x, y, _ := s.position(id, w, h)
			point(x, y, start)
			previous = id
		}
	}
	first := 0
	for x := range w {
		end := n
		if x < w-1 {
			end = sampleMulDiv(2*x+1, n-1, 2*(w-1), true)
		}
		emit(first, end-first)
		first = end
	}
}

func (s *plotSeries) project(w, h int, point func(x, y float64, start bool)) {
	if w <= 0 || h <= 0 {
		return
	}
	if len(s.values) > 4*w {
		s.dense(w, h, point)
		return
	}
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
	if w <= 0 || h <= 0 {
		return nil
	}
	if len(s.cols) == w && s.height == h {
		return s.cols
	}
	cols := make([]plotExtent, w)
	for i := range cols {
		cols[i].plotSpan = plotSpan{h, -1}
	}
	mark := func(x, y int) {
		c := &cols[x]
		c.top, c.bottom = min(c.top, y), max(c.bottom, y)
	}
	var x0, y0 int
	s.project(w, h, func(x, y float64, start bool) {
		x1, y1 := int(math.Round(x)), int(math.Round(y))
		if start || x0 == x1 {
			if c := &cols[x1]; start && c.bottom >= 0 {
				c.breaks = append(c.breaks, c.plotSpan)
				c.plotSpan = plotSpan{h, -1}
			}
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
	if len(cols) < w {
		return
	}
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
				top := c.top
				for u := -1; u < len(c.breaks); u++ {
					span := c.plotSpan
					if u >= 0 {
						span = c.breaks[u]
						top = min(top, span.top)
					}
					for k := max(sy, span.top); k <= min(sy+3, span.bottom+stroke); k++ {
						mask |= brailleBit[k-sy][j]
					}
				}
				coverage += min(4, max(0, sy+4-top))
			}
			ch, bg, ink := ' ', NoColor, d.FG
			if d.Fill.IsSet() && coverage > 0 {
				bg = shade
				if coverage < 8 {
					bg = shade.Alpha(shade.floatAlpha() * float64(coverage) / 8)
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
	return d.Fill.Alpha(d.Fill.floatAlpha() * (1 - .68*float64(y)/float64(height)))
}

func drawPlot(f *Framebuffer, d plotData) {
	f.Clear(d.BG)
	// Resolve the gradient once per scanline instead of blending every pixel.
	var area [][4]uint8
	if d.Fill.IsSet() {
		area = make([][4]uint8, f.Height)
		for y := range area {
			c := d.shade(y, f.Height).BlendOver(d.BG)
			area[y] = [4]uint8{c.R, c.G, c.B, c.A}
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
