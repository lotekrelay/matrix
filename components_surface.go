package matrix

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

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

// ThemeControls exposes live Neo theme state and mutators supplied by [ThemeProvider].
type ThemeControls struct {
	Theme           Theme
	Mode            ThemeMode
	Light           LightSource
	RenderMode      SurfaceRenderMode
	ShadowIntensity float64

	SetMode         func(ThemeMode)
	ToggleMode      func()
	SetLight        func(LightSource)
	CycleLight      func()
	SetRenderMode   func(SurfaceRenderMode)
	CycleRenderMode func()
	SetBackground   func(Color)
	SetText         func(Color)
	ResetOverrides  func()

	active bool
}

func defaultThemeControls() ThemeControls {
	th := DefaultDarkTheme()
	return ThemeControls{
		Theme:           th,
		Mode:            th.Mode,
		Light:           th.Light,
		RenderMode:      th.RenderMode,
		ShadowIntensity: th.ShadowIntensity,
		SetMode:         func(ThemeMode) {},
		ToggleMode:      func() {},
		SetLight:        func(LightSource) {},
		CycleLight:      func() {},
		SetRenderMode:   func(SurfaceRenderMode) {},
		CycleRenderMode: func() {},
		SetBackground:   func(Color) {},
		SetText:         func(Color) {},
		ResetOverrides:  func() {},
	}
}

// ThemeControlsContext carries interactive [ThemeControls] down a [ThemeProvider] subtree.
var ThemeControlsContext = NewContext(defaultThemeControls())

// UseThemeControls returns the nearest ancestor [ThemeProvider] controls.
func UseThemeControls(c *Ctx) ThemeControls {
	tc := UseContext(c, ThemeControlsContext)
	if !tc.active {
		th := UseTheme(c)
		tc = defaultThemeControls()
		tc.Theme = th
		tc.Mode = th.Mode
		tc.Light = th.Light
		tc.RenderMode = th.RenderMode
		tc.ShadowIntensity = th.ShadowIntensity
	}
	return tc
}

// ThemeProviderProps configures a [ThemeProvider].
type ThemeProviderProps struct {
	Density            Density
	DefaultMode        ThemeMode
	Mode               *ThemeMode
	DefaultLight       LightSource
	Light              *LightSource
	DefaultRenderMode  SurfaceRenderMode
	RenderMode         *SurfaceRenderMode
	ShadowIntensity    float64
	Background         Color
	Text               Color
	Primary            Color
	DisableMotion      bool
	OnModeChange       func(ThemeMode)
	OnLightChange      func(LightSource)
	OnRenderModeChange func(SurfaceRenderMode)
	Style              Style
	ID                 string
}

type themeModeOverrides struct {
	bg, text [2]Color
}

func themeSlot(mode ThemeMode) int {
	if mode == ModeDark {
		return 1
	}
	return 0
}

// A root provider can sit inside wrapper components, but must wrap the
// entire app. Every ThemeProvider renders a box around its children.
func isRootThemeProvider(f *fiber) bool {
	for ; f != nil; f = f.Return {
		if f.Index != 0 || f.Sibling != nil {
			return false
		}
		switch f.Tag {
		case tagHostRoot:
			return true
		case tagHostBox, tagPortal, tagWindow:
			return false
		}
	}
	return false
}

