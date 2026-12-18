package matrix

import "math"

// DefaultShadowIntensity is the canonical Neo morphonic OKLCH shadow lightness delta (0.06).
const DefaultShadowIntensity = 0.06

// ThemeContext propagates the active perceptual Neo [Theme] down the VDOM tree (and across [Portal] layers).
var ThemeContext = NewContext(defaultDarkThemeVal)

// ThemeMode selects light or dark perceptual theme polarity.
type ThemeMode uint8

// ThemeMode constants enumerate supported Neo perceptual modes.
// ModeAuto (the zero value) inherits the parent or terminal polarity (resolving to [ModeDark] in [BuildTheme]).
const (
	ModeAuto ThemeMode = iota
	ModeDark
	ModeLight
)

// String returns "auto", "dark", or "light".
func (m ThemeMode) String() string {
	switch m {
	case ModeLight:
		return "light"
	case ModeDark:
		return "dark"
	default:
		return "auto"
	}
}

// Toggle flips between [ModeDark] and [ModeLight].
func (m ThemeMode) Toggle() ThemeMode {
	if m == ModeLight {
		return ModeDark
	}
	return ModeLight
}

// LightSource selects the directional light origin used to compute raised/inset bevel highlights
// and dual Gaussian shadows across all morphonic surfaces.
type LightSource uint8

// LightSource constants enumerate the four directional light corners.
const (
	LightTopLeft LightSource = iota
	LightTopRight
	LightBottomRight
	LightBottomLeft
)

// String returns the CSS light-source name ("top-left", "top-right", "bottom-right", or "bottom-left").
func (s LightSource) String() string {
	switch s {
	case LightTopRight:
		return "top-right"
	case LightBottomRight:
		return "bottom-right"
	case LightBottomLeft:
		return "bottom-left"
	default:
		return "top-left"
	}
}

// Next returns the next [LightSource] clockwise around the viewport.
func (s LightSource) Next() LightSource { return LightSource((uint8(s) + 1) % 4) }

// Angle returns the clockwise rotation angle in degrees (0, 90, 180, 270).
func (s LightSource) Angle() int { return int(s) * 90 }

// SurfaceRenderMode selects how Matrix renders surfaces and controls.
type SurfaceRenderMode uint8

// SurfaceRenderMode constants select between automatic negotiation, pixel rendering,
// and text rendering.
const (
	// RenderAuto draws surfaces in pixels where the terminal can place them under its own
	// text (Kitty graphics, or Sixel when a cell is a whole number of sixel rows tall) and
	// in text everywhere else. Text is always the terminal's own.
	RenderAuto SurfaceRenderMode = iota
	// RenderPixels draws in pixels wherever the terminal can show them at all. Where pixels
	// cannot go under text (iTerm2 inline images, or Sixel on other cell heights) the whole
	// screen is drawn as one image, text included: it can no longer be selected or read by a
	// screen reader, and every frame sends a full image. On a terminal with no graphics it
	// falls back to text.
	RenderPixels
	// RenderText forces the text renderer across every terminal.
	RenderText
)

// String returns "auto", "pixels", or "text".
func (m SurfaceRenderMode) String() string {
	switch m {
	case RenderPixels:
		return "pixels"
	case RenderText:
		return "text"
	default:
		return "auto"
	}
}

// Next cycles from [RenderAuto] to [RenderPixels] to [RenderText] and back to [RenderAuto].
func (m SurfaceRenderMode) Next() SurfaceRenderMode { return SurfaceRenderMode((uint8(m) + 1) % 3) }

// ColorRole selects a semantic Neo accent role for surfaces and components.
type ColorRole uint8

// ColorRole constants enumerate semantic Neo color roles.
const (
	RoleDefault ColorRole = iota
	RolePrimary
	RoleSecondary
	RoleSuccess
	RoleWarning
	RoleDanger
)

// String returns the semantic role name.
func (r ColorRole) String() string {
	switch r {
	case RolePrimary:
		return "primary"
	case RoleSecondary:
		return "secondary"
	case RoleSuccess:
		return "success"
	case RoleWarning:
		return "warning"
	case RoleDanger:
		return "danger"
	default:
		return "default"
	}
}

// Density controls the default spacing of cards and buttons.
type Density uint8

// DensityComfortable is the default. Explicit component styles take precedence.
const (
	DensityComfortable Density = iota
	DensityCompact
	DensitySpacious
)

