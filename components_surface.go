package matrix

import (
	"cmp"
	"fmt"
	"math"
	"sync"
	"time"
)

// themeControls are what [UseThemeControls] returns below a [Root] or a [ThemeProvider].
type themeControls struct {
	theme  Theme
	update func(func(*Override))
}

var themeControlsContext = NewContext(themeControls{})

// UseThemeControls returns the theme of the nearest [ThemeProvider], or of the [Root] outside any, and a
// function that changes the [Override] it is made with:
//
//	th, update := matrix.UseThemeControls(c)
//	toggle := func() { update(func(o *matrix.Override) { o.Mode = th.Mode.Toggle() }) }
//	cycle := func() { update(func(o *matrix.Override) { o.Light = matrix.Some(th.Light.Next()) }) }
//	reset := func() { update(func(o *matrix.Override) { *o = matrix.Override{} }) }
//
// The function given to update must be pure, as it may run more than once. Updates build on the ones before
// them, also within one handler. They do nothing in the static root of [RenderString].
//
// A theme given to [ThemeContext] directly is a constant of the application that update could not change.
// Below one, [UseTheme] returns that theme and UseThemeControls the one update does change.
func UseThemeControls(c *Ctx) (theme Theme, update func(edit func(*Override))) {
	ctl := Use(c, themeControlsContext)
	ctl.theme.drawnWith(Use(c, defaultColorsContext))
	return ctl.theme, ctl.update
}

// ThemeProviderProps configures a scoped [ThemeProvider].
type ThemeProviderProps struct {
	DefaultOverride Override       // Initial uncontrolled override when Override is nil.
	Override        *Override      // Controlled override owned by the parent.
	OnChange        func(Override) // Invoked with the override that an update of [UseThemeControls] asks for.
	Style           Style          // Outer container layout and appearance overrides.
	ID              string         // Element identifier for the provider container box.
}

// ThemeProvider gives its subtree a theme of its own: the theme around it with an [Override] laid over it.
// Everything the override leaves open follows the theme around the provider, which stays as it is. For the
// theme of the whole application, use [UseThemeControls] outside any provider with [WithTheme] or
// [WithAutoTheme].
func ThemeProvider(props ThemeProviderProps, children ...Node) *Element {
	return themeProviderComp(props, children...)
}

// SurfaceProps configures a declarative Neo morphonic [Surface] container with state transitions.
type SurfaceProps struct {
	Elevation    int       // Resting elevation level between [MinElevation] and [MaxElevation]; positive is raised, negative is inset.
	Hover        int       // Elevation delta applied while Hovered is true.
	Active       int       // Elevation override applied while IsActive is true (when non-zero).
	Pressed      bool      // Renders pressed recessed relief styling.
	Convex       bool      // Enables dome-lit convex relief shading.
	Glass        bool      // Enables translucent frosted-glass material with a lit-edge hairline.
	Filled       bool      // Enables solid high-contrast accent or foreground fill.
	Opaque       bool      // Enables opaque filled-border hairline lighting on elevated panels.
	Tinted       bool      // Mixes a subtle accent tint into the surface background.
	Borderless   bool      // Hides the 1px border hairline while keeping directional shadow relief.
	Shadow       bool      // Casts a directional outer drop shadow without changing layout geometry.
	Rounded      Radius    // Corner rounding preset (zero uses [RadiusAuto]).
	Role         ColorRole // Semantic color role for accent tinting, fill, and focus highlights.
	Skeleton     bool      // Renders an animated pulsing placeholder skeleton instead of normal relief.
	Hovered      bool      // Marks the surface as hovered for elevation and lighting transitions.
	Focused      bool      // Marks the surface as focused for accent highlight styling.
	IsActive     bool      // Marks the surface as actively pressed or engaged.
	Wave         float64   // Normalized shadow-ripple animation phase; values above zero draw pulsing shadow waves.
	WaveCoalesce bool      // Contracts shadow waves inward instead of expanding outward when Wave is positive.

	Style        Style             // Layout and visual style of the surface box; what it says about the surface holds unless the prop for it is set too.
	ID           string            // Element and focus identifier.
	Focusable    bool              // Allows the surface to receive keyboard focus.
	AutoFocus    bool              // Focuses the surface when mounted.
	TabIndex     int               // Explicit tab order offset for keyboard focus traversal.
	FocusTrap    bool              // Keeps focus inside this surface: Tab wraps in it, and nothing behind it can take the focus.
	Cursor       Cursor            // Hardware terminal cursor position and style inside this surface.
	Ref          any               // Host node handle receiver ([*Ref] to [*HostNode], func(*HostNode), or func(*HostNode) [Cleanup]).
	OnClick      func(*MouseEvent) // Invoked on mouse click inside the surface.
	OnKeyDown    func(*KeyEvent)   // Invoked on key press while focused or bubbling from descendants.
	OnMouseEnter func(*MouseEvent) // Invoked when the pointer enters the surface bounds.
	OnMouseLeave func(*MouseEvent) // Invoked when the pointer leaves the surface bounds.
	OnPaste      func(*PasteEvent) // Invoked on bracketed paste while focused or bubbling from descendants.
	OnLayout     func(Rect)        // Receives the committed layout rectangle; see [Props.OnLayout] for when it fires.

	chip *iconChip // Draws the surface as a chip with an icon.
	host *Props    // What the box of the surface is beside its looks, in place of the fields from ID on.
}

// Surface renders a declarative Neo morphonic container with cubic-bezier elevation and lighting transitions.
func Surface(props SurfaceProps, children ...Node) *Element {
	return surfaceComp(props, children...)
}

