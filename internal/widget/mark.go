package widget

import (
	"cmp"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Signs of something that is checked: what a box stands for, and what an option of a list has before it.
const (
	SignOff   = ""
	SignOn    = "✓"
	SignMixed = "−"
)

// markStates are the states that the box of a control shows in what it is filled with.
const markStates = style.Invalid | style.FocusVisible

// block is what the box of a control is drawn with: three quarters of a cell from the bottom up. So a box is about
// as high as the text beside it, as on a page, and boxes right below each other stay apart.
const block = "▆"

// blocks returns cells of the box of a control in the color c, or in idle while the control takes no input.
func blocks(cells int, c, idle style.Color) element.Node {
	if cells == 0 {
		return nil
	}
	return Text(strings.Repeat(block, cells), style.Style{
		Ink: style.Ink{FG: c}, TextWrap: style.WrapNone, FlexShrink: style.Off, Ornament: style.On,
		When: style.When{style.Disabled: {Ink: style.Ink{FG: idle}}},
	})
}

// CheckBox returns the box of something that is checked, in Text Mode: a filled square of two cells, as a checkbox on
// a page is a box and not a character. It has the tone while sign is [SignOn], half of it has while sign is
// [SignMixed], and it is a bare panel otherwise. The states in s that show are that it is wrong, and that it has the
// focus from the keyboard.
//
// What tells the states apart is the color alone: a sign in the box would need all of the height of its cell, and
// then boxes right below each other run into a bar.
func CheckBox(th *style.Theme, tone style.Tone, sign string, s style.State) *element.Element {
	bare := style.Surface{Material: style.Tint, Tone: style.Neutral, Elevation: 2}
	full := style.Surface{Material: style.Solid, Tone: cmp.Or(tone, style.Primary)}
	empty, _, _ := th.Paint(bare, s&markStates)
	filled, _, _ := th.Paint(full, s&markStates)
	idle, _, _ := th.Paint(bare, style.Disabled)
	first, second := empty, empty
	switch sign {
	case SignOn:
		first, second = filled, filled
	case SignMixed:
		first = filled
	}
	return Host("Box", Props{Style: style.Style{FlexDirection: style.Row, FlexShrink: style.Off}},
		blocks(1, first, idle), blocks(1, second, idle))
}

// SwitchTrack returns a switch in Text Mode: a track of four cells with a knob of two, which is at the end that it is
// switched to, or in the middle if it is neither on nor off. The track has the tone while it is on.
func SwitchTrack(th *style.Theme, tone style.Tone, s style.State) *element.Element {
	on, mixed := s.Has(style.Selected), s.Has(style.Mixed)
	track := style.Surface{Material: style.Panel, Elevation: -1}
	knob := th.FGSecondary
	if on || mixed {
		track = style.Surface{Material: style.Solid, Tone: cmp.Or(tone, style.Primary)}
		knob = th.FGHighlight
	}
	fill, _, _ := th.Paint(track, s&markStates)
	idle, faint, _ := th.Paint(track, style.Disabled)
	before, after := 0, 2
	switch {
	case mixed:
		before, after = 1, 1
	case on:
		before, after = 2, 0
	}
	return Host("Box", Props{Style: style.Style{FlexDirection: style.Row, FlexShrink: style.Off}},
		blocks(before, fill, idle), blocks(2, knob, faint), blocks(after, fill, idle))
}
