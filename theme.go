package matrix

import (
	"cmp"
	"math"
	"sync"
)

// DefaultShadowIntensity is the canonical Neo morphonic OKLCH shadow lightness delta (0.06).
const DefaultShadowIntensity = 0.06

// ThemeContext propagates the active perceptual Neo [Theme] down the VDOM tree (and across [Portal] layers).
var ThemeContext = NewContext(defaultDarkThemeVal)

// defaultColorsContext holds what the terminal draws [DefaultColor] in.
var defaultColorsContext = NewContext(Capabilities{}.defaultColors())

// ThemeMode selects light or dark perceptual theme polarity.
type ThemeMode uint8

// ThemeMode constants enumerate supported Neo perceptual modes.
// ModeAuto (the zero value) follows the parent or terminal polarity in an [Override] and resolves to
// [ModeDark] in [BuildTheme].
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
// [ModeDark]). Background, Text, Primary and Secondary are seeds: each is used as given when it
// suits Mode. A seed from the other side, such as a dark background in [ModeLight], keeps its hue
// and takes the matching lightness on Mode's side, so one seed gives a readable theme in both
// modes. An accent seed that would not show against the background moves in lightness until it
// does.
type ThemeOpts struct {
	Density         Density           // Default spacing density for cards and buttons.
	Mode            ThemeMode         // Dark or light polarity; [ModeAuto] resolves to [ModeDark].
	Background      Color             // Optional custom seed background.
	Text            Color             // Optional custom seed text.
	Primary         Color             // Optional custom seed primary accent.
	Secondary       Color             // Optional custom seed secondary accent, which headings and code keywords take.
	Light           LightSource       // Directional light origin for surface bevels and shadows.
	RenderMode      SurfaceRenderMode // Surface rendering backend selection.
	ShadowIntensity float64           // OKLCH shadow lightness delta; defaults to [DefaultShadowIntensity].
	DisableMotion   bool              // Disables transitions and spring animations when true.
}

// Override changes parts of the [Theme] it is laid over: the theme of the [Root], or that around a
// [ThemeProvider]. A field left at its zero value keeps what the theme has.
//
// Mode, the seeds and ShadowIntensity derive colors anew. Colors that were set by hand on a theme built
// by [BuildTheme] outlast that: in the same mode as they are, unless the override gives their own
// seed, and in the other mode with the lightness that suits it.
type Override struct {
	Mode            ThemeMode              // Dark or light; [ModeAuto] follows the parent theme, or at the root the terminal under [WithAutoTheme].
	Light           Opt[LightSource]       // Directional light origin, such as [Some]([LightTopLeft]).
	RenderMode      Opt[SurfaceRenderMode] // Surface rendering backend selection.
	Density         Opt[Density]           // Default spacing density for cards and buttons.
	Background      Color                  // Seed background, as in [ThemeOpts].
	Text            Color                  // Seed text.
	Primary         Color                  // Seed primary accent.
	Secondary       Color                  // Seed secondary accent.
	ShadowIntensity float64                // OKLCH shadow lightness delta; zero keeps that of the theme.
	DisableMotion   Opt[bool]              // Disables animations, or with [Some](false) enables them.
}

