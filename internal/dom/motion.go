package dom

import (
	"time"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/spring"
	"github.com/lotekrelay/matrix/style"
)

// motion holds active geometry and color transitions for a node.
type motion struct {
	place travel
	from  boxAt // Starting box for the active place transition.
	to    boxAt

	fade   travel
	colors Colors // Starting colors for the active fade transition.

	elapsed time.Duration // Elapsed time since the node last settled.
	listed  bool          // Present in tree.moving.
	dropped bool          // Halted; omit from Tree.Finished.
}

// travel tracks a transition's progress from 0 to 1 (springs may overshoot).
type travel struct {
	on    bool
	at    float64
	speed float64
	spent time.Duration
}

// boxAt stores a box's position and size in fractional cells relative to its parent's origin.
type boxAt [4]float64

func newBoxAt(r style.Rect) boxAt {
	return boxAt{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}
}

// toward linearly interpolates from b to o by fraction t.
func (b boxAt) toward(o boxAt, t float64) boxAt {
	for i := range b {
		b[i] += (o[i] - b[i]) * t
	}
	return b
}

// cells rounds b to integer cell coordinates.
func (b boxAt) cells() style.Rect {
	return style.Rect{
		Point: style.Point{X: pack.RoundDim(b[0]), Y: pack.RoundDim(b[1])},
		Size:  style.Size{W: max(0, pack.RoundDim(b[2])), H: max(0, pack.RoundDim(b[3]))},
	}
}

// start resets t to 0 and activates it with the given initial velocity.
func (t *travel) start(speed float64) { *t = travel{on: true, speed: speed} }

// step advances t by dt according to m and reports whether the transition has finished.
func (t *travel) step(m style.Motion, dt time.Duration) (arrived bool) {
	if m.Duration > 0 {
		t.spent += dt
		t.at = spring.Ease(uint8(m.Ease), float64(t.spent)/float64(m.Duration))
		arrived = t.spent >= m.Duration
	} else {
		t.at, t.speed, arrived = spring.Step(t.at, t.speed, 1, spring.Params{
			Stiffness: m.Stiffness, Damping: m.Damping, Mass: m.Mass, Precision: m.Precision,
		}, dt)
	}
	t.on = !arrived
	return arrived
}

// transition returns n's active transition configuration, or false if transitions are disabled.
func (n *Node) transition() (style.Motion, bool) {
	m := n.shown.style.Transition
	theme := n.inherits.theme
	return m, m != (style.Motion{}) && m.Duration >= 0 && theme != nil && theme.Motion != style.MotionReduced
}

// glide updates n's geometry transition for its current slot and returns its active bounds and maximum available room.
func (p *pass) glide(n *Node) (box style.Rect, room style.Size) {
	s := &n.slot
	origin := n.origin()
	rel := s.box.Add(style.Point{X: -origin.X, Y: -origin.Y})
	was, moved := n.rel, n.laid && n.rel != rel
	n.rel = rel
	_, moves := n.transition()
	m := n.motion
	if !moves {
		if m != nil {
			m.place.on = false
		}
		return s.box, s.room
	}
	switch {
	case !n.laid || p.snap:
		if m != nil {
			m.place.on = false
		}
	case moved && p.following > 0:
		if m != nil {
			m.to = newBoxAt(rel)
		}
	case moved:
		n.headFor(was, rel)
		m = n.motion
	}
	if m == nil || !m.place.on {
		return s.box, s.room
	}
	box = m.box()
	room = box.Size
	if s.room.W > s.box.W {
		room.W = max(room.W, s.room.W)
	}
	if s.room.H > s.box.H {
		room.H = max(room.H, s.room.H)
	}
	return box.Add(origin), room
}

// headFor starts or retargets n's geometry transition from was (or its current interpolated box) to to.
func (n *Node) headFor(was, to style.Rect) {
	m := n.anyMotion()
	from, speed := newBoxAt(was), 0.0
	target := newBoxAt(to)
	if m.place.on {
		// Project the current velocity onto the direction toward the new target.
		from = m.from.toward(m.to, m.place.at)
		along, length := 0.0, 0.0
		for i := range from {
			along += (m.to[i] - m.from[i]) * (target[i] - from[i])
			length += (target[i] - from[i]) * (target[i] - from[i])
		}
		if length > 0 {
			speed = m.place.speed * along / length
		}
	}
	m.from, m.to = from, target
	m.place.start(speed)
	n.setOff()
}

// box returns the current interpolated box in parent-relative cells.
func (m *motion) box() style.Rect { return m.from.toward(m.to, m.place.at).cells() }

// anyMotion returns n's motion state, allocating it if needed.
func (n *Node) anyMotion() *motion {
	if n.motion == nil {
		n.motion = new(motion)
	}
	return n.motion
}

// isResizing reports whether n is currently transitioning to a different size.
func (n *Node) isResizing() bool {
	m := n.motion
	return m != nil && m.place.on && m.box().Size != m.to.cells().Size
}