var themeProviderComp = Component(func(c *Ctx, p ThemeProviderProps) Node {
	parentTh := UseTheme(c)
	initRender := p.DefaultRenderMode
	if p.RenderMode == nil && initRender == RenderAuto && parentTh.initialized && parentTh.RenderMode != RenderAuto {
		initRender = parentTh.RenderMode
	}
	curMode, changeMode := useControlValue(c, p.Mode, p.DefaultMode, p.OnModeChange)
	curLight, changeLight := useControlValue(c, p.Light, p.DefaultLight, p.OnLightChange)
	curRender, changeRender := useControlValue(c, p.RenderMode, initRender, p.OnRenderModeChange)
	overrides, setOverrides := UseUpdater(c, themeModeOverrides{})
	slot := themeSlot(curMode)
	liveSlot := UseRef(c, slot)
	liveSlot.Current = slot

	bgSeed := p.Background
	if overrides.bg[slot].IsSet() {
		bgSeed = overrides.bg[slot]
	}
	fgSeed := p.Text
	if overrides.text[slot].IsSet() {
		fgSeed = overrides.text[slot]
	}

	th := UseMemo(c, func() Theme {
		return BuildTheme(ThemeOpts{
			Mode:            curMode,
			Background:      bgSeed,
			Text:            fgSeed,
			Primary:         p.Primary,
			Light:           curLight,
			RenderMode:      curRender,
			ShadowIntensity: p.ShadowIntensity,
			DisableMotion:   p.DisableMotion,
			Density:         p.Density,
		})
	}, curMode, bgSeed, fgSeed, p.Primary, curLight, curRender, p.ShadowIntensity, p.DisableMotion, p.Density)

	app := UseApp(c)
	atRoot := isRootThemeProvider(c.workInProgress)
	UseEffect(c, func() Cleanup {
		if atRoot {
			app.SetTheme(th)
		}
		return nil
	}, atRoot, th)

	setMode := func(m ThemeMode) { liveSlot.Current = themeSlot(m); changeMode(m) }
	controls := ThemeControls{
		Theme:           th,
		Mode:            curMode,
		Light:           curLight,
		RenderMode:      curRender,
		ShadowIntensity: th.ShadowIntensity,
		SetMode:         setMode,
		ToggleMode:      func() { setMode(curMode.Toggle()) },
		SetLight:        changeLight,
		CycleLight:      func() { changeLight(curLight.Next()) },
		SetRenderMode:   changeRender,
		CycleRenderMode: func() { changeRender(curRender.Next()) },
		SetBackground: func(col Color) {
			idx := liveSlot.Current
			setOverrides(func(o themeModeOverrides) themeModeOverrides {
				o.bg[idx] = col
				return o
			})
		},
		SetText: func(col Color) {
			idx := liveSlot.Current
			setOverrides(func(o themeModeOverrides) themeModeOverrides {
				o.text[idx] = col
				return o
			})
		},
		ResetOverrides: func() {
			idx := liveSlot.Current
			setOverrides(func(o themeModeOverrides) themeModeOverrides {
				o.bg[idx] = NoColor
				o.text[idx] = NoColor
				return o
			})
		},
		active: true,
	}

	st := fillStyle(p.Style)
	if !st.BG.IsSet() {
		st.BG = th.BG
	}
	if !st.FG.IsSet() {
		st.FG = th.FG
	}

	rootBox := Box(Props{ID: p.ID, Style: st}, c.Children()...)
	return ThemeControlsContext.Provider(controls, ThemeContext.Provider(th, rootBox))
})

// ThemeProvider sets the application theme when it wraps the entire app.
// Providers inside a layout or another provider theme only their subtree.
func ThemeProvider(props ThemeProviderProps, children ...Node) *Element {
	return themeProviderComp(props, children...)
}

