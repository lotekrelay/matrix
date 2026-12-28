package overlay

import (
	"cmp"
	"math"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// DialogProps are the props of a component.Dialog.
type DialogProps struct {
	widget.Props
	widget.Parts
	Open       state.Prop[bool]
	Side       style.Side
	NoBackdrop bool
	NoClose    bool
}

// Dialog is component.Dialog. The children scroll between the header and the footer if there is no room for all of
// them. The ZIndex of its style is its place among the overlays.
func Dialog(p DialogProps, children ...element.Node) *element.Element {
	return widget.Render("Dialog", p.Key, renderDialog, p, children...)
}

// arrived is the share of its way that a drawer has left when it counts as gone.
const arrived = 0.02

func renderDialog(c *state.Ctx, p DialogProps) element.Node {
	binding := state.UseBinding(c, p.Open)
	open := binding.Get() && !state.Use(c, around).leaving
	target, motion := 0.0, style.Instant
	if open {
		target = 1
	}
	if p.Side != 0 {
		motion = style.Smooth
	}
	out := app.UseSpring(c, target, motion)
	if !open && (p.Side == 0 || out <= arrived) {
		return nil
	}
	return widget.Render("DialogPanel", "", renderDialogPanel, sheet{
		DialogProps: p, open: open, out: min(max(out, 0), 1), close: func() { binding.Set(false) },
	}, element.Children(c)...)
}

// sheet is the props of a dialog that is on the screen.
type sheet struct {
	DialogProps
	open  bool
	out   float64 // Share of its way that it has come out of its side.
	close func()
}

func renderDialogPanel(c *state.Ctx, p sheet) element.Node {
	th := widget.UseTheme(c)
	screen := state.Use(c, app.Viewport)
	ref := state.UseRef[*element.Host](c, nil)
	useEntry(c, ref, p.open)

	content, box := widget.SplitContent(p.Style)
	surface := box.Surface
	surface.Material, surface.Elevation = cmp.Or(surface.Material, style.Panel), cmp.Or(surface.Elevation, 4)
	_, _, edge := th.Paint(surface, 0)
	look := style.Style{
		Surface: style.Surface{Material: surface.Material, Elevation: surface.Elevation, Shadow: style.On},
		When: style.When{
			style.MaxHeight(15): {Padding: style.Edges{Top: style.Zero, Bottom: style.Zero}},
			// It has the focus only when nothing in it can, and then there is nothing to tell it from.
			style.FocusVisible: {Border: style.Border{Color: edge}},
		},
	}
	veil := style.Style{Padding: box.Margin}
	box.Margin = style.Edges{}
	if p.Side == 0 {
		look.Width = style.Clamp(24, style.Full-6, 60)
		veil.JustifyContent, veil.AlignItems = style.Center, style.Center
		fit(&box, style.Full, style.Full)
	} else {
		p.slide(&look, &box, &veil, screen)
	}
	if !p.NoBackdrop {
		veil.BG = th.Backdrop
		if p.out < 1 {
			veil.BG = veil.BG.Alpha(p.out * float64(veil.BG.NRGBA().A) / math.MaxUint8)
		}
	}

	level := box.ZIndex
	box.ZIndex = 0
	body, props := useBody(c, p.Props, content, box.Padding, true, nil)
	props.Style = widget.Dress(look, box)
	props.Ref = state.JoinRefs[*element.Host](p.Ref, ref)
	props.Label = cmp.Or(p.Label, p.Title)
	props.Focusable, props.TabIndex = true, cmp.Or(p.TabIndex, -1)
	card := widget.CardProps{Props: props.As("dialog"), Parts: p.Parts}
	if !p.NoClose {
		card.OnClose = p.close
	}
	var shown element.Node
	if children := element.Children(c); !widget.HasNothing(children) {
		shown = body.element(children...)
	}
	return layer{style: veil, level: level, leaving: !p.open, onClose: p.close}.element(
		widget.Panel(th, "Dialog", card, shown))
}

// slide puts the panel to its side of the screen, as far out as it has come. In that direction it has a fixed size, so
// that nothing in it is laid out again on the way. Across it is as long as the screen, unless it is in a corner.
func (p *sheet) slide(look, box, veil *style.Style, screen style.Size) {
	const across, down = style.Left | style.Right, style.Top | style.Bottom
	horizontal, corner := p.Side&across != 0, p.Side&across != 0 && p.Side&down != 0

	length, least, most, room := &box.Width, &box.MinWidth, &box.MaxWidth, screen.W
	before, after := veil.Padding.Left, veil.Padding.Right
	size := style.Clamp(20, style.Full/2, 40)
	if !horizontal {
		length, least, most, room = &box.Height, &box.MinHeight, &box.MaxHeight, screen.H
		before, after = veil.Padding.Top, veil.Padding.Bottom
		size = style.Clamp(12, style.Full/2, 16)
	}
	margins := cellsOf(before, room, 0) + cellsOf(after, room, 0)
	n := cellsOf(*length, room, cellsOf(size, room, room))
	n = max(min(n, cellsOf(*most, room, n)), cellsOf(*least, room, 0))
	n = max(min(n, room-margins), 0)
	*length, *least, *most = style.Cells(n), style.Auto, style.Auto
	away := int(math.Round(float64(n+margins) * (1 - p.out)))

	fromStart := p.Side.Has(style.Left)
	veil.FlexDirection, veil.AlignItems = style.Row, style.Stretch
	switch {
	case !horizontal:
		veil.FlexDirection, fromStart = style.Column, p.Side.Has(style.Top)
	case corner && p.Side.Has(style.Top):
		veil.AlignItems = style.Start
	case corner:
		veil.AlignItems = style.End
	}
	veil.JustifyContent = style.End
	if fromStart {
		veil.JustifyContent, away = style.Start, -away
	}
	if horizontal {
		box.Translate.X += away
	} else {
		box.Translate.Y += away
	}
	fit(box, style.Full, style.Full)

	// It is flush with the sides of the screen, so it has an edge only where the page goes on.
	look.Border = style.Border{Frame: style.FrameHairline, Sides: facing(p.Side)}
	if box.Margin != (style.Edges{}) || veil.Padding != (style.Edges{}) || corner {
		look.Border.Sides = across | down
	}
}

// facing returns the side of a panel that faces the page if the panel is at side.
func facing(side style.Side) style.Side {
	switch {
	case side.Has(style.Left):
		return style.Right
	case side.Has(style.Right):
		return style.Left
	case side.Has(style.Top):
		return style.Bottom
	}
	return style.Top
}

// cellsOf returns d in cells inside of a parent of the given length, or fallback if it leaves that open.
func cellsOf(d style.Dimension, parent, fallback int) int {
	if n, ok := d.Resolve(parent); ok {
		return n
	}
	return fallback
}
