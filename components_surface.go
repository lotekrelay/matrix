package matrix

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	controlRowFrac       = 0.92
	checkboxSidePx       = 22.0
	checkboxRadiusPx     = 4.0
	checkboxUnit         = (16.0 / 24.0 * 1.6) / (checkboxSidePx / 2)
	controlScale         = controlRowFrac / checkboxSidePx
	refLinePx            = 24.0
	switchRailPx         = 18.0
	switchKnobPx         = 14.0
	switchRailAspc       = 37.2 / 18.0
	radioSidePx          = 18.0
	radioDotFrac         = 0.5
	rangeSliderPx        = 20.0
	rangeFillFrac        = 14.0 / 20.0
	rangeKnobFrac        = 18.0 * 0.9 / 20.0
	rangeTickPx          = 4.0
	progressBarPx        = 8.0
	progressFillPx       = 6.0
	switchDefaultDepth   = 2
	rangeDefaultDepth    = 2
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
	Render          SurfaceRenderMode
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
}

func defaultThemeControls() ThemeControls {
	th := DefaultDarkTheme()
	return ThemeControls{
		Theme:           th,
		Mode:            th.Mode,
		Light:           th.Light,
		Render:          th.Render,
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
	if !tc.Theme.initialized {
		th := UseTheme(c)
		tc = defaultThemeControls()
		tc.Theme = th
		tc.Mode = th.Mode
		tc.Light = th.Light
		tc.Render = th.Render
		tc.ShadowIntensity = th.ShadowIntensity
	}
	return tc
}

// ThemeProviderProps configures a root or scoped Neo [ThemeProvider] island.
type ThemeProviderProps struct {
	InitialMode       ThemeMode
	Mode              *ThemeMode
	InitialLight      LightSource
	Light             *LightSource
	InitialRenderMode SurfaceRenderMode
	RenderMode        *SurfaceRenderMode
	ShadowIntensity   float64
	Background        Color
	Text              Color
	DisableMotion     bool
	SyncRoot          bool
	OnModeChange      func(ThemeMode)
	OnLightChange     func(LightSource)
	OnRenderChange    func(SurfaceRenderMode)
	Style             Style
	ID                string
}

type themeProviderBag struct {
	props    ThemeProviderProps
	children []Node
}

type themeModeOverrides struct {
	bg, text [2]Color
}

var themeProviderComp = Component(func(c *Ctx, bag themeProviderBag) Node {
	p := bag.props
	modeState, setModeState := UseState(c, p.InitialMode)
	lightState, setLightState := UseState(c, p.InitialLight)
	renderState, setRenderState := UseState(c, p.InitialRenderMode)
	overrides, setOverrides := UseUpdater(c, themeModeOverrides{})

	curMode := modeState
	if p.Mode != nil {
		curMode = *p.Mode
	}
	curLight := lightState
	if p.Light != nil {
		curLight = *p.Light
	}
	curRender := renderState
	if p.RenderMode != nil {
		curRender = *p.RenderMode
	}

	slot := 0
	if curMode == ModeDark {
		slot = 1
	}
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
			Light:           curLight,
			Render:          curRender,
			ShadowIntensity: p.ShadowIntensity,
			DisableMotion:   p.DisableMotion,
		})
	}, curMode, bgSeed, fgSeed, curLight, curRender, p.ShadowIntensity, p.DisableMotion)

	app := UseApp(c)
	UseEffect(c, func() Cleanup {
		if p.SyncRoot {
			app.SetTheme(th)
		}
		return nil
	}, p.SyncRoot, th)

	controls := ThemeControls{
		Theme:           th,
		Mode:            curMode,
		Light:           curLight,
		Render:          curRender,
		ShadowIntensity: th.ShadowIntensity,
		SetMode: func(m ThemeMode) {
			if m == ModeDark {
				liveSlot.Current = 1
			} else {
				liveSlot.Current = 0
			}
			if p.Mode == nil {
				setModeState(m)
			}
			if p.OnModeChange != nil {
				p.OnModeChange(m)
			}
		},
		ToggleMode: func() {
			next := curMode.Toggle()
			if next == ModeDark {
				liveSlot.Current = 1
			} else {
				liveSlot.Current = 0
			}
			if p.Mode == nil {
				setModeState(next)
			}
			if p.OnModeChange != nil {
				p.OnModeChange(next)
			}
		},
		SetLight: func(s LightSource) {
			if p.Light == nil {
				setLightState(s)
			}
			if p.OnLightChange != nil {
				p.OnLightChange(s)
			}
		},
		CycleLight: func() {
			next := curLight.Next()
			if p.Light == nil {
				setLightState(next)
			}
			if p.OnLightChange != nil {
				p.OnLightChange(next)
			}
		},
		SetRenderMode: func(rm SurfaceRenderMode) {
			if p.RenderMode == nil {
				setRenderState(rm)
			}
			if p.OnRenderChange != nil {
				p.OnRenderChange(rm)
			}
		},
		CycleRenderMode: func() {
			next := curRender.Next()
			if p.RenderMode == nil {
				setRenderState(next)
			}
			if p.OnRenderChange != nil {
				p.OnRenderChange(next)
			}
		},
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
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		st.Height = Pct(100)
	}
	if !st.BG.IsSet() {
		st.BG = th.BG
	}
	if !st.FG.IsSet() {
		st.FG = th.FG
	}

	rootBox := Box(Props{ID: p.ID, Style: st}, bag.children...)
	return ThemeControlsContext.Provider(controls, ThemeContext.Provider(th, rootBox))
})