// ThemeOpts configures perceptual Neo [Theme] generation via [BuildTheme].
//
// Mode decides whether the theme is dark or light ([ModeAuto], the zero value, resolves to
// [ModeDark]). Background, Text and Primary are seeds: each is used as given when it suits Mode.
// A seed from the other side, such as a dark background in [ModeLight], keeps its hue and takes
// the matching lightness on Mode's side, so one seed gives a readable theme in both modes.
type ThemeOpts struct {
	Density         Density           // Default spacing density for cards and buttons.
	Name            string            // Optional display name overriding the mode default.
	Mode            ThemeMode         // Dark or light polarity; [ModeAuto] resolves to [ModeDark].
	Background      Color             // Optional custom seed background.
	Text            Color             // Optional custom seed text.
	Primary         Color             // Optional custom seed primary accent.
	Light           LightSource       // Directional light origin for surface bevels and shadows.
	RenderMode      SurfaceRenderMode // Surface rendering backend selection.
	ShadowIntensity float64           // OKLCH shadow lightness delta; defaults to [DefaultShadowIntensity].
	DisableMotion   bool              // Disables transitions and spring animations when true.
}

// Theme holds the complete perceptual Neo OKLCH semantic token system, directional light source,
// and morphonic surface rendering configuration.
type Theme struct {
	Density     Density // Default spacing density for cards and buttons.
	initialized bool
	seedName    string
	seedBG      Color
	seedFG      Color
	seedPrimary Color

	Name            string            // Theme display name.
	Mode            ThemeMode         // Resolved dark or light polarity.
	Light           LightSource       // Directional light origin for surface bevels and shadows.
	RenderMode      SurfaceRenderMode // Active surface rendering mode.
	ShadowIntensity float64           // OKLCH shadow lightness delta.
	Animations      bool              // Enables transitions and spring animations when true.

	// Surfaces & Backgrounds

	BG               Color // Base canvas and surface background.
	BGHover          Color // Surface background on pointer hover.
	BGTinted         Color // Lightly tinted surface background.
	BGTintedHover    Color // Tinted surface background on pointer hover.
	BGSecondary      Color // Secondary panel background.
	BGSecondaryHover Color // Secondary background on pointer hover.
	BGInset          Color // Recessed well and input background.
	Backdrop         Color // Translucent modal overlay backdrop.
	BackdropFilled   Color // Opaque filled backdrop variant.

	// Morphonic Directional Lighting Shadows

	ShadowLight Color // Highlight shadow cast on the lit edge.
	ShadowDark  Color // Shade shadow cast on the unlit edge.

	// Typography

	FG                   Color // Primary foreground ink.
	FGInverse            Color // Inverted foreground ink matching BG.
	FGHighlight          Color // Emphasized foreground ink.
	FGHighlightStrong    Color // High-contrast foreground ink.
	FGSecondary          Color // Secondary muted foreground ink.
	FGSecondaryHover     Color // Secondary foreground ink on hover.
	FGSecondaryHighlight Color // Emphasized secondary foreground ink.
	FGHover              Color // Primary foreground ink on hover.
	FGHoverActive        Color // Primary foreground ink while hovered and active.
	FGActive             Color // Primary foreground ink in active state.
	FGDisabled           Color // Dimmed foreground ink for disabled controls.
	FGHighlightBG        Color // Tinted background behind highlighted text or selections.

	// Borders

	Border          Color // Default hairline border.
	BorderFocused   Color // Border for focused controls.
	BorderHighlight Color // Emphasized border.
	BorderDisabled  Color // Border for disabled controls.
	FilledBorder    Color // Border for filled surfaces.

	// Glass Tokens

	GlassBG                  Color // Translucent glass surface fill.
	GlassBGHover             Color // Glass surface fill on hover.
	GlassBGTinted            Color // Primary-tinted glass surface fill.
	GlassBGTintedHover       Color // Tinted glass surface fill on hover.
	GlassShadowLight         Color // Highlight shadow for glass surfaces.
	GlassShadowDark          Color // Shade shadow for glass surfaces.
	GlassBorder              Color // Border for raised glass surfaces.
	GlassBorderFlat          Color // Border for flat glass surfaces.
	GlassBorderFlatHighlight Color // Emphasized border for flat glass surfaces.

	// Semantic Brand & Status

	Primary          Color // Primary brand accent.
	Primary50        Color // Primary accent at 50% opacity.
	Secondary        Color // Secondary brand accent.
	Error            Color // Error and danger status color.
	Error50          Color // Error color at 50% opacity.
	Error75          Color // Error color at 75% opacity.
	ErrorHighlight   Color // Emphasized error color.
	Warning          Color // Warning status color.
	Success          Color // Success status color.
	Success50        Color // Success color at 50% opacity.
	SuccessHighlight Color // Emphasized success color.
	Default          Color // Default neutral role color.

	// Close Affordance

	Close          Color // Close button foreground.
	CloseHover     Color // Close button foreground on hover.
	CloseFocused   Color // Close button foreground when focused.
	CloseBGHover   Color // Close button background on hover.
	CloseBGFocused Color // Close button background when focused.

	// Skeleton & Scrollbar

	Skeleton      Color // Loading skeleton placeholder fill.
	GlassSkeleton Color // Loading skeleton fill on glass surfaces.
	Scrollbar     Color // Scrollbar thumb fill.
}

