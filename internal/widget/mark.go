package widget

import (
	"cmp"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Check state symbols used by [CheckBox] and selectable list options.
const (
	SignOff   = ""
	SignOn    = "✓"
	SignMixed = "−"
)

// markStates masks the interactive states reflected in checkbox and switch fills.
const markStates = style.Invalid | style.FocusVisible

// block draws checkbox and switch fills at 3/4 cell height so they match adjacent
// text height and stay visually separated on consecutive rows.
const block = "▆"

// blocks renders cells copies of block in color c, switching to idle when disabled.
func blocks(cells int, c, idle style.Color) element.Node {
	if cells == 0 {
		return nil
	}
	return Text(strings.Repeat(block, cells), style.Style{
		Ink: style.Ink{FG: c}, TextWrap: style.WrapNone, FlexShrink: style.Off, Ornament: style.On,
		When: style.When{style.Disabled: {Ink: style.Ink{FG: idle}}},
	})
}

// CheckBox returns a 2-cell Text Mode checkbox indicator. Both cells use tone
// when sign is [SignOn], the left cell uses tone when sign is [SignMixed], and
// both use a neutral fill otherwise. Validation and keyboard-focus states in s
// tint the fill colors.
//
// States are distinguished by color rather than an embedded glyph because a
// full-height cell box merges adjacent rows into a solid vertical bar.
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

// SwitchTrack returns a 4-cell Text Mode toggle switch with a 2-cell knob placed
// at the left (off), center (mixed), or right (on). The track uses tone when on
// or mixed.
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
