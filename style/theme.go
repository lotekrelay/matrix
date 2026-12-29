package style

import (
	"cmp"

	"github.com/lotekrelay/matrix/internal/names"
	"github.com/lotekrelay/matrix/internal/theme"
)

// Settings configures non-color theme preferences. Zero-valued fields inherit from the enclosing theme, or from
// terminal defaults at the root.
type Settings struct {
	Scheme          Scheme      // Dark or light polarity.
	Density         Density     // Component spacing scale.
	Render          RenderMode  // Text Mode or Pixel Mode rendering.
	Motion          MotionLevel // Animation preference.
	Light           Side        // Light source corner, such as Top|Left.
	ShadowIntensity float64     // Shadow and elevation lightness delta.
}

// Seed supplies the base settings and palette colors used to derive a [Theme]. Unset fields inherit from the parent
// theme.
type Seed struct {
	Settings
	Background Color // Base page background; hues are preserved and lightness is adjusted to match Scheme.
	Text       Color // Primary text color.
	Primary    Color // Primary accent color.
	Secondary  Color // Secondary accent color.
}

// Theme holds fully resolved settings and accessible palette colors derived from a [Seed].
type Theme struct {
	Settings

	BG          Color // Page background.
	BGSecondary Color // Elevated panel background.
	BGInset     Color // Recessed control background, such as text inputs.
	Backdrop    Color // Scrim behind modal dialogs.

	FG          Color // Primary text color.
	FGSecondary Color // Muted secondary text color.
	FGHighlight Color // Emphasized text color.
	FGDisabled  Color // Disabled text color.
	Selection   Color // Selected text and item highlight background.

	Border        Color // Default border color.
	BorderFocused Color // Focused element border color.
	Scrollbar     Color // Scrollbar thumb color.
	ShadowLight   Color // Highlight edge color for raised surfaces.
	ShadowDark    Color // Shadow edge color for raised surfaces.

	Primary   Color // Primary accent color.
	Secondary Color // Secondary accent color.
	Success   Color // Success state color.
	Warning   Color // Warning state color.
	Danger    Color // Error or destructive state color.

	seed theme.Seed // Retained seed colors so With can re-derive the palette.
}

// NewTheme derives a standalone [Theme] from seed, defaulting unset fields to the built-in dark theme.
func NewTheme(seed Seed) Theme {
	return Theme{}.With(seed)
}

// With derives a new [Theme] by applying seed over t, preserving fields left unset in seed.
func (t Theme) With(seed Seed) Theme {
	was := theme.Look{Light: t.Scheme == Light, Depth: t.ShadowIntensity}
	t.Settings = Settings{
		Scheme:          cmp.Or(seed.Scheme, t.Scheme, Dark),
		Density:         cmp.Or(seed.Density, t.Density, Comfortable),
		Render:          cmp.Or(seed.Render, t.Render),
		Motion:          cmp.Or(seed.Motion, t.Motion, MotionFull),
		Light:           cmp.Or(seed.Light, t.Light, Top|Left),
		ShadowIntensity: cmp.Or(max(seed.ShadowIntensity, 0), t.ShadowIntensity, theme.DefaultDepth),
	}
	theme.Grow([...]*Color{
		&t.BG, &t.BGSecondary, &t.BGInset, &t.Backdrop, &t.FG, &t.FGSecondary, &t.FGHighlight, &t.FGDisabled,
		&t.Selection, &t.Border, &t.BorderFocused, &t.Scrollbar, &t.ShadowLight, &t.ShadowDark,
		&t.Primary, &t.Secondary, &t.Success, &t.Warning, &t.Danger,
	}, &t.seed, was, theme.Look{Light: t.Scheme == Light, Depth: t.ShadowIntensity}, theme.Seed{
		Page:      uint64(seed.Background),
		Text:      uint64(seed.Text),
		Primary:   uint64(seed.Primary),
		Secondary: uint64(seed.Secondary),
	})
	return t
}

// Tone returns the resolved palette color for tone.
func (t Theme) Tone(tone Tone) Color {
	return theme.Tone([...]*Color{
		&t.BG, &t.BGSecondary, &t.BGInset, &t.Backdrop, &t.FG, &t.FGSecondary, &t.FGHighlight, &t.FGDisabled,
		&t.Selection, &t.Border, &t.BorderFocused, &t.Scrollbar, &t.ShadowLight, &t.ShadowDark,
		&t.Primary, &t.Secondary, &t.Success, &t.Warning, &t.Danger,
	}, t.Scheme == Light, uint8(tone))
}

// Paint resolves the fill, foreground text, and border colors for surface s in the given state.
func (t Theme) Paint(s Surface, state State) (fill, ink, edge Color) {
	return theme.Paint([...]*Color{
		&t.BG, &t.BGSecondary, &t.BGInset, &t.Backdrop, &t.FG, &t.FGSecondary, &t.FGHighlight, &t.FGDisabled,
		&t.Selection, &t.Border, &t.BorderFocused, &t.Scrollbar, &t.ShadowLight, &t.ShadowDark,
		&t.Primary, &t.Secondary, &t.Success, &t.Warning, &t.Danger,
	}, t.Scheme == Light, theme.Surface{
		Material:  uint8(s.Material),
		Tone:      uint8(s.Tone),
		Elevation: int8(s.Elevation),
	}, uint16(state))
}

// Scheme selects dark or light theme polarity.
type Scheme uint8

// Theme schemes.
const (
	SchemeAuto Scheme = iota // Inherit from parent theme or terminal background.
	Dark                     // Light text on a dark background.
	Light                    // Dark text on a light background.
)

// Toggle returns the opposite scheme ([Dark] for [Light], and [Light] otherwise).
func (s Scheme) Toggle() Scheme {
	if s == Light {
		return Dark
	}
	return Light
}

// String returns "auto", "dark", or "light".
func (s Scheme) String() string {
	return names.Scheme(uint8(s))
}

// Density selects the spacing scale used by components.
type Density uint8

// Density scales.
const (
	DensityAuto Density = iota // Inherit from parent theme.
	Comfortable                // Default spacing.
	Compact                    // Reduced spacing with single-row controls.
	Spacious                   // Expanded spacing.
)

// RenderMode selects whether Matrix renders surfaces in Text Mode or Pixel Mode.
type RenderMode uint8

// Render modes.
const (
	RenderAuto RenderMode = iota // Pixel Mode when the terminal supports layered images under text, otherwise Text Mode.
	TextMode                     // Render strictly with terminal cells.
	PixelMode                    // Render with terminal graphics wherever supported.
)

// String returns "auto", "text", or "pixel".
func (m RenderMode) String() string {
	return names.RenderMode(uint8(m))
}

// MotionLevel controls animation playback according to user preference.
type MotionLevel uint8

// Motion levels.
const (
	MotionAuto    MotionLevel = iota // Inherit from parent theme.
	MotionFull                       // Run full transitions and animations.
	MotionReduced                    // Minimize motion and snap transitions immediately.
)
