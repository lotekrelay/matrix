package widget

import (
	"cmp"
	"reflect"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// UseTheme returns the theme that a component is drawn with. It is not a hook.
func UseTheme(c *state.Ctx) *style.Theme {
	th := state.Use(c, app.Theme)
	return &th
}

// Dress returns look with the user's own style over it. What own sets wins over the conditions of look as well: a
// button that is given a background keeps it under the mouse, unless a condition in own says otherwise. The Material
// alone does not, since look is made for it, and what it makes of that in a state is on purpose.
func Dress(look, own style.Style) style.Style {
	under := own
	under.When, under.Material = nil, style.MaterialAuto
	if len(look.When) > 0 && !reflect.ValueOf(&under).Elem().IsZero() {
		kept := make(style.When, len(look.When))
		for condition, over := range look.When {
			kept[condition] = Dress(over, under)
		}
		look.When = kept
	}
	return style.Merge(look, own)
}

// Fills reports whether a component that likes to have all the room there is should grow into it, as own does not say
// how large it is to be.
func Fills(own *style.Style) bool {
	return own.Width == style.Auto && own.Height == style.Auto && own.FlexBasis == style.Auto && own.FlexGrow == 0
}

// IsSingle reports whether a control that has rows to spare is to be drawn in a single one: if it is given that height,
// or if it is given none and the theme is compact.
func IsSingle(th *style.Theme, own *style.Style) bool {
	return own.Height == 1 || own.Height == style.Auto && th.Density == style.Compact
}

// Spaced returns what th leaves of space that is compact, comfortable or spacious.
func Spaced(th *style.Theme, compact, comfortable, spacious int) int {
	switch th.Density {
	case style.Compact:
		return compact
	case style.Spacious:
		return spacious
	}
	return comfortable
}

// Gap returns the space between the parts of a component.
func Gap(th *style.Theme) style.Dimension { return style.Cells(Spaced(th, 0, 1, 1)) }

// Quiet returns the ink of text that is of less weight, such as a hint.
func Quiet(th *style.Theme) style.Ink { return style.Ink{FG: th.FGSecondary} }

// QuietIn is [Quiet] for a part of something that may be disabled. If it is, the part has the ink of the rest.
func QuietIn(th *style.Theme, disabled bool) style.Ink {
	if disabled {
		return style.Ink{}
	}
	return Quiet(th)
}

// Accent returns the color of tone, or of fallback if there is none.
func Accent(th *style.Theme, tone, fallback style.Tone) style.Color {
	return th.Tone(cmp.Or(tone, fallback))
}

// ToneInk returns the color of the tone of the surface s for text that is to have it, such as a title. It can be read
// on what s is filled with, which is a panel if s has no material of its own.
func ToneInk(th *style.Theme, s style.Surface) style.Color {
	s.Material = cmp.Or(s.Material, style.Panel)
	_, ink, _ := th.Paint(s, 0)
	return ink
}

// sides are the two sides of a control in a single row that its frame is on.
const sides = style.Left | style.Right

// frameOf returns the frame that a surface has in Text Mode, if it is to have one. One that differs from what is around
// it has no lines: its fill is what shows it, and that begins and ends half a row in, as the padding of a box on a page
// does. One that does not differ has a line through the middle of the cells.
func frameOf(s style.Surface) style.Frame {
	if s.Material == style.Plain || s.Elevation == style.Flat && s.Material != style.Solid {
		return style.FrameRounded
	}
	return style.FramePad
}

// ButtonStyle returns how something looks that is pressed, on the surface s. The runtime gives it the colors of its
// states. What is added here is what they need to show:
//
//   - With the focus from the keyboard it takes on the accent, as the runtime has it. There is no mark beside it.
//   - One without a material looks like text in its tone. It shows a surface only while it is used, at the level of s,
//     or selected, which stands out at any level.
//   - It has a single row, or else three, of which the first and the last are half ones of its fill. Both are equally
//     wide.
func ButtonStyle(th *style.Theme, s style.Surface, single bool) style.Style {
	look := style.Style{
		Surface: s, FlexDirection: style.Row, JustifyContent: style.Center, AlignItems: style.Center,
		Gap: 1, MouseShape: style.MouseShapePointer,
		Padding: style.XY(Spaced(th, 1, 1, 2), 0), Height: 3, Border: style.Border{Frame: frameOf(s)},
	}
	if s.Material == style.Plain {
		look.Border.Frame = style.FramePad // Of what fills it while it is used. Without that there is nothing to see.
	}
	if single {
		look.Height, look.Border = 1, style.Border{Frame: style.FrameHidden, Sides: sides}
	}
	busy := style.Style{MouseShape: style.MouseShapeProgress}
	disabled := style.Style{MouseShape: style.MouseShapeNotAllowed}
	look.When = style.When{style.Busy: busy, style.Disabled: disabled}
	if s.Material == style.Plain {
		shown := style.Style{Surface: style.Surface{Material: style.Panel, Elevation: s.Elevation}}
		if s.Tone > style.Neutral {
			look.FG = th.Tone(s.Tone)
		}
		disabled.Material, disabled.FG = style.Plain, th.FGDisabled
		look.When[style.Hovered], look.When[style.Pressed] = shown, shown
		look.When[style.Selected] = style.Style{Surface: style.Surface{Material: style.Tint, Elevation: 1}}
		look.When[style.FocusVisible] = shown
		look.When[style.Disabled] = disabled
	}
	return look
}

// WellStyle returns how something looks that is typed into, or that holds a value: a box sunk into what is around it,
// as high as a button. The runtime gives it the colors of its states: it takes on the accent with the focus, and the
// color of what is wrong. With a material of [style.Plain] it is nothing but the value.
func WellStyle(th *style.Theme, s style.Surface, framed bool) style.Style {
	if s.Material == style.Plain {
		return style.Style{
			FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, MouseShape: style.MouseShapeText,
			When: style.When{style.Disabled: {
				Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed,
			}},
		}
	}
	s.Material = cmp.Or(s.Material, style.Panel)
	s.Elevation = cmp.Or(s.Elevation, -1)
	look := style.Style{
		Surface: s, FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, MouseShape: style.MouseShapeText,
		Height: 1, Padding: style.XY(1, 0), Border: style.Border{Frame: style.FrameHidden, Sides: sides},
	}
	if framed {
		look.Height, look.Border = 3, style.Border{Frame: style.FramePad}
	}
	look.When = style.When{style.Disabled: {MouseShape: style.MouseShapeNotAllowed}}
	return look
}

// RowStyle returns how one of many looks, such as an option or a row of a list: a line that lights up under the mouse,
// for which a component has the color of its [Band], and with that of a selection where it is [style.Selected]. A list
// that has the focus itself puts the row that the keys are on into [style.Selected] as well.
func RowStyle(th *style.Theme) style.Style {
	selected := style.Style{Ink: style.Ink{BG: th.Selection, FG: th.FGHighlight}}
	return style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, Padding: style.XY(1, 0),
		FlexShrink: style.Off, MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered:                  {Ink: style.Ink{BG: th.BGSecondary}},
			style.Selected:                 selected,
			style.Selected | style.Hovered: selected, // The mouse does not hide the selection.
			style.FocusVisible:             selected,
			style.Disabled: {
				Ink: style.Ink{BG: style.Transparent, FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed,
			},
		},
	}
}