// CardProps configures a morphonic Neo [Card] panel.
type CardProps struct {
	Title      string    // Primary heading text shown when Header is nil.
	Subtitle   string    // Secondary text rendered beneath Title.
	Header     Node      // Custom header node replacing Title and Subtitle.
	Footer     Node      // Optional left-aligned footer content.
	Action     Node      // Optional right-aligned footer action element.
	Closable   bool      // Renders a top-right close button in the header row.
	OnClose    func()    // Invoked when the close button is clicked.
	Elevation  int       // Surface elevation level (defaults to [DefaultElevation] unless Flat is true).
	Flat       bool      // Keeps elevation at zero when Elevation is unset.
	Glass      bool      // Enables translucent frosted-glass surface material.
	Tinted     bool      // Mixes a subtle accent tint into the card surface.
	Opaque     bool      // Enables opaque filled-border hairline lighting.
	Borderless bool      // Hides the 1px border hairline while keeping shadow relief.
	Shadow     bool      // Casts a directional outer drop shadow around the card.
	Rounded    Radius    // Corner rounding preset for the card surface.
	Role       ColorRole // Semantic color role for the title accent and surface styling.
	Skeleton   bool      // Renders the card surface as a pulsing skeleton placeholder.
	Style      Style     // Layout and visual style overrides applied to the card surface.
	ID         string    // Element identifier; also prefixes the close button ID.

	onClick func(*MouseEvent) // Invoked on a click inside the card that nothing in it took.
}

// Card renders an elevated Neo morphonic panel with optional header, subtitle, close affordance, and footer.
func Card(props CardProps, children ...Node) *Element {
	return cardComp(props, children...)
}

// DividerProps configures a tactile morphonic groove [Divider].
type DividerProps struct {
	Label     string // Optional centered label splitting a horizontal divider.
	Vertical  bool   // Renders a 1-column vertical divider instead of a horizontal rule.
	Elevation int    // Relief elevation; positive raises the rule, negative insets it, zero draws flat.
	Glass     bool   // Uses the frosted-glass flat border ink instead of directional relief.
	Style     Style  // Layout and size overrides for the divider container.
}

// Divider renders a horizontal or vertical Neo morphonic groove separator.
func Divider(props ...DividerProps) *Element {
	var p DividerProps
	if len(props) > 0 {
		p = props[0]
	}
	return dividerComp(p)
}

// PillProps configures a compact Neo capsule [Pill].
type PillProps struct {
	Label     string    // Text displayed inside the capsule.
	Icon      string    // Optional leading icon glyph separated from Label by a space.
	Role      ColorRole // Semantic color role for capsule styling.
	Elevation int       // Surface elevation level for the capsule.
	Filled    bool      // Renders a solid high-contrast accent fill.
	Tinted    bool      // Mixes a subtle accent tint into the capsule background.
	Glass     bool      // Enables translucent frosted-glass capsule material.
	Style     Style     // Layout and visual style overrides for the capsule surface.
}

// Pill renders a compact 1-row semicircular Neo morphonic capsule tag.
func Pill(props PillProps) *Element {
	text := props.Label
	if props.Icon != "" && text != "" {
		text = props.Icon + " " + text
	} else if props.Icon != "" {
		text = props.Icon
	}
	st := props.Style
	st.Height = Cells(1)
	if st.Padding == (Edges{}) {
		st.Padding = XY(1, 0)
	}
	st.FlexShrink = -1
	st.FlexDirection = FlexRow
	st.JustifyContent = JustifyCenter
	st.AlignItems = AlignCenter
	return Surface(SurfaceProps{
		Elevation: props.Elevation,
		Filled:    props.Filled,
		Tinted:    props.Tinted,
		Glass:     props.Glass,
		Rounded:   RadiusPill,
		Role:      props.Role,
		Style:     st,
	}, Text(text, NewStyle().Bold().WrapMode(WrapNone)))
}

// BadgeProps configures a compact status or counter [Badge].
type BadgeProps struct {
	Label  string    // Explicit text label overriding the formatted Count.
	Count  int       // Numeric counter rendered when Label is empty.
	Max    int       // Upper display cap; counts above Max format as "Max+" (for example, "99+").
	Role   ColorRole // Semantic color role (defaults to [RolePrimary] when Filled is true).
	Filled bool      // Renders a solid high-contrast accent fill instead of a tinted capsule.
	Glass  bool      // Enables translucent frosted-glass badge material.
	Style  Style     // Layout and visual style overrides for the badge capsule.
}

// Badge renders a status counter or label capsule (for example, "99+" when Count exceeds Max).
func Badge(props BadgeProps) *Element {
	lbl := props.Label
	if lbl == "" {
		if props.Max > 0 && props.Count > props.Max {
			lbl = fmt.Sprintf("%d+", props.Max)
		} else {
			lbl = fmt.Sprintf("%d", props.Count)
		}
	}
	role := props.Role
	if role == RoleDefault && props.Filled {
		role = RolePrimary
	}
	return Pill(PillProps{
		Label:     lbl,
		Role:      role,
		Filled:    props.Filled,
		Tinted:    !props.Filled && !props.Glass,
		Glass:     props.Glass,
		Elevation: 1,
		Style:     props.Style,
	})
}