// ThemeProvider establishes a root or scoped Neo perceptual theme context and opaque backdrop surface.
func ThemeProvider(props ThemeProviderProps, children ...Node) *Element {
	return themeProviderComp(themeProviderBag{props: props, children: children})
}

func useSkeletonPulse(c *Ctx, enabled bool) float64 {
	th := UseTheme(c)
	tick, setTick := UseUpdater(c, 0)
	iv := time.Duration(0)
	if enabled && th.Animations {
		iv = skeletonCycle / skeletonPhases
	}
	UseInterval(c, iv, func() {
		setTick(func(n int) int { return (n + 1) % skeletonPhases })
	})
	if !enabled {
		return 0
	}
	return float64(tick%skeletonPhases) / float64(skeletonPhases)
}

func useWidgetPixels(c *Ctx, th Theme) (Capabilities, bool) {
	caps := UseApp(c).Capabilities()
	_, ok := isNativePixelProto(th.Render, caps)
	return caps, ok
}

func controlDepth(elev, def int) int {
	if elev == 0 {
		return def
	}
	return absInt(CoerceElevation(elev, MinShallowElevation, MaxShallowElevation))
}

func depthTone(tone float64, depth, def int) float64 {
	if depth == def || def == 0 {
		return tone
	}
	return min(0.70, tone*float64(depth)/float64(def))
}

func controlAccent(role ColorRole, th *Theme) Color {
	if role == RoleDefault {
		return th.FG
	}
	return th.RoleColor(role)
}

func controlWell(base Color, tone float64, lightElev, depth, def int, th *Theme, src LightSource) morphLighting {
	if depth != def {
		lightElev = CoerceElevation(lightElev-(depth-def), MinElevation, -1)
	}
	return resolveMorphLighting(morphVisual{Elevation: lightElev}, Mix(base, th.ShadowDark, depthTone(tone, depth, def)), th, src)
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

type surfaceBag struct {
	props    SurfaceProps
	children []Node
}

var surfaceComp = Component(func(c *Ctx, bag surfaceBag) Node {
	p := bag.props
	th := UseTheme(c)
	_, usePixels := useWidgetPixels(c, th)
	pulsePhase := useSkeletonPulse(c, p.Skeleton)

	effElev := ResolveElevation(p.Elevation, p.Hover, p.Active, p.Hovered, p.IsActive)
	pressed := p.Pressed || (p.IsActive && effElev < 0 && p.Elevation >= 0)

	tweenRef := UseRef(c, surfaceTween{})
	tick, bumpTick := UseUpdater(c, 0)
	target := SurfaceTweenFrom{
		Set:       true,
		Elevation: effElev,
		Pressed:   pressed,
		Hovered:   p.Hovered,
		Focused:   p.Focused,
		Active:    p.IsActive,
	}
	tweenFrom, tweenT, running := tweenRef.Current.advance(target, tick, th.Animations && usePixels && !p.Skeleton)

	iv := time.Duration(0)
	if running {
		iv = surfaceTweenInterval
	}
	UseInterval(c, iv, func() {
		bumpTick(func(n int) int { return n + 1 })
	})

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
	if p.Rounded != RadiusMD {
		st.SurfaceRadius = p.Rounded
	}
	if p.Role != RoleDefault {
		st.SurfaceRole = p.Role
	}
	st.SurfaceHovered = p.Hovered
	st.SurfaceFocused = p.Focused
	st.SurfaceActive = p.IsActive
	st.SurfaceSkeleton = p.Skeleton
	st.SurfacePulsePhase = pulsePhase
	if p.Wave > 0 {
		st.SurfaceWave = p.Wave
		st.SurfaceWaveElev = p.Elevation
		st.SurfaceWaveCoalesce = p.WaveCoalesce
	}
	st.SurfaceTween = tweenFrom
	st.SurfaceTweenT = tweenT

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
	}, bag.children...)
})

