package matrix

import (
	"math"
	"time"
)

const maxSegmentedItems = 8

// SegmentedItem describes one interactive segment inside a [SegmentedBar] or [Gauge] action strip.
type SegmentedItem struct {
	ID       string
	Icon     IconName
	Label    string
	Role     ColorRole
	Muted    bool
	Active   bool
	Disabled bool
	// Weight sets the relative horizontal proportion of this segment (default 1.0).
	Weight  float64
	OnClick func()
}

type segState struct {
	Hovered bool
	Focused bool
	Pressed bool
}

type segDrawSlot struct {
	Icon     IconName
	Role     ColorRole
	Muted    bool
	Active   bool
	Disabled bool
	Hovered  bool
	Focused  bool
	Pressed  bool
	Weight   float64
}

func resolveSegWeights(slots *[maxSegmentedItems]segDrawSlot, count int) (total float64, bounds [maxSegmentedItems + 1]float64) {
	for i := range count {
		w := slots[i].Weight
		if w <= 0 {
			w = 1.0
		}
		total += w
	}
	if total <= 0 {
		total = 1.0
	}
	acc := 0.0
	for i := range count {
		bounds[i] = acc / total
		w := slots[i].Weight
		if w <= 0 {
			w = 1.0
		}
		acc += w
	}
	bounds[count] = 1.0
	return total, bounds
}

// SegmentedBarProps configures a hairline-separated unified [SegmentedBar] dock.
type SegmentedBarProps struct {
	Items   []SegmentedItem
	Rounded Radius
	Shadow  bool
	Style   Style
	ID      string
}

var segmentedBarComp = Component(func(c *Ctx, p SegmentedBarProps) Node {
	th := UseTheme(c)
	app := UseApp(c)
	services := c.services()
	baseID := UseID(c)
	if p.ID != "" {
		baseID = p.ID
	}

	n := min(len(p.Items), maxSegmentedItems)
	states, setStates := UseUpdater(c, [maxSegmentedItems]segState{})
	_, bumpFocus := UseUpdater(c, 0)
	UseLayoutEffect(c, func() Cleanup {
		if services == nil {
			return nil
		}
		return services.subscribeFocus(func(string) {
			bumpFocus(func(v int) int { return v + 1 })
		})
	}, OnMount)
	flashStops := UseRef(c, [maxSegmentedItems]Cleanup{})
	UseEffect(c, func() Cleanup {
		return func() {
			for i := range flashStops.Current {
				if flashStops.Current[i] != nil {
					flashStops.Current[i]()
				}
			}
		}
	}, OnMount)

	activeFocusID := ""
	focusVisible := false
	if services != nil {
		activeFocusID = services.ActiveFocusID()
		focusVisible = services.FocusVisible()
	}

	var slots [maxSegmentedItems]segDrawSlot
	for i := range n {
		it := p.Items[i]
		sid := it.ID
		if sid == "" {
			sid = suffixID(baseID, string(rune('0'+i)))
		}
		w := it.Weight
		if w <= 0 {
			w = 1.0
		}
		st := states[i]
		slots[i] = segDrawSlot{
			Icon:     it.Icon,
			Role:     it.Role,
			Muted:    it.Muted,
			Active:   it.Active,
			Disabled: it.Disabled,
			Hovered:  st.Hovered && !it.Disabled,
			Focused:  focusVisible && activeFocusID == sid && !it.Disabled,
			Pressed:  st.Pressed && !it.Disabled,
			Weight:   w,
		}
	}

	rad := p.Rounded
	if rad == RadiusMD {
		rad = RadiusPill
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Cells(max(12, n*7+2))
	}
	if st.Height.IsAuto() {
		if p.Shadow {
			st.Height = Cells(3)
		} else {
			st.Height = Cells(2)
		}
	}
	st.NoShrink = true

	hitZones := make([]Node, 0, n)
	for i := range n {
		idx := i
		it := p.Items[idx]
		segID := it.ID
		if segID == "" {
			segID = suffixID(baseID, string(rune('0'+idx)))
		}
		weight := it.Weight
		if weight <= 0 {
			weight = 1.0
		}
		trigger := func() {
			if it.Disabled {
				return
			}
			if flashStops.Current[idx] != nil {
				flashStops.Current[idx]()
			}
			setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
				cur[idx].Pressed = true
				return cur
			})
			if clk := app.Clock(); clk != nil && th.Animations {
				flashStops.Current[idx] = clk.AfterFunc(120*time.Millisecond, func() {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Pressed = false
						return cur
					})
				})
			} else {
				setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
					cur[idx].Pressed = false
					return cur
				})
			}
			if it.OnClick != nil {
				it.OnClick()
			}
		}

		hitStyle := NewStyle().Grow(weight).HPct(100)
		if !it.Disabled {
			hitStyle.MouseShape = MouseShapePointer
		}
		hitZones = append(hitZones, Box(Props{
			ID:        segID,
			Focusable: !it.Disabled,
			Style:     hitStyle,
			OnMouseEnter: func(*MouseEvent) {
				if !it.Disabled {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Hovered = true
						return cur
					})
				}
			},
			OnMouseLeave: func(*MouseEvent) {
				setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
					cur[idx].Hovered = false
					cur[idx].Pressed = false
					return cur
				})
			},
			OnMouseDown: func(ev *MouseEvent) {
				if ev.Button == MouseLeft && !it.Disabled {
					ev.StopPropagation()
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Pressed = true
						return cur
					})
				}
			},
			OnMouseUp: func(ev *MouseEvent) {
				if ev.Button == MouseLeft {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Pressed = false
						return cur
					})
				}
			},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				trigger()
			},
			OnFocus: func(*FocusEvent) {
				setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
					cur[idx].Focused = true
					return cur
				})
			},
			OnBlur: func(*FocusEvent) {
				setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
					cur[idx].Focused = false
					cur[idx].Pressed = false
					return cur
				})
			},
			OnKeyDown: func(ev *KeyEvent) {
				if ev.Key == KeyEnter || ev.Key == KeySpace {
					ev.StopPropagation()
					ev.PreventDefault()
					trigger()
				}
			},
		}))
	}

	padX := 0
	if p.Shadow {
		padX = 1
	}
	overlay := Row(Props{
		Style: NewStyle().Absolute().LeftOffset(padX).RightOffset(padX).TopOffset(0).BottomOffset(0),
	}, hitZones...)

	art := graphic(segmentedBarGraphic{
		Count:    n,
		Slots:    slots,
		Rounded:  rad,
		Shadow:   p.Shadow,
		CustomBG: st.BG,
	}, Props{Style: NewStyle().WPct(100).HPct(100)})

	// Remove BG from wrapper Box so the graphic controls straight-alpha transparency outside the pill.
	wrapperStyle := st
	wrapperStyle.BG = NoColor
	return Box(Props{ID: p.ID, Style: wrapperStyle}, art, overlay)
})