// ProgressProps configures a morphonic Neo [Progress] bar.
type ProgressProps struct {
	Value         float64   // Current value between Min and Max (defaults to 0..1 when Max <= Min).
	Buffer        float64   // Optional secondary buffer value ahead of Value.
	Min           float64   // Lower bound of the value range.
	Max           float64   // Upper bound of the value range (defaults to 1 when <= Min).
	Indeterminate bool      // Animates an indeterminate sliding bar instead of a fixed fraction.
	Elevation     int       // Track elevation level (defaults to inset depth -2 when zero).
	Role          ColorRole // Semantic color role for the progress fill and percentage text.
	ShowPercent   bool      // Displays the rounded percentage after the track when determinate.
	Label         string    // Optional leading text label rendered before the track.
	SyncWindow    bool      // Synchronizes progress state with the terminal tab indicator (OSC 9;4).
	Style         Style     // Outer row layout and appearance overrides.
	ID            string    // Element identifier for the progress row.
}

// Progress renders a Neo morphonic progress bar with fractional coverage and optional OSC 9;4 sync.
func Progress(props ProgressProps) *Element {
	return progressComp(props)
}

// SpinnerKind selects a built-in frame animation preset for [Spinner].
type SpinnerKind uint8

// SpinnerKind constants enumerate built-in [Spinner] frame presets.
const (
	SpinnerDot      SpinnerKind = iota // Rotating braille dot pattern.
	SpinnerLine                        // Rotating ASCII line segments.
	SpinnerMiniDot                     // Compact braille dot pattern.
	SpinnerPulse                       // Pulsing block shade sequence.
	SpinnerPoints                      // Traveling three-point sequence.
	SpinnerMeter                       // Oscillating three-bar meter.
	SpinnerEllipsis                    // Expanding dot ellipsis.
	SpinnerGlobe                       // Rotating globe emoji sequence.
	SpinnerMoon                        // Cycling moon phase emoji sequence.
	SpinnerJump                        // Bouncing braille dot pattern.
)

// SpinnerProps configures an animated [Spinner].
type SpinnerProps struct {
	Label    string        // Optional status text displayed beside the spinner glyph.
	Kind     SpinnerKind   // Built-in animation preset (defaults to [SpinnerDot]).
	Frames   []string      // Optional custom frame sequence overriding Kind when non-empty.
	Role     ColorRole     // Semantic color role for the spinner glyph.
	Interval time.Duration // Duration between frames (defaults to 80ms).
	Style    Style         // Container layout and appearance overrides.
}

// Spinner renders an animated spinner with optional frame preset and status label.
func Spinner(props ...SpinnerProps) *Element {
	var p SpinnerProps
	if len(props) > 0 {
		p = props[0]
	}
	return spinnerComp(p)
}

// LoadingMatrixProps configures a diagonal block-wave [LoadingMatrix] loader.
type LoadingMatrixProps struct {
	Size     int           // Grid dimension in tiles per side (defaults to 3).
	Label    string        // Optional status label rendered below the grid.
	Role     ColorRole     // Semantic color role for the tile accent color.
	Interval time.Duration // Duration between animation phases (defaults to 50ms).
	Style    Style         // Outer column layout and appearance overrides.
}

// LoadingMatrix renders a diagonal block-wave morphonic loader grid.
func LoadingMatrix(props ...LoadingMatrixProps) *Element {
	var p LoadingMatrixProps
	if len(props) > 0 {
		p = props[0]
	}
	return loadingMatrixComp(p)
}

const (
	refLinePx            = 24.0
	progressBarPx        = 8.0
	progressFillPx       = 6.0
	progressDefaultDepth = 2
	skeletonCycle        = 3 * time.Second
	skeletonPhases       = 30
	loadingMatrixPhases  = 24
	progressIndetPhases  = 60
)

// themeScope holds the override of a mounted [ThemeProvider] with the updates that are not rendered yet.
type themeScope struct {
	mu       sync.Mutex
	override Override
	set      func(Override)
	updates  int
}

var themeProviderComp = Component(func(c *Ctx, p ThemeProviderProps) Node {
	override, set := useControlValue(c, p.Override, p.DefaultOverride, p.OnChange)
	rendered, count := UseUpdater(c, 0)
	scope := useOnce(c, func() *themeScope { return &themeScope{override: override, set: set} })
	UseInsertionEffect(c, func() Cleanup {
		scope.mu.Lock()
		defer scope.mu.Unlock()
		scope.set = set
		if rendered == scope.updates {
			scope.override = override
		}
		return nil
	})
	update := useOnce(c, func() func(func(*Override)) {
		return func(edit func(*Override)) {
			var next Override
			var set func(Override)
			if editOverride(&scope.mu, &scope.override, edit, func() {
				next, set = scope.override, scope.set
				scope.updates++
			}) {
				set(next)
				count(func(n int) int { return n + 1 })
			}
		}
	})

	subscribeContext(c, ThemeContext.id)
	around := c.reconciler.contextTheme()
	th := UseMemo(c, func() Theme { return override.resolve(around) }, around, override)

	st := fillStyle(p.Style)
	st.BG, st.FG = cmp.Or(st.BG, th.BG), cmp.Or(st.FG, th.FG)
	return themeControlsContext.Provider(themeControls{theme: th, update: update},
		ThemeContext.Provider(th, Box(Props{ID: p.ID, Style: st}, c.Children()...)))
})

// Visual animations share the root frame clock. Quantize elapsed time so a
// slow terminal skips intermediate steps without accumulating timer work.
func useAnimationSteps(c *Ctx, active bool, interval time.Duration, advance func(func(int) int)) {
	app := c.app()
	UseLayoutEffect(c, func() Cleanup {
		if !active || interval <= 0 {
			return nil
		}
		var elapsed time.Duration
		return app.registerFrame(func(dt time.Duration) {
			elapsed += dt
			if elapsed >= interval {
				steps := int(elapsed / interval)
				elapsed %= interval
				advance(func(n int) int { return n + steps })
			}
		})
	}, active, interval)
}