// CardStyle returns how a panel looks whose own style is given, at the level raised unless that has another one. What
// it is made of shows a tone, and so do its edge and its title, but the text in it is there to be read. A panel that is
// [style.Plain] has nothing around it either, so that it is in line with what is above and below.
func CardStyle(th *style.Theme, own *style.Style, raised style.Elevation) style.Style {
	s := own.Surface
	s.Material, s.Elevation = cmp.Or(s.Material, style.Panel), cmp.Or(s.Elevation, raised)
	look := style.Style{
		Surface: s, Border: style.Border{Frame: frameOf(s)}, Gap: Gap(th),
		Padding: style.XY(Spaced(th, 1, 2, 3), Spaced(th, 0, 1, 2)), When: Still(th, s),
	}
	if s.Material == style.Plain {
		look.Border, look.Padding = style.Border{}, style.Edges{}
	}
	if s.Tone > style.Neutral && s.Material != style.Solid && own.BG == style.NoColor {
		look.FG = th.FG
		if look.When == nil {
			look.When = style.When{}
		}
		for condition, rest := range look.When {
			rest.FG = th.FG
			look.When[condition] = rest
		}
		look.When[style.Disabled] = style.Style{Ink: style.Ink{FG: th.FGDisabled}}
	}
	return look
}