// DefaultDarkTheme returns the canonical perceptual Neo dark [Theme].
func DefaultDarkTheme() Theme {
	return defaultDarkThemeVal
}

// DefaultLightTheme returns the canonical perceptual Neo light [Theme].
func DefaultLightTheme() Theme {
	return defaultLightThemeVal
}

// BuildTheme derives all 45+ perceptual Neo surface, shadow, glass, border, typography, and semantic
// tokens from opts using exact CSS Color 4 OKLCH relative transforms and premultiplied sRGB color-mix ratios.
func BuildTheme(opts ThemeOpts) Theme {
	intensity := opts.ShadowIntensity
	if intensity <= 0 {
		intensity = DefaultShadowIntensity
	}
	mode := opts.Mode
	if mode == ModeAuto {
		mode = ModeDark
	}
	isDark := mode == ModeDark
	bg := NeoWhiteSoft
	fg := NeoGreyDark
	name := "Neo Light"
	if isDark {
		bg = NeoGrey
		fg = NeoWhiteSoft
		name = "Neo Dark"
	}
	if opts.Name != "" {
		name = opts.Name
	}
	if opts.Background.IsSet() {
		bg = backgroundSeedFor(opts.Background, isDark)
	}
	if opts.Text.IsSet() {
		fg = textSeedFor(opts.Text, isDark)
	}

	t := Theme{
		initialized:     true,
		seedName:        opts.Name,
		seedBG:          opts.Background,
		seedFG:          opts.Text,
		seedPrimary:     opts.Primary,
		Density:         opts.Density,
		Name:            name,
		Mode:            mode,
		Light:           opts.Light,
		RenderMode:      opts.RenderMode,
		ShadowIntensity: normZero(intensity),
		Animations:      !opts.DisableMotion,
		BG:              bg,
		FG:              fg,
	}

	// Derive surface and shadow colors from the same base as Neo's
	// styles/common/colors.scss so custom background seeds work too.
	toward := NeoWhite
	if isDark {
		toward = NeoBlack
		t.Primary, t.Secondary = NeoBlueDark, NeoPurpleLight
		t.Success, t.Warning, t.Error = NeoGreenLight, NeoOrangeLight, NeoRedLight
	} else {
		t.Primary, t.Secondary = NeoBlue, NeoPurple
		t.Success, t.Warning, t.Error = NeoGreen, NeoOrange, NeoRed
	}
	if opts.Primary.IsSet() {
		t.Primary = primarySeedFor(opts.Primary, bg, isDark)
	}

	t.Default, t.FGInverse = fg, bg
	t.FGSecondary = Mix(fg, toward, .20)
	t.BGTinted = Mix(bg, fg, .02)
	t.BGTintedHover = Mix(bg, fg, .03)
	t.BackdropFilled = Mix(bg, fg, .01)
	t.Border = fg.Alpha(.20)
	t.BorderDisabled = fg.Alpha(.10)
	t.Primary50 = t.Primary.Alpha(0.50)
	t.Error50 = t.Error.Alpha(0.50)
	t.Error75 = t.Error.Alpha(0.75)
	t.Success50 = t.Success.Alpha(0.50)
	t.ErrorHighlight = t.Error.DeltaL(-0.15)
	t.SuccessHighlight = t.Success.DeltaL(-0.15)
	t.Close = t.Error
	t.CloseHover = t.Error.Alpha(0.75)
	t.CloseFocused = t.Error.Alpha(0.50)
	t.CloseBGFocused = t.Error.Alpha(0.05)

	hl := 0.10
	if isDark {
		hl = 0.20
		t.FGHighlight, t.FGHover = fg.DeltaL(.15), fg.DeltaL(-.075)
		t.FGHighlightStrong = fg.DeltaL(1)
		t.FGDisabled = fg.Alpha(.40)
		t.ShadowLight = bg.DeltaL(intensity + .03)
		t.ShadowDark = bg.DeltaL(-intensity - .015)
		t.BGHover = bg.DeltaL(-.005)
		t.BGSecondary = Mix(bg, NeoWhite, .05)
		t.BGSecondaryHover = Mix(bg, NeoWhite, .08)
		t.BGInset = Mix(bg, NeoBlack, .23)
		t.FGHighlightBG = Mix(bg, t.Primary, .20)
		t.Backdrop = bg.Alpha(backdropFogDark)
		t.BorderFocused = Mix(t.Border, t.Primary, .40)
		t.BorderHighlight = fg.Alpha(.30)
		t.GlassBG = Mix(bg, fg, .04).Alpha(.78)
		t.GlassBGHover = Mix(bg, fg, .07).Alpha(.84)
		t.GlassBGTinted = Mix(bg, t.Primary, .12).Alpha(.78)
		t.GlassBGTintedHover = Mix(bg, t.Primary, .18).Alpha(.84)
		t.GlassShadowLight = t.ShadowLight.Alpha(.60)
		t.GlassShadowDark = NeoBlack.Alpha(.18)
		t.GlassBorderFlat = Mix(t.GlassShadowLight, fg, .10)
		t.GlassBorderFlatHighlight = Mix(t.GlassShadowLight, fg, .30)
		t.Skeleton = fg.Alpha(.30)
		t.GlassSkeleton = fg.Alpha(.20)
		t.Scrollbar = fg.Alpha(.40)
		t.CloseBGHover = t.Error.Alpha(0.10)
	} else {
		t.FGHighlight, t.FGHover = fg.DeltaL(-.15), fg.DeltaL(.075)
		t.FGHighlightStrong = fg.DeltaL(-1)
		t.FGDisabled = fg.Alpha(.60)
		t.ShadowLight = bg.DeltaL(intensity)
		t.ShadowDark = bg.DeltaL(-intensity - .03)
		t.BGHover = bg.DeltaL(-.01)
		t.BGSecondary = Mix(bg, NeoBlack, .05)
		t.BGSecondaryHover = Mix(bg, NeoBlack, .08)
		t.BGInset = Mix(bg, NeoBlack, .08)
		t.FGHighlightBG = Mix(bg, t.Primary, .115)
		t.Backdrop = fg.Alpha(backdropFogLight)
		t.BorderFocused = Mix(t.Border, t.Primary, .5)
		t.BorderHighlight = fg.Alpha(.40)
		t.GlassBG = Mix(bg, NeoWhite, .38).Alpha(.78)
		t.GlassBGHover = Mix(bg, NeoWhite, .48).Alpha(.84)
		t.GlassBGTinted = Mix(bg, t.Primary, .10).Alpha(.78)
		t.GlassBGTintedHover = Mix(bg, t.Primary, .16).Alpha(.84)
		t.GlassShadowLight = t.ShadowLight.Alpha(.60)
		t.GlassShadowDark = NeoBlack.Alpha(.08)
		t.GlassBorderFlat = Mix(t.GlassShadowDark, fg, .10)
		t.GlassBorderFlatHighlight = Mix(t.GlassShadowDark, fg, .30)
		t.Skeleton = fg.Alpha(.60)
		t.GlassSkeleton = fg.Alpha(.40)
		t.Scrollbar = fg.Alpha(.30)
		t.CloseBGHover = t.Error.Alpha(0.07)
	}
	t.GlassBorder = Mix(t.ShadowLight.Alpha(.10), fg, .05)
	t.FilledBorder = t.ShadowLight
	t.FGActive = Mix(fg, toward, 0.10)
	t.FGHoverActive = Mix(t.FGHover, toward, 0.10)
	t.FGSecondaryHover = Mix(fg, toward, 0.10)
	t.FGSecondaryHighlight = Mix(t.FGHighlight, toward, hl)

	return t
}

