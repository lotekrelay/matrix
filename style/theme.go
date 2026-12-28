package style

// Surface elevation bounds and defaults.
const (
	MinElevation           = -5   // Deepest recessed surface elevation.
	MaxElevation           = 5    // Highest raised surface elevation.
	MinShallowElevation    = -3   // Lowest elevation for compact recessed controls.
	MaxShallowElevation    = 3    // Highest elevation for compact raised controls.
	DefaultElevation       = 3    // Default card elevation when unset.
	DefaultShadowIntensity = 0.06 // Default OKLCH lightness shift for directional shadows.
)

// ThemeMode selects dark, light, or automatic theme polarity.
type ThemeMode uint8

// Theme polarity modes.
const (
	ModeAuto  ThemeMode = iota // Follow terminal or parent theme polarity.
	ModeDark                   // Dark theme polarity.
	ModeLight                  // Light theme polarity.
)

// String returns "auto", "dark", or "light".
func (m ThemeMode) String() string {
	panic("not implemented")
}

// Toggle returns ModeDark for ModeLight, and ModeLight otherwise.
func (m ThemeMode) Toggle() ThemeMode {
	panic("not implemented")
}

// LightSource identifies the directional light corner for surface bevels and shadows.
type LightSource uint8

// Corner light directions.
const (
	LightTopLeft LightSource = iota
	LightTopRight
	LightBottomRight
	LightBottomLeft
)

// String returns the hyphenated corner name for s.
func (s LightSource) String() string {
	panic("not implemented")
}

// Next advances clockwise to the next LightSource.
func (s LightSource) Next() LightSource {
	panic("not implemented")
}

// Angle returns the corner light angle in degrees (0, 90, 180, or 270).
func (s LightSource) Angle() int {
	panic("not implemented")
}

// SurfaceRenderMode selects between automatic, Pixel Mode, and Text Mode rendering.
type SurfaceRenderMode uint8

// Surface rendering modes.
const (
	RenderAuto   SurfaceRenderMode = iota // Use Pixel Mode only when layered cleanly under text.
	RenderPixels                          // Prefer Pixel Mode whenever supported.
	RenderText                            // Render strictly in Text Mode.
)

// String returns "auto", "pixels", or "text".
func (m SurfaceRenderMode) String() string {
	panic("not implemented")
}

// Next cycles RenderAuto, RenderPixels, and RenderText.
func (m SurfaceRenderMode) Next() SurfaceRenderMode {
	panic("not implemented")
}

// ColorRole selects a semantic accent token from a [Theme].
type ColorRole uint8

// Semantic accent roles.
const (
	RoleDefault   ColorRole = iota // Neutral foreground ink.
	RolePrimary                    // Primary brand accent.
	RoleSecondary                  // Secondary accent.
	RoleSuccess                    // Positive status accent.
	RoleWarning                    // Caution status accent.
	RoleDanger                     // Error and destructive status accent.
)

// String returns the lowercase name of r.
func (r ColorRole) String() string {
	panic("not implemented")
}

// Density controls default spacing and compact heights across components.
type Density uint8

// Spacing density presets.
const (
	DensityComfortable Density = iota // Standard spacing.
	DensityCompact                    // Tight spacing and single-row controls.
	DensitySpacious                   // Extra breathing room around panels and controls.
)

// ThemeOpts configures seed colors and rendering preferences for [BuildTheme].
type ThemeOpts struct {
	Density         Density           // Spacing density preset.
	Mode            ThemeMode         // Dark or light polarity.
	Background      Color             // Optional base background seed.
	Text            Color             // Optional primary text seed.
	Primary         Color             // Optional primary accent seed.
	Secondary       Color             // Optional secondary accent seed.
	Light           LightSource       // Directional light origin.
	RenderMode      SurfaceRenderMode // Preferred rendering mode.
	ShadowIntensity float64           // OKLCH lightness shift for shadows.
	DisableMotion   bool              // Disable spring and frame animations.
}

// Override patches selected fields of an inherited [Theme].
type Override struct {
	Mode            ThemeMode              // Polarity override; ModeAuto inherits.
	Light           Opt[LightSource]       // Optional light source override.
	RenderMode      Opt[SurfaceRenderMode] // Optional render mode override.
	Density         Opt[Density]           // Optional spacing density override.
	Background      Color                  // Optional background seed override.
	Text            Color                  // Optional text seed override.
	Primary         Color                  // Optional primary accent seed override.
	Secondary       Color                  // Optional secondary accent seed override.
	ShadowIntensity float64                // Positive value overrides shadow intensity.
	DisableMotion   Opt[bool]              // Optional motion disable override.
}

// Theme holds resolved palette tokens, density, lighting, and motion preferences.
type Theme struct {
	Density         Density
	Mode            ThemeMode
	Light           LightSource
	RenderMode      SurfaceRenderMode
	ShadowIntensity float64
	Animations      bool

	BG               Color
	BGHover          Color
	BGTinted         Color
	BGTintedHover    Color
	BGSecondary      Color
	BGSecondaryHover Color
	BGInset          Color
	Backdrop         Color

	ShadowLight Color
	ShadowDark  Color

	FG            Color
	FGHover       Color
	FGActive      Color
	FGHoverActive Color
	FGHighlight   Color
	FGSecondary   Color
	FGDisabled    Color
	FGHighlightBG Color

	Border          Color
	BorderFocused   Color
	BorderHighlight Color
	BorderDisabled  Color

	GlassBG                  Color
	GlassBGHover             Color
	GlassBGTinted            Color
	GlassBGTintedHover       Color
	GlassShadowLight         Color
	GlassShadowDark          Color
	GlassBorder              Color
	GlassBorderFlat          Color
	GlassBorderFlatHighlight Color

	Primary   Color
	Secondary Color
	Error     Color
	Warning   Color
	Success   Color

	Close          Color
	CloseHover     Color
	CloseFocused   Color
	CloseBGHover   Color
	CloseBGFocused Color

	Skeleton      Color
	GlassSkeleton Color
	Scrollbar     Color
}

// DefaultDarkTheme returns the built-in dark Theme.
func DefaultDarkTheme() Theme {
	panic("not implemented")
}

// DefaultLightTheme returns the built-in light Theme.
func DefaultLightTheme() Theme {
	panic("not implemented")
}

// BuildTheme derives a contrast-checked Theme from opts.
func BuildTheme(opts ThemeOpts) Theme {
	panic("not implemented")
}

// RoleColor resolves role to its corresponding Theme color token.
func (t Theme) RoleColor(role ColorRole) Color {
	panic("not implemented")
}

// WithLight returns a copy of t using src as its directional light origin.
func (t Theme) WithLight(src LightSource) Theme {
	panic("not implemented")
}

// WithRenderMode returns a copy of t using rm as its rendering mode.
func (t Theme) WithRenderMode(rm SurfaceRenderMode) Theme {
	panic("not implemented")
}

// WithDensity returns a copy of t using d as its spacing density.
func (t Theme) WithDensity(d Density) Theme {
	panic("not implemented")
}