// SegmentedBar renders a unified capsule or bar of hairline-separated interactive action segments.
func SegmentedBar(props SegmentedBarProps) *Element {
	return segmentedBarComp(props)
}

type segmentedBarGraphic struct {
	Count    int
	Slots    [maxSegmentedItems]segDrawSlot
	Rounded  Radius
	Shadow   bool
	CustomBG Color
}

func segmentedSurfaceBG(custom Color, th *Theme) Color {
	if custom.IsSet() {
		return custom
	}
	if th.Mode == ModeDark {
		return Mix(th.BG, NeoWhite, 0.055)
	}
	return NeoWhite
}

func (g segmentedBarGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	if fb == nil || g.Count <= 0 {
		return
	}
	isDark := th.Mode == ModeDark
	alphaOut := caps.KittyGraphics || caps.ITerm2Graphics
	canvas := okRGB(th.BG)
	surfCol := segmentedSurfaceBG(g.CustomBG, th)
	surf := okRGB(surfCol)
	rimCol := NeoWhite
	rimA := 0.075
	divA := 0.075
	shdCol := okRGB(NeoBlack)
	shdAlpha := 0.28
	if !isDark {
		rimCol = Hex("#0F172A")
		rimA = 0.085
		divA = 0.08
		shdCol = okRGB(Hex("#0F172A"))
		shdAlpha = 0.095
	}
	rim := okRGB(rimCol)
	prim := okRGB(th.Primary)

	physW, physH := float64(fb.Width), float64(fb.Height)
	padX, padY := 2.0, 2.0
	cyOff := 0.0
	if g.Shadow && physW >= 60 && physH >= 48 {
		padX = 8.0
		padY = 11.0 // 220x60 -> 204x38 exact pill with generous bottom shadow room
		cyOff = -2.0
	}
	bw := max(8.0, physW-2*padX)
	bh := max(8.0, physH-2*padY)
	cx, cy := physW*0.5, physH*0.5+cyOff
	hx, hy := bw*0.5, bh*0.5
	rad := radiusPixels(g.Rounded, min(bw, bh), max(16.0, bh*0.55))
	if g.Rounded == RadiusPill {
		rad = min(hx, hy)
	}
	x0, y0 := cx-hx, cy-hy

	_, bounds := resolveSegWeights(&g.Slots, g.Count)
	var segX [maxSegmentedItems + 1]float64
	for i := 0; i <= g.Count; i++ {
		segX[i] = x0 + bounds[i]*bw
	}

	var slotInks [maxSegmentedItems]rgbF
	var slotAccs [maxSegmentedItems]rgbF
	for i := range g.Count {
		s := g.Slots[i]
		acc := th.Primary
		if s.Role != RoleDefault {
			acc = th.RoleColor(s.Role)
		}
		slotAccs[i] = okRGB(acc)
		var ink Color
		switch {
		case s.Disabled:
			ink = th.FGDisabled.BlendOver(surfCol)
		case s.Role != RoleDefault:
			ink = acc
		case s.Muted && !s.Hovered && !s.Focused && !s.Pressed:
			ink = Mix(th.FG, th.BG, 0.48)
		default:
			ink = th.FG
		}
		slotInks[i] = okRGB(ink)
	}

	pix := fb.Pix
	w, h := fb.Width, fb.Height
	for y := range h {
		fy := float64(y) + 0.5
		rowOff := y * w * 4
		for x := range w {
			fx := float64(x) + 0.5
			var pr, pg, pb float64
			pt := 1.0
			blend := func(c rgbF, a float64) {
				if a <= 0 {
					return
				}
				a = clamp01(a)
				k := 1.0 - a
				pr = pr*k + c[0]*a
				pg = pg*k + c[1]*a
				pb = pb*k + c[2]*a
				pt *= k
			}

			d := sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)
			cov := clamp01(0.5 - d)

			// Smooth ambient elevation shadow beneath the dock.
			if cov < 1.0 && g.Shadow {
				ex := min(fx, physW-fx) - 0.5
				ey := min(fy, physH-fy) - 0.5
				if ex > 0 && ey > 0 {
					guard := smoothstep01(0, 2.5, ex) * smoothstep01(0, 2.5, ey)
					dShd := sdRoundedBox(fx, fy-3.0, cx, cy, hx-0.5, hy-0.5, max(1, rad-0.5))
					if sw := gaussianShadowWeight(dShd, 3.6) * shdAlpha * guard; sw > 0.004 {
						blend(shdCol, sw)
					}
				}
			}

			if cov > 0 {
				// Base pill body.
				blend(surf, cov)

				// Identify active segment slice for fx.
				segIdx := g.Count - 1
				for i := range g.Count {
					if fx < segX[i+1] {
						segIdx = i
						break
					}
				}
				s := g.Slots[segIdx]

				// Per-segment hover / active / focus / pressed surface tint (clipped by pill SDF!).
				switch {
				case s.Pressed:
					if s.Role != RoleDefault {
						blend(slotAccs[segIdx], cov*0.28)
					} else if isDark {
						blend(okRGB(NeoWhite), cov*0.18)
					} else {
						blend(rim, cov*0.14)
					}
					if fy-y0 < 6.0 {
						insetA := clamp01(1.0-(fy-y0)/6.0) * 0.26
						if !isDark {
							insetA *= 0.5
						}
						blend(shdCol, cov*insetA)
					}
				case s.Focused:
					blend(slotAccs[segIdx], cov*0.12)
				case s.Hovered || s.Active:
					if s.Role != RoleDefault {
						blend(slotAccs[segIdx], cov*0.10)
					} else if isDark {
						blend(okRGB(NeoWhite), cov*0.065)
					} else {
						blend(rim, cov*0.048)
					}
				}

				// Full-height 1px vertical hairline dividers touching top & bottom edges.
				for i := 1; i < g.Count; i++ {
					dx := math.Abs(fx - segX[i])
					if dx < 1.0 {
						blend(rim, cov*clamp01(1.0-dx)*divA)
					}
				}

				// Crisp 1px outer border rim.
				rimBand := clamp01(0.5-d) - clamp01(0.5-(d+1.0))
				if rimBand > 0 {
					blend(rim, rimBand*rimA)
				}

				// Per-segment keyboard focus ring tracing ONLY the focused segment's edges.
				if s.Focused {
					segLeft := segX[segIdx]
					segRight := segX[segIdx+1]
					inEdge := false
					edgeCov := 0.0
					if segIdx > 0 && fx-segLeft < 1.8 {
						inEdge = true
						edgeCov = max(edgeCov, clamp01(1.8-(fx-segLeft)))
					}
					if segIdx < g.Count-1 && segRight-fx < 1.8 {
						inEdge = true
						edgeCov = max(edgeCov, clamp01(1.8-(segRight-fx)))
					}
					if d > -1.8 {
						inEdge = true
						edgeCov = max(edgeCov, clamp01(0.5-d)-clamp01(0.5-(d+1.6)))
					}
					if inEdge && edgeCov > 0 {
						rc := prim
						if s.Role != RoleDefault {
							rc = slotAccs[segIdx]
						}
						blend(rc, cov*edgeCov*0.88)
					}
				}

				// Centered vector icon inside this segment.
				if s.Icon != IconNone {
					scx := (segX[segIdx] + segX[segIdx+1]) * 0.5
					scy := y0 + bh*0.5
					iconSz := 14.0
					if s.Icon == IconPlus || s.Icon == IconMinus {
						iconSz = 14.5
					}
					if s.Pressed {
						iconSz *= 0.86
					}
					bold := s.Role != RoleDefault || s.Active
					if ic := evalIconCoverage(s.Icon, fx, fy, scx, scy, iconSz, bold); ic > 0 {
						blend(slotInks[segIdx], cov*ic)
					}
				}
			}

			off := rowOff + x*4
			pix[off+0], pix[off+1], pix[off+2], pix[off+3] = resolveMorphRGBA(pr, pg, pb, pt, alphaOut, canvas)
		}
	}
}