// Visual animations share the root frame clock. Quantize elapsed time so a
// slow terminal skips intermediate steps without accumulating timer work.
func useAnimationSteps(c *Ctx, active bool, interval time.Duration, advance func(func(int) int)) {
	services := c.services()
	UseLayoutEffect(c, func() Cleanup {
		if !active || interval <= 0 || services == nil {
			return nil
		}
		var elapsed time.Duration
		return services.registerFrame(func(dt time.Duration) {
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

// SurfaceProps configures a declarative Neo morphonic [Surface] container with smooth state transitions.
type SurfaceProps struct {
	Elevation    int
	Hover        int
	Active       int
	Pressed      bool
	Convex       bool
	Glass        bool
	Filled       bool
	Opaque       bool
	Tinted       bool
	Borderless   bool
	Shadow       bool
	Rounded      Radius
	Role         ColorRole
	Skeleton     bool
	Hovered      bool
	Focused      bool
	IsActive     bool
	Wave         float64
	WaveCoalesce bool

	Style        Style
	ID           string
	Focusable    bool
	AutoFocus    bool
	TabIndex     int
	FocusTrap    bool
	Cursor       Cursor
	Ref          any
	OnClick      func(*MouseEvent)
	OnKeyDown    func(*KeyEvent)
	OnMouseEnter func(*MouseEvent)
	OnMouseLeave func(*MouseEvent)
	OnPaste      func(*PasteEvent)
	OnLayout     func(Rect)
}

var surfaceComp = Component(func(c *Ctx, p SurfaceProps) Node {
	th := UseTheme(c)
	_, usePixels := isNativePixelProto(th.RenderMode, UseApp(c).Capabilities())
	pulsePhase := useSkeletonPulse(c, p.Skeleton && th.Animations)

	effElev := resolveElevation(p.Elevation, p.Hover, p.Active, p.Hovered, p.IsActive)
	pressed := p.Pressed || (p.IsActive && effElev < 0 && p.Elevation >= 0)

	tweenRef := UseRef(c, surfaceTween{})
	tick, bumpTick := UseUpdater(c, 0)
	target := surfaceTweenFrom{
		Set:       true,
		Elevation: effElev,
		Pressed:   pressed,
		Hovered:   p.Hovered,
		Focused:   p.Focused,
		Active:    p.IsActive,
	}
	tweenFrom, tweenT, running := tweenRef.Current.advance(target, tick, th.Animations && usePixels && !p.Skeleton)

	useAnimationSteps(c, running, surfaceTweenInterval, bumpTick)

	st := p.Style
	st.Morph = true
	st.Border = BorderNone
	st.SurfaceElevation = effElev
	st.SurfacePressed = pressed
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
	st.SurfaceHovered = p.Hovered
	st.SurfaceFocused = p.Focused
	st.SurfaceActive = p.IsActive
	st.SurfaceSkeleton = p.Skeleton
	st.surfacePulsePhase = pulsePhase
	if p.Wave > 0 {
		st.surfaceWave = p.Wave
		st.surfaceWaveElev = p.Elevation
		st.surfaceWaveCoalesce = p.WaveCoalesce
	}
	st.surfaceTween = tweenFrom
	st.surfaceTweenT = tweenT

	if !st.FG.IsSet() {
		vis := morphVisualFromStyle(st, th)
		st.FG = surfaceTextColor(vis, &th)
	}

	return Box(Props{
		ID:           p.ID,
		Style:        st,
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
	}, c.Children()...)
})

// Surface renders a declarative Neo morphonic container with cubic-bezier elevation & lighting transitions.
func Surface(props SurfaceProps, children ...Node) *Element {
	return surfaceComp(props, children...)
}

// CardProps configures a morphonic Neo [Card] panel.
type CardProps struct {
	Title      string
	Subtitle   string
	Header     Node
	Footer     Node
	Action     Node
	Closable   bool
	OnClose    func()
	Elevation  int
	Flat       bool
	Glass      bool
	Tinted     bool
	Opaque     bool
	Borderless bool
	Shadow     bool
	Rounded    Radius
	Role       ColorRole
	Skeleton   bool
	Style      Style
	ID         string
}

var cardComp = Component(func(c *Ctx, p CardProps) Node {
	th := UseTheme(c)

	elev := p.Elevation
	if elev == 0 && !p.Flat {
		elev = DefaultElevation
	}

	var headerRow Node
	if p.Header != nil || p.Title != "" || p.Closable {
		var left Node
		if p.Header != nil {
			left = p.Header
		} else {
			titleFG := th.accentOr(p.Role, th.FGHighlight)
			tNode := Text(p.Title, NewStyle().FGColor(titleFG).Bold().Truncate())
			if p.Subtitle != "" {
				left = Col(Props{Style: NewStyle().Clip()},
					tNode,
					Text(p.Subtitle, NewStyle().FGColor(th.FGSecondary).Truncate()),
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
			})
		}

		headerRow = Row(Props{
			Style: NewStyle().WPct(100).Justify(JustifySpaceBetween).Align(AlignCenter).GapAll(1).Fixed(),
		}, left, closeBtn)
	}

	var footerRow Node
	if p.Footer != nil || p.Action != nil {
		justify := JustifySpaceBetween
		if p.Footer == nil {
			justify = JustifyEnd
		}
		footerRow = Row(Props{
			Style: NewStyle().WPct(100).Justify(justify).Align(AlignCenter).GapAll(1).Fixed(),
		}, p.Footer, p.Action)
	}

	_, usePixels := isNativePixelProto(th.RenderMode, UseApp(c).Capabilities())
	st := p.Style
	if !st.BG.IsSet() && !p.Glass && !p.Skeleton && elev >= 0 && usePixels {
		st.BG = th.BG
		if p.Tinted {
			st.BG = th.BGTinted
		}
	}
	st.FlexDirection = FlexColumn
	if st.Padding == (Edges{}) {
		st.Padding = PadXY(th.Density.padding(), th.Density.padding()-1)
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
	}, headerRow, body, footerRow)
})

// Card renders an elevated Neo morphonic panel with optional header, subtitle, close affordance, and footer.
func Card(props CardProps, children ...Node) *Element {
	return cardComp(props, children...)
}

// DividerProps configures a tactile morphonic groove [Divider].
type DividerProps struct {
	Label     string
	Vertical  bool
	Elevation int
	Glass     bool
	Style     Style
}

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
	st := p.Style.Fixed()
	if p.Vertical {
		if st.Height.IsAuto() {
			st.Height = Pct(100)
		}
		return graphic(data, Props{Style: st.W(1)})
	}
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.Height = Cells(1)
	if p.Label == "" {
		return graphic(data, Props{Style: st})
	}
	part := Props{Style: NewStyle().Grow(1).H(1)}
	return Row(Props{Style: st.Align(AlignCenter).GapAll(1)},
		graphic(data, part),
		Text(p.Label, NewStyle().FGColor(th.FGSecondary).Truncate()),
		graphic(data, part))
})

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
	Label     string
	Icon      string
	Role      ColorRole
	Elevation int
	Filled    bool
	Tinted    bool
	Glass     bool
	Style     Style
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
		st.Padding = PadXY(1, 0)
	}
	st.NoShrink = true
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
	}, Text(text, NewStyle().Bold().NoWrapText()))
}

