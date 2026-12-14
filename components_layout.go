package matrix

import (
	"maps"
	"math"
	"strings"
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

// SplitPaneProps configures a resizable horizontal or vertical [SplitPane].
type SplitPaneProps struct {
	DefaultRatio float64  // Initial fraction, defaults to 0.5.
	Ratio        *float64 // Overrides any saved Dock ratio.
	Vertical     bool     // Stack Top / Bottom instead of Left / Right
	MinFirst     int
	MinSecond    int
	ID           string
	Style        Style
	OnChange     func(float64)
}

var splitPaneComp = Component(func(c *Ctx, p SplitPaneProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID})
	measureRef, boxRect := UseMeasure(c)

	dock := UseContext(c, dockContext)
	managed := p.Ratio == nil && dock.resize != nil && p.ID != ""
	if managed {
		ratio, ok := dock.ratios[p.ID]
		if !ok {
			ratio = p.DefaultRatio
		}
		p.Ratio = &ratio
	}
	ratio, setRatio := useControlValue(c, p.Ratio, p.DefaultRatio, p.OnChange)
	if !(ratio > 0 && ratio < 1) {
		ratio = 0.5
	}

	total := boxRect.W - 1
	prev, next, cursor := KeyLeft, KeyRight, MouseShapeResizeEW
	st := fillStyle(p.Style).Row()
	first, second, handle := NewStyle().HPct(100), NewStyle().HPct(100), NewStyle().W(1).HPct(100)
	if p.Vertical {
		total = boxRect.H - 1
		prev, next, cursor = KeyUp, KeyDown, MouseShapeResizeNS
		st = st.Col()
		first, second, handle = NewStyle().WPct(100), NewStyle().WPct(100), NewStyle().WPct(100).H(1)
	}
	minA, minB := max(2, p.MinFirst), max(2, p.MinSecond)
	if minA+minB > total {
		minA, minB = min(1, max(0, total/2)), min(1, max(0, total/2))
	}
	clamp := func(n int) int { return max(minA, min(total-minB, n)) }
	resize := func(n int) {
		if total <= 1 {
			return
		}
		r := float64(clamp(n)) / float64(total)
		setRatio(r)
		if managed {
			dock.resize(p.ID, r)
		}
	}
	cells := clamp(int(math.Round(ratio * float64(total))))
	if total > 0 {
		first = first.Basis(Cells(cells)).Fixed()
	} else {
		first = first.Grow(ratio)
	}
	fg := th.Border.BlendOver(th.BG)
	if focus.Visible {
		fg = th.Primary
	}
	inner := boxRect.Inset(st.borderInsetsAt(boxRect.W, boxRect.H)).Inset(st.Padding)
	length, line, grip, gripSize := inner.H, "│", "┃", 3
	if p.Vertical {
		length, line, grip, gripSize = inner.W, "─", "━", 5
	}
	if length < gripSize+2 {
		gripSize = 0
	}
	before := length/2 - gripSize/2
	divider := RichText(Props{ID: focus.ID, Focusable: true, Style: handle.Fixed().Clip().CursorShape(cursor).FGColor(fg).WrapMode(WrapChar),
		OnKeyDown: func(ev *KeyEvent) {
			step := max(1, total/20)
			switch ev.Key {
			case prev:
				resize(cells - step)
			case next:
				resize(cells + step)
			default:
				return
			}
			ev.StopPropagation()
			ev.PreventDefault()
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action != MouseDrag {
				return
			}
			ev.StopPropagation()
			if p.Vertical {
				resize(ev.Y - boxRect.Y)
			} else {
				resize(ev.X - boxRect.X)
			}
		},
	}, S(strings.Repeat(line, before)+strings.Repeat(grip, gripSize)+strings.Repeat(line, length-before-gripSize)))
	return Box(Props{Ref: measureRef, Style: st}, Box(Props{Style: first.Clip()}, c.Children()[0]), divider, Box(Props{Style: second.Grow(1).Clip()}, c.Children()[1]))
})

// SplitPane renders a keyboard- and mouse-resizable horizontal or vertical split view.
func SplitPane(props SplitPaneProps, first, second Node) *Element {
	// Keep both slots even when one pane is conditionally empty.
	return splitPaneComp(props, Fragment(first), Fragment(second))
}
