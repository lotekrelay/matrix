package input

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ToggleProps are the props of a component.Checkbox, a component.Switch and a component.Toggle.
type ToggleProps struct {
	widget.Field[bool]
	Icon widget.Icon
}

// Checkbox is component.Checkbox.
func Checkbox(p ToggleProps) *element.Element {
	return widget.Render("Checkbox", p.Key, renderCheckbox, p)
}

// Switch is component.Switch.
func Switch(p ToggleProps) *element.Element { return widget.Render("Switch", p.Key, renderSwitch, p) }

// Toggle is component.Toggle.
func Toggle(p ToggleProps) *element.Element { return widget.Render("Toggle", p.Key, renderToggle, p) }

func isOff(on bool) bool { return !on }

// useToggle returns the control of p, which a click turns on and off, with its states.
func useToggle(c *state.Ctx, p *ToggleProps) widget.Control[bool] {
	k := widget.UseField(c, p.Field, isOff)
	k.State |= style.Selected.If(k.Value.Get())
	if k.State.Has(style.Mixed) {
		k.State &^= style.Selected
	}
	k.OnClick = widget.Then(k.OnClick, func(*event.MouseEvent) { k.Value.Update(func(on bool) bool { return !on }) })
	k.Keys(func(ev *event.KeyEvent) {
		if ev.Repeat && (ev.Key == event.KeySpace || ev.Key == event.KeyEnter) {
			widget.Take(ev) // A key that is held down turns it over once.
		}
	})
	return k
}

// useKeyed reports whether the control has the focus from the keyboard, for what shows that inside of it.
func useKeyed(c *state.Ctx, k *widget.Control[bool]) bool {
	host := state.UseRef[*element.Host](c, nil)
	k.Ref = state.JoinRefs[*element.Host](k.Ref, host)
	return state.Use(c, state.Select(element.WatchState(host), func(s style.State) bool {
		return s.Has(style.FocusVisible)
	}))
}

func renderCheckbox(c *state.Ctx, p ToggleProps) element.Node {
	k := useToggle(c, &p)
	keyed := useKeyed(c, &k)
	mark := " "
	switch {
	case k.State.Has(style.Mixed):
		mark = "−"
	case k.State.Has(style.Selected):
		mark = widget.IconCheck.Glyph()
	}
	return beside(&k, &p, keyed, "Checkbox", "checkbox", true, mark)
}

func renderSwitch(c *state.Ctx, p ToggleProps) element.Node {
	k := useToggle(c, &p)
	keyed := useKeyed(c, &k)
	knob := "○  "
	switch {
	case k.State.Has(style.Mixed):
		knob = " ◐ "
	case k.State.Has(style.Selected):
		knob = "  ●"
	}
	return beside(&k, &p, keyed, "Switch", "switch", false, knob)
}

func renderToggle(c *state.Ctx, p ToggleProps) element.Node {
	k := useToggle(c, &p)
	return k.FrameBare(widget.Button(widget.ButtonProps{Props: k.Props, Icon: p.Icon}))
}

// beside returns a control that is a small box with content, and its label beside it. If it is not boxed, it is a track
// with a knob in place of the box.
//
// If the control is keyed, its box takes the accent: the focus is on the box, as on a page, and the label stays as it
// is.
func beside(
	k *widget.Control[bool], p *ToggleProps, keyed bool, tag, role string, boxed bool, content string,
) *element.Element {
	th := k.Theme
	indicator := drawnBox(k, p, keyed, content)
	switch {
	case th.Render == style.PixelMode:
	case !boxed:
		indicator = writtenTrack(k, p, keyed)
	default:
		indicator = writtenBox(k, p, keyed)
	}

	var icon, label, must element.Node
	if p.Icon != "" {
		icon = widget.Fixed(p.Icon.Glyph(), style.Ink{})
	}
	if p.Label != "" {
		label = widget.Line(p.Label, style.Ink{})
	}
	if p.Required {
		must = widget.Fixed("*", style.Ink{FG: th.Danger})
	}

	props := k.Props.Dress(style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, AlignSelf: style.Start, MaxWidth: style.Full,
		MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered:  {Ink: style.Ink{FG: th.FGHighlight}},
			style.Disabled: {Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed},
		},
	}).As(role)
	props.Focusable, props.Label = true, cmp.Or(p.Label, p.Tooltip)
	return k.FrameBare(widget.Host(tag, props, indicator, icon, label, must))
}

// writtenBox returns the box of a checkbox in Text Mode, see [widget.CheckBox].
func writtenBox(k *widget.Control[bool], p *ToggleProps, keyed bool) *element.Element {
	sign := widget.SignOff
	switch {
	case k.State.Has(style.Mixed):
		sign = widget.SignMixed
	case k.State.Has(style.Selected):
		sign = widget.SignOn
	}
	return widget.CheckBox(k.Theme, p.Tone, sign, k.State&style.Invalid|style.FocusVisible.If(keyed))
}

// writtenTrack returns a switch in Text Mode, see [widget.SwitchTrack].
func writtenTrack(k *widget.Control[bool], p *ToggleProps, keyed bool) *element.Element {
	return widget.SwitchTrack(k.Theme, p.Tone, k.State|style.FocusVisible.If(keyed))
}

// drawnBox returns the box of a control in Pixel Mode. It is filled if the value is on, or part of what it stands for
// is.
func drawnBox(k *widget.Control[bool], p *ToggleProps, keyed bool, content string) *element.Element {
	box := style.Surface{Material: style.Tint, Tone: style.Neutral, Elevation: -1}
	ink := style.Ink{}
	if k.State&(style.Selected|style.Mixed) != 0 {
		box = style.Surface{Material: style.Solid, Tone: p.Tone}
		if box.Tone <= style.Neutral {
			box.Tone = style.Primary
		}
		ink.Attrs = style.Bold
	}
	return widget.Host("Box", widget.Props{State: k.State&style.Invalid | style.FocusVisible.If(keyed), Style: style.Style{
		Surface: box, Border: style.Border{Frame: style.FrameHairline, Sides: style.Left | style.Right},
		Height: 1, FlexShrink: style.Off,
	}}, widget.Fixed(content, ink))
}
