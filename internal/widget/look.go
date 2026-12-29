package widget

import (
	"cmp"
	"reflect"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// UseTheme returns the active theme from context. UseTheme is not a hook.
func UseTheme(c *state.Ctx) *style.Theme {
	th := state.Use(c, app.Theme)
	return &th
}

// Dress merges own over look. Non-zero fields in own also override look's
// conditional styles (look.When), except Material, because look's conditional
// rules are computed for that material and own.When can override them explicitly.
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

// Fills reports whether own specifies no explicit size or flex growth, meaning
// a stretchable component should grow to fill available space.
func Fills(own *style.Style) bool {
	return own.Width == style.Auto && own.Height == style.Auto && own.FlexBasis == style.Auto && own.FlexGrow == 0
}

// IsSingle reports whether a control should render as a single row, either
// because own.Height is 1 or because own.Height is Auto under [style.Compact] density.
func IsSingle(th *style.Theme, own *style.Style) bool {
	return own.Height == 1 || own.Height == style.Auto && th.Density == style.Compact
}

// Spaced selects compact, comfortable, or spacious according to th.Density.
func Spaced(th *style.Theme, compact, comfortable, spacious int) int {
	switch th.Density {
	case style.Compact:
		return compact
	case style.Spacious:
		return spacious
	}
	return comfortable
}

// Gap returns the default spacing between parts of a component for th.Density.
func Gap(th *style.Theme) style.Dimension { return style.Cells(Spaced(th, 0, 1, 1)) }

// Quiet returns the secondary foreground ink used for hints and de-emphasized text.
func Quiet(th *style.Theme) style.Ink { return style.Ink{FG: th.FGSecondary} }

// QuietIn returns [Quiet](th) when enabled, or a zero [style.Ink] when disabled so the element inherits disabled styling.
func QuietIn(th *style.Theme, disabled bool) style.Ink {
	if disabled {
		return style.Ink{}
	}
	return Quiet(th)
}

// Accent returns th's color for tone, defaulting to fallback when tone is zero.
func Accent(th *style.Theme, tone, fallback style.Tone) style.Color {
	return th.Tone(cmp.Or(tone, fallback))
}

// ToneInk returns a legible foreground color matching s's tone against its
// surface fill, defaulting to [style.Panel] when s.Material is unset.
func ToneInk(th *style.Theme, s style.Surface) style.Color {
	s.Material = cmp.Or(s.Material, style.Panel)
	_, ink, _ := th.Paint(s, 0)
	return ink
}

// sides is the horizontal border mask for single-row controls.
const sides = style.Left | style.Right

// frameOf returns the Text Mode border frame for surface s. Surfaces that share
// their background get a rounded line border; elevated or solid surfaces use
// half-row fill padding ([style.FramePad]) without border lines.
func frameOf(s style.Surface) style.Frame {
	if s.Material == style.Plain || s.Elevation == style.Flat && s.Material != style.Solid {
		return style.FrameRounded
	}
	return style.FramePad
}

// ButtonStyle returns the base style for a clickable control on surface s.
// Interactive surface colors come from the runtime; this adds layout and state rules:
//
//   - Keyboard focus uses the runtime's accent styling without an extra marker.
//   - [style.Plain] buttons render as bare text in s.Tone and reveal a surface
//     only when hovered, pressed, focused, or selected.
//   - Single-row buttons have height 1 with hidden left/right borders; multi-row
//     buttons have height 3 with half-row top/bottom fill padding so both widths match.
func ButtonStyle(th *style.Theme, s style.Surface, single bool) style.Style {
	look := style.Style{
		Surface: s, FlexDirection: style.Row, JustifyContent: style.Center, AlignItems: style.Center,
		Gap: 1, MouseShape: style.MouseShapePointer,
		Padding: style.XY(Spaced(th, 1, 1, 2), 0), Height: 3, Border: style.Border{Frame: frameOf(s)},
	}
	if s.Material == style.Plain {
		look.Border.Frame = style.FramePad // Use pad framing so the button stays borderless at rest and fills cleanly when active.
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

// WellStyle returns the base style for a recessed input or value container.
// Focus and invalid state colors come from the runtime. When s.Material is
// [style.Plain], the well renders without a recessed box.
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

// RowStyle returns the base style for selectable list or option rows, with hover,
// focus, selection, and disabled states. Lists that hold focus on the container
// highlight the active row by setting [style.Selected].
func RowStyle(th *style.Theme) style.Style {
	selected := style.Style{Ink: style.Ink{BG: th.Selection, FG: th.FGHighlight}}
	return style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, Padding: style.XY(1, 0),
		FlexShrink: style.Off, MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered:                  {Ink: style.Ink{BG: th.BGSecondary}},
			style.Selected:                 selected,
			style.Selected | style.Hovered: selected, // Keep selection highlight visible while hovered.
			style.FocusVisible:             selected,
			style.Disabled: {
				Ink: style.Ink{BG: style.Transparent, FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed,
			},
		},
	}
}

// CardStyle returns the base style for a panel or card using elevation raised
// when own.Elevation is unset. Non-solid toned cards keep body text in th.FG for
// readability, and [style.Plain] cards omit borders and padding.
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

// Still returns conditional styles that lock surface s to its resting colors on
// hover and press, suppressing the runtime's default interactive highlight for
// non-interactive containers.
func Still(th *style.Theme, s style.Surface) style.When {
	if s.Material == style.Plain || s.Material == style.Glass || s.Material == style.Skeleton {
		return nil // No opaque resting fill to lock.
	}
	var rest style.Style
	rest.BG, rest.FG, rest.Border.Color = th.Paint(s, 0)
	return style.When{style.Hovered: rest, style.Pressed: rest}
}

// split partitions st into picked (fields copied by pick) and rest (remaining
// fields after drop), recursively splitting st.When entries into both results.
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

// SplitOuter splits st into outer layout/positioning properties for a wrapper
// element and inner styling properties for the wrapped control.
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

// SplitContent splits st into child-layout properties (flex, grid, gap, overflow)
// for an inner content container and box styling properties for the outer shell.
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