// BadgeProps configures a compact status or counter [Badge].
type BadgeProps struct {
	Label  string
	Count  int
	Max    int
	Role   ColorRole
	Filled bool
	Glass  bool
	Style  Style
}

// Badge renders a status counter or label capsule (e.g. "99+" when Count exceeds Max).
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
	Value         float64 // Current value between Min and Max (default 0..1 when Max == 0)
	Buffer        float64 // Optional secondary buffer value ahead of Value
	Min           float64
	Max           float64
	Indeterminate bool
	Elevation     int
	Role          ColorRole
	ShowPercent   bool
	Label         string
	SyncWindow    bool // Synchronize with native terminal tab progress indicator (OSC 9;4)
	Style         Style
	ID            string
}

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
	trackStyle := NewStyle().Grow(1).H(1)
	if !p.Style.Height.IsAuto() {
		trackStyle = NewStyle().Grow(1).HPct(100)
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
			Progress: NewProgressBar(pbState, int(math.Round(frac*100))),
		})
	}

	var beforeNode, afterNode Node
	if p.Label != "" {
		beforeNode = Text(p.Label, NewStyle().FGColor(th.FGSecondary).Truncate())
	}
	if p.ShowPercent && !p.Indeterminate {
		afterNode = Text(fmt.Sprintf("%3d%%", int(math.Round(frac*100))), NewStyle().FGColor(fillCol).Bold().NoWrapText().Fixed())
	}

	st := p.Style
	if st.Width.IsAuto() && st.FlexGrow == 0 {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	return Row(Props{ID: p.ID, Style: st}, winNode, beforeNode, trackNode, afterNode)
})