func (g segmentedBarGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	if buf == nil || r.Empty() || g.Count <= 0 {
		return
	}
	clip := buf.Clip()
	isDark := th.Mode == ModeDark
	surfCol := segmentedSurfaceBG(g.CustomBG, th)
	divCol := Mix(surfCol, th.FG, 0.16)
	outerAt := func(x, y int) Color {
		if c := buf.At(x, y).BG; c.IsSet() && !c.IsDefault() {
			return c
		}
		return th.BG
	}

	x0 := r.X
	w := r.W
	if g.Shadow && r.W >= 8 {
		x0 = r.X + 1
		w = r.W - 2
	}
	x1 := x0 + w - 1
	_, bounds := resolveSegWeights(&g.Slots, g.Count)
	var colBounds [maxSegmentedItems + 1]int
	for i := 0; i <= g.Count; i++ {
		colBounds[i] = x0 + int(math.Round(bounds[i]*float64(w)))
	}
	colBounds[0] = x0
	colBounds[g.Count] = x0 + w

	segBG := func(i int) Color {
		s := g.Slots[i]
		acc := th.Primary
		if s.Role != RoleDefault {
			acc = th.RoleColor(s.Role)
		}
		switch {
		case s.Pressed:
			if s.Role != RoleDefault {
				return Mix(surfCol, acc, 0.36)
			}
			if isDark {
				return Mix(surfCol, NeoWhite, 0.22)
			}
			return Mix(surfCol, NeoBlack, 0.16)
		case s.Focused:
			return Mix(surfCol, acc, 0.22)
		case s.Hovered || s.Active:
			if s.Role != RoleDefault {
				return Mix(surfCol, acc, 0.11)
			}
			if isDark {
				return Mix(surfCol, NeoWhite, 0.08)
			}
			return Mix(surfCol, NeoBlack, 0.06)
		default:
			return surfCol
		}
	}

	segInk := func(i int) (Color, TextAttr) {
		s := g.Slots[i]
		acc := th.Primary
		if s.Role != RoleDefault {
			acc = th.RoleColor(s.Role)
		}
		var attrs TextAttr
		if s.Role != RoleDefault || s.Focused || s.Pressed || s.Active {
			attrs = AttrBold
		}
		switch {
		case s.Disabled:
			return th.FGDisabled.BlendOver(surfCol), attrs
		case s.Role != RoleDefault:
			return acc, attrs
		case s.Muted && !s.Hovered && !s.Focused && !s.Pressed:
			return Mix(th.FG, th.BG, 0.52), attrs
		default:
			return th.FG, attrs
		}
	}

	segAtCol := func(x int) int {
		for i := range g.Count {
			if x < colBounds[i+1] {
				return i
			}
		}
		return g.Count - 1
	}

	// 3-row seamless half-block pill (200x40px visual footprint matching 204x38px pixel pill).
	if r.H >= 3 {
		yTop := r.Y
		yMid := r.Y + 1
		yBot := r.Y + 2
		shadowAlpha := 0.28
		if !isDark {
			shadowAlpha = 0.11
		}

		for x := x0; x <= x1; x++ {
			idx := segAtCol(x)
			bg := segBG(idx)
			if clip.Contains(x, yTop) {
				ch := '▄'
				if x == x0 {
					ch = '▗'
				} else if x == x1 {
					ch = '▖'
				}
				buf.SetCell(x, yTop, Cell{Rune: ch, Width: 1, FG: bg, BG: outerAt(x, yTop)})
			}
			if clip.Contains(x, yBot) {
				ch := '▀'
				if x == x0 {
					ch = '▝'
				} else if x == x1 {
					ch = '▘'
				}
				botOuter := outerAt(x, yBot)
				if g.Shadow {
					botOuter = Mix(botOuter, th.ShadowDark, shadowAlpha)
				}
				buf.SetCell(x, yBot, Cell{Rune: ch, Width: 1, FG: bg, BG: botOuter})
			}
			if clip.Contains(x, yMid) {
				if x == x0 {
					buf.SetCell(x, yMid, Cell{Rune: '▐', Width: 1, FG: bg, BG: outerAt(x, yMid)})
				} else if x == x1 {
					buf.SetCell(x, yMid, Cell{Rune: '▌', Width: 1, FG: bg, BG: outerAt(x, yMid)})
				} else {
					buf.SetCell(x, yMid, Cell{Rune: ' ', Width: 1, FG: th.FG, BG: bg})
				}
			}
		}
		// Crisp vertical dividers on middle row between segments.
		for i := 1; i < g.Count; i++ {
			dx := colBounds[i]
			if dx > x0 && dx < x1 && clip.Contains(dx, yMid) {
				buf.SetCell(dx, yMid, Cell{Rune: '│', Width: 1, FG: divCol, BG: segBG(i)})
			}
		}
		// Symmetrical razor-thin 1/8th vertical focus rails (▏/▕) on focused segment.
		for i := range g.Count {
			if !g.Slots[i].Focused {
				continue
			}
			acc := th.Primary
			if g.Slots[i].Role != RoleDefault {
				acc = th.RoleColor(g.Slots[i].Role)
			}
			lx := colBounds[i]
			if lx == x0 {
				lx = x0 + 1
			}
			rx := colBounds[i+1] - 1
			if rx == x1 {
				rx = x1 - 1
			}
			bg := segBG(i)
			if clip.Contains(lx, yMid) {
				buf.SetCell(lx, yMid, Cell{Rune: '▏', Width: 1, FG: acc, BG: bg})
			}
			if clip.Contains(rx, yMid) {
				buf.SetCell(rx, yMid, Cell{Rune: '▕', Width: 1, FG: acc, BG: bg})
			}
		}
		// Centered icons.
		for i := range g.Count {
			cx := (colBounds[i] + colBounds[i+1]) / 2
			if clip.Contains(cx, yMid) {
				ink, attrs := segInk(i)
				buf.SetCell(cx, yMid, Cell{Rune: g.Slots[i].Icon.TextGlyph(), Width: 1, FG: ink, BG: segBG(i), Attrs: attrs})
			}
		}
		return
	}

	// 1-2 row compact bar fallback.
	my := r.Y + r.H/2
	for x := x0; x <= x1; x++ {
		if !clip.Contains(x, my) {
			continue
		}
		idx := segAtCol(x)
		bg := segBG(idx)
		if x == x0 {
			buf.SetCell(x, my, Cell{Rune: '▐', Width: 1, FG: bg, BG: outerAt(x, my)})
		} else if x == x1 {
			buf.SetCell(x, my, Cell{Rune: '▌', Width: 1, FG: bg, BG: outerAt(x, my)})
		} else {
			buf.SetCell(x, my, Cell{Rune: ' ', Width: 1, FG: th.FG, BG: bg})
		}
	}
	for i := 1; i < g.Count; i++ {
		dx := colBounds[i]
		if dx > x0 && dx < x1 && clip.Contains(dx, my) {
			buf.SetCell(dx, my, Cell{Rune: '│', Width: 1, FG: divCol, BG: segBG(i)})
		}
	}
	for i := range g.Count {
		cx := (colBounds[i] + colBounds[i+1]) / 2
		if clip.Contains(cx, my) {
			ink, attrs := segInk(i)
			buf.SetCell(cx, my, Cell{Rune: g.Slots[i].Icon.TextGlyph(), Width: 1, FG: ink, BG: segBG(i), Attrs: attrs})
		}
	}
}

