// Package theme grows the colors of a theme from a few seeds, and computes what a surface looks like under it. A color
// is the number that package pack makes of it.
package theme

import (
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Indexes of the colors of a theme.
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
	Success // From here on, colors tell how something went.
	Warning
	Danger

	Count // Number of colors.
)

// Colors are the colors of a theme.
type Colors [Count]uint64

// Refs are where a theme keeps its colors.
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

// Look is the settings of a theme that its colors depend on.
type Look struct {
	Light bool    // Whether the page is light.
	Depth float64 // How far shadows stand out, as a change in lightness.
}

// Seed is the colors that a theme grows from. One that is zero is not set.
type Seed struct {
	Page, Text, Primary, Secondary uint64
}

// Tones of a surface, numbered as in package style.
const (
	toneAuto uint8 = iota
	toneNeutral
	tonePrimary
	toneSecondary
	toneSuccess
	toneWarning
	toneDanger
)

// Tone returns the color of a style.Tone.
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

// at returns the color at i as it is under a light or a dark scheme.
func (c *Colors) at(i int, light bool) uint64 {
	return pack.ForScheme(c[i], !light)
}

// isTerminals reports whether c leaves the color to the terminal: its own one, or nothing drawn over it.
func isTerminals(c uint64) bool {
	kind := pack.KindOf(c)
	return kind == pack.ColorDefault || kind == pack.ColorTransparent
}

// drawnAs returns the opaque color to compute with for c, which is own where c leaves it to the terminal.
func drawnAs(c, own uint64) uint64 {
	if isTerminals(c) {
		return own
	}
	return chroma.Opaque(c)
}