// Surface renders a declarative Neo morphonic container with cubic-bezier elevation & lighting transitions.
func Surface(props SurfaceProps, children ...Node) *Element {
	return surfaceComp(surfaceBag{props: props, children: children})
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

type cardBag struct {
	props    CardProps
	children []Node
}

var cardComp = Component(func(c *Ctx, bag cardBag) Node {
	p := bag.props
	th := UseTheme(c)

	elev := p.Elevation
	if elev == 0 && !p.Flat {
		elev = 2
	}

	var headerRow Node
	if p.Header != nil || p.Title != "" || p.Closable {
		var left Node
		if p.Header != nil {
			left = p.Header
		} else {
			titleFG := th.FG
			if p.Role != RoleDefault {
				titleFG = th.RoleColor(p.Role)
			}
			tNode := Text(p.Title, NewStyle().FGColor(titleFG).Bold().Truncate())
			if p.Subtitle != "" {
				left = Col(Props{Style: NewStyle().Fixed()},
					tNode,
					Text(p.Subtitle, NewStyle().FGColor(th.FGSecondary).Truncate()),
				)
			} else {
				left = tNode
			}
		}

		var closeBtn Node
		if p.Closable {
			closeBtn = CloseButton(CloseButtonProps{
				ID:      suffixID(p.ID, "close"),
				OnClick: p.OnClose,
			})
		}

		headerRow = Row(Props{
			Style: NewStyle().WPct(100).Justify(JustifySpaceBetween).Align(AlignCenter).GapAll(1).Fixed(),
		}, left, closeBtn)
	}

	var footerRow Node
	if p.Footer != nil || p.Action != nil {
		footerRow = Row(Props{
			Style: NewStyle().WPct(100).Justify(JustifySpaceBetween).Align(AlignCenter).GapAll(1).Fixed(),
		}, p.Footer, p.Action)
	}

	st := p.Style
	st.FlexDirection = FlexColumn
	if st.Padding == (Edges{}) {
		st.Padding = PadXY(2, 1)
	}
	if st.Gap == 0 && (headerRow != nil || footerRow != nil) {
		st.Gap = 1
	}

	body := Col(Props{Style: NewStyle().Grow(1).GapAll(max(0, p.Style.Gap))}, bag.children...)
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
	return cardComp(cardBag{props: props, children: children})
}

// DividerProps configures a tactile morphonic groove [Divider].
type DividerProps struct {
	Label     string
	Vertical  bool
	Elevation int
	Glass     bool
	Style     Style
}

type dividerPixelData struct {
	Elev     int
	Vertical bool
	Glass    bool
	Theme    Theme
	PhysCW   int
	PhysCH   int
}

func drawDividerPixels(fb *Framebuffer, d dividerPixelData) {
	th := &d.Theme
	ml := resolveMorphLighting(morphVisual{Elevation: d.Elev, Glass: d.Glass}, th.BG, th, th.Light)
	depth := float64(absInt(d.Elev)) / float64(MaxElevation)
	darkOK := Mix(th.BG, ml.darkPeak, 0.55+0.40*depth)
	litOK := Mix(th.BG, ml.lightPeak, 0.55+0.40*depth)
	if d.Elev == 0 {
		darkOK = th.Border.BlendOver(th.BG)
		litOK = th.BG
	} else if d.Elev > 0 {
		darkOK, litOK = litOK, darkOK
	}
	if d.Glass {
		darkOK = th.GlassBorder.BlendOver(th.BG)
		litOK = th.BG
	}

	canvas := okRGB(th.BG)
	physW := float64(fb.Width)
	physH := float64(fb.Height)

	if d.Vertical {
		leftOK, rightOK := darkOK, litOK
		if ml.lx > 0 {
			leftOK, rightOK = rightOK, leftOK
		}
		lC, rC := okRGB(leftOK), okRGB(rightOK)
		cx := physW * 0.5
		halfW := max(1.2, float64(d.PhysCW)*0.16)
		shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
			ey := min(fy, physH-fy)
			taper := clamp01(ey / max(2.0, float64(d.PhysCH)*0.3))
			dx := fx - cx
			wL := math.Exp(-((dx + halfW*0.55) * (dx + halfW*0.55)) / (halfW * halfW * 0.7))
			wR := math.Exp(-((dx - halfW*0.65) * (dx - halfW*0.65)) / (halfW * halfW * 0.8))
			out := mixRGB(mixRGB(canvas, lC, wL*taper), rC, wR*taper*0.85)
			return out[0], out[1], out[2]
		})
		return
	}

	topOK, botOK := darkOK, litOK
	if ml.ly > 0 {
		topOK, botOK = botOK, topOK
	}
	tC, bC := okRGB(topOK), okRGB(botOK)
	cy := physH * 0.5
	halfH := max(1.5, float64(d.PhysCH)*0.12)
	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
		ex := min(fx, physW-fx)
		taper := clamp01(ex / max(2.0, float64(d.PhysCW)*0.4))
		dy := fy - cy
		wTop := math.Exp(-((dy + halfH*0.55) * (dy + halfH*0.55)) / (halfH * halfH * 0.7))
		wBot := math.Exp(-((dy - halfH*0.65) * (dy - halfH*0.65)) / (halfH * halfH * 0.8))
		out := mixRGB(mixRGB(canvas, tC, wTop*taper), bC, wBot*taper*0.85)
		return out[0], out[1], out[2]
	})
}

