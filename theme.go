package matrix

// ThemeMode selects light or dark perceptual theme polarity.
type ThemeMode uint8

// ThemeMode constants enumerate supported Neo perceptual modes.
const (
	ModeDark ThemeMode = iota
	ModeLight
)

// String returns `"dark"` or `"light"`.
func (m ThemeMode) String() string {
	if m == ModeLight {
		return "light"
	}
	return "dark"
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

// String returns the CSS light-source name (`"top-left"`, `"top-right"`, `"bottom-right"`, `"bottom-left"`).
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

// SurfaceRenderMode selects how morphonic surfaces and tactile controls rasterize directional
// soft shadows, rounded corners, and specular bevels.
type SurfaceRenderMode uint8

// SurfaceRenderMode constants enumerate morphonic rendering backends.
const (
	// RenderAuto uses native pixel-shader frames when the terminal supports Kitty Graphics or
	// cell-aligned DEC Sixel, and the curved directional OKLCH text renderer otherwise.
	RenderAuto SurfaceRenderMode = iota
	// RenderPixels explicitly requests native pixel-shader frames (falling back to RenderText if unsupported).
	RenderPixels
	// RenderText forces the unified curve-first directional OKLCH text renderer across every terminal.
	RenderText
)

// String returns `"auto"`, `"pixels"`, or `"text"`.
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

// Next cycles `auto -> pixels -> text -> auto`.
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

// DefaultShadowIntensity is the canonical Neo morphonic OKLCH shadow lightness delta (0.06).
const DefaultShadowIntensity = 0.06

const (
	backdropFogLight = 0.70
	backdropFogDark  = 0.69
)

// Density controls the default spacing of cards and buttons.
type Density uint8

// DensityComfortable is the default. Explicit component styles take precedence.
const (
	DensityComfortable Density = iota
	DensityCompact
	DensitySpacious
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

// ThemeOpts configures perceptual Neo [Theme] generation via [BuildTheme].
type ThemeOpts struct {
	Density         Density
	Name            string
	Mode            ThemeMode
	Background      Color // Optional custom seed background (defaults to NeoGrey in dark, NeoWhiteSoft in light)
	Text            Color // Optional custom seed text (defaults to NeoWhiteSoft in dark, NeoGreyDark in light)
	Light           LightSource
	Render          SurfaceRenderMode
	ShadowIntensity float64
	DisableMotion   bool
}

// Theme holds the complete perceptual Neo OKLCH semantic token system, directional light source,
// and morphonic surface rendering configuration.
type Theme struct {
	Density     Density
	initialized bool

	Name            string
	Mode            ThemeMode
	Light           LightSource
	Render          SurfaceRenderMode
	ShadowIntensity float64
	Animations      bool

	// Surfaces & Backgrounds
	BG               Color
	BGHover          Color
	BGTinted         Color
	BGTintedHover    Color
	BGSecondary      Color
	BGSecondaryHover Color
	BGInset          Color
	Backdrop         Color
	BackdropFilled   Color

	// Morphonic Directional Lighting Shadows
	ShadowLight Color
	ShadowDark  Color

	// Typography
	FG                   Color
	FGInverse            Color
	FGHighlight          Color
	FGHighlightStrong    Color
	FGSecondary          Color
	FGSecondaryHover     Color
	FGSecondaryHighlight Color
	FGHover              Color
	FGHoverActive        Color
	FGActive             Color
	FGDisabled           Color
	FGHighlightBG        Color

	// Borders
	Border          Color
	BorderFocused   Color
	BorderHighlight Color
	BorderDisabled  Color
	FilledBorder    Color

	// Glass Tokens
	GlassBG                  Color
	GlassBGHover             Color
	GlassBGTinted            Color
	GlassBGTintedHover       Color
	GlassShadowLight         Color
	GlassShadowDark          Color
	GlassBorder              Color
	GlassBorderFlat          Color
	GlassBorderFlatHighlight Color

	// Semantic Brand & Status
	Primary          Color
	Primary50        Color
	Secondary        Color
	Error            Color
	Error50          Color
	Error75          Color
	ErrorHighlight   Color
	Warning          Color
	Success          Color
	Success50        Color
	SuccessHighlight Color
	Default          Color

	// Close Affordance
	Close          Color
	CloseHover     Color
	CloseFocused   Color
	CloseBGHover   Color
	CloseBGFocused Color

	// Skeleton & Scrollbar
	Skeleton      Color
	GlassSkeleton Color
	Scrollbar     Color
}

// DefaultDarkTheme returns the canonical perceptual Neo dark [Theme] seeded from [NeoGrey] and [NeoWhiteSoft].
func DefaultDarkTheme() Theme {
	return defaultDarkThemeVal
}

// DefaultLightTheme returns the canonical perceptual Neo light [Theme] seeded from [NeoWhiteSoft] and [NeoGreyDark].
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
	isDark := opts.Mode == ModeDark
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
		l, c, h, _ := opts.Background.ToOKLCH()
		bg = OKLCH(l, c, h)
	}
	if opts.Text.IsSet() {
		l, c, h, _ := opts.Text.ToOKLCH()
		fg = OKLCH(l, c, h)
	}

	t := Theme{
		initialized:     true,
		Density:         opts.Density,
		Name:            name,
		Mode:            opts.Mode,
		Light:           opts.Light,
		Render:          opts.Render,
		ShadowIntensity: normZero(intensity),
		Animations:      !opts.DisableMotion,
		BG:              bg,
		FG:              fg,
	}

	if !isDark {
		t.Primary = NeoBlue
		t.Secondary = NeoPurple
		t.Error = NeoRed
		t.Warning = NeoOrange
		t.Success = NeoGreen
		t.Default = NeoGreyDark

		t.FGInverse = NeoWhiteSoft
		t.FGHighlight = fg.DeltaL(-0.15)
		t.FGSecondary = Mix(fg, NeoWhite, 0.20)
		t.FGHover = fg.DeltaL(0.075)
		t.FGDisabled = fg.Alpha(0.60)
		t.FGHighlightBG = fg.DeltaL(0.30).Alpha(0.20)

		t.BGHover = bg.DeltaL(-0.01)
		t.BGTinted = Mix(bg, fg, 0.02)
		t.BGTintedHover = Mix(bg, fg, 0.03)
		t.BGSecondary = Mix(bg, NeoBlack, 0.05)
		t.BGSecondaryHover = Mix(bg, NeoBlack, 0.08)

		t.ShadowLight = bg.DeltaL(intensity)
		t.ShadowDark = bg.DeltaL(-intensity - 0.03)
		t.BGInset = Mix(bg, t.ShadowDark, 0.28)
		t.Backdrop = bg.Alpha(backdropFogLight)
		t.BackdropFilled = Mix(bg, fg, 0.01)

		t.Border = fg.Alpha(0.20)
		t.BorderFocused = Mix(t.Border, t.Primary, 0.50)
		t.BorderHighlight = fg.Alpha(0.40)
		t.BorderDisabled = fg.Alpha(0.10)

		t.GlassShadowLight = t.ShadowLight.Alpha(0.60)
		t.GlassShadowDark = NeoBlack.Alpha(0.08)
		t.GlassBorder = Mix(t.ShadowLight.Alpha(0.10), fg, 0.05)
		t.GlassBorderFlat = Mix(t.GlassShadowDark, fg, 0.10)
		t.GlassBorderFlatHighlight = Mix(t.GlassShadowDark, fg, 0.30)

		t.Skeleton = fg.Alpha(0.60)
		t.GlassSkeleton = fg.Alpha(0.40)
		t.Scrollbar = fg.Alpha(0.30)
	} else {
		t.Primary = NeoBlueDark
		t.Secondary = NeoPurpleLight
		t.Error = NeoRedLight
		t.Warning = NeoOrangeLight
		t.Success = NeoGreenLight
		t.Default = NeoWhiteSoft

		t.FGInverse = NeoGrey
		t.FGHighlight = fg.DeltaL(0.15)
		t.FGSecondary = Mix(fg, NeoBlack, 0.20)
		t.FGHover = fg.DeltaL(-0.075)
		t.FGDisabled = fg.Alpha(0.40)
		t.FGHighlightBG = fg.DeltaL(0.30).Alpha(0.20)

		t.BGHover = bg.DeltaL(-0.005)
		t.BGTinted = Mix(bg, fg, 0.02)
		t.BGTintedHover = Mix(bg, fg, 0.03)
		t.BGSecondary = Mix(bg, NeoWhite, 0.05)
		t.BGSecondaryHover = Mix(bg, NeoWhite, 0.08)

		t.ShadowLight = bg.DeltaL(intensity + 0.03)
		t.ShadowDark = bg.DeltaL(-intensity - 0.015)
		t.BGInset = Mix(bg, t.ShadowDark, 0.42)
		t.Backdrop = bg.Alpha(backdropFogDark)
		t.BackdropFilled = Mix(bg, fg, 0.01)

		t.Border = fg.Alpha(0.20)
		t.BorderFocused = Mix(t.Border, t.Primary, 0.40)
		t.BorderHighlight = fg.Alpha(0.30)
		t.BorderDisabled = fg.Alpha(0.10)

		t.GlassShadowLight = t.ShadowLight.Alpha(0.60)
		t.GlassShadowDark = NeoBlack.Alpha(0.18)
		t.GlassBorder = Mix(t.ShadowLight.Alpha(0.10), fg, 0.05)
		t.GlassBorderFlat = Mix(t.GlassShadowLight, fg, 0.10)
		t.GlassBorderFlatHighlight = Mix(t.GlassShadowLight, fg, 0.30)

		t.Skeleton = fg.Alpha(0.30)
		t.GlassSkeleton = fg.Alpha(0.20)
		t.Scrollbar = fg.Alpha(0.40)
	}

	t.GlassBG = fg.Alpha(0.01)
	t.GlassBGHover = fg.Alpha(0.02)
	t.GlassBGTinted = fg.Alpha(0.05)
	t.GlassBGTintedHover = fg.Alpha(0.04)
	t.FilledBorder = t.ShadowLight

	t.Primary50 = t.Primary.Alpha(0.50)
	t.Error50 = t.Error.Alpha(0.50)
	t.Error75 = t.Error.Alpha(0.75)
	t.Success50 = t.Success.Alpha(0.50)
	t.ErrorHighlight = t.Error.DeltaL(-0.15)
	t.SuccessHighlight = t.Success.DeltaL(-0.15)

	toward, hl := NeoWhite, 0.10
	if isDark {
		toward, hl = NeoBlack, 0.20
		t.FGHighlightStrong = fg.DeltaL(1)
	} else {
		t.FGHighlightStrong = fg.DeltaL(-1)
	}
	t.FGActive = Mix(fg, toward, 0.10)
	t.FGHoverActive = Mix(t.FGHover, toward, 0.10)
	t.FGSecondaryHover = Mix(fg, toward, 0.10)
	t.FGSecondaryHighlight = Mix(t.FGHighlight, toward, hl)

	t.Close = t.Error
	t.CloseHover = t.Error.Alpha(0.75)
	t.CloseFocused = t.Error.Alpha(0.50)
	t.CloseBGFocused = t.Error.Alpha(0.05)
	if isDark {
		t.CloseBGHover = t.Error.Alpha(0.10)
	} else {
		t.CloseBGHover = t.Error.Alpha(0.07)
	}

	return t
}

// RoleColor returns the semantic [Color] token corresponding to role.
func (t Theme) RoleColor(role ColorRole) Color {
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
		return t.FG
	}
}

// WithLight returns a copy of t with its directional [LightSource] set to src.
func (t Theme) WithLight(src LightSource) Theme {
	t.Light = src
	return t
}

// WithRenderMode returns a copy of t with its [SurfaceRenderMode] set to rm.
func (t Theme) WithRenderMode(rm SurfaceRenderMode) Theme {
	t.Render = rm
	return t
}

var (
	defaultDarkThemeVal  = BuildTheme(ThemeOpts{Mode: ModeDark})
	defaultLightThemeVal = BuildTheme(ThemeOpts{Mode: ModeLight})

	// ThemeContext propagates the active perceptual Neo [Theme] down the VDOM tree (and across [Portal] layers).
	ThemeContext = NewContext(defaultDarkThemeVal)

	themeContextDepsSlice = []uint64{ThemeContext.id}
)
