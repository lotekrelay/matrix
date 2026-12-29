// Package style defines visual styling primitives for Matrix: geometry, color, layout, materials, motion, and themes.
//
// [Style] provides a typed style specification with CSS-aligned field names, cell-based lengths, and built-in state
// and responsive rules:
//
//	style.Style{
//		Width:      style.Full - 4,
//		Padding:    style.XY(2, 1),
//		BG:         0x181C24,
//		Transition: style.Snappy,
//		When: style.When{
//			style.Hovered:      {BG: 0x222834},
//			style.MaxWidth(40): {FlexDirection: style.Column},
//		},
//	}
//
// Every field's zero value means unset, leaving the default to the component so styles can be layered with [Merge].
// Explicit clearing values therefore have dedicated constants: [Zero] for zero cells, [Off] for boolean switches,
// [Plain] for no material, and [Flat] for no elevation.
//
// [Style] describes Text Mode rendering; Pixel Mode extensions live in [Pixel].
//
// Package style does not import any other public Matrix packages.
package style