var dividerComp = Component(func(c *Ctx, p DividerProps) Node {
	th := UseTheme(c)
	caps, usePixels := useWidgetPixels(c, th)
	elev := p.Elevation
	if elev == 0 {
		elev = -2
	}

	measureRef, rect := UseMeasure(c)
	ml := resolveMorphLighting(morphVisual{Elevation: elev, Glass: p.Glass}, th.BG, &th, th.Light)
	depth := float64(absInt(elev)) / float64(MaxElevation)
	grooveFG := Mix(th.BG, ml.darkPeak, 0.68+0.32*depth)
	if elev > 0 {
		grooveFG = Mix(th.BG, ml.lightPeak, 0.55+0.40*depth)
	} else if p.Glass {
		grooveFG = th.GlassBorder.BlendOver(th.BG)
	}

	if p.Vertical {
		st := p.Style
		st.Width = Cells(1)
		if st.Height.IsAuto() {
			st.Height = Pct(100)
		}
		st.NoShrink = true
		if usePixels {
			physCW, physCH := physicalCellPixels(caps)
			return Pixels(dividerPixelData{
				Elev: elev, Vertical: true, Glass: p.Glass, Theme: th, PhysCW: physCW, PhysCH: physCH,
			}, Props{Style: st}, drawDividerPixels)
		}
		h := max(1, rect.H)
		lines := make([]Node, h)
		for i := range h {
			ch := "│"
			if h >= 3 {
				if i == 0 {
					ch = "╷"
				} else if i == h-1 {
					ch = "╵"
				}
			}
			lines[i] = Text(ch, NewStyle().FGColor(grooveFG).NoWrapText()).Key(fmt.Sprintf("v-%d", i))
		}
		return Col(Props{Ref: measureRef, Style: st}, lines...)
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.Height = Cells(1)
	st.NoShrink = true

	if usePixels && p.Label == "" {
		physCW, physCH := physicalCellPixels(caps)
		return Pixels(dividerPixelData{
			Elev: elev, Vertical: false, Glass: p.Glass, Theme: th, PhysCW: physCW, PhysCH: physCH,
		}, Props{Style: st}, drawDividerPixels)
	}
	if usePixels && p.Label != "" {
		physCW, physCH := physicalCellPixels(caps)
		segData := dividerPixelData{Elev: elev, Glass: p.Glass, Theme: th, PhysCW: physCW, PhysCH: physCH}
		st.FlexDirection = FlexRow
		st.AlignItems = AlignCenter
		st.Gap = 1
		return Row(Props{Style: st},
			Pixels(segData, Props{Style: NewStyle().Grow(1).H(1)}, drawDividerPixels),
			Text(p.Label, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()),
			Pixels(segData, Props{Style: NewStyle().Grow(1).H(1)}, drawDividerPixels),
		)
	}

	w := max(4, rect.W)
	makeSeg := func(n int) string {
		if n <= 0 {
			return ""
		}
		if n == 1 {
			return "─"
		}
		if n == 2 {
			return "╶╴"
		}
		return "╶" + strings.Repeat("─", n-2) + "╴"
	}
	if p.Label == "" {
		return Box(Props{Ref: measureRef, Style: st},
			Text(makeSeg(w), NewStyle().FGColor(grooveFG).NoWrapText()),
		)
	}
	lbl := " " + p.Label + " "
	lw := StringWidth(lbl)
	leftW := max(1, (w-lw)/2)
	rightW := max(1, w-lw-leftW)
	return Box(Props{Ref: measureRef, Style: st},
		RichText(Props{Style: NewStyle().NoWrapText()},
			S(makeSeg(leftW), NewStyle().FGColor(grooveFG)),
			S(lbl, NewStyle().FGColor(th.FGSecondary)),
			S(makeSeg(rightW), NewStyle().FGColor(grooveFG)),
		),
	)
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

type progressPixelData struct {
	Frac    float64
	BufFrac float64
	Indet   bool
	Phase   int
	Elev    int
	Fill    Color
	BufCol  Color
	Theme   Theme
	PhysCW  int
	PhysCH  int
}

func drawProgressPixels(fb *Framebuffer, d progressPixelData) {
	th := &d.Theme
	elev := d.Elev
	if elev == 0 {
		elev = -progressDefaultDepth
	}
	raised := elev > 0
	phase := float64(d.Phase) / float64(progressIndetPhases)
	segs := progressSegments(d.Frac, d.BufFrac, d.Indet, phase)

	var ml morphLighting
	if raised {
		ml = resolveMorphLighting(morphVisual{Elevation: elev}, th.BG, th, th.Light)
	} else {
		ml = controlWell(th.BG, 0.28, -3, -elev, progressDefaultDepth, th, th.Light)
	}
	canvas := okRGB(th.BG)
	body := okRGB(ml.bodyOK)
	lit := okRGB(ml.lightPeak)
	dark := okRGB(ml.darkPeak)
	fill := okRGB(d.Fill)
	fillLit := okRGB(d.Fill.DeltaL(0.10))
	bufC := okRGB(d.BufCol)

	physW := float64(fb.Width)
	physH := float64(fb.Height)
	thick := max(4.0, physH*progressBarPx/refLinePx)
	inner := max(2.0, thick*progressFillPx/progressBarPx)
	cx, cy := physW*0.5, physH*0.5
	var raiseOff, raiseSigma float64
	if raised {
		raiseOff = max(0.6, thick*0.5*0.12*float64(elev))
		raiseSigma = max(0.8, thick*0.5*0.16*float64(elev))
	}
	hx := max(thick*0.5, physW*0.5-0.5-raiseOff-2*raiseSigma)
	hy := thick * 0.5
	rad := thick * 0.5
	sigma := max(0.8, thick*0.30)
	offX := ml.lx * max(0.6, thick*0.16)
	offY := ml.ly * max(0.6, thick*0.16)
	ir := inner * 0.5
	axisLo, axisLen := (cx-hx)+(thick-inner)*0.5, 2*hx-(thick-inner)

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
				v := clamp01((fy - (cy - ir)) / max(1, 2*ir))
				c = mixRGB(fillLit, fill, 0.35+0.65*v)
			}
			in = mixRGB(in, c, sc)
		}
		return in
	}

	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
		dist := sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)
		cov := clamp01(0.5 - dist)
		if raised {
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
		}
		if cov <= 0 {
			return canvas[0], canvas[1], canvas[2]
		}
		in := insetWell(sdRoundedBox(fx+offX, fy+offY, cx, cy, hx, hy, rad), sdRoundedBox(fx-offX, fy-offY, cx, cy, hx, hy, rad), sigma, body, dark, lit, 0.72, 0.68)
		out := mixRGB(canvas, drawBars(in, fx, fy), cov)
		return out[0], out[1], out[2]
	})
}