func usePhase(c *Ctx, active bool, interval time.Duration, count int) int {
	tick, advance := UseUpdater(c, 0)
	useAnimationSteps(c, active, interval, advance)
	if !active {
		return 0
	}
	return tick % count
}

func useSkeletonPulse(c *Ctx, enabled bool) float64 {
	tick := usePhase(c, enabled, skeletonCycle/skeletonPhases, skeletonPhases)
	return float64(tick) / float64(skeletonPhases)
}

func controlDepth(elev, def int) int {
	if elev == 0 {
		return def
	}
	return absInt(coerceElevation(elev, MinShallowElevation, MaxShallowElevation))
}

func depthTone(tone float64, depth, def int) float64 {
	if depth == def || def == 0 {
		return tone
	}
	return min(0.70, tone*float64(depth)/float64(def))
}

func controlWell(base Color, tone float64, lightElev, depth, def int, th *Theme, src LightSource) morphLighting {
	if depth != def {
		lightElev = coerceElevation(lightElev-(depth-def), MinElevation, -1)
	}
	return resolveMorphLighting(lightElev, Mix(base, th.ShadowDark, depthTone(tone, depth, def)), th, src)
}

var surfaceComp = Component(func(c *Ctx, p SurfaceProps) Node {
	th := UseTheme(c)
	_, usePixels := isNativePixelProto(th.RenderMode, UseApp(c).Capabilities())
	pulsePhase := useSkeletonPulse(c, p.Skeleton && th.Animations)

	st := p.Style.Surface()
	elev := cmp.Or(p.Elevation, st.SurfaceElevation)
	st.SurfaceHovered = st.SurfaceHovered || p.Hovered
	st.SurfaceFocused = st.SurfaceFocused || p.Focused
	st.SurfaceActive = st.SurfaceActive || p.IsActive
	st.SurfaceElevation = resolveElevation(elev, p.Hover, p.Active, st.SurfaceHovered, st.SurfaceActive)
	st.SurfacePressed = st.SurfacePressed || p.Pressed || (st.SurfaceActive && st.SurfaceElevation < 0 && elev >= 0)
	if p.Skeleton {
		st.SurfaceSkeleton, st.surfacePulsePhase = true, pulsePhase
	}

	tweenRef := UseRef(c, surfaceTween{})
	tick, bumpTick := UseUpdater(c, 0)
	target := surfaceTweenFrom{
		Set:       true,
		Elevation: st.SurfaceElevation,
		Pressed:   st.SurfacePressed,
		Hovered:   st.SurfaceHovered,
		Focused:   st.SurfaceFocused,
		Active:    st.SurfaceActive,
	}
	tweenFrom, tweenT, running := tweenRef.Current.advance(target, tick, th.Animations && usePixels && !st.SurfaceSkeleton && p.chip == nil)

	useAnimationSteps(c, running, surfaceTweenInterval, bumpTick)

	st.SurfaceConvex = st.SurfaceConvex || p.Convex
	st.SurfaceGlass = st.SurfaceGlass || p.Glass
	st.SurfaceFilled = st.SurfaceFilled || p.Filled
	st.SurfaceOpaque = st.SurfaceOpaque || p.Opaque
	st.SurfaceTinted = st.SurfaceTinted || p.Tinted
	st.SurfaceBorderless = st.SurfaceBorderless || p.Borderless
	st.SurfaceShadow = st.SurfaceShadow || p.Shadow
	if p.Rounded != RadiusAuto {
		st.SurfaceRadius = p.Rounded
	}
	if p.Role != RoleDefault {
		st.SurfaceRole = p.Role
	}
	if p.Wave > 0 {
		st.surfaceWave = p.Wave
		st.surfaceWaveElev = elev
		st.surfaceWaveCoalesce = p.WaveCoalesce
	}
	st.surfaceTween = tweenFrom
	st.surfaceTweenT = tweenT

	if p.chip != nil {
		chip, host := *p.chip, *p.host
		chip.morphVisual = morphVisualFromStyle(st.drawnWith(Use(c, defaultColorsContext)), &th)
		host.Style = p.Style
		host.Style.Morph, host.Style.BG = false, NoColor
		return graphic(chip, host)
	}
	if !st.FG.IsSet() {
		vis := morphVisualFromStyle(st.drawnWith(Use(c, defaultColorsContext)), &th)
		st.FG = surfaceTextColor(vis, &th)
	}

	host := Props{
		ID:           p.ID,
		Focusable:    p.Focusable,
		AutoFocus:    p.AutoFocus,
		TabIndex:     p.TabIndex,
		FocusTrap:    p.FocusTrap,
		Cursor:       p.Cursor,
		Ref:          p.Ref,
		OnClick:      p.OnClick,
		OnKeyDown:    p.OnKeyDown,
		OnMouseEnter: p.OnMouseEnter,
		OnMouseLeave: p.OnMouseLeave,
		OnPaste:      p.OnPaste,
		OnLayout:     p.OnLayout,
	}
	if p.host != nil {
		host = *p.host
	}
	host.Style = st
	return Box(host, surfaceDepthContext.Provider(st.SurfaceElevation, c.Children()...))
})

// surfaceDepthContext tells the controls inside a [Surface] its elevation, so a control on a recessed surface can pick a fill that
// stands out from it. It is 0 outside any surface.
var surfaceDepthContext = NewContext(0)

