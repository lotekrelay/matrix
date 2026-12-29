package draw

import (
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// PlotProps configures [Plot].
type PlotProps struct {
	widget.Props
	Values   []float64
	Color    style.Color
	Fill     style.Color
	Selected state.Prop[int]
	Detail   graphics.Detail
}

// Plot implements component.Plot.
func Plot(p PlotProps) *element.Element { return widget.Render("Plot", p.Key, renderPlot, p) }

func renderPlot(c *state.Ctx, p PlotProps) element.Node {
	th := widget.UseTheme(c)
	s := useSeries(c, p.Values)
	last := len(p.Values) - 1
	selected := state.UseBinding(c, p.Selected)
	at := min(selected.Get(), last) // Negative values hide the cursor.

	disabled := p.Disabled || p.State.Has(style.Disabled)

	// Show the cursor when hovered or focused, or when the caller controls selection.
	host := state.UseRef[*element.Host](c, nil)
	active := state.Use(c, state.Select(element.WatchState(host), func(s style.State) bool {
		return s.Has(style.FocusVisible) || s.Has(style.Hovered)
	})) && !disabled
	if !active && p.Selected == nil {
		at = -1
	}

	line := p.Color
	switch {
	case disabled:
		line = th.FGDisabled
	case line == style.NoColor:
		line = widget.Accent(th, p.Tone, style.Primary)
	}

	chart := state.UseRef[*element.Host](c, nil)
	props := filling(c, p.Props).Dress(style.Style{
		FlexDirection: style.Row, AlignItems: style.Stretch, MouseShape: style.MouseShapeCrosshair,
	}).As("img")
	props.Focusable = true
	props.Ref = state.JoinRefs[*element.Host](p.Ref, host)
	if last >= 0 {
		keys := plotKeys(selected, last)
		props.OnKeyDown = widget.Then(p.OnKeyDown, keys)
		follow := func(ev *event.MouseEvent, held bool) {
			room := chart.Current.Layout().Content
			c := s.scaleIn(room.Size)
			x := ev.X - room.X - c.margin
			if held || x >= 0 && room.Contains(ev.Point) {
				if i := s.indexAt(x, c.chart().W); i != selected.Get() {
					selected.Set(i)
				}
			}
		}
		props.OnMouseMove = widget.Then(p.OnMouseMove, func(ev *event.MouseEvent) {
			if ev.Button == event.MouseNone || ev.Button == event.MouseLeft {
				follow(ev, ev.Button == event.MouseLeft)
			}
		})
		props.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) {
			if ev.Button == event.MouseLeft {
				follow(ev, false)
			}
		})
	}
	return widget.Host("Plot", props, widget.Render("Chart", "", renderChart, chartProps{
		series: s, at: at, active: active, line: line, fill: p.Fill, detail: p.Detail, ref: chart,
	}))
}

// useSeries caches a series for values, rebuilding it whenever the slice
// contents change, including in-place mutations.
func useSeries(c *state.Ctx, values []float64) *series {
	kept := state.UseRef[*series](c, nil)
	if kept.Current == nil || !kept.Current.has(values) {
		kept.Current = newSeries(values)
	}
	return kept.Current
}

// plotKeys returns a key handler that moves the cursor across [0, last] by one
// step, by 10% of the series when Shift is held, or to the ends on Home/End.
func plotKeys(selected state.Binding[int], last int) func(ev *event.KeyEvent) {
	return func(ev *event.KeyEvent) {
		step := 1
		if ev.Mod == event.ModShift {
			step = max(1, (last+1)/10)
		} else if ev.Mod != 0 {
			return
		}
		switch ev.Key {
		case event.KeyLeft:
			step = -step
		case event.KeyRight:
		case event.KeyHome:
			step = -last - 1
		case event.KeyEnd:
			step = last + 1
		default:
			return
		}
		widget.Take(ev)
		selected.Update(func(at int) int { return min(max(min(at, last)+step, 0), last) })
	}
}