// GaugeProps configures a flush rounded-clipped fill [Gauge] card with an optional docked action strip.
type GaugeProps struct {
	// Value is the normalized fill ratio in [0, 1].
	Value    float64
	Text     string
	Suffix   string
	SuffixFG Color
	Role     ColorRole
	Rounded  Radius
	Shadow   bool
	Actions  []SegmentedItem
	Style    Style
	ID       string
}

var gaugeComp = Component(func(c *Ctx, p GaugeProps) Node {
	th := UseTheme(c)
	app := UseApp(c)
	services := c.services()
	artRef, artRect := UseMeasure(c)
	baseID := UseID(c)
	if p.ID != "" {
		baseID = p.ID
	}

	n := min(len(p.Actions), maxSegmentedItems)
	states, setStates := UseUpdater(c, [maxSegmentedItems]segState{})
	_, bumpFocus := UseUpdater(c, 0)
	UseLayoutEffect(c, func() Cleanup {
		if services == nil {
			return nil
		}
		return services.subscribeFocus(func(string) {
			bumpFocus(func(v int) int { return v + 1 })
		})
	}, OnMount)
	flashStops := UseRef(c, [maxSegmentedItems]Cleanup{})
	UseEffect(c, func() Cleanup {
		return func() {
			for i := range flashStops.Current {
				if flashStops.Current[i] != nil {
					flashStops.Current[i]()
				}
			}
		}
	}, OnMount)

	activeFocusID := ""
	focusVisible := false
	if services != nil {
		activeFocusID = services.ActiveFocusID()
		focusVisible = services.FocusVisible()
	}

	var slots [maxSegmentedItems]segDrawSlot
	for i := range n {
		it := p.Actions[i]
		sid := it.ID
		if sid == "" {
			sid = suffixID(baseID, string(rune('0'+i)))
		}
		w := it.Weight
		if w <= 0 {
			w = 1.0
		}
		st := states[i]
		slots[i] = segDrawSlot{
			Icon:     it.Icon,
			Role:     it.Role,
			Muted:    it.Muted,
			Active:   it.Active,
			Disabled: it.Disabled,
			Hovered:  st.Hovered && !it.Disabled,
			Focused:  focusVisible && activeFocusID == sid && !it.Disabled,
			Pressed:  st.Pressed && !it.Disabled,
			Weight:   w,
		}
	}

	rad := p.Rounded
	if rad == RadiusMD {
		rad = RadiusLG
	}
	role := p.Role
	if role == RoleDefault {
		role = RolePrimary
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Cells(38)
	}
	if st.Height.IsAuto() {
		st.Height = Cells(11)
	}
	st.NoShrink = true

	var overlay Node
	if n > 0 {
		hitZones := make([]Node, 0, n)
		for i := range n {
			idx := i
			it := p.Actions[idx]
			segID := it.ID
			if segID == "" {
				segID = suffixID(baseID, string(rune('0'+idx)))
			}
			weight := it.Weight
			if weight <= 0 {
				weight = 1.0
			}
			trigger := func() {
				if it.Disabled {
					return
				}
				if flashStops.Current[idx] != nil {
					flashStops.Current[idx]()
				}
				setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
					cur[idx].Pressed = true
					return cur
				})
				if clk := app.Clock(); clk != nil && th.Animations {
					flashStops.Current[idx] = clk.AfterFunc(120*time.Millisecond, func() {
						setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
							cur[idx].Pressed = false
							return cur
						})
					})
				} else {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Pressed = false
						return cur
					})
				}
				if it.OnClick != nil {
					it.OnClick()
				}
			}

			hitStyle := NewStyle().Grow(weight).HPct(100)
			if !it.Disabled {
				hitStyle.MouseShape = MouseShapePointer
			}
			hitZones = append(hitZones, Box(Props{
				ID:        segID,
				Focusable: !it.Disabled,
				Style:     hitStyle,
				OnMouseEnter: func(*MouseEvent) {
					if !it.Disabled {
						setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
							cur[idx].Hovered = true
							return cur
						})
					}
				},
				OnMouseLeave: func(*MouseEvent) {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Hovered = false
						cur[idx].Pressed = false
						return cur
					})
				},
				OnMouseDown: func(ev *MouseEvent) {
					if ev.Button == MouseLeft && !it.Disabled {
						ev.StopPropagation()
						setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
							cur[idx].Pressed = true
							return cur
						})
					}
				},
				OnMouseUp: func(ev *MouseEvent) {
					if ev.Button == MouseLeft {
						setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
							cur[idx].Pressed = false
							return cur
						})
					}
				},
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					trigger()
				},
				OnFocus: func(*FocusEvent) {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Focused = true
						return cur
					})
				},
				OnBlur: func(*FocusEvent) {
					setStates(func(cur [maxSegmentedItems]segState) [maxSegmentedItems]segState {
						cur[idx].Focused = false
						cur[idx].Pressed = false
						return cur
					})
				},
				OnKeyDown: func(ev *KeyEvent) {
					if ev.Key == KeyEnter || ev.Key == KeySpace {
						ev.StopPropagation()
						ev.PreventDefault()
						trigger()
					}
				},
			}))
		}
		// Cover the cells the strip is painted in, measured from the box edge.
		strip := gaugeStrip(artRect.W, artRect.H, p.Shadow)
		in := st.borderInsets()
		overlay = Row(Props{
			Style: NewStyle().Absolute().LeftOffset(in.Left + st.Padding.Left + strip.X).TopOffset(in.Top + st.Padding.Top + strip.Y).W(strip.W).H(strip.H),
		}, hitZones...)
	}

	art := graphic(gaugeGraphic{
		Value:    clamp01(p.Value),
		Text:     p.Text,
		Suffix:   p.Suffix,
		SuffixFG: p.SuffixFG,
		Role:     role,
		Rounded:  rad,
		Shadow:   p.Shadow,
		Count:    n,
		Slots:    slots,
		CustomBG: st.BG,
	}, Props{Ref: artRef, Style: NewStyle().WPct(100).HPct(100)})

	wrapperStyle := st
	wrapperStyle.BG = NoColor
	return Box(Props{ID: p.ID, Style: wrapperStyle}, art, overlay)
})

