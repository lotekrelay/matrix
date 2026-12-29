// Package theme derives theme color palettes from seed colors and computes
// surface fill, text, and border colors for packed uint64 colors from package pack.
package theme

import (
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Palette slot indices in [Colors] and [Refs].
const (
	BG = iota
	BGSecondary
	BGInset
	Backdrop
	FG
	FGSecondary
	FGHighlight
	FGDisabled
	Selection
	Border
	BorderFocused
	Scrollbar
	ShadowLight
	ShadowDark
	Primary
	Secondary
	Success // Status colors start here (Success through Danger).
	Warning
	Danger

	Count // Total number of palette slots.
)

// Colors holds a theme's packed color palette indexed by the slot constants.
type Colors [Count]uint64

// Refs holds pointers to a caller's theme color fields indexed by the slot constants.
type Refs[C ~uint64] [Count]*C

func (r *Refs[C]) load() (c Colors) {
	for i, ref := range r {
		c[i] = uint64(*ref)
	}
	return c
}

func (r *Refs[C]) store(c *Colors) {
	for i, ref := range r {
		*ref = C(c[i])
	}
}

// Look configures the scheme and shadow depth used to derive a theme palette.
type Look struct {
	Light bool    // Enables light mode when true, dark mode when false.
	Depth float64 // Shadow lightness offset; non-positive values use [DefaultDepth].
}

// Seed holds the base colors used to generate a theme palette. Zero fields use
// built-in scheme defaults.
type Seed struct {
	Page, Text, Primary, Secondary uint64
}

// Surface tone identifiers matching style.Tone.
const (
	toneAuto uint8 = iota
	toneNeutral
	tonePrimary
	toneSecondary
	toneSuccess
	toneWarning
	toneDanger
)

// Tone returns the resolved palette color for the given style.Tone value.
func Tone[C ~uint64](refs Refs[C], light bool, tone uint8) C {
	colors := refs.load()
	return C(colors.tone(light, tone))
}

func (c *Colors) tone(light bool, tone uint8) uint64 {
	i := FG
	switch tone {
	case tonePrimary:
		i = Primary
	case toneSecondary:
		i = Secondary
	case toneSuccess:
		i = Success
	case toneWarning:
		i = Warning
	case toneDanger:
		i = Danger
	}
	return c.at(i, light)
}

// at returns slot i resolved for the light or dark scheme.
func (c *Colors) at(i int, light bool) uint64 {
	return pack.ForScheme(c[i], !light)
}

// isTerminals reports whether c is the terminal default color or transparent.
func isTerminals(c uint64) bool {
	kind := pack.KindOf(c)
	return kind == pack.ColorDefault || kind == pack.ColorTransparent
}

// drawnAs returns c as an opaque color for math, substituting own when c is
// terminal-default or transparent.
func drawnAs(c, own uint64) uint64 {
	if isTerminals(c) {
		return own
	}
	return chroma.Opaque(c)
}