// RoleColor returns the semantic [Color] token corresponding to role.
func (t Theme) RoleColor(role ColorRole) Color {
	return t.accentOr(role, t.FG)
}

// WithLight returns a copy of t with its directional [LightSource] set to src.
func (t Theme) WithLight(src LightSource) Theme {
	t.Light = src
	return t
}

// WithRenderMode returns a copy of t with its [SurfaceRenderMode] set to rm.
func (t Theme) WithRenderMode(rm SurfaceRenderMode) Theme {
	t.RenderMode = rm
	return t
}

// WithDensity returns a copy of t with its [Density] set to d.
func (t Theme) WithDensity(d Density) Theme {
	t.Density = d
	return t
}

const (
	backdropFogLight = 0.46
	backdropFogDark  = 0.76
)

// lightSeedChroma is how much of a dark background's chroma its light counterpart keeps. A
// light surface reads as tinted with about half the chroma of a dark one. Seeds between the
// two default backgrounds keep more, up to all of it at the midpoint, which does not move.
const lightSeedChroma = 0.55

// minPrimaryContrast is the WCAG contrast a primary accent needs against the background to
// show as a rule, ring or large label.
const minPrimaryContrast = 3.0

var (
	defaultDarkThemeVal   = BuildTheme(ThemeOpts{Mode: ModeDark})
	defaultLightThemeVal  = BuildTheme(ThemeOpts{Mode: ModeLight})
	themeContextDepsSlice = []uint64{ThemeContext.id}
)