var cardComp = Component(func(c *Ctx, p CardProps) Node {
	th := UseTheme(c)

	elev := cmp.Or(p.Elevation, p.Style.SurfaceElevation)
	if elev == 0 && !p.Flat {
		elev = DefaultElevation
	}

	var headerRow Node
	if p.Header != nil || p.Title != "" || p.Subtitle != "" || p.Closable {
		var left Node
		if p.Header != nil {
			left = p.Header
		} else {
			titleFG := th.FGHighlight
			if p.Role != RoleDefault {
				titleFG = NoColor // The ink of the surface, which is that of the role.
				if p.Style.FG.IsSet() {
					titleFG = readableInk(th.RoleColor(p.Role), p.Style.BG.BlendOver(th.BG))
				}
			}
			tNode := Text(p.Title, NewStyle().FGColor(titleFG).Bold().WrapMode(WrapTruncate))
			if p.Subtitle != "" {
				left = Col(Props{Style: NewStyle().Clip()},
					tNode,
					Text(p.Subtitle, NewStyle().FGColor(th.FGSecondary).WrapMode(WrapTruncate)),
				)
			} else {
				left = tNode
			}
		}

		var closeBtn Node
		if p.Closable {
			closeBtn = Button(ButtonProps{
				ID:        suffixID(p.ID, "close"),
				Icon:      "✕",
				Variant:   ButtonText,
				Rounded:   RadiusPill,
				HoverRole: RoleDanger,
				OnClick:   p.OnClose,
				closes:    true,
			})
		}

		headerRow = Row(Props{
			Style: NewStyle().W(Pct(100)).Justify(JustifySpaceBetween).Align(AlignCenter).GapAll(1).Shrink(0),
		}, left, closeBtn)
	}

	var footerRow Node
	if p.Footer != nil || p.Action != nil {
		justify := JustifySpaceBetween
		if p.Footer == nil {
			justify = JustifyEnd
		}
		footerRow = Row(Props{
			Style: NewStyle().W(Pct(100)).Justify(justify).Align(AlignCenter).GapAll(1).Shrink(0),
		}, p.Footer, p.Action)
	}

	_, usePixels := isNativePixelProto(th.RenderMode, UseApp(c).Capabilities())
	st := p.Style
	if !st.BG.IsSet() && !p.Glass && !st.SurfaceGlass && !p.Skeleton && !st.SurfaceSkeleton && elev >= 0 && usePixels && p.Shadow {
		st.BG = th.BG
		if p.Tinted {
			st.BG = th.BGTinted
		}
	}
	st.FlexDirection = FlexColumn
	if st.Padding == (Edges{}) {
		st.Padding = XY(th.Density.padding(), th.Density.padding()-1)
	}
	if st.Gap == 0 && th.Density != DensityCompact && (headerRow != nil || footerRow != nil) {
		st.Gap = 1
	}

	var body Node
	if len(c.Children()) > 0 {
		body = Col(Props{Style: NewStyle().Grow(1).GapAll(max(0, p.Style.Gap)).Clip()}, c.Children()...)
	}
	return Surface(SurfaceProps{
		ID:         p.ID,
		Elevation:  elev,
		Glass:      p.Glass,
		Tinted:     p.Tinted,
		Opaque:     p.Opaque,
		Borderless: p.Borderless,
		Shadow:     p.Shadow,
		Rounded:    p.Rounded,
		Role:       p.Role,
		Skeleton:   p.Skeleton,
		Style:      st,
		OnClick:    p.onClick,
	}, headerRow, body, footerRow)
})

type dividerGraphic struct {
	Elev     int
	Vertical bool
	Glass    bool
}

func (d dividerGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	fb.Clear(th.BG)
	ink := th.Border
	if d.Glass {
		ink = th.GlassBorderFlat
	}
	line := func(offset int, color Color) {
		if d.Vertical {
			fb.FillRect(fb.Width/2+offset, 0, 1, fb.Height, color)
		} else {
			fb.FillRect(0, fb.Height/2+offset, fb.Width, 1, color)
		}
	}
	if d.Elev == 0 || d.Glass {
		line(0, ink)
		return
	}
	// A raised or inset rule uses two adjacent edges facing the light.
	lx, ly := lightDirVec(th.Light)
	offset := 1
	if (d.Vertical && lx > 0) || (!d.Vertical && ly > 0) {
		offset = -1
	}
	if d.Elev < 0 {
		offset = -offset
	}
	strength := .2 + .07*float64(absInt(d.Elev))
	line(0, th.ShadowLight.Alpha(strength))
	line(offset, th.ShadowDark.Alpha(strength))
}

func (d dividerGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	ink := th.Border
	if d.Elev > 0 {
		ink = th.ShadowLight
	} else if d.Elev < 0 {
		ink = th.ShadowDark
	}
	if d.Glass {
		ink = th.GlassBorderFlat
	}
	vis := r.Intersect(buf.clipRect())
	ch := '─'
	if d.Vertical {
		ch = '│'
	}
	for y := vis.Y; y < vis.Y+vis.H; y++ {
		for x := vis.X; x < vis.X+vis.W; x++ {
			buf.setCell(x, y, Cell{Rune: ch, Width: 1, FG: ink})
		}
	}
}

var dividerComp = Component(func(c *Ctx, p DividerProps) Node {
	th := UseTheme(c)
	data := dividerGraphic{Elev: p.Elevation, Vertical: p.Vertical, Glass: p.Glass}
	st := p.Style.Shrink(0)
	if p.Vertical {
		if st.Height.IsAuto() {
			st.Height = Pct(100)
		}
		return graphic(data, Props{Style: st.W(Cells(1))})
	}
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.Height = Cells(1)
	if p.Label == "" {
		return graphic(data, Props{Style: st})
	}
	part := Props{Style: NewStyle().Grow(1).H(Cells(1))}
	return Row(Props{Style: st.Align(AlignCenter).GapAll(1)},
		graphic(data, part),
		Text(p.Label, NewStyle().FGColor(th.FGSecondary).WrapMode(WrapTruncate)),
		graphic(data, part))
})