// Still returns the conditions under which the surface s, which only holds other things, stays as it is while the mouse
// is over them. A surface lights up by itself.
func Still(th *style.Theme, s style.Surface) style.When {
	if s.Material == style.Plain || s.Material == style.Glass || s.Material == style.Skeleton {
		return nil // Those have no opaque fill to stay at.
	}
	var rest style.Style
	rest.BG, rest.FG, rest.Border.Color = th.Paint(s, 0)
	return style.When{style.Hovered: rest, style.Pressed: rest}
}

// split takes st apart into two styles: one with the fields that pick copies from its second argument to its first, and
// one with all others, which drop clears. Conditions go to both sides, each with the fields that are for it.
func split(st style.Style, pick func(to, from *style.Style), drop func(st *style.Style)) (picked, rest style.Style) {
	when := st.When
	st.When = nil
	pick(&picked, &st)
	drop(&st)
	rest = st
	if len(when) > 0 {
		picked.When, rest.When = make(style.When, len(when)), make(style.When, len(when))
		for condition, over := range when {
			picked.When[condition], rest.When[condition] = split(over, pick, drop)
		}
	}
	return picked, rest
}

// SplitOuter takes the style of a component apart whose element is inside of another one: outer is its size and its
// place among its siblings, for the element around, and inner is all else. The inner one is as wide as the outer one.
func SplitOuter(st style.Style) (outer, inner style.Style) {
	outer, inner = split(st, func(to, from *style.Style) {
		to.Width, to.MinWidth, to.MaxWidth = from.Width, from.MinWidth, from.MaxWidth
		to.Display = hiddenOnly(from.Display)
		to.FlexGrow, to.FlexShrink, to.FlexBasis = from.FlexGrow, from.FlexShrink, from.FlexBasis
		to.AlignSelf, to.JustifySelf = from.AlignSelf, from.JustifySelf
		to.GridColumn, to.GridRow = from.GridColumn, from.GridRow
		to.ColumnSpan, to.RowSpan = from.ColumnSpan, from.RowSpan
		to.Margin, to.Position, to.ZIndex, to.Translate = from.Margin, from.Position, from.ZIndex, from.Translate
		to.Top, to.Right, to.Bottom, to.Left = from.Top, from.Right, from.Bottom, from.Left
	}, func(st *style.Style) {
		st.Width, st.MinWidth, st.MaxWidth = 0, 0, 0
		if st.Display == style.DisplayNone {
			st.Display = 0
		}
		st.FlexGrow, st.FlexShrink, st.FlexBasis = 0, 0, 0
		st.AlignSelf, st.JustifySelf = 0, 0
		st.GridColumn, st.GridRow, st.ColumnSpan, st.RowSpan = 0, 0, 0, 0
		st.Margin, st.Position, st.ZIndex, st.Translate = style.Edges{}, 0, 0, style.Point{}
		st.Top, st.Right, st.Bottom, st.Left = 0, 0, 0, 0
	})
	return outer, inner
}

func hiddenOnly(d style.Display) style.Display {
	if d == style.DisplayNone {
		return d
	}
	return 0
}

// SplitContent takes the style of a component apart that has something around its children: content is how they are
// laid out, for the element that they are in, and box is all else.
func SplitContent(st style.Style) (content, box style.Style) {
	return split(st, func(to, from *style.Style) {
		if from.Display != style.DisplayNone {
			to.Display = from.Display
		}
		to.FlexDirection, to.FlexWrap, to.JustifyContent = from.FlexDirection, from.FlexWrap, from.JustifyContent
		to.AlignItems, to.JustifyItems = from.AlignItems, from.JustifyItems
		to.Gap, to.RowGap, to.ColumnGap = from.Gap, from.RowGap, from.ColumnGap
		to.GridTemplateColumns, to.GridTemplateRows = from.GridTemplateColumns, from.GridTemplateRows
		to.GridAutoColumns, to.GridAutoRows = from.GridAutoColumns, from.GridAutoRows
		to.GridAutoFlow, to.GridDense = from.GridAutoFlow, from.GridDense
		to.Overflow = from.Overflow
	}, func(st *style.Style) {
		st.Display = hiddenOnly(st.Display)
		st.FlexDirection, st.FlexWrap, st.JustifyContent, st.AlignItems, st.JustifyItems = 0, 0, 0, 0, 0
		st.Gap, st.RowGap, st.ColumnGap = 0, 0, 0
		st.GridTemplateColumns, st.GridTemplateRows = nil, nil
		st.GridAutoColumns, st.GridAutoRows, st.GridAutoFlow, st.GridDense = 0, 0, 0, 0
		st.Overflow = 0
	})
}
