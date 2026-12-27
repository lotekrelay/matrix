package matrix

import (
	"maps"
	"math"
	"strings"
	"time"
)

// Responsive renders against the measured space of its container. The render
// function receives the content rectangle of the container, inside its border and
// padding, in terminal coordinates, and runs after the first measurement.
// Give the container a size independent of its children to avoid feedback.
func Responsive(style Style, render func(Rect) Node) *Element {
	return responsiveComp(responsiveProps{style, render})
}

// MotionProps configures a spring-animated [Motion] layout transition.
type MotionProps struct {
	Style    Style        // Layout slot dimensions and styling.
	X        int          // Horizontal offset in cells applied without displacing siblings.
	Y        int          // Vertical offset in cells applied without displacing siblings.
	Spring   SpringConfig // Spring physics parameters for position transitions.
	Disabled bool         // Disables animation and applies layout changes immediately.
}

// Motion animates position changes using the previous committed layout.
// Key each moving item by its data identity to animate reordering.
func Motion(props MotionProps, children ...Node) *Element { return motionComp(props, children...) }

// DockProps configures a [Dock] that persists ratios for named [SplitPane] descendants.
type DockProps struct {
	Ratios   map[string]float64       // Controlled map of SplitPane IDs to split fractions.
	OnChange func(map[string]float64) // Invoked with the updated ratio map when a descendant resizes.
	Style    Style                    // Container layout and appearance overrides.
}

// Dock shares saved split ratios by ID. Nest [SplitPane] elements to build the layout.
func Dock(props DockProps, children ...Node) *Element { return dockComp(props, children...) }

// SplitPaneProps configures a resizable horizontal or vertical [SplitPane].
type SplitPaneProps struct {
	DefaultRatio float64       // Initial first-pane fraction when uncontrolled (defaults to 0.5).
	Ratio        *float64      // Controlled first-pane fraction; overrides any saved [Dock] ratio.
	Vertical     bool          // Stack panes top and bottom instead of left and right.
	MinFirst     int           // Minimum size in cells for the first pane (clamped to at least 2).
	MinSecond    int           // Minimum size in cells for the second pane (clamped to at least 2).
	ID           string        // Focus identifier and persistence key within an ancestor [Dock].
	Style        Style         // Outer container layout and appearance overrides.
	OnChange     func(float64) // Invoked with the new split fraction during resize.
}

// SplitPane renders a keyboard- and mouse-resizable horizontal or vertical split view.
func SplitPane(props SplitPaneProps, first, second Node) *Element {
	// Keep both slots even when one pane is conditionally empty.
	return splitPaneComp(props, Fragment(first), Fragment(second))
}

type responsiveProps struct {
	style  Style
	render func(Rect) Node
}

var responsiveComp = Component(func(c *Ctx, p responsiveProps) Node {
	ref, bounds := UseMeasure(c)
	var child Node
	if !bounds.Empty() && p.render != nil {
		child = p.render(bounds.Inset(p.style.borderInsetsAt(bounds.W, bounds.H)).Inset(p.style.Padding))
	}
	return Box(Props{Style: boundStyle(p.style), Ref: ref}, child)
})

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
	return dockContext.Provider(dockState{ratios, resize}, Box(Props{Style: boundStyle(fillStyle(p.Style))}, c.Children()...))
})

var splitPaneComp = Component(func(c *Ctx, p SplitPaneProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID})
	measureRef, boxRect := UseMeasure(c)

	dock := Use(c, dockContext)
	if !(p.DefaultRatio > 0 && p.DefaultRatio < 1) {
		p.DefaultRatio = 0.5
	}
	managed := p.Ratio == nil && dock.resize != nil && p.ID != ""
	if managed {
		ratio, ok := dock.ratios[p.ID]
		if !ok {
			ratio = p.DefaultRatio
		}
		p.Ratio = &ratio
	}
	// A ratio the parent owns is taken as given: 0 and 1 mean a pane at its minimum, not the middle.
	ratio, setRatio := useControlValue(c, p.Ratio, p.DefaultRatio, p.OnChange)
	if ratio != ratio {
		ratio = p.DefaultRatio
	}
	ratio = min(1, max(0, ratio))

	prev, next, cursor := KeyLeft, KeyRight, MouseShapeResizeEW
	st := boundStyle(fillStyle(p.Style)).Row()
	first, second, handle := NewStyle().H(Pct(100)), NewStyle().H(Pct(100)), NewStyle().W(Cells(1)).H(Pct(100))
	if p.Vertical {
		prev, next, cursor = KeyUp, KeyDown, MouseShapeResizeNS
		st = st.Col()
		first, second, handle = NewStyle().W(Pct(100)), NewStyle().W(Pct(100)), NewStyle().W(Pct(100)).H(Cells(1))
	}
	inner := boxRect.Inset(st.borderInsetsAt(boxRect.W, boxRect.H)).Inset(st.Padding)
	total := inner.W - 1
	if p.Vertical {
		total = inner.H - 1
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
		first = first.Basis(Cells(cells)).Shrink(0)
	} else {
		first = first.Grow(ratio)
	}
	fg := th.Border.BlendOver(th.BG)
	if focus.Visible {
		fg = th.Primary
	}
	length, line, grip, gripSize := inner.H, "│", "┃", 3
	if p.Vertical {
		length, line, grip, gripSize = inner.W, "─", "━", 5
	}
	if length < gripSize+2 {
		gripSize = 0
	}
	before := length/2 - gripSize/2
	divider := RichText(Props{ID: focus.ID, Focusable: true, Style: handle.Shrink(0).Clip().CursorShape(cursor).FGColor(fg).WrapMode(WrapChar),
		OnKeyDown: func(ev *KeyEvent) {
			if ev.Mod != ModNone {
				return
			}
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
				resize(ev.Y - inner.Y)
			} else {
				resize(ev.X - inner.X)
			}
		},
	}, S(strings.Repeat(line, before)+strings.Repeat(grip, gripSize)+strings.Repeat(line, length-before-gripSize)))
	return Box(Props{Ref: measureRef, Style: st}, Box(Props{Style: first.Clip()}, c.Children()[0]), divider, Box(Props{Style: second.Flex(1).Clip()}, c.Children()[1]))
})