type progressSeg struct {
	lo, hi float64
	buffer bool
}

func progressSegments(frac, bufFrac float64, indet bool, t float64) []progressSeg {
	clip := func(lo, hi float64, buffer bool, out []progressSeg) []progressSeg {
		lo, hi = clamp01(lo), clamp01(hi)
		if hi-lo > 1e-4 {
			out = append(out, progressSeg{lo: lo, hi: hi, buffer: buffer})
		}
		return out
	}
	var out []progressSeg
	if indet {
		var a, b float64
		switch {
		case t < 0.1:
			a, b = 0, 0.4*t/0.1
		case t < 0.6:
			u := (t - 0.1) / 0.5
			a, b = 1.1*u, 0.4+0.2*u
		default:
			a, b = 1.1, 0.6
		}
		out = clip(a, a+b, false, out)
		switch {
		case t < 0.4:
			a, b = 0, 0
		case t < 0.6:
			a, b = 0, 0.6*(t-0.4)/0.2
		case t < 0.9:
			u := (t - 0.6) / 0.3
			a, b = 1.1*u, 0.6-0.5*u
		default:
			a, b = 1.1, 0.1
		}
		return clip(a, a+b, false, out)
	}
	if bufFrac > frac {
		out = clip(0, bufFrac, true, out)
	}
	return clip(0, frac, false, out)
}

type progressGraphic struct {
	Frac    float64
	BufFrac float64
	Indet   bool
	Phase   int
	Elev    int
	Fill    Color
	BufCol  Color
}

func (d progressGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	elev := d.Elev
	raised := elev > 0
	phase := float64(d.Phase) / float64(progressIndetPhases)
	segs := progressSegments(d.Frac, d.BufFrac, d.Indet, phase)

	canvas := okRGB(th.BG)
	fill := okRGB(d.Fill)
	bufC := okRGB(d.BufCol)

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	thick := max(4.5, min(5.0, physH*0.25))
	inner := thick
	if raised {
		thick = max(4.0, physH*progressBarPx/refLinePx)
		inner = max(2.0, thick*progressFillPx/progressBarPx)
	}
	cx, cy := physW*0.5, physH*0.5
	var raiseOff, raiseSigma float64
	if raised {
		raiseOff = max(0.6, thick*0.5*0.12*float64(elev))
		raiseSigma = max(0.8, thick*0.5*0.16*float64(elev))
	}
	padX := 3.0
	if raised {
		padX = 0.5 + raiseOff + 2*raiseSigma
	}
	hx := max(thick*0.5, physW*0.5-padX)
	hy := thick * 0.5
	rad := thick * 0.5
	ir := inner * 0.5
	axisLo, axisLen := (cx-hx)+(thick-inner)*0.5, 2*hx-(thick-inner)

	var fillLit rgbF
	if raised {
		fillLit = okRGB(d.Fill.DeltaL(0.10))
	}
	segBox := func(fx, fy, lo, hi float64) float64 {
		a := axisLo + lo*axisLen
		b := axisLo + hi*axisLen
		if b-a < 0.01 {
			return 1e9
		}
		half := (b - a) * 0.5
		r := min(ir, half)
		return sdRoundedBox(fx, fy, a+half, cy, half, ir, r)
	}
	drawBars := func(in rgbF, fx, fy float64) rgbF {
		for _, s := range segs {
			sc := clamp01(0.5 - segBox(fx, fy, s.lo, s.hi))
			if sc <= 0 {
				continue
			}
			c := bufC
			if !s.buffer {
				if raised {
					v := clamp01((fy - (cy - ir)) / max(1, 2*ir))
					c = mixRGB(fillLit, fill, 0.35+0.65*v)
				} else {
					c = fill
				}
			}
			in = mixRGB(in, c, sc)
		}
		return in
	}

	if raised {
		ml := resolveMorphLighting(elev, th.BG, th, th.Light)
		body := okRGB(ml.bodyOK)
		lit := okRGB(ml.lightPeak)
		dark := okRGB(ml.darkPeak)
		shadeFramebuffer(fb, func(fx, fy float64) (float64, float64, float64) {
			dist := sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)
			cov := clamp01(0.5 - dist)
			out := canvas
			if cov < 1 {
				wL := gaussianShadowWeight(sdRoundedBox(fx-ml.lx*raiseOff, fy-ml.ly*raiseOff, cx, cy, hx, hy, rad), raiseSigma) * 0.55
				wD := gaussianShadowWeight(sdRoundedBox(fx+ml.lx*raiseOff, fy+ml.ly*raiseOff, cx, cy, hx, hy, rad), raiseSigma) * 0.60
				out = mixRGB(mixRGB(out, lit, wL), dark, wD)
			}
			if cov > 0 {
				out = mixRGB(out, drawBars(body, fx, fy), cov)
			}
			return out[0], out[1], out[2]
		})
		return
	}

	trackCol := Mix(th.BG, th.FG, 0.085)
	if th.Mode == ModeLight {
		trackCol = Mix(th.BG, th.FG, 0.095)
	}
	track := okRGB(trackCol)
	shadeMorphFramebuffer(fb, false, canvas, func(fx, fy float64, out *morphLayer) {
		if cov := clamp01(0.5 - sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)); cov > 0 {
			out.over(drawBars(track, fx, fy), cov)
		}
	})
}