func (d Density) padding() int {
	switch d {
	case DensityCompact:
		return 1
	case DensitySpacious:
		return 3
	default:
		return 2
	}
}

func (t Theme) accentOr(role ColorRole, fallback Color) Color {
	switch role {
	case RolePrimary:
		return t.Primary
	case RoleSecondary:
		return t.Secondary
	case RoleSuccess:
		return t.Success
	case RoleWarning:
		return t.Warning
	case RoleDanger:
		return t.Error
	default:
		return fallback
	}
}

func (t Theme) disabledInk() Color {
	return t.FGDisabled.BlendOver(t.BG)
}

func (t Theme) rebuildOpts() ThemeOpts {
	return ThemeOpts{
		Density:         t.Density,
		Name:            t.seedName,
		Mode:            t.Mode,
		Background:      t.seedBG,
		Text:            t.seedFG,
		Primary:         t.seedPrimary,
		Light:           t.Light,
		RenderMode:      t.RenderMode,
		ShadowIntensity: t.ShadowIntensity,
		DisableMotion:   !t.Animations,
	}
}

// mirrorLightness maps a lightness onto the opposite side of a dark/light pair of anchors:
// the dark anchor becomes the light one, black becomes white, and the point halfway between
// the anchors stays put. Applying it twice returns the original.
func mirrorLightness(l, dark, light float64) float64 {
	switch {
	case l <= dark:
		return 1 - l/dark*(1-light)
	case l >= light:
		return dark * (1 - l) / (1 - light)
	default:
		return dark + light - l
	}
}

// backgroundSeedFor returns seed as a background for the mode: unchanged when it is already
// on the mode's side, otherwise its counterpart on the other side with the same hue.
func backgroundSeedFor(seed Color, isDark bool) Color {
	l, c, h, _ := seed.ToOKLCH()
	dark, light := NeoGrey.l, NeoWhiteSoft.l
	mid := (dark + light) / 2
	if seedIsDark := l < mid; seedIsDark != isDark {
		keep := lerpF(1, lightSeedChroma, math.Abs(l-mid)/(mid-dark))
		l = mirrorLightness(l, dark, light)
		if isDark {
			c /= keep
		} else {
			c *= keep
		}
	}
	return OKLCH(l, c, h)
}

// textSeedFor returns seed as body text for the mode: light text on a dark theme, dark text
// on a light one.
func textSeedFor(seed Color, isDark bool) Color {
	l, c, h, _ := seed.ToOKLCH()
	dark, light := NeoGreyDark.l, NeoWhiteSoft.l
	if seedIsLight := l > (dark+light)/2; seedIsLight != isDark {
		l = mirrorLightness(l, dark, light)
	}
	return OKLCH(l, c, h)
}

// primarySeedFor returns seed as the primary accent over bg. A seed that would not show
// against the background moves toward the mode's side in lightness until it does.
func primarySeedFor(seed, bg Color, isDark bool) Color {
	l, c, h, _ := seed.ToOKLCH()
	out := OKLCH(l, c, h)
	step := -0.02
	if isDark {
		step = 0.02
	}
	for contrastRatio(out, bg) < minPrimaryContrast {
		l += step
		if l <= 0 || l >= 1 {
			break
		}
		out = OKLCH(l, c, h)
	}
	return out
}

// contrastRatio returns the WCAG contrast ratio between a and b, from 1 to 21.
func contrastRatio(a, b Color) float64 {
	la, lb := a.Luminance(), b.Luminance()
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}