// Progress renders a Neo morphonic progress bar with fractional coverage and optional OSC 9;4 sync.
func Progress(props ProgressProps) *Element {
	return progressComp(props)
}

// Built-in frame presets for [SpinnerProps.Frames].
var (
	SpinnerDot      = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	SpinnerLine     = []string{"|", "/", "-", "\\"}
	SpinnerMiniDot  = []string{"⠋", "⠙", "⠚", "⠞", "⠖", "⠦", "⠴", "⠲", "⠳", "⠓"}
	SpinnerPulse    = []string{"█", "▓", "▒", "░", "▒", "▓"}
	SpinnerPoints   = []string{"∙∙∙", "●∙∙", "∙●∙", "∙∙●"}
	SpinnerMeter    = []string{"▱▱▱", "▰▱▱", "▰▰▱", "▰▰▰", "▰▰▱", "▰▱▱"}
	SpinnerEllipsis = []string{"   ", ".  ", ".. ", "..."}
	SpinnerGlobe    = []string{"🌍", "🌎", "🌏"}
	SpinnerMoon     = []string{"🌑", "🌒", "🌓", "🌔", "🌕", "🌖", "🌗", "🌘"}
	SpinnerJump     = []string{"⢄", "⢂", "⢁", "⡁", "⡈", "⡐", "⡠"}

	spinnerFrames = SpinnerDot
)

// SpinnerProps configures an animated [Spinner].
type SpinnerProps struct {
	Label    string
	Frames   []string // Custom frame sequence (defaults to [SpinnerDot] when empty).
	Role     ColorRole
	Interval time.Duration
	Style    Style
}

var spinnerComp = Component(func(c *Ctx, p SpinnerProps) Node {
	th := UseTheme(c)
	iv := p.Interval
	if iv <= 0 {
		iv = 80 * time.Millisecond
	}
	frames := p.Frames
	if len(frames) == 0 {
		frames = SpinnerDot
	}
	tick := usePhase(c, th.Animations, iv, len(frames))

	fg := th.accentOr(p.Role, th.Primary)
	glyph := frames[tick%len(frames)]
	st := p.Style
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	if p.Label == "" {
		return Text(glyph, st.FGColor(fg).Bold().NoWrapText())
	}
	return Row(Props{Style: st},
		Text(glyph, NewStyle().FGColor(fg).Bold().NoWrapText().Fixed()),
		Text(p.Label, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()),
	)
})

// Spinner renders an animated spinner with optional frame preset and status label.
func Spinner(props ...SpinnerProps) *Element {
	var p SpinnerProps
	if len(props) > 0 {
		p = props[0]
	}
	return spinnerComp(p)
}

// Spin runs fn in a background goroutine while showing an inline [Spinner] with label,
// quitting cleanly as soon as fn returns or ctx is canceled, and returning fn's error.
func Spin(ctx context.Context, label string, fn func(context.Context) error, opts ...Option) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return ctx.Err()
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		fnErr    error
		fnExited atomic.Bool
		fnDone   = make(chan struct{})
	)
	go func() {
		defer func() {
			fnExited.Store(true)
			close(fnDone)
			cancel()
		}()
		fnErr = fn(runCtx)
	}()

	allOpts := make([]Option, 0, len(opts)+1)
	allOpts = append(allOpts, WithInline())
	allOpts = append(allOpts, opts...)
	runErr := RunContext(runCtx, Spinner(SpinnerProps{Label: label}), allOpts...)
	cancel()
	<-fnDone

	if fnErr != nil {
		if errors.Is(runErr, ErrInterrupted) && ctx.Err() == nil && errors.Is(fnErr, context.Canceled) {
			return runErr
		}
		return fnErr
	}
	if fnExited.Load() && errors.Is(runErr, context.Canceled) && ctx.Err() == nil {
		return nil
	}
	if runErr != nil {
		return runErr
	}
	return ctx.Err()
}

