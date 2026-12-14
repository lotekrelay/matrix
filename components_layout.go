package matrix

import (
	"maps"
	"math"
	"time"
)

// Responsive renders against the measured space of its container. The render
// function receives terminal coordinates and runs after the first measurement.
// Give the container a size independent of its children to avoid feedback.
func Responsive(style Style, render func(Rect) Node) *Element {
	return responsiveComp(responsiveProps{style, render})
}

type responsiveProps struct {
	style  Style
	render func(Rect) Node
}

var responsiveComp = Component(func(c *Ctx, p responsiveProps) Node {
	ref, bounds := UseMeasure(c)
	var child Node
	if !bounds.Empty() && p.render != nil {
		child = p.render(bounds)
	}
	return Box(Props{Style: p.style, Ref: ref}, child)
})

// MotionProps controls a layout transition. Style sizes the layout slot.
// X and Y translate its contents in cells without displacing siblings.
type MotionProps struct {
	Style    Style
	X, Y     int
	Spring   SpringConfig
	Disabled bool
}

type motionPosition struct {
	x, y   int
	moving bool
}
type motionSprings struct {
	x, y        Spring
	initialized bool
}

var motionComp = Component(func(c *Ctx, p MotionProps) Node {
	animate := UseTheme(c).Animations && !p.Disabled
	springs := UseRef(c, motionSprings{})
	pos, setPos := UseState(c, motionPosition{})
	UseFrame(c, animate && pos.moving, func(dt time.Duration) {
		pair := &springs.Current
		x, xDone := pair.x.Step(dt)
		y, yDone := pair.y.Step(dt)
		setPos(motionPosition{int(math.Round(x - pair.x.Target)), int(math.Round(y - pair.y.Target)), !xDone || !yDone})
	})
	layout := func(r Rect) {
		x, y := float64(r.X+p.X), float64(r.Y+p.Y)
		pair := &springs.Current
		if !animate || !pair.initialized {
			*pair = motionSprings{NewSpring(x, p.Spring), NewSpring(y, p.Spring), true}
			if pos.moving {
				setPos(motionPosition{})
			}
			return
		}
		pair.x.Config, pair.y.Config = p.Spring, p.Spring
		if pair.x.Target == x && pair.y.Target == y {
			return
		}
		pair.x.Target, pair.y.Target = x, y
		setPos(motionPosition{int(math.Round(pair.x.Value - x)), int(math.Round(pair.y.Value - y)), true})
	}
	offsetX, offsetY := p.X, p.Y
	if animate {
		offsetX += pos.x
		offsetY += pos.y
	}
	return Box(Props{Style: p.Style, OnLayout: layout},
		Box(Props{Style: NewStyle().Grow(1).Translate(offsetX, offsetY)}, c.Children()...))
})

// Motion animates position changes using the previous committed layout.
// Key each moving item by its data identity to animate reordering.
func Motion(props MotionProps, children ...Node) *Element { return motionComp(props, children...) }

// PopoverProps configures an anchored panel. Size is in cells.
type PopoverProps struct {
	Open          bool
	Width, Height int
	Above         bool
	Content       Node
	OnClose       func()
	Style         Style
}

// anchorPanel prefers one side, flips when the other has more space and
// clamps both dimensions to the available terminal area.
func anchorPanel(win, anchor Rect, w, h int, above, center bool) Rect {
	w = min(max(1, w), win.W)
	h = min(max(1, h), win.H)
	x := anchor.X
	if center {
		x += (anchor.W - w) / 2
	}
	x = max(win.X, min(x, win.X+win.W-w))
	before, after := anchor.Y-win.Y, win.Y+win.H-anchor.Y-anchor.H
	if above && before < h && after > before {
		above = false
	}
	if !above && after < h && before > after {
		above = true
	}
	y := anchor.Y + anchor.H
	if above {
		if before > 0 {
			h = min(h, before)
		}
		y = anchor.Y - h
	} else if after > 0 {
		h = min(h, after)
	}
	return Rect{X: x, Y: max(win.Y, min(y, win.Y+win.H-h)), W: w, H: h}
}

func anchoredStyle(r Rect) Style {
	return NewStyle().Absolute().LeftOffset(r.X).TopOffset(r.Y).W(r.W).H(r.H)
}

var popoverComp = Component(func(c *Ctx, p PopoverProps) Node {
	win := UseWindowSize(c)
	ref, anchor := UseMeasure(c)
	useDismiss(c, p.Open, 400, p.OnClose)
	var popup Node
	if p.Open && !anchor.Empty() {
		w, h := p.Width, p.Height
		if w <= 0 {
			w = max(24, anchor.W)
		}
		if h <= 0 {
			h = 6
		}
		r := anchorPanel(win, anchor, w, h, p.Above, false)
		surfSt := anchoredStyle(r).Clip()
		if r.W >= 16 {
			surfSt = surfSt.PadXY(1, 0)
		}
		popup = PortalWith(PortalProps{ZIndex: overlayLevel(c, 400), FocusTrap: true},
			Box(Props{Style: NewStyle().WPct(100).HPct(100), OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				if p.OnClose != nil {
					p.OnClose()
				}
			}}, Surface(SurfaceProps{
				Style:     surfSt,
				Opaque:    true,
				Elevation: 3,
				Rounded:   RadiusLG,
				OnClick:   func(ev *MouseEvent) { ev.StopPropagation() },
			}, p.Content)))
	}
	return Fragment(Box(Props{Style: p.Style, Ref: ref}, c.Children()...), popup)
})

// Popover displays Content beside its trigger and dismisses on Escape or an outside click.
func Popover(props PopoverProps, trigger Node) *Element { return popoverComp(props, trigger) }

// DockProps lets a parent persist the ratios of named [SplitPane] descendants.
type DockProps struct {
	Ratios   map[string]float64
	OnChange func(map[string]float64)
	Style    Style
}

type dockState struct {
	ratios map[string]float64
	resize func(string, float64)
}

var dockContext = NewContext(dockState{})

var dockComp = Component(func(c *Ctx, p DockProps) Node {
	ratios, set := UseState(c, map[string]float64(nil))
	if p.Ratios != nil {
		ratios = p.Ratios
	}
	resize := func(id string, ratio float64) {
		next := make(map[string]float64, len(ratios)+1)
		maps.Copy(next, ratios)
		next[id] = ratio
		if p.Ratios == nil {
			set(next)
		}
		if p.OnChange != nil {
			p.OnChange(next)
		}
	}
	return dockContext.Provider(dockState{ratios, resize}, Box(Props{Style: fillStyle(p.Style)}, c.Children()...))
})

// Dock shares saved split ratios by ID. Nest [SplitPane] elements to build the layout.
func Dock(props DockProps, children ...Node) *Element { return dockComp(props, children...) }
