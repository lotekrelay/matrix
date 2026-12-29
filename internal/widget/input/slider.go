package input

import (
	"math"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

const (
	sliderSteps = 20  // Default step divisions when Step is 0.
	sliderMax   = 100 // Default upper bound when both Min and Max are 0.
	sliderPage  = 4   // Step multiplier for PageUp and PageDown.
	sliderCells = 20  // Default horizontal track width in cells.
	sliderRows  = 6   // Default vertical track height in cells.
	mostPlaces  = 12  // Maximum decimal precision before clamping floating-point noise.
)

// SliderProps holds the props for component.Slider.
type SliderProps struct {
	NumberProps
	Ticks     int
	ShowValue bool
}

// Slider renders a component.Slider.
func Slider(p SliderProps) *element.Element { return widget.Render("Slider", p.Key, renderSlider, p) }

// scale represents a normalized slider range and step increment.
type scale struct{ edit.Number }

// scaleOf normalizes Min, Max, and Step from p, filling in default bounds and step size.
func scaleOf(p *SliderProps) scale {
	s := scale{edit.Number{Min: min(p.Min, p.Max), Max: max(p.Min, p.Max), Step: math.Abs(p.Step)}}
	if s.Min == 0 && s.Max == 0 {
		s.Max = sliderMax
	}
	if s.Step == 0 {
		s.Step = (s.Max - s.Min) / sliderSteps
	}
	return s
}

// share maps value to a normalized position in [0, 1] along the track.
func (s scale) share(value float64) float64 {
	if s.Max <= s.Min || math.IsNaN(value) {
		return 0
	}
	return (s.Clamp(value) - s.Min) / (s.Max - s.Min)
}

// at snaps normalized track position share in [0, 1] to the nearest step value.
func (s scale) at(share float64) float64 {
	if share >= 1 || s.Step == 0 {
		return s.Max
	}
	return s.Add(s.Min, int(math.Round(max(share, 0)*(s.Max-s.Min)/s.Step)))
}

// format formats value using the decimal precision of Min and Step, and returns
// the maximum formatted width across the slider's range for stable layout.
func (s scale) format(value float64) (content string, width int) {
	places := 0
	for _, v := range [...]float64{s.Min, s.Step} {
		_, fraction, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
		places = max(places, len(fraction))
	}
	if places > mostPlaces {
		places = max(2, -int(math.Floor(math.Log10(s.Step)))) // Guard against binary float representation tails.
	}
	write := func(v float64) string { return strconv.FormatFloat(v, 'f', places, 64) }
	return write(value), max(len(write(s.Min)), len(write(s.Max)))
}

func renderSlider(c *state.Ctx, p SliderProps) element.Node {
	k := widget.UseField(c, p.Field, nil)
	host, track := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	around := state.Use(c, state.Select(element.WatchState(host), func(s style.State) style.State {
		return s & (style.Disabled | style.FocusVisible)
	}))
	off := around.Has(style.Disabled)
	s := scaleOf(&p)
	value := s.Clamp(k.Value.Get())
	if math.IsNaN(value) {
		value = s.Min
	}
	put := func(next float64) {
		if next != k.Value.Get() {
			k.Value.Set(next)
		}
	}

	direction := k.FlexDirection
	vertical := direction == style.Column || direction == style.ColumnReverse
	backward := direction == style.Column || direction == style.RowReverse // Minimum value starts at the far end (bottom or right).
	color := widget.Accent(k.Theme, p.Tone, style.Primary)
	if off || p.Disabled {
		color = k.Theme.FGDisabled
	}
	seek := func(at style.Point) {
		in := track.Current.Layout().Bounds
		cell, length := at.X-in.X, in.W
		if vertical {
			cell, length = at.Y-in.Y, in.H
		}
		share := float64(cell) / float64(max(length-1, 1))
		if backward {
			share = 1 - share
		}
		put(s.at(share))
	}

	line := rail{
		share: s.share(value), ticks: p.Ticks, vertical: vertical, backward: backward,
		keyed: around.Has(style.FocusVisible), color: color, rest: k.Theme.Border,
	}
	revision := widget.UseRevision(c, state.On(line))
	bar := widget.Props{Ref: track, Style: style.Style{
		FlexGrow: 1, Width: sliderCells, MinWidth: 4, Height: 1, MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered: {Ink: style.Ink{FG: k.Theme.FGHighlight}}, style.Pressed: {Ink: style.Ink{FG: color}},
			style.Disabled: {Ink: style.Ink{FG: k.Theme.FGDisabled}, MouseShape: style.MouseShapeNotAllowed},
		},
	}}
	if vertical {
		bar.Width, bar.MinWidth, bar.Height, bar.MinHeight = 1, 0, sliderRows, 3
	}
	bar.OnMouseDown = func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			ev.PreventDefault() // Prevent ancestor drag handling while scrubbing.
			host.Current.Focus()
			seek(ev.Point)
		}
	}
	bar.OnMouseMove = func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			seek(ev.Point)
		}
	}

	var shown element.Node
	if p.ShowValue {
		content, width := s.format(value)
		ink := style.Ink{FG: color, Attrs: style.Bold}
		st := style.Style{Ink: ink, TextWrap: style.WrapNone, FlexShrink: style.Off}
		if !vertical {
			st.Width, st.TextAlign = style.Cells(width), style.End
		}
		shown = widget.Text(content, st)
	}

	// Keep the track flush with the field label; keyboard focus is indicated on the thumb instead.
	look := style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1,
		When: style.When{style.FocusVisible: {Ink: style.Ink{FG: color}}},
	}
	if vertical {
		look.AlignItems, look.AlignSelf, look.Gap = style.Center, style.Start, style.Zero
		if _, fixed := k.Height.Resolve(0); !fixed {
			look.FlexGrow = 1
		}
	}
	k.Keys(func(ev *event.KeyEvent) {
		if next, ok := s.by(ev, value); ok && !k.ReadOnly {
			widget.Take(ev)
			put(next)
		}
	})
	props := k.Props.Dress(look).As("slider")
	props.FlexDirection = style.Row
	if vertical {
		props.FlexDirection = style.Column // Always place the value readout below the track regardless of reverse direction.
	}
	props.Ref, props.Focusable = state.JoinRefs[*element.Host](props.Ref, host), true
	return k.Frame(widget.Host("Slider", props, widget.Drawing("Track", bar, dom.Picture{
		Revision: revision, Cells: line.draw,
	}), shown))
}