// chartProps holds internal rendering state passed from [Plot] to its chart view.
type chartProps struct {
	series     *series
	at         int // Selected value index, or negative to hide the cursor.
	active     bool
	line, fill style.Color
	detail     graphics.Detail
	ref        state.Ref[*element.Host]
}

func renderChart(c *state.Ctx, p chartProps) element.Node {
	th := widget.UseTheme(c)
	if pixels := p.detail == graphics.DetailColor || p.detail == graphics.DetailBalanced; pixels ||
		th.Render == style.PixelMode {
		return widget.Render("Layers", "", renderLayers, p)
	}
	k, g := colorsOf(th, p.line, p.fill, p.active), &dotted
	if p.detail == graphics.DetailASCII {
		g = &plain
	}
	gap := widget.UseWords(c).Gap
	revision := useRevision(c, th, state.On(p.series, p.at, p.active, p.line, p.fill, p.detail, gap))
	return widget.Drawing("Chart", widget.Props{Ref: p.ref, Style: chartStyle}, dom.Picture{
		Cells: func(b *graphics.Buffer) { p.series.drawCells(b, &k, g, p.at, gap) },
		Size:  blankSize, Revision: revision,
	})
}

var chartStyle = style.Style{FlexGrow: 1}

// renderLayers renders the chart line as pixels with separate sibling elements
// for axis labels and cursor marks, so moving the cursor does not redraw the
// line.
func renderLayers(c *state.Ctx, p chartProps) element.Node {
	th := widget.UseTheme(c)
	host := state.UseRef[*element.Host](c, nil)
	size := state.Use(c, state.Select(element.WatchLayout(host), func(l element.Layout) style.Size {
		return l.Content.Size
	}))
	k, scale := colorsOf(th, p.line, p.fill, p.active), p.series.scaleIn(size)
	line := widget.Drawing("Line", widget.Props{Style: style.Style{
		FlexGrow: 1, Margin: style.Edges{Left: style.Cells(scale.margin)},
	}}, dom.Picture{
		Pixels: func(fb *graphics.Framebuffer) { p.series.drawPixels(fb, &k, &scale) },
		Detail: p.detail, Size: blankSize,
		Revision: useRevision(c, th, state.On(p.series, size, p.line, p.fill)),
	})
	return widget.Host("Chart", widget.Props{
		Ref: state.JoinRefs[*element.Host](p.ref, host), Style: chartStyle,
	}, line, labels(&scale, &k), marks(c, &p, &scale, &k))
}

// labels renders the axis ticks of c as positioned text elements.
func labels(c *scale, k *colors) element.Node {
	return element.Each(c.ticks, func(t tick) string { return strconv.Itoa(t.row) }, func(_ int, t tick) element.Node {
		at := style.Point{X: c.margin - 1 - len(t.label), Y: t.row}
		return over(at, t.label, style.Ink{FG: k.axis})
	})
}

// marks renders the cursor guide, point marker, and value readout as overlaid elements.
func marks(c *state.Ctx, p *chartProps, in *scale, k *colors) element.Node {
	cur := p.series.cursorAt(p.at, in, widget.UseWords(c).Gap)
	if !cur.shown {
		return nil
	}
	guide := strings.TrimSuffix(strings.Repeat(dotted.guide+"\n", in.size.H), "\n")
	var point, label element.Node
	if !cur.gap {
		point = over(style.Point{X: in.margin + cur.x, Y: cur.y}, dotted.point,
			style.Ink{FG: k.line, Attrs: style.Bold})
	}
	if cur.label != "" {
		label = over(cur.at.Add(style.Point{X: in.margin}), cur.label, k.inkOf(&cur))
	}
	return element.Fragment(over(style.Point{X: in.margin + cur.x}, guide, style.Ink{FG: k.guide}), point, label)
}

// over positions a non-interactive text overlay at cell coordinates at.
func over(at style.Point, content string, ink style.Ink) *element.Element {
	return widget.Text(content, style.Style{
		Position: style.PositionAbsolute, Left: style.Cells(at.X), Top: style.Cells(at.Y), Ink: ink,
		TextWrap: style.WrapNone, PointerEvents: style.PointerNone, Ornament: style.On,
	})
}
