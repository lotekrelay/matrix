// Package names has the names of the values that package style counts from zero.
package names

import (
	"math/bits"
	"strings"
)

// Tables of names, in the order in which style declares the values.
var (
	tones   = [...]string{"auto", "neutral", "primary", "secondary", "success", "warning", "danger"}
	schemes = [...]string{"auto", "dark", "light"}
	renders = [...]string{"auto", "text", "pixel"}
	mouse   = [...]string{
		"auto", "default", "pointer", "text", "crosshair", "move", "grab", "grabbing", "ew-resize", "ns-resize",
		"not-allowed", "wait", "progress", "help",
	}
	states = [...]string{
		"Selected", "Mixed", "Expanded", "ReadOnly", "Hovered", "FocusWithin", "Focused", "FocusVisible", "Editing",
		"Pressed", "DropTarget", "Dragged", "Invalid", "Busy", "Disabled",
	}
)

// Tone returns the name of a style.Tone.
func Tone(t uint8) string { return at(tones[:], t) }

// Scheme returns the name of a style.Scheme.
func Scheme(s uint8) string { return at(schemes[:], s) }

// RenderMode returns the name of a style.RenderMode.
func RenderMode(m uint8) string { return at(renders[:], m) }

// MouseShape returns the CSS cursor keyword of a style.MouseShape.
func MouseShape(m uint8) string { return at(mouse[:], m) }

// State returns the names of the flags in a style.State joined with "|".
func State(s uint16) string {
	if i := bits.TrailingZeros16(s); i < len(states) && s == 1<<i {
		return states[i]
	}
	var b strings.Builder
	for i, name := range states {
		if s&(1<<i) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('|')
		}
		b.WriteString(name)
	}
	return b.String()
}

// at returns the name at i, or the first one for a value that has none.
func at(names []string, i uint8) string {
	if int(i) < len(names) {
		return names[i]
	}
	return names[0]
}
