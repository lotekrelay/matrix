// Package style says how things look: geometry, color, layout, materials, motion and themes.
//
// A [Style] is React's style object, typed. Its fields have their CSS names, lengths are plain numbers of cells, and
// what depends on a state or on the space there is belongs to the style, not to code around it:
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
// The zero value of a field always means that it is not set, which leaves it to the component. So styles can be laid
// over each other with [Merge], as object spread does it in JSX. A value that takes something away therefore has a name
// of its own: [Zero] for no cells, [Off] for a switch, [Plain] for no material, [Flat] for no elevation.
//
// Style describes Text Mode. What only Pixel Mode can draw is set apart in [Pixel].
//
// The package imports nothing else of Matrix.
package style