// Gauge renders a unified fill-gauge surface where the rounded chamber fills directly
// behind hero display typography, with an optional docked hairline action strip below.
func Gauge(props GaugeProps) *Element {
	return gaugeComp(props)
}

type gaugeGraphic struct {
	Value    float64
	Text     string
	Suffix   string
	SuffixFG Color
	Role     ColorRole
	Rounded  Radius
	Shadow   bool
	Count    int
	Slots    [maxSegmentedItems]segDrawSlot
	CustomBG Color
}

func (g gaugeGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	if fb == nil {
		return
	}
	isDark := th.Mode == ModeDark
	alphaOut := caps.KittyGraphics || caps.ITerm2Graphics
	canvas := okRGB(th.BG)
	surfCol := segmentedSurfaceBG(g.CustomBG, th)
	surf := okRGB(surfCol)
	accentCol := th.RoleColor(g.Role)
	acc := okRGB(accentCol)
	prim := okRGB(th.Primary)

	fillAlpha := 0.14
	rimCol := NeoWhite
	rimA := 0.075
	divA := 0.065
	shdCol := okRGB(NeoBlack)
	shdAlpha := 0.48
	if !isDark {
		fillAlpha = 0.11
		rimCol = Hex("#0F172A")
		rimA = 0.085
		divA = 0.075
		shdCol = okRGB(Hex("#0F172A"))
		shdAlpha = 0.10
	}
	rim := okRGB(rimCol)

	physW, physH := float64(fb.Width), float64(fb.Height)
	padX, padY := 2.0, 2.0
	if g.Shadow && physW >= 120 && physH >= 120 {
		padX = clampF((physW-310.0)*0.5, 16.0, 40.0) // 380 -> 310 exact card width dead-centered
		padY = clampF((physH-156.0)*0.5, 10.0, 36.0) // 220 -> 156 exact card height with lush shadow
	}
	bw := max(16.0, physW-2*padX)
	bh := max(16.0, physH-2*padY)
	cx, cy := physW*0.5, physH*0.5
	hx, hy := bw*0.5, bh*0.5
	rad := radiusPixels(g.Rounded, min(bw, bh), 20.0)
	x0, y0 := cx-hx, cy-hy
	y1 := cy + hy

	barH := 0.0
	if g.Count > 0 {
		barH = min(44.0, bh*0.32)
	}
	chamberH := bh - barH
	splitY := y0 + chamberH
	fillX := x0 + clamp01(g.Value)*bw

	var segX [maxSegmentedItems + 1]float64
	var slotInks [maxSegmentedItems]rgbF
	var slotAccs [maxSegmentedItems]rgbF
	if g.Count > 0 {
		_, bounds := resolveSegWeights(&g.Slots, g.Count)
		for i := 0; i <= g.Count; i++ {
			segX[i] = x0 + bounds[i]*bw
		}
		for i := range g.Count {
			s := g.Slots[i]
			sa := th.Primary
			if s.Role != RoleDefault {
				sa = th.RoleColor(s.Role)
			}
			slotAccs[i] = okRGB(sa)
			var ink Color
			switch {
			case s.Disabled:
				ink = th.FGDisabled.BlendOver(surfCol)
			case s.Role != RoleDefault:
				ink = sa
			case s.Muted && !s.Hovered && !s.Focused && !s.Pressed:
				ink = Mix(th.FG, th.BG, 0.48)
			default:
				ink = th.FG
			}
			slotInks[i] = okRGB(ink)
		}
	}

	pix := fb.Pix
	w, h := fb.Width, fb.Height
	for y := range h {
		fy := float64(y) + 0.5
		rowOff := y * w * 4
		for x := range w {
			fx := float64(x) + 0.5
			var pr, pg, pb float64
			pt := 1.0
			blend := func(c rgbF, a float64) {
				if a <= 0 {
					return
				}
				a = clamp01(a)
				k := 1.0 - a
				pr = pr*k + c[0]*a
				pg = pg*k + c[1]*a
				pb = pb*k + c[2]*a
				pt *= k
			}

			d := sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)
			cov := clamp01(0.5 - d)

			// Smooth ambient elevation drop shadow beneath the card.
			if cov < 1.0 && g.Shadow {
				ex := min(fx, physW-fx) - 0.5
				ey := min(fy, physH-fy) - 0.5
				if ex > 0 && ey > 0 {
					guard := smoothstep01(0, 4.0, ex) * smoothstep01(0, 4.0, ey)
					dShd := sdRoundedBox(fx, fy-7.5, cx, cy, hx-2.0, hy-2.0, max(1, rad-2.0))
					if sw := gaussianShadowWeight(dShd, 8.0) * shdAlpha * guard; sw > 0.004 {
						blend(shdCol, sw)
					}
				}
			}

			if cov > 0 {
				// Base card surface.
				blend(surf, cov)

				if fy < splitY {
					// Flush rounded-clipped fill chamber (ZERO inner margin/gutter!).
					if fx < fillX+0.5 {
						fc := clamp01(fillX - fx + 0.5)
						blend(acc, cov*fc*fillAlpha)
						// Crisp 2.5px bottom accent indicator bar along the fill chamber floor.
						if fy >= splitY-2.6 {
							barCov := clamp01(fy-(splitY-2.6)+0.5) * clamp01(splitY-fy+0.5)
							blend(acc, cov*fc*barCov)
						}
					}
				} else if g.Count > 0 {
					// Docked bottom action strip.
					segIdx := g.Count - 1
					for i := range g.Count {
						if fx < segX[i+1] {
							segIdx = i
							break
						}
					}
					s := g.Slots[segIdx]

					switch {
					case s.Pressed:
						if s.Role != RoleDefault {
							blend(slotAccs[segIdx], cov*0.28)
						} else if isDark {
							blend(okRGB(NeoWhite), cov*0.18)
						} else {
							blend(rim, cov*0.14)
						}
						if fy-splitY < 6.0 {
							insetA := clamp01(1.0-(fy-splitY)/6.0) * 0.28
							if !isDark {
								insetA *= 0.5
							}
							blend(shdCol, cov*insetA)
						}
					case s.Focused:
						blend(slotAccs[segIdx], cov*0.12)
					case s.Hovered || s.Active:
						if s.Role != RoleDefault {
							blend(slotAccs[segIdx], cov*0.10)
						} else if isDark {
							blend(okRGB(NeoWhite), cov*0.065)
						} else {
							blend(rim, cov*0.048)
						}
					}

					// Full-height 1px vertical dividers touching horizontal divider & bottom edge.
					for i := 1; i < g.Count; i++ {
						dx := math.Abs(fx - segX[i])
						if dx < 1.0 {
							blend(rim, cov*clamp01(1.0-dx)*divA)
						}
					}

					// Focused segment crisp outline (clipped cleanly to card bottom corners).
					if s.Focused {
						segLeft := segX[segIdx]
						segRight := segX[segIdx+1]
						edgeCov := 0.0
						if fy-splitY < 1.8 {
							edgeCov = max(edgeCov, clamp01(1.8-(fy-splitY)))
						}
						if segIdx > 0 && fx-segLeft < 1.8 {
							edgeCov = max(edgeCov, clamp01(1.8-(fx-segLeft)))
						}
						if segIdx < g.Count-1 && segRight-fx < 1.8 {
							edgeCov = max(edgeCov, clamp01(1.8-(segRight-fx)))
						}
						if d > -1.8 {
							edgeCov = max(edgeCov, clamp01(0.5-d)-clamp01(0.5-(d+1.6)))
						}
						if edgeCov > 0 {
							rc := prim
							if s.Role != RoleDefault {
								rc = slotAccs[segIdx]
							}
							blend(rc, cov*edgeCov*0.88)
						}
					}

					// Centered vector icon inside this action segment.
					if s.Icon != IconNone {
						scx := (segX[segIdx] + segX[segIdx+1]) * 0.5
						scy := (splitY + y1) * 0.5
						iconSz := 14.0
						if s.Icon == IconPlus || s.Icon == IconMinus {
							iconSz = 14.5
						}
						if s.Pressed {
							iconSz *= 0.92
						}
						bold := s.Role != RoleDefault || s.Active
						if ic := evalIconCoverage(s.Icon, fx, fy, scx, scy, iconSz, bold); ic > 0 {
							blend(slotInks[segIdx], cov*ic)
						}
					}
				}

				// Full-width 1px horizontal divider between chamber and action strip.
				if g.Count > 0 {
					dy := math.Abs(fy - splitY)
					if dy < 1.0 {
						blend(rim, cov*clamp01(1.0-dy)*divA)
					}
				}

				// Crisp 1px outer card border.
				rimBand := clamp01(0.5-d) - clamp01(0.5-(d+1.0))
				if rimBand > 0 {
					blend(rim, rimBand*rimA)
				}
			}

			off := rowOff + x*4
			pix[off+0], pix[off+1], pix[off+2], pix[off+3] = resolveMorphRGBA(pr, pg, pb, pt, alphaOut, canvas)
		}
	}

	// Composite crisp 2x supersampled hero display text directly centered in the top chamber.
	if g.Text != "" {
		sfg := g.SuffixFG
		if !sfg.IsSet() || sfg.IsDefault() {
			sfg = Mix(th.FG, th.BG, 0.48)
		}
		if atlas := getSharedFontAtlas(); atlas != nil {
			atlas.renderDisplayStringInRect(
				fb, g.Text, th.FG, g.Suffix, sfg, TextCenter,
				int(math.Round(x0)), int(math.Round(y0)), int(math.Round(bw)), int(math.Round(chamberH)),
				46.5,
			)
		}
	}
}