// by computes the next slider value for an unmodified navigation key event.
func (s scale) by(ev *event.KeyEvent, value float64) (next float64, ok bool) {
	if ev.Mod != 0 {
		return value, false
	}
	switch ev.Key {
	case event.KeyLeft, event.KeyDown:
		return s.Add(value, -1), true
	case event.KeyRight, event.KeyUp:
		return s.Add(value, 1), true
	case event.KeyPageDown:
		return s.Add(value, -sliderPage), true
	case event.KeyPageUp:
		return s.Add(value, sliderPage), true
	case event.KeyHome:
		return s.Min, true
	case event.KeyEnd:
		return s.Max, true
	}
	return value, false
}

// rail holds the drawing parameters for a slider track.
type rail struct {
	share    float64 // Normalized thumb position in [0, 1].
	ticks    int
	vertical bool
	backward bool // Origin is at the right or bottom edge.
	keyed    bool // Keyboard focus indicator is active.
	color    style.Color
	rest     style.Color // Unfilled track color past the thumb.
}

// draw paints the slider track, tick marks, and thumb into b. The filled
// segment uses heavier box-drawing strokes so progress remains distinguishable
// without color, ticks protrude from one side of the track, and keyboard focus
// switches the thumb glyph to a ringed circle.
func (r rail) draw(b *graphics.Buffer) {
	length, line, heavy, tick, heavyTick := b.W, "─", "━", "┬", "┳"
	if r.vertical {
		length, line, heavy, tick, heavyTick = b.H, "│", "┃", "├", "┣"
	}
	at := func(share float64) int { return int(math.Round(share * float64(length-1))) }
	thumb := at(r.share)
	put := func(i int, glyph string, color style.Color) {
		if r.backward {
			i = length - 1 - i
		}
		cell := style.Point{X: i}
		if r.vertical {
			cell = style.Point{Y: i}
		}
		b.Set(cell, graphics.Cell{Text: glyph, Width: 1, Ink: style.Ink{FG: color}})
	}
	for i := range length {
		if i < thumb {
			put(i, heavy, r.color)
		} else {
			put(i, line, r.rest)
		}
	}
	if r.ticks > 1 && r.ticks < length {
		for i := range r.ticks + 1 {
			if cell := at(float64(i) / float64(r.ticks)); cell < thumb {
				put(cell, heavyTick, r.color)
			} else {
				put(cell, tick, r.rest)
			}
		}
	}
	knob := "●"
	if r.keyed {
		knob = "◉"
	}
	put(thumb, knob, style.NoColor)
}