// Theme holds the complete perceptual Neo OKLCH semantic token system, directional light source,
// and morphonic surface rendering configuration.
type Theme struct {
	Density     Density // Default spacing density for cards and buttons.
	initialized bool
	seedBG      Color
	seedFG      Color
	seedPrimary Color
	seedSecond  Color

	Mode            ThemeMode         // Resolved dark or light polarity.
	Light           LightSource       // Directional light origin for surface bevels and shadows.
	RenderMode      SurfaceRenderMode // Active surface rendering mode.
	ShadowIntensity float64           // OKLCH shadow lightness delta.
	Animations      bool              // Enables transitions and spring animations when true.

	// Surfaces & Backgrounds

	BG               Color // Base canvas and surface background.
	BGHover          Color // Background of a surface without a role on pointer hover.
	BGTinted         Color // Lightly tinted surface background.
	BGTintedHover    Color // Background under the tint of a tinted surface without a role on pointer hover.
	BGSecondary      Color // Secondary panel background.
	BGSecondaryHover Color // Secondary background on pointer hover.
	BGInset          Color // Recessed well and input background.
	Backdrop         Color // Translucent modal overlay backdrop.

	// Morphonic Directional Lighting Shadows

	ShadowLight Color // Highlight shadow cast on the lit edge.
	ShadowDark  Color // Shade shadow cast on the unlit edge.

	// Typography

	FG            Color // Primary foreground ink.
	FGHover       Color // Foreground ink of a surface on pointer hover.
	FGActive      Color // Foreground ink of a surface while active.
	FGHoverActive Color // Foreground ink of a surface while hovered and active.
	FGHighlight   Color // Emphasized foreground ink.
	FGSecondary   Color // Secondary muted foreground ink.
	FGDisabled    Color // Dimmed foreground ink for disabled controls.
	FGHighlightBG Color // Tinted background behind highlighted text or selections.

	// Borders

	Border          Color // Default hairline border.
	BorderFocused   Color // Border for focused controls.
	BorderHighlight Color // Emphasized border.
	BorderDisabled  Color // Border for disabled controls.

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

	Primary   Color // Primary brand accent.
	Secondary Color // Secondary brand accent.
	Error     Color // Error and danger status color.
	Warning   Color // Warning status color.
	Success   Color // Success status color.

	// Close Affordance

	Close          Color // Close button ink at rest.
	CloseHover     Color // Close button ink on pointer hover.
	CloseFocused   Color // Close button ink while focused.
	CloseBGHover   Color // Translucent close button background on pointer hover.
	CloseBGFocused Color // Translucent close button background while focused.

	// Skeleton & Scrollbar

	Skeleton      Color // Loading skeleton placeholder fill.
	GlassSkeleton Color // Loading skeleton fill on glass surfaces.
	Scrollbar     Color // Scrollbar thumb at rest.
}

// DefaultDarkTheme returns the canonical perceptual Neo dark [Theme].
func DefaultDarkTheme() Theme {
	return defaultDarkThemeVal
}

// DefaultLightTheme returns the canonical perceptual Neo light [Theme].
func DefaultLightTheme() Theme {
	return defaultLightThemeVal
}

