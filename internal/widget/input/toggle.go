package input

import (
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

func renderCheckbox(c *state.Ctx, p ToggleProps) element.Node {
	k := useToggle(c, &p)
	mark := " "
	switch {
	case k.State.Has(style.Mixed):
		mark = "−"
	case k.State.Has(style.Selected):
		mark = widget.IconCheck.Glyph()
	}
	return beside(&k, &p, "Checkbox", "checkbox", mark)
}

func renderSwitch(c *state.Ctx, p ToggleProps) element.Node {
	k := useToggle(c, &p)
	knob := "○  "
	switch {
	case k.State.Has(style.Mixed):
		knob = " ◐ "
	case k.State.Has(style.Selected):
		knob = "  ●"
	}
	return beside(&k, &p, "Switch", "switch", knob)
}

func renderToggle(c *state.Ctx, p ToggleProps) element.Node {
	k := useToggle(c, &p)
	return k.FrameBare(widget.Button(widget.ButtonProps{Props: k.Props, Icon: p.Icon}))
}

// beside returns a control that is a small box with content, and its label beside it. The box is filled if the value is
// on, or part of what it stands for is. The lines at its sides show where it is without colors.
func beside(k *widget.Control[bool], p *ToggleProps, tag, role, content string) *element.Element {
	th := k.Theme
	box := style.Surface{Material: style.Tint, Tone: style.Neutral, Elevation: -1}
	ink := style.Ink{}
	if k.State&(style.Selected|style.Mixed) != 0 {
		box = style.Surface{Material: style.Solid, Tone: p.Tone}
		if box.Tone <= style.Neutral {
			box.Tone = style.Primary
		}
		ink.Attrs = style.Bold
	}
	indicator := widget.Host("Box", widget.Props{State: k.State & style.Invalid, Style: style.Style{
		Surface: box, Border: style.Border{Frame: style.FrameHairline, Sides: style.Left | style.Right},
		Height: 1, FlexShrink: style.Off,
	}}, widget.Fixed(content, ink))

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

	accent := widget.Accent(th, p.Tone, style.Primary)
	props := k.Props.Dress(style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, AlignSelf: style.Start, MaxWidth: style.Full,
		MouseShape: style.MouseShapePointer, Border: style.Border{Frame: style.FrameHidden, Sides: style.Left},
		When: style.When{
			style.Hovered: {Ink: style.Ink{FG: th.FGHighlight}},
			style.FocusVisible: {
				Ink: style.Ink{FG: accent}, Border: style.Border{Frame: style.FrameBar, Color: accent},
			},
			style.Disabled: {Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed},
		},
	}).As(role)
	props.Focusable = true
	return k.FrameBare(widget.Host(tag, props, indicator, icon, label, must))
}