// Card cell bounds: 32x9 visible card inside 38x11 (y=90..250px, x=120..440px matching 310x156px web card).
func gaugeCardPads(w, h int, shadow bool) (padX, padTop, padBot int) {
	if shadow && w >= 12 && h >= 6 {
		padX = 2
		if w >= 38 {
			padX = 3
		}
		if h >= 10 {
			padTop, padBot = 1, 1
		} else if h == 9 {
			padTop, padBot = 0, 1
		}
	}
	return padX, padTop, padBot
}

// gaugeStrip is the cell rectangle paintCells gives the action strip of a
// w×h gauge, relative to its top-left cell.
func gaugeStrip(w, h int, shadow bool) Rect {
	padX, padTop, padBot := gaugeCardPads(w, h, shadow)
	cw, ch := w-2*padX, h-padTop-padBot
	if cw < 4 || ch < 4 {
		return Rect{}
	}
	barRows := 2
	if ch >= 9 {
		barRows = 3
	}
	chamberRows := max(2, ch-barRows)
	return Rect{X: padX, Y: padTop + chamberRows, W: cw, H: ch - chamberRows}
}

func (g gaugeGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	if buf == nil || r.Empty() {
		return
	}
	clip := buf.Clip()
	isDark := th.Mode == ModeDark
	surfCol := segmentedSurfaceBG(g.CustomBG, th)
	accentCol := th.RoleColor(g.Role)
	fillMix := 0.16
	if !isDark {
		fillMix = 0.13
	}
	fillBG := Mix(surfCol, accentCol, fillMix)
	divCol := Mix(surfCol, th.FG, 0.15)
	outerAt := func(x, y int) Color {
		if c := buf.At(x, y).BG; c.IsSet() && !c.IsDefault() {
			return c
		}
		return th.BG
	}

	padX, padTop, padBot := gaugeCardPads(r.W, r.H, g.Shadow)
	x0 := r.X + padX
	y0 := r.Y + padTop
	cw := r.W - 2*padX
	ch := r.H - padTop - padBot
	if cw < 4 || ch < 4 {
		return
	}
	x1 := x0 + cw - 1
	y1 := y0 + ch - 1

	barRows := 0
	if g.Count > 0 {
		barRows = 2
		if ch >= 9 {
			barRows = 3
		}
	}
	chamberRows := max(2, ch-barRows)
	splitRow := y0 + chamberRows // first row of action strip
	iconRow := splitRow
	if barRows >= 3 {
		iconRow = splitRow + 1
	}
	fillCols := int(math.Round(clamp01(g.Value) * float64(cw)))
	shadowAlpha := 0.28
	if !isDark {
		shadowAlpha = 0.11
	}

	// 1. Edge-to-edge zero-gutter full-width top fill chamber (zero left/right bar overhang).
	for y := y0; y < splitRow; y++ {
		for x := x0; x <= x1; x++ {
			if !clip.Contains(x, y) {
				continue
			}
			cellBG := surfCol
			if x-x0 < fillCols {
				cellBG = fillBG
			}
			switch {
			case y == y0:
				buf.SetCell(x, y, Cell{Rune: '▄', Width: 1, FG: cellBG, BG: outerAt(x, y)})
			case y == splitRow-1:
				// Bottom of chamber: crisp 2.5px accent bar along filled portion + hairline divider.
				if x-x0 < fillCols {
					buf.SetCell(x, y, Cell{Rune: '▂', Width: 1, FG: accentCol, BG: cellBG})
				} else {
					buf.SetCell(x, y, Cell{Rune: '▁', Width: 1, FG: divCol, BG: cellBG})
				}
			default:
				buf.SetCell(x, y, Cell{Rune: ' ', Width: 1, FG: th.FG, BG: cellBG})
			}
		}
	}

	// 2. Centered crisp quadrant hero typography floating transparently over the split fill.
	if g.Text != "" {
		sfg := g.SuffixFG
		if !sfg.IsSet() || sfg.IsDefault() {
			sfg = Mix(th.FG, th.BG, 0.48)
		}
		textY := y0 + 1
		textH := max(1, chamberRows-2)
		if chamberRows >= 6 {
			textY = y0 + 2
			textH = chamberRows - 3
		}
		displayTextGraphic{
			Text:     g.Text,
			Suffix:   g.Suffix,
			SuffixFG: sfg,
			Scale:    3,
			FG:       th.FG,
			Align:    TextCenter,
		}.paintCells(buf, Rect{X: x0 + 1, Y: textY, W: cw - 2, H: textH}, th)
	}

	// 3. Flush bottom action strip (row splitRow = icons + dividers, row y1 = seamless bottom half-block + shadow).
	if g.Count == 0 {
		return
	}
	_, bounds := resolveSegWeights(&g.Slots, g.Count)
	var colBounds [maxSegmentedItems + 1]int
	for i := 0; i <= g.Count; i++ {
		colBounds[i] = x0 + int(math.Round(bounds[i]*float64(cw)))
	}
	colBounds[0] = x0
	colBounds[g.Count] = x0 + cw

	segBG := func(i int) Color {
		s := g.Slots[i]
		acc := th.Primary
		if s.Role != RoleDefault {
			acc = th.RoleColor(s.Role)
		}
		switch {
		case s.Pressed:
			if s.Role != RoleDefault {
				return Mix(surfCol, acc, 0.36)
			}
			if isDark {
				return Mix(surfCol, NeoWhite, 0.22)
			}
			return Mix(surfCol, NeoBlack, 0.16)
		case s.Focused:
			return Mix(surfCol, acc, 0.22)
		case s.Hovered || s.Active:
			if s.Role != RoleDefault {
				return Mix(surfCol, acc, 0.11)
			}
			if isDark {
				return Mix(surfCol, NeoWhite, 0.08)
			}
			return Mix(surfCol, NeoBlack, 0.06)
		default:
			return surfCol
		}
	}
	segAtCol := func(x int) int {
		for i := range g.Count {
			if x < colBounds[i+1] {
				return i
			}
		}
		return g.Count - 1
	}

	for x := x0; x <= x1; x++ {
		idx := segAtCol(x)
		bg := segBG(idx)
		for y := splitRow; y < y1; y++ {
			if !clip.Contains(x, y) {
				continue
			}
			if barRows >= 3 && y == splitRow && g.Slots[idx].Focused {
				acc := th.Primary
				if g.Slots[idx].Role != RoleDefault {
					acc = th.RoleColor(g.Slots[idx].Role)
				}
				buf.SetCell(x, y, Cell{Rune: '▔', Width: 1, FG: acc, BG: bg})
				continue
			}
			buf.SetCell(x, y, Cell{Rune: ' ', Width: 1, FG: th.FG, BG: bg})
		}
		if y1 > splitRow && clip.Contains(x, y1) {
			botOuter := outerAt(x, y1)
			if g.Shadow {
				botOuter = Mix(botOuter, th.ShadowDark, shadowAlpha)
			}
			buf.SetCell(x, y1, Cell{Rune: '▀', Width: 1, FG: bg, BG: botOuter})
		}
	}
	for i := 1; i < g.Count; i++ {
		dx := colBounds[i]
		if dx > x0 && dx < x1 {
			for y := splitRow; y < y1; y++ {
				if barRows >= 3 && y == splitRow && g.Slots[i].Focused {
					continue
				}
				if clip.Contains(dx, y) {
					buf.SetCell(dx, y, Cell{Rune: '│', Width: 1, FG: divCol, BG: segBG(i)})
				}
			}
		}
	}
	if barRows < 3 {
		for i := range g.Count {
			if !g.Slots[i].Focused {
				continue
			}
			acc := th.Primary
			if g.Slots[i].Role != RoleDefault {
				acc = th.RoleColor(g.Slots[i].Role)
			}
			bg := segBG(i)
			if clip.Contains(colBounds[i], iconRow) {
				buf.SetCell(colBounds[i], iconRow, Cell{Rune: '▎', Width: 1, FG: acc, BG: bg})
			}
			if clip.Contains(colBounds[i+1]-1, iconRow) {
				buf.SetCell(colBounds[i+1]-1, iconRow, Cell{Rune: '▕', Width: 1, FG: acc, BG: bg})
			}
		}
	}
	for i := range g.Count {
		cx := (colBounds[i] + colBounds[i+1]) / 2
		if clip.Contains(cx, iconRow) {
			s := g.Slots[i]
			acc := th.Primary
			if s.Role != RoleDefault {
				acc = th.RoleColor(s.Role)
			}
			var attrs TextAttr
			if s.Role != RoleDefault || s.Focused || s.Pressed || s.Active {
				attrs = AttrBold
			}
			var ink Color
			switch {
			case s.Disabled:
				ink = th.FGDisabled.BlendOver(surfCol)
			case s.Role != RoleDefault:
				ink = acc
			case s.Muted && !s.Hovered && !s.Focused && !s.Pressed:
				ink = Mix(th.FG, th.BG, 0.52)
			default:
				ink = th.FG
			}
			buf.SetCell(cx, iconRow, Cell{Rune: s.Icon.TextGlyph(), Width: 1, FG: ink, BG: segBG(i), Attrs: attrs})
		}
	}
}
