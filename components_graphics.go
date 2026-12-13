package matrix

import (
	"math"
	"time"
)

// ShaderProps describes a procedural surface. Sample receives coordinates
// in [0,1] and elapsed animation time. A zero interval draws a static image.
type ShaderProps struct {
	Style    Style
	Mode     GraphicsMode
	Interval time.Duration
	Sample   func(x, y float64, elapsed time.Duration) Color
}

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

// Shader renders a normalized pixel function through the negotiated graphics backend.
func Shader(props ShaderProps) *Element { return shaderComp(props) }

// PlotProps describes an interactive, auto-scaled series. Replace Values on
// updates. Non-finite samples create gaps. Index is the initial cursor position.
type PlotProps struct {
	Values     []float64
	Color      Color
	Fill       Color // Optional area below the line.
	Mode       GraphicsMode
	Index      int
	Controlled bool
	OnChange   func(int)
	ID         string
	AutoFocus  bool
	Style      Style
}

type plotData struct {
	Values       []float64
	FG, BG, Fill Color
	Index        int
}

var plotComp = Component(func(c *Ctx, p PlotProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	index, change := useControlValue(c, p.Index, p.Index, p.Controlled, p.OnChange)
	last := len(p.Values) - 1
	index = min(last, max(0, index))
	selectAt := func(ev *MouseEvent) {
		if last < 0 {
			return
		}
		ev.StopPropagation()
		w := max(1, ev.CurrentTarget.ContentRect().W-1)
		change(int(math.Round(float64(last) * float64(min(w, max(0, ev.LocalX))) / float64(w))))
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
		ev.StopPropagation()
		ev.PreventDefault()
	}
	fg := p.Color
	if !fg.IsSet() {
		fg = th.Primary
	}
	if !focus.Focused {
		index = -1
	}
	return PixelsMode(p.Mode, plotData{p.Values, fg, th.BG, p.Fill, index}, Props{Style: fillStyle(p.Style), ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, OnKeyDown: keys, OnClick: selectAt, OnMouseMove: func(ev *MouseEvent) {
		if ev.Action == MouseDrag {
			selectAt(ev)
		}
	}}, drawPlot)
})

// Plot draws a line chart. Click, drag or use Left, Right, Home and End to inspect a sample.
func Plot(props PlotProps) *Element { return plotComp(props) }

func drawPlot(f *Framebuffer, d plotData) {
	f.Clear(d.BG)
	valid := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range d.Values {
		if valid(v) {
			lo = min(lo, v)
			hi = max(hi, v)
		}
	}
	if lo > hi {
		return
	}
	w, h := f.Width-1, f.Height-1
	var x0, y0 float64
	connected := false
	for i, v := range d.Values {
		if !valid(v) {
			connected = false
			continue
		}
		x := float64(w) * float64(i) / float64(max(1, len(d.Values)-1))
		y := float64(h) / 2
		if hi > lo {
			y = float64(h) * (hi - v) / (hi - lo)
		}
		if connected {
			if d.Fill.IsSet() {
				for col := int(math.Floor(x0)) + 1; col <= int(x); col++ {
					top := int(math.Ceil(y0 + (y-y0)*(float64(col)-x0)/(x-x0)))
					f.FillRect(col, top, 1, h-top+1, d.Fill)
				}
			}
			f.DrawLineAA(x0, y0, x, y, d.FG)
		} else {
			f.SetPixel(int(x), int(y), d.FG)
		}
		if i == d.Index {
			cx, cy := int(math.Round(x)), int(math.Round(y))
			f.DrawLine(cx, 0, cx, h, d.FG.Alpha(.45))
			f.FillCircle(cx, cy, max(1, h/32), d.FG)
		}
		x0, y0, connected = x, y, true
	}
}
