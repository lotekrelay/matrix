package style

import "github.com/lotekrelay/matrix/internal/names"

// Surface describes an element's background material, semantic tone, and elevation. Text inside a Surface preserves
// readable contrast against it.
type Surface struct {
	Material    Material  // Fill style.
	Tone        Tone      // Semantic color role.
	Elevation   Elevation // Depth relative to the page; negative values appear recessed.
	Shadow      Switch    // Whether the surface casts a shadow in Pixel Mode (unused in Text Mode).
	ShadowColor Color     // Shadow color; defaults to the theme shadow color when unset.
}

// Material selects how a surface fills its area.
type Material uint8

// Surface materials.
const (
	MaterialAuto Material = iota // Component default; plain boxes have no fill.
	Plain                        // Unfilled surface showing underlying content.
	Panel                        // Neutral surface lightened or darkened by Elevation.
	Tint                         // Panel surface tinted with Tone.
	Solid                        // Full-saturation Tone fill.
	Glass                        // Translucent surface optionally tinted by Tone.
	Skeleton                     // Pulsing placeholder fill for loading content.
)

// Tone identifies the semantic color role resolved through a [Theme].
type Tone uint8

// Semantic tones.
const (
	ToneAuto  Tone = iota // Component default.
	Neutral               // Default non-semantic tone.
	Primary               // Primary call-to-action or emphasis.
	Secondary             // Secondary accent.
	Success               // Positive or completed state.
	Warning               // Cautionary state requiring attention.
	Danger                // Error or destructive action.
)

// String returns the lowercase name of t.
func (t Tone) String() string {
	return names.Tone(uint8(t))
}

// Elevation sets a surface's height relative to the page, from [MinElevation] to [MaxElevation]. Zero means unset.
type Elevation int8

// Elevation bounds and sentinel values.
const (
	Flat         Elevation = -128 // Explicitly flush with the page (level 0).
	MinElevation Elevation = -5   // Maximum recessed depth.
	MaxElevation Elevation = 5    // Maximum raised height.
)

// Pixel configures visual refinements rendered only in Pixel Mode. Text Mode ignores these fields, so elements should
// remain legible without them.
type Pixel struct {
	Radius Radius // Corner rounding.
	Relief Relief // Surface contour driven by Elevation.
	Rim    Switch // Hairline outline around the surface; drawn unless Off.
	Ripple Ripple // Repeating shadow wave radiating from the edge.
}

// Radius selects the corner rounding applied in Pixel Mode.
type Radius uint8

// Corner radii.
const (
	RadiusAuto Radius = iota // Component default.
	RadiusNone
	RadiusSM
	RadiusMD
	RadiusLG
	RadiusXL
	RadiusPill // Fully rounded capsule ends.
)

// Relief selects the surface contour of a raised or recessed element in Pixel Mode.
type Relief uint8

// Surface reliefs.
const (
	ReliefAuto   Relief = iota // Component default.
	ReliefBevel                // Flat face with beveled edges.
	ReliefConvex               // Domed contour.
	ReliefWell                 // Raised rim surrounding a recessed center.
)

// Ripple selects an animated shadow wave around a surface in Pixel Mode.
type Ripple uint8

// Ripple directions.
const (
	RippleAuto Ripple = iota // Component default.
	RippleNone
	RippleOut // Expands outward from the surface.
	RippleIn  // Contracts inward toward the surface.
)