type clockAnchor struct {
	mu   sync.Mutex
	last time.Time
	dur  time.Duration
}

func (a *clockAnchor) mark(now time.Time) {
	a.mu.Lock()
	a.last = now
	a.mu.Unlock()
}

func (a *clockAnchor) delta(now time.Time, fallback time.Duration) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last.IsZero() {
		a.last = now
		return fallback
	}
	dt := now.Sub(a.last)
	a.last = now
	if dt <= 0 {
		return fallback
	}
	return dt
}

func (a *clockAnchor) setDur(d time.Duration) {
	a.mu.Lock()
	a.dur = d
	a.mu.Unlock()
}

func (a *clockAnchor) getDur() time.Duration {
	a.mu.Lock()
	d := a.dur
	a.mu.Unlock()
	return d
}

func clockNow(clk Clock) time.Time {
	if clk != nil {
		return clk.Now()
	}
	return time.Now()
}

func formatClockDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int(d / time.Second)
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// UseCountdown counts down from duration while running, ticking on the active [Clock] at
// interval (default 100ms). It returns the remaining duration (clamped >= 0), whether the
// countdown has reached zero, and a reset callback restoring remaining to duration.
func UseCountdown(c *Ctx, duration time.Duration, running bool, interval ...time.Duration) (remaining time.Duration, timedOut bool, reset func()) {
	dur := max(0, duration)
	iv := 100 * time.Millisecond
	if len(interval) > 0 && interval[0] > 0 {
		iv = interval[0]
	}
	clk := c.clock()
	rem, setRem := UseUpdater(c, dur)
	anchor := useOnce(c, func() *clockAnchor { return &clockAnchor{dur: dur} })
	anchor.setDur(dur)

	active := running && rem > 0
	UseEffect(c, func() Cleanup {
		if active {
			anchor.mark(clockNow(clk))
		}
		return nil
	}, active)

	tickIv := time.Duration(0)
	if active {
		tickIv = iv
	}
	UseInterval(c, tickIv, func() {
		dt := anchor.delta(clockNow(clk), iv)
		setRem(func(prev time.Duration) time.Duration {
			if prev <= dt {
				return 0
			}
			return prev - dt
		})
	})

	resetFn := useOnce(c, func() func() {
		return func() {
			anchor.mark(clockNow(clk))
			setRem(func(time.Duration) time.Duration { return anchor.getDur() })
		}
	})
	return rem, rem <= 0, resetFn
}

// TimerProps configures a countdown [Timer] component.
type TimerProps struct {
	Duration  time.Duration
	Running   bool
	Interval  time.Duration
	Label     string
	Format    func(time.Duration) string // Optional duration formatter (defaults to mm:ss or h:mm:ss).
	Role      ColorRole
	OnTimeout func()
	Style     Style
	ID        string
}

var timerComp = Component(func(c *Ctx, p TimerProps) Node {
	th := UseTheme(c)
	rem, timedOut, _ := UseCountdown(c, p.Duration, p.Running, p.Interval)
	firedRef := UseRef(c, false)
	onTimeout := UseEffectEvent(c, func() {
		if p.OnTimeout != nil {
			p.OnTimeout()
		}
	})
	UseEffect(c, func() Cleanup {
		if timedOut && !firedRef.Current {
			firedRef.Current = true
			onTimeout()
		} else if !timedOut {
			firedRef.Current = false
		}
		return nil
	}, timedOut)

	text := formatClockDuration(rem)
	if p.Format != nil {
		text = p.Format(rem)
	}
	fg := th.accentOr(p.Role, th.Primary)
	if timedOut && p.Role == RoleDefault {
		fg = th.RoleColor(RoleDanger)
	}
	st := p.Style
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	if p.Label == "" {
		return Text(text, st.FGColor(fg).Bold().NoWrapText())
	}
	return Row(Props{ID: p.ID, Style: st},
		Text(p.Label, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()),
		Text(text, NewStyle().FGColor(fg).Bold().NoWrapText().Fixed()),
	)
})