// One continuous constant-thickness rail spans the content width with sub-cell
// anti-aliased blending at segment boundaries so text mode matches pixel bars.
func (d progressGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	track := Mix(th.BGSecondary, th.FG, depthTone(.14, absInt(d.Elev), progressDefaultDepth))
	if th.Mode == ModeLight {
		track = Mix(th.BGInset, th.ShadowDark, .16)
	}
	if d.Elev > 0 {
		track = Mix(track, th.ShadowLight, .30)
	}
	segments := progressSegments(d.Frac, d.BufFrac, d.Indet, float64(d.Phase)/progressIndetPhases)
	vis := r.Intersect(buf.clipRect())
	py := r.Y + r.H/2
	if py < vis.Y || py >= vis.Y+vis.H {
		return
	}
	for x := vis.X; x < vis.X+vis.W; x++ {
		buf.setRune(x, py, '━', track, NoColor)
	}
	for _, seg := range segments {
		fill := d.Fill
		if seg.buffer {
			fill = d.BufCol
		}
		lo := max(0, min(r.W, int(math.Round(seg.lo*float64(r.W)))))
		hi := max(lo, min(r.W, int(math.Round(seg.hi*float64(r.W)))))
		if hi == lo && seg.hi-seg.lo > 0.01 && lo < r.W {
			hi = lo + 1
		}
		buf.rail(r.X+lo, py, hi-lo, fill)
	}
}

