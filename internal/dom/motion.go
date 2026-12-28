package dom

import (
	"time"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/spring"
	"github.com/lotekrelay/matrix/style"
)

// motion is what the transition of a node is moving.
type motion struct {
	place travel
	from  boxAt // Where the place moves from.
	to    boxAt

	fade   travel
	colors Colors // The colors that the fade starts from.

	elapsed time.Duration // Time since the node last rested.
	listed  bool          // It is among the moving nodes of the tree.
	dropped bool          // It has been stopped, and is not to be reported.
}

// travel is a movement on its way from 0 to 1. A spring can overshoot.
type travel struct {
	on    bool
	at    float64
	speed float64
	spent time.Duration
}

// boxAt is the place and size of a box in fractions of cells, from the corner of its parent.
type boxAt [4]float64

func newBoxAt(r style.Rect) boxAt {
	return boxAt{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}
}

// toward returns the box a share t of the way from b to o.
func (b boxAt) toward(o boxAt, t float64) boxAt {
	for i := range b {
		b[i] += (o[i] - b[i]) * t
	}
	return b
}

// cells returns b in whole cells.
func (b boxAt) cells() style.Rect {
	return style.Rect{
		Point: style.Point{X: pack.RoundDim(b[0]), Y: pack.RoundDim(b[1])},
		Size:  style.Size{W: max(0, pack.RoundDim(b[2])), H: max(0, pack.RoundDim(b[3]))},
	}
}

// start sets t off, from where it is with some speed.
func (t *travel) start(speed float64) { *t = travel{on: true, speed: speed} }

// step moves t on by dt as m has it, and reports whether it has arrived.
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

// transition returns how n moves, or false if it is wherever it goes at once.
func (n *Node) transition() (style.Motion, bool) {
	m := n.shown.style.Transition
	theme := n.inherits.theme
	return m, m != (style.Motion{}) && m.Duration >= 0 && theme != nil && theme.Motion != style.MotionReduced
}

// glide returns the box that n has right now, on its way to its slot, and the most that it could have had.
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

// headFor moves n from the box was, or wherever it is on its way there, to another one.
func (n *Node) headFor(was, to style.Rect) {
	m := n.anyMotion()
	from, speed := newBoxAt(was), 0.0
	target := newBoxAt(to)
	if m.place.on {
		// It turns to the new place with as much of its speed as goes there.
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

// box returns the box that a movement has got to, from the corner of the parent.
func (m *motion) box() style.Rect { return m.from.toward(m.to, m.place.at).cells() }

// anyMotion returns the motion of n, and makes one if there is none.
func (n *Node) anyMotion() *motion {
	if n.motion == nil {
		n.motion = new(motion)
	}
	return n.motion
}

// isResizing reports whether n is on its way to another size.
func (n *Node) isResizing() bool {
	m := n.motion
	return m != nil && m.place.on && m.box().Size != m.to.cells().Size
}

// setOff has [Tree.Advance] move n from now on.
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

// halt stops n where it is to go, without that being reported.
func (n *Node) halt() {
	if m := n.motion; m != nil {
		m.place.on, m.fade.on, m.dropped = false, false, true
	}
}

// isFading reports whether the colors of n are on their way to others.
func (n *Node) isFading() bool { return n.motion != nil && n.motion.fade.on }

// fade starts a transition from the colors that n had before to those that it has now. If n does not move any longer it
// calls off what is on its way instead, and returns what that changes.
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

// Advance moves everything that is in transition on by dt, the time since the last frame. After a rest that is the time
// of a single frame. It reports whether anything is still on its way, and so needs another frame. The nodes then have
// to be laid out and painted.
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

// Moving reports whether anything is in transition, and so whether the tree needs [Tree.Advance] with every frame.
func (t *Tree) Moving() bool { return len(t.moving) > 0 }

// Finished returns the nodes whose transition the last [Tree.Advance] has brought to its end. The slice is good until
// the next one.
func (t *Tree) Finished() []Arrival { return t.finished }

// Colors are the colors of a node that fade in a transition. Zero is none.
type Colors struct {
	FG, BG  style.Color
	Border  style.Color    // Color of the border,
	Borders [4]style.Color // and of its top, right, bottom and left side, where they differ from that.
	Shadow  style.Color

	// The colors that the theme has for the surface of the node in its state, if it has a material: what it is filled
	// with, the text on it, and its edge. Those above come before them where they are set.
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

// Colors returns the colors that n has once it is at rest.
func (n *Node) Colors() Colors { return colorsOf(n.appearance()) }

// Fade returns the colors that n fades from and how far it has got, from 0 to 1. If it is false there is nothing to
// fade.
func (n *Node) Fade() (from Colors, progress float64, ok bool) {
	if !n.isFading() {
		return Colors{}, 1, false
	}
	m := n.motion
	return m.colors, min(max(m.fade.at, 0), 1), true
}

// Toward returns the colors a share t of the way from c to o. A color that only one of them has fades in or out. Where
// the other has something behind it that shows instead, such as an FG that comes from around the node, fill that in
// before.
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