// BuildTheme derives every perceptual Neo surface, shadow, glass, border, typography, and semantic
// token from opts with OKLCH lightness shifts and premultiplied sRGB mixes (see [Mix]).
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
	if isDark {
		bg = NeoGrey
		fg = NeoWhiteSoft
	}
	if opts.Background.IsSet() {
		bg = backgroundSeedFor(opts.Background, isDark)
	}
	if opts.Text.IsSet() {
		fg = textSeedFor(opts.Text, isDark)
	}

	t := Theme{
		initialized:     true,
		seedBG:          opts.Background,
		seedFG:          opts.Text,
		seedPrimary:     opts.Primary,
		seedSecond:      opts.Secondary,
		Density:         opts.Density,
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
	if opts.Secondary.IsSet() {
		t.Secondary = primarySeedFor(opts.Secondary, bg, isDark)
	}

	t.FGSecondary = Mix(fg, toward, .20)
	t.FGActive = Mix(fg, toward, .10)
	t.BGTinted = Mix(bg, fg, .02)
	t.BGHover = Mix(bg, fg, .09)
	t.BGTintedHover = Mix(t.BGTinted, fg, .09)
	t.Border = fg.Alpha(.20)
	t.BorderDisabled = fg.Alpha(.10)
	t.Close = t.FGSecondary
	t.CloseBGFocused = t.Error.Alpha(.05)
	t.Scrollbar = Mix(t.FGSecondary, t.Primary, .45)

	if isDark {
		t.FGHighlight, t.FGHover = fg.DeltaL(.15), fg.DeltaL(-.075)
		t.FGDisabled = fg.Alpha(.40)
		t.ShadowLight = bg.DeltaL(intensity + .03)
		t.ShadowDark = bg.DeltaL(-intensity - .015)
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
		t.CloseBGHover = t.Error.Alpha(.10)
	} else {
		t.FGHighlight, t.FGHover = fg.DeltaL(-.15), fg.DeltaL(.075)
		t.FGDisabled = fg.Alpha(.60)
		t.ShadowLight = bg.DeltaL(intensity)
		t.ShadowDark = bg.DeltaL(-intensity - .03)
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
		t.CloseBGHover = t.Error.Alpha(.07)
	}
	t.GlassBorder = Mix(t.ShadowLight.Alpha(.10), fg, .05)
	t.FGHoverActive = Mix(t.FGHover, toward, .10)
	ground := bg
	if isDark {
		ground = Mix(bg, t.ShadowLight, .5) // The highest surface, which takes the most of the contrast.
	}
	t.CloseHover = fadedInk(t.Error, .75, t.CloseBGHover.BlendOver(ground))
	t.CloseFocused = fadedInk(t.Error, .50, t.CloseBGFocused.BlendOver(ground))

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
// show as a rule, ring or large label, and a close button to show as a mark.
const minPrimaryContrast = 3.0

var (
	defaultDarkThemeVal   = BuildTheme(ThemeOpts{Mode: ModeDark})
	defaultLightThemeVal  = BuildTheme(ThemeOpts{Mode: ModeLight})
	themeContextDepsSlice = []uint64{ThemeContext.id, defaultColorsContext.id}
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

// themeGrounds is how many of the [Theme.tokens] are drawn as areas; statusTokens is where Error, Warning
// and Success begin.
const (
	themeGrounds = 21
	statusTokens = 41
)

// tokens returns the color tokens of t: backgrounds, shadows and other fills, then inks and borders, and
// last the status colors.
func (t *Theme) tokens() [44]*Color {
	return [...]*Color{
		&t.BG, &t.BGHover, &t.BGTinted, &t.BGTintedHover, &t.BGSecondary, &t.BGSecondaryHover, &t.BGInset, &t.Backdrop, &t.FGHighlightBG,
		&t.ShadowLight, &t.ShadowDark, &t.GlassBG, &t.GlassBGHover, &t.GlassBGTinted, &t.GlassBGTintedHover,
		&t.GlassShadowLight, &t.GlassShadowDark, &t.Skeleton, &t.GlassSkeleton, &t.CloseBGHover, &t.CloseBGFocused,

		&t.FG, &t.FGHover, &t.FGActive, &t.FGHoverActive, &t.FGHighlight, &t.FGSecondary, &t.FGDisabled,
		&t.Border, &t.BorderFocused, &t.BorderHighlight, &t.BorderDisabled,
		&t.GlassBorder, &t.GlassBorderFlat, &t.GlassBorderFlatHighlight,
		&t.Primary, &t.Secondary, &t.Close, &t.CloseHover, &t.CloseFocused, &t.Scrollbar,

		&t.Error, &t.Warning, &t.Success,
	}
}

// drawnWith gives the tokens that are [DefaultColor] the RGB values the terminal draws them in.
func (t *Theme) drawnWith(d defaultColors) {
	for i, c := range t.tokens() {
		if i < themeGrounds {
			*c = c.drawnAs(d.bg)
		} else {
			*c = c.drawnAs(d.fg)
		}
	}
}

// hoverBG is the background a hovered surface at elevation 0 has under its tint: the hover token, or for a
// role other than the default the background with a little of its accent.
func (t *Theme) hoverBG(role ColorRole, tinted bool) Color {
	switch {
	case role != RoleDefault:
		return Mix(t.BG, t.RoleColor(role), .08)
	case tinted:
		return t.BGTintedHover
	}
	return t.BGHover
}

// sameTheme reports whether a and b have the same values. Nodes of one theme share a copy of it, so
// that is mostly a comparison of two pointers.
func sameTheme(a, b *Theme) bool { return a == b || *a == *b }

// sharedThemes hands out one copy of each of the last themes it was asked for. Nobody writes to a copy.
type sharedThemes struct {
	recent [8]*Theme
	next   int
}

func (s *sharedThemes) share(th *Theme) *Theme {
	for _, t := range s.recent {
		if t != nil && *t == *th {
			return t
		}
	}
	t := *th
	s.recent[s.next] = &t
	s.next = (s.next + 1) % len(s.recent)
	return &t
}

// matchStyle marks the letters of a text that a filter found, on a selected row where that is drawn in the
// primary color or not.
func (t *Theme) matchStyle(selected bool) Style {
	st := NewStyle().FGColor(t.Primary).Bold().Underline()
	if selected {
		st.FG = t.FGHighlight
	}
	return st
}

func (t Theme) disabledInk() Color {
	return t.FGDisabled.BlendOver(t.BG)
}

func (t Theme) rebuildOpts() ThemeOpts {
	return ThemeOpts{
		Density:         t.Density,
		Mode:            t.Mode,
		Background:      t.seedBG,
		Text:            t.seedFG,
		Primary:         t.seedPrimary,
		Secondary:       t.seedSecond,
		Light:           t.Light,
		RenderMode:      t.RenderMode,
		ShadowIntensity: t.ShadowIntensity,
		DisableMotion:   !t.Animations,
	}
}

// resolve returns base with o laid over it, and base itself where o sets nothing.
func (o Override) resolve(base Theme) Theme {
	t := base
	if cmp.Or(o.Mode, t.Mode) != t.Mode || o.ShadowIntensity > 0 ||
		o.Background.IsSet() || o.Text.IsSet() || o.Primary.IsSet() || o.Secondary.IsSet() {
		t = o.rebuild(base)
	}
	t.Light = o.Light.or(t.Light)
	t.RenderMode = o.RenderMode.or(t.RenderMode)
	t.Density = o.Density.or(t.Density)
	t.Animations = !o.DisableMotion.or(!t.Animations)
	return t
}

// rebuild builds t again with the mode, seeds and shadow intensity of o, and carries over the tokens that
// are not what the seeds of t give: somebody set them.
func (o Override) rebuild(t Theme) Theme {
	opts := t.rebuildOpts()
	plain := BuildTheme(opts)
	opts.Mode = cmp.Or(o.Mode, t.Mode)
	flip := opts.Mode != t.Mode
	for _, s := range [...]struct {
		seed, token  *Color
		plain, given Color
	}{
		{&opts.Background, &t.BG, plain.BG, o.Background},
		{&opts.Text, &t.FG, plain.FG, o.Text},
		{&opts.Primary, &t.Primary, plain.Primary, o.Primary},
		{&opts.Secondary, &t.Secondary, plain.Secondary, o.Secondary},
	} {
		if flip && *s.token != s.plain && !s.token.IsDefault() {
			*s.seed, *s.token = *s.token, s.plain
		}
		if s.given.IsSet() {
			*s.seed, *s.token = s.given, s.plain
		}
	}
	if o.ShadowIntensity > 0 {
		opts.ShadowIntensity = o.ShadowIntensity
		t.ShadowLight, t.ShadowDark = plain.ShadowLight, plain.ShadowDark
	}

	next := BuildTheme(opts)
	built, to := plain.tokens(), next.tokens()
	for i, c := range t.tokens() {
		switch {
		case *c == *built[i]:
		case !flip:
			*to[i] = *c
		case c.IsDefault(): // The terminal draws it in one color, which suits one mode.
		case i >= statusTokens:
			*to[i] = primarySeedFor(*c, next.BG, next.Mode == ModeDark)
		default:
			l, ch, h, a := c.ToOKLCH()
			*to[i] = OKLCHA(mirrorLightness(l, NeoGrey.l, NeoWhiteSoft.l), ch, h, a)
		}
	}
	return next
}

// editOverride has edit change *o, which mu guards, and calls changed under mu if it did. edit runs without
// mu, and again if *o was changed meanwhile.
func editOverride(mu *sync.Mutex, o *Override, edit func(*Override), changed func()) bool {
	for {
		mu.Lock()
		prev := *o
		mu.Unlock()
		next := prev
		edit(&next)
		if next == prev {
			return false
		}
		mu.Lock()
		if *o == prev {
			*o = next
			changed()
			mu.Unlock()
			return true
		}
		mu.Unlock()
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

// primarySeedFor returns seed as an accent over bg. A seed that would not show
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

// fadedInk returns ink with an alpha of a, or as much more as it takes to show over bg.
func fadedInk(ink Color, a float64, bg Color) Color {
	for a < 1 && contrastRatio(ink.Alpha(a).BlendOver(bg), bg) < minPrimaryContrast {
		a += .05
	}
	return ink.Alpha(a)
}

// contrastRatio returns the WCAG contrast ratio between a and b, from 1 to 21.
func contrastRatio(a, b Color) float64 {
	la, lb := a.Luminance(), b.Luminance()
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}