// Timer renders a formatted countdown display backed by [UseCountdown].
func Timer(props TimerProps) *Element {
	return timerComp(props)
}

// UseStopwatch tracks elapsed time while running, ticking on the active [Clock] at interval
// (default 100ms). It returns the elapsed duration and a reset callback zeroing the stopwatch.
func UseStopwatch(c *Ctx, running bool, interval ...time.Duration) (elapsed time.Duration, reset func()) {
	iv := 100 * time.Millisecond
	if len(interval) > 0 && interval[0] > 0 {
		iv = interval[0]
	}
	clk := c.clock()
	el, setEl := UseUpdater(c, time.Duration(0))
	anchor := useOnce(c, func() *clockAnchor { return &clockAnchor{} })

	UseEffect(c, func() Cleanup {
		if running {
			anchor.mark(clockNow(clk))
		}
		return nil
	}, running)

	tickIv := time.Duration(0)
	if running {
		tickIv = iv
	}
	UseInterval(c, tickIv, func() {
		dt := anchor.delta(clockNow(clk), iv)
		setEl(func(prev time.Duration) time.Duration { return prev + dt })
	})

	resetFn := useOnce(c, func() func() {
		return func() {
			anchor.mark(clockNow(clk))
			setEl(func(time.Duration) time.Duration { return 0 })
		}
	})
	return el, resetFn
}

// StopwatchProps configures an elapsed-time [Stopwatch] component.
type StopwatchProps struct {
	Running  bool
	Interval time.Duration
	Label    string
	Format   func(time.Duration) string // Optional duration formatter (defaults to mm:ss or h:mm:ss).
	Role     ColorRole
	Style    Style
	ID       string
}

var stopwatchComp = Component(func(c *Ctx, p StopwatchProps) Node {
	th := UseTheme(c)
	elapsed, _ := UseStopwatch(c, p.Running, p.Interval)
	text := formatClockDuration(elapsed)
	if p.Format != nil {
		text = p.Format(elapsed)
	}
	fg := th.accentOr(p.Role, th.Primary)
	st := p.Style
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	if p.Label == "" {
		return Text(text, st.FGColor(fg).Bold().NoWrapText())
	}
	return Row(Props{ID: p.ID, Style: st},
		Text(p.Label, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()),
		Text(text, NewStyle().FGColor(fg).Bold().NoWrapText().Fixed()),
	)
})

// Stopwatch renders a formatted elapsed-time display backed by [UseStopwatch].
func Stopwatch(props StopwatchProps) *Element {
	return stopwatchComp(props)
}

// LoadingMatrixProps configures Neo's signature 3x3 block-wave [LoadingMatrix].
type LoadingMatrixProps struct {
	Size     int
	Label    string
	Role     ColorRole
	Interval time.Duration
	Style    Style
}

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

func (d loadingMatrixGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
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
	gridNode := graphic(loadingMatrixGraphic{Dim: dim, Phase: phase, Accent: accent}, Props{Style: NewStyle().W(dim * 2).H(dim).Fixed()})

	var lblNode Node
	if p.Label != "" {
		lblNode = Text(p.Label, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
	}

	st := p.Style
	st.FlexDirection = FlexColumn
	st.AlignItems = AlignCenter
	if st.Gap == 0 && lblNode != nil {
		st.Gap = 1
	}
	st.NoShrink = true
	return Col(Props{Style: st}, gridNode, lblNode)
})

// LoadingMatrix renders Neo's signature 3x3 diagonal block-wave morphonic loader.
func LoadingMatrix(props ...LoadingMatrixProps) *Element {
	var p LoadingMatrixProps
	if len(props) > 0 {
		p = props[0]
	}
	return loadingMatrixComp(p)
}

func suffixID(base, suffix string) string {
	if base == "" {
		return ""
	}
	return base + "-" + suffix
}