var progressComp = Component(func(c *Ctx, p ProgressProps) Node {
	th := UseTheme(c)
	caps, usePixels := useWidgetPixels(c, th)
	measureRef, rect := UseMeasure(c)

	minV, maxV := p.Min, p.Max
	if maxV <= minV {
		minV, maxV = 0, 1
	}
	frac := clamp01((p.Value - minV) / (maxV - minV))
	bufFrac := clamp01((p.Buffer - minV) / (maxV - minV))

	tick, bumpTick := UseUpdater(c, 0)
	iv := time.Duration(0)
	if p.Indeterminate && th.Animations {
		iv = 50 * time.Millisecond
	}
	UseInterval(c, iv, func() {
		bumpTick(func(n int) int { return (n + 1) % progressIndetPhases })
	})

	fillCol := th.Primary
	if p.Role != RoleDefault {
		fillCol = th.RoleColor(p.Role)
	}
	bufCol := Mix(th.BG, fillCol, 0.30)
	elev := p.Elevation
	if elev == 0 {
		elev = -progressDefaultDepth
	}

	var trackNode Node
	if usePixels {
		physCW, physCH := physicalCellPixels(caps)
		q := 400.0
		snapped := math.Round(frac*q) / q
		snappedBuf := math.Round(bufFrac*q) / q
		trackNode = Pixels(progressPixelData{
			Frac: snapped, BufFrac: snappedBuf, Indet: p.Indeterminate,
			Phase: tick % progressIndetPhases, Elev: elev,
			Fill: fillCol, BufCol: bufCol, Theme: th, PhysCW: physCW, PhysCH: physCH,
		}, Props{Style: NewStyle().Grow(1).H(1)}, drawProgressPixels)
	} else {
		w := max(4, rect.W)
		var trackOK Color
		if elev > 0 {
			trackOK = Mix(th.BG, th.ShadowLight, depthTone(0.30, elev, progressDefaultDepth))
		} else {
			trackOK = Mix(th.BG, th.ShadowDark, depthTone(0.30, -elev, progressDefaultDepth))
		}
		phase := float64(tick%progressIndetPhases) / float64(progressIndetPhases)
		segs := progressSegments(frac, bufFrac, p.Indeterminate, phase)
		cellColor := func(u0, u1 float64) Color {
			col := trackOK
			span := max(1e-6, u1-u0)
			for _, s := range segs {
				ov := min(u1, s.hi) - max(u0, s.lo)
				if ov <= 0 {
					continue
				}
				sc := fillCol
				if s.buffer {
					sc = bufCol
				}
				col = Mix(col, sc, clamp01(ov/span))
			}
			return col
		}
		eighths := [7]string{"▏", "▎", "▍", "▌", "▋", "▊", "▉"}
		spans := make([]Span, 0, w)
		for i := range w {
			u0 := float64(i) / float64(w)
			u1 := float64(i+1) / float64(w)
			if w >= 3 && i == 0 {
				spans = append(spans, S("\ue0b6", NewStyle().FGColor(cellColor(u0, u1)).BGColor(th.BG)))
				continue
			}
			if w >= 3 && i == w-1 {
				spans = append(spans, S("\ue0b4", NewStyle().FGColor(cellColor(u0, u1)).BGColor(th.BG)))
				continue
			}
			edge, hasEdge := 0.0, false
			for _, s := range segs {
				for _, e := range [2]float64{s.lo, s.hi} {
					if e > u0+1e-6 && e < u1-1e-6 && e > 0 && e < 1 {
						edge, hasEdge = e, true
					}
				}
			}
			if !hasEdge {
				cc := cellColor(u0, u1)
				spans = append(spans, S(" ", NewStyle().FGColor(cc).BGColor(cc)))
				continue
			}
			leftC := cellColor(u0, edge)
			rightC := cellColor(edge, u1)
			e := int(math.Round(((edge - u0) / max(1e-6, u1-u0)) * 8))
			switch {
			case e <= 0:
				spans = append(spans, S(" ", NewStyle().FGColor(rightC).BGColor(rightC)))
			case e >= 8:
				spans = append(spans, S(" ", NewStyle().FGColor(leftC).BGColor(leftC)))
			default:
				spans = append(spans, S(eighths[e-1], NewStyle().FGColor(leftC).BGColor(rightC)))
			}
		}
		trackNode = Box(Props{Ref: measureRef, Style: NewStyle().Grow(1).H(1)},
			RichText(Props{Style: NewStyle().NoWrapText()}, spans...),
		)
	}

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
		beforeNode = Text(p.Label, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
	}
	if p.ShowPercent && !p.Indeterminate {
		afterNode = Text(fmt.Sprintf("%3d%%", int(math.Round(frac*100))), NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	st.Gap = 1
	st.NoShrink = true
	return Row(Props{ID: p.ID, Style: st}, winNode, beforeNode, trackNode, afterNode)
})

// Progress renders a Neo morphonic progress bar with sub-pixel/eighth-block precision and optional OSC 9;4 sync.
func Progress(props ProgressProps) *Element {
	return progressComp(props)
}

var spinnerFrames = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// SpinnerProps configures an animated [Spinner].
type SpinnerProps struct {
	Label    string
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
	if !th.Animations {
		iv = 0
	}
	tick, bump := UseUpdater(c, 0)
	UseInterval(c, iv, func() {
		bump(func(n int) int { return (n + 1) % len(spinnerFrames) })
	})

	fg := th.Primary
	if p.Role != RoleDefault {
		fg = th.RoleColor(p.Role)
	}
	glyph := spinnerFrames[tick%len(spinnerFrames)]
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

// Spinner renders an animated Braille spinner with optional status label.
func Spinner(props ...SpinnerProps) *Element {
	var p SpinnerProps
	if len(props) > 0 {
		p = props[0]
	}
	return spinnerComp(p)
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

type loadingMatrixPixelData struct {
	Dim    int
	Phase  int
	Accent Color
	Theme  Theme
	PhysCW int
	PhysCH int
}

func drawLoadingMatrixPixels(fb *Framebuffer, d loadingMatrixPixelData) {
	th := &d.Theme
	ml := resolveMorphLighting(morphVisual{Elevation: 1}, th.BG, th, th.Light)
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

	shadeFramebuffer(fb, physW, physH, func(fx, fy float64) (float64, float64, float64) {
		col := canvas
		for tr := range dim {
			tcy := (float64(tr) + 0.5) * tileH
			if math.Abs(fy-tcy) > tileH*0.75 {
				continue
			}
			for tc := range dim {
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
					nx := (fx - tcx) / max(1, s)
					ny := (fy - tcy) / max(1, s)
					spec := clamp01(0.5 - 0.5*(nx*ml.lx+ny*ml.ly))
					col = mixRGB(col, mixRGB(base, lit, 0.10*spec), cov)
				}
			}
		}
		return col[0], col[1], col[2]
	})
}

var loadingMatrixComp = Component(func(c *Ctx, p LoadingMatrixProps) Node {
	th := UseTheme(c)
	caps, usePixels := useWidgetPixels(c, th)
	dim := p.Size
	if dim <= 0 {
		dim = 3
	}
	iv := p.Interval
	if iv <= 0 {
		iv = 1200 * time.Millisecond / loadingMatrixPhases
	}
	if !th.Animations {
		iv = 0
	}
	tick, bump := UseUpdater(c, 0)
	UseInterval(c, iv, func() {
		bump(func(n int) int { return (n + 1) % loadingMatrixPhases })
	})

	phase := tick % loadingMatrixPhases
	accent := controlAccent(p.Role, &th)
	var gridNode Node
	if usePixels {
		physCW, physCH := physicalCellPixels(caps)
		gridNode = Pixels(loadingMatrixPixelData{
			Dim: dim, Phase: phase, Accent: accent, Theme: th, PhysCW: physCW, PhysCH: physCH,
		}, Props{Style: NewStyle().W(dim * 2).H(dim).Fixed()}, drawLoadingMatrixPixels)
	} else {
		diag := func(r, col int) (int, int) {
			if dim <= 3 {
				return r, col
			}
			return r * 2 / (dim - 1), col * 2 / (dim - 1)
		}
		rows := make([]Node, dim)
		for r := range dim {
			var sb strings.Builder
			for col := range dim {
				if col > 0 {
					sb.WriteByte(' ')
				}
				dr, dc := diag(r, col)
				s := loadingMatrixScale(phase, dr, dc)
				switch {
				case s < 0.45:
					sb.WriteRune('·')
				case s < 0.75:
					sb.WriteRune('▪')
				default:
					sb.WriteRune('■')
				}
			}
			rows[r] = Text(sb.String(), NewStyle().FGColor(accent).NoWrapText()).Key(fmt.Sprintf("lm-%d", r))
		}
		gridNode = Col(Props{Style: NewStyle().W(dim*2 - 1).H(dim).Fixed()}, rows...)
	}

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