// setOff registers n in tree.moving so [Tree.Advance] steps its transitions.
func (n *Node) setOff() {
	m := n.motion
	if m.dropped || !m.listed {
		m.elapsed = 0
	}
	m.dropped = false
	if !m.listed {
		m.listed = true
		n.tree.moving = append(n.tree.moving, n)
	}
}

// halt cancels n's active transitions without reporting an [Arrival].
func (n *Node) halt() {
	if m := n.motion; m != nil {
		m.place.on, m.fade.on, m.dropped = false, false, true
	}
}

// isFading reports whether n has an active color transition.
func (n *Node) isFading() bool { return n.motion != nil && n.motion.fade.on }

// fade starts a color transition from before to n's current colors, or halts
// active transitions if transitions are disabled. It returns the resulting invalidation flags.
func (n *Node) fade(before appearance) (c change) {
	if _, moves := n.transition(); !moves {
		if m := n.motion; m != nil {
			if m.place.on {
				c |= changesReach
			}
			if m.fade.on {
				c |= changesPaint
			}
			n.halt()
		}
		return c
	}
	if !n.laid || before.theme == nil {
		return 0
	}
	from, to := colorsOf(before), n.Colors()
	if from == to {
		return 0
	}
	m := n.anyMotion()
	if m.fade.on {
		from = m.colors.Toward(from, m.fade.at)
	}
	m.colors = from
	m.fade.start(0)
	n.setOff()
	return changesPaint
}

// Advance steps all active transitions by dt, the elapsed time since the
// previous frame (or one frame duration after idle). It reports whether any
// transitions remain active and require another frame. Callers must re-layout
// and repaint the tree afterward.
func (t *Tree) Advance(dt time.Duration) (active bool) {
	clear(t.finished)
	t.finished = t.finished[:0]
	moving := t.moving[:0]
	for _, n := range t.moving {
		m := n.motion
		if m.dropped || n.released {
			m.listed = false
			continue
		}
		how, _ := n.transition()
		m.elapsed += dt
		if m.place.on {
			was := m.box()
			if m.place.step(how, dt) || m.box() != was {
				n.markStale()
			}
		}
		if m.fade.on {
			m.fade.step(how, dt)
			n.markPaint()
		}
		if m.place.on || m.fade.on {
			moving = append(moving, n)
			continue
		}
		m.listed = false
		t.finished = append(t.finished, Arrival{Node: n, Elapsed: m.elapsed})
	}
	clear(t.moving[len(moving):])
	t.moving = moving
	return len(moving) > 0
}

// Moving reports whether any node has an active transition requiring [Tree.Advance] each frame.
func (t *Tree) Moving() bool { return len(t.moving) > 0 }

// Finished returns the transitions completed by the most recent [Tree.Advance] call.
// The returned slice is valid until the next call to [Tree.Advance].
func (t *Tree) Finished() []Arrival { return t.finished }

// Colors holds the node colors interpolated during a color transition.
// A zero [style.Color] means unset.
type Colors struct {
	FG, BG  style.Color
	Border  style.Color    // Default border color.
	Borders [4]style.Color // Per-side overrides (top, right, bottom, left).
	Shadow  style.Color

	// Theme surface colors (fill, text ink, and edge) when the node has a
	// material. Explicit fields above take precedence when set.
	Fill, Ink, Edge style.Color
}

func colorsOf(a appearance) Colors {
	s := a.style
	c := Colors{FG: s.FG, BG: s.BG, Border: s.Border.Color, Borders: s.Border.Colors, Shadow: s.ShadowColor}
	if a.theme != nil && hasMaterial(s) {
		c.Fill, c.Ink, c.Edge = a.theme.Paint(s.Surface, a.state)
	}
	return c
}

// Colors returns n's target colors at rest.
func (n *Node) Colors() Colors { return colorsOf(n.appearance()) }

// Fade returns the starting colors and progress in [0, 1] for n's active color
// transition, or ok=false if no color transition is active.
func (n *Node) Fade() (from Colors, progress float64, ok bool) {
	if !n.isFading() {
		return Colors{}, 1, false
	}
	m := n.motion
	return m.colors, min(max(m.fade.at, 0), 1), true
}

// Toward interpolates each color field from c toward o by fraction t. A color
// set on only one side fades in or out; callers should pre-fill inherited
// colors (such as an ancestor's FG) before calling Toward.
func (c Colors) Toward(o Colors, t float64) Colors {
	mix := func(from *style.Color, to style.Color) {
		if *from != to {
			*from = style.Color(chroma.Gradient(t, []style.Color{*from, to}))
		}
	}
	mix(&c.FG, o.FG)
	mix(&c.BG, o.BG)
	mix(&c.Border, o.Border)
	for i := range c.Borders {
		mix(&c.Borders[i], o.Borders[i])
	}
	mix(&c.Shadow, o.Shadow)
	mix(&c.Fill, o.Fill)
	mix(&c.Ink, o.Ink)
	mix(&c.Edge, o.Edge)
	return c
}