var progressComp = Component(func(c *Ctx, p ProgressProps) Node {
	th := UseTheme(c)

	minV, maxV := p.Min, p.Max
	if maxV <= minV {
		minV, maxV = 0, 1
	}
	frac := clamp01((p.Value - minV) / (maxV - minV))
	bufFrac := clamp01((p.Buffer - minV) / (maxV - minV))

	tick := usePhase(c, p.Indeterminate && th.Animations, 50*time.Millisecond, progressIndetPhases)

	fillCol := th.accentOr(p.Role, th.Primary)
	bufCol := Mix(th.BGSecondary, fillCol, 0.42)
	elev := coerceElevation(p.Elevation, MinElevation, MaxElevation)
	if elev == 0 {
		elev = -progressDefaultDepth
	}

	if p.Indeterminate && !th.Animations {
		tick = progressIndetPhases / 4
	}
	trackStyle := NewStyle().Grow(1).H(Cells(1))
	if !p.Style.Height.IsAuto() {
		trackStyle = NewStyle().Grow(1).H(Pct(100))
	}
	trackNode := graphic(progressGraphic{Frac: frac, BufFrac: bufFrac, Indet: p.Indeterminate, Phase: tick,
		Elev: elev, Fill: fillCol, BufCol: bufCol}, Props{Style: trackStyle})

	var winNode Node
	if p.SyncWindow {
		pbState := ProgressDefault
		switch {
		case p.Indeterminate:
			pbState = ProgressIndeterminate
		case p.Role == RoleDanger:
			pbState = ProgressError
		case p.Role == RoleWarning:
			pbState = ProgressWarning
		}
		winNode = Window(WindowProps{
			Progress: &ProgressBar{State: pbState, Value: int(math.Round(frac * 100))},
		})
	}

	var beforeNode, afterNode Node
	if p.Label != "" {
		beforeNode = Text(p.Label, NewStyle().FGColor(th.FGSecondary).WrapMode(WrapTruncate))
	}
	if p.ShowPercent && !p.Indeterminate {
		afterNode = Text(fmt.Sprintf("%3d%%", int(math.Round(frac*100))), NewStyle().FGColor(fillCol).Bold().WrapMode(WrapNone).Shrink(0))
	}

	st := p.Style
	if st.Width.IsAuto() && st.FlexGrow == 0 {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.FlexShrink = -1
	return Row(Props{ID: p.ID, Style: st}, winNode, beforeNode, trackNode, afterNode)
})

var spinnerPresets = [...][]string{
	SpinnerDot:      {"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	SpinnerLine:     {"|", "/", "-", "\\"},
	SpinnerMiniDot:  {"⠋", "⠙", "⠚", "⠞", "⠖", "⠦", "⠴", "⠲", "⠳", "⠓"},
	SpinnerPulse:    {"█", "▓", "▒", "░", "▒", "▓"},
	SpinnerPoints:   {"∙∙∙", "●∙∙", "∙●∙", "∙∙●"},
	SpinnerMeter:    {"▱▱▱", "▰▱▱", "▰▰▱", "▰▰▰", "▰▰▱", "▰▱▱"},
	SpinnerEllipsis: {"   ", ".  ", ".. ", "..."},
	SpinnerGlobe:    {"🌍", "🌎", "🌏"},
	SpinnerMoon:     {"🌑", "🌒", "🌓", "🌔", "🌕", "🌖", "🌗", "🌘"},
	SpinnerJump:     {"⢄", "⢂", "⢁", "⡁", "⡈", "⡐", "⡠"},
}

func spinnerPresetFrames(k SpinnerKind) []string {
	if int(k) < len(spinnerPresets) {
		return spinnerPresets[k]
	}
	return spinnerPresets[SpinnerDot]
}

var spinnerFrames = spinnerPresetFrames(SpinnerDot)

var spinnerComp = Component(func(c *Ctx, p SpinnerProps) Node {
	th := UseTheme(c)
	iv := p.Interval
	if iv <= 0 {
		iv = 80 * time.Millisecond
	}
	frames := p.Frames
	if len(frames) == 0 {
		frames = spinnerPresetFrames(p.Kind)
	}
	tick := usePhase(c, th.Animations, iv, len(frames))

	fg := th.accentOr(p.Role, th.Primary)
	glyph := frames[tick%len(frames)]
	st := p.Style
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.FlexShrink = -1
	if p.Label == "" {
		return Text(glyph, st.FGColor(fg).Bold().WrapMode(WrapNone))
	}
	return Row(Props{Style: st},
		Text(glyph, NewStyle().FGColor(fg).Bold().WrapMode(WrapNone).Shrink(0)),
		Text(p.Label, NewStyle().FGColor(th.FGSecondary).WrapMode(WrapNone).Shrink(0)),
	)
})

func loadingMatrixScale(phase, r, c int) float64 {
	t := phase - 2*(r+c)
	if t < 0 || t >= 12 {
		return 1
	}
	const minS = 1.33 / 7.33
	tri := 1 - math.Abs(float64(t)-6)/6
	return 1 - (1-minS)*tri
}

type loadingMatrixGraphic struct {
	Dim    int
	Phase  int
	Accent Color
}

func (d loadingMatrixGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	ml := resolveMorphLighting(1, th.BG, th, th.Light)
	canvas := okRGB(th.BG)
	lit := okRGB(ml.lightPeak)
	dark := okRGB(ml.darkPeak)
	base := okRGB(d.Accent)
	dim := max(1, d.Dim)
	physW := float64(fb.Width)
	physH := float64(fb.Height)
	tileW := physW / float64(dim)
	tileH := physH / float64(dim)
	halfMax := min(tileW, tileH)*0.5 - max(0.75, min(tileW, tileH)*0.05)

	diag := func(r, c int) (int, int) {
		if dim <= 3 {
			return r, c
		}
		return r * 2 / (dim - 1), c * 2 / (dim - 1)
	}
	scales := make([]float64, dim*dim)
	for r := range dim {
		for c := range dim {
			dr, dc := diag(r, c)
			scales[r*dim+c] = loadingMatrixScale(d.Phase, dr, dc)
		}
	}

	shadeFramebuffer(fb, func(fx, fy float64) (float64, float64, float64) {
		col := canvas
		// Only adjacent tiles can contribute a shadow at this sample.
		row, column := int(fy/tileH), int(fx/tileW)
		for tr := max(0, row-1); tr <= min(dim-1, row+1); tr++ {
			tcy := (float64(tr) + 0.5) * tileH
			if math.Abs(fy-tcy) > tileH*0.75 {
				continue
			}
			for tc := max(0, column-1); tc <= min(dim-1, column+1); tc++ {
				tcx := (float64(tc) + 0.5) * tileW
				if math.Abs(fx-tcx) > tileW*0.75 {
					continue
				}
				s := halfMax * scales[tr*dim+tc]
				rad := max(0.5, s*0.18)
				dist := sdRoundedBox(fx, fy, tcx, tcy, s, s, rad)
				cov := clamp01(0.5 - dist)
				if cov < 1.0 {
					off := max(0.6, s*0.12)
					sig := max(0.8, s*0.16)
					wL := gaussianShadowWeight(sdRoundedBox(fx-ml.lx*off, fy-ml.ly*off, tcx, tcy, s, s, rad), sig) * 0.55
					wD := gaussianShadowWeight(sdRoundedBox(fx+ml.lx*off, fy+ml.ly*off, tcx, tcy, s, s, rad), sig) * 0.60
					col = mixRGB(mixRGB(col, lit, wL), dark, wD)
				}
				if cov > 0 {
					spec := lightSpec((fx-tcx)/max(1, s), (fy-tcy)/max(1, s), ml)
					col = mixRGB(col, mixRGB(base, lit, 0.10*spec), cov)
				}
			}
		}
		return col[0], col[1], col[2]
	})
}

func (d loadingMatrixGraphic) paintCells(buf *Buffer, r Rect, _ *Theme) {
	vis := r.Intersect(buf.clipRect())
	for y := vis.Y; y < vis.Y+vis.H; y++ {
		for x := vis.X; x < vis.X+vis.W; x++ {
			row, col := y-r.Y, (x-r.X)/2
			if d.Dim > 3 {
				row, col = row*2/(d.Dim-1), col*2/(d.Dim-1)
			}
			scale := loadingMatrixScale(d.Phase, row, col)
			ch := '▐'
			if (x-r.X)%2 == 1 {
				ch = '▌'
			}
			buf.setCell(x, y, Cell{Rune: ch, Width: 1, FG: d.Accent.Alpha(scale)})
		}
	}
}

var loadingMatrixComp = Component(func(c *Ctx, p LoadingMatrixProps) Node {
	th := UseTheme(c)

	dim := p.Size
	if dim <= 0 {
		dim = 3
	}
	iv := p.Interval
	if iv <= 0 {
		iv = 1200 * time.Millisecond / loadingMatrixPhases
	}
	phase := usePhase(c, th.Animations, iv, loadingMatrixPhases)

	accent := th.RoleColor(p.Role)
	gridNode := graphic(loadingMatrixGraphic{Dim: dim, Phase: phase, Accent: accent}, Props{Style: NewStyle().W(Cells(dim * 2)).H(Cells(dim)).Shrink(0)})

	var lblNode Node
	if p.Label != "" {
		lblNode = Text(p.Label, NewStyle().FGColor(th.FGSecondary).WrapMode(WrapNone).Shrink(0))
	}

	st := p.Style
	st.FlexDirection = FlexColumn
	st.AlignItems = AlignCenter
	if st.Gap == 0 && lblNode != nil {
		st.Gap = 1
	}
	st.FlexShrink = -1
	return Col(Props{Style: st}, gridNode, lblNode)
})

func suffixID(base, suffix string) string {
	if base == "" {
		return ""
	}
	return base + "-" + suffix
}
