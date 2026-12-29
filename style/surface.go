package style

import "github.com/lotekrelay/matrix/internal/names"

// Surface is what an element is made of, and how it sits in the light. Any element can have one, and the text inside
// keeps its contrast against it.
type Surface struct {
	Material    Material  // What fills the element.
	Tone        Tone      // Meaning that its colors carry.
	Elevation   Elevation // Level above the page. Below zero it is sunk in.
	Shadow      Switch    // Whether it casts a shadow on what is behind it, in Pixel Mode. Text Mode has none.
	ShadowColor Color     // Color of the shadow; not set, it is the theme's.
}

// Material is what fills an element.
type Material uint8

// Materials.
const (
	MaterialAuto Material = iota // The component's own. A plain box has none.
	Plain                        // Nothing: the content sits on whatever is behind it.
	Panel                        // Neutral, and lighter or darker with Elevation.
	Tint                         // A panel with a wash of its Tone.
	Solid                        // Its Tone at full strength.
	Glass                        // Translucent, tinted by its Tone if it has one.
	Skeleton                     // A pulsing placeholder for content on its way.
)

// Tone is the meaning of a color. A [Theme] has the color for it.
type Tone uint8

// Tones.
const (
	ToneAuto  Tone = iota // The component's own.
	Neutral               // No meaning in particular.
	Primary               // The main thing to look at or do.
	Secondary             // The next one.
	Success               // It went well.
	Warning               // It needs attention.
	Danger                // It went wrong, or destroys something.
)

// String returns the name of t in lower case.
func (t Tone) String() string {
	return names.Tone(uint8(t))
}

// Elevation is a level above the page, from [MinElevation] to [MaxElevation]. Zero is not set.
type Elevation int8

// Elevation levels.
const (
	Flat         Elevation = -128 // Level with the page.
	MinElevation Elevation = -5   // Sunk in the deepest.
	MaxElevation Elevation = 5    // Raised the highest.
)

// Pixel is what only Pixel Mode draws. Text Mode leaves all of it out, so an element has to look right without it.
type Pixel struct {
	Radius Radius // Rounding of the corners.
	Relief Relief // Shape that Elevation gives the surface.
	Rim    Switch // Hairline around the surface; it has one unless this is Off.
	Ripple Ripple // Rings of shadow that keep running from the edge.
}

// Radius is a corner rounding.
type Radius uint8

// Corner roundings.
const (
	RadiusAuto Radius = iota // The component's own.
	RadiusNone
	RadiusSM
	RadiusMD
	RadiusLG
	RadiusXL
	RadiusPill // Round ends.
)

// Relief is the shape of a raised or sunk surface.
type Relief uint8

// Reliefs.
const (
	ReliefAuto   Relief = iota // The component's own.
	ReliefBevel                // Flat, with beveled edges.
	ReliefConvex               // Domed.
	ReliefWell                 // A raised rim around a sunk middle.
)

// Ripple is a repeating wave of shadow that draws the eye to a surface.
type Ripple uint8

// Ripples.
const (
	RippleAuto Ripple = iota // The component's own.
	RippleNone
	RippleOut // Away from the surface.
	RippleIn  // Toward the surface.
)
