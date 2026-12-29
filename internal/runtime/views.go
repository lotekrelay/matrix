package runtime

import (
	"math"
	"slices"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// animations tracks active view transitions in paint order (back to front).
type animations struct {
	all []*animation
}

// animation blends a view from its pre-commit snapshot to the live rendered
// frame. It paints over the completed frame and re-snapshots the target region
// each tick so ongoing updates inside the view stay live during the transition.
type animation struct {
	view   *fiber.View
	how    style.Animation
	draw   func(out, old, now *graphics.Buffer, progress float64)
	change paint.Change
	glide
	cleanup state.Cleanup

	from   style.Rect       // Visible bounds of the view before the commit.
	old    *graphics.Buffer // Pre-commit snapshot of the view (or its background when entering).
	behind *graphics.Buffer // Pre-commit snapshot of the destination rect for moving views.
	now    *graphics.Buffer // Live snapshot of the destination rect from the current frame.
	to     style.Rect
}

// viewEvent classifies the lifecycle change triggering a view transition.
type viewEvent uint8

const (
	viewUpdates viewEvent = iota
	viewEnters
	viewExits
	viewShares
)

// of returns the animation configured in a for e, falling back to a.Default.
func (e viewEvent) of(a *element.Animations) style.Animation {
	own := [...]style.Animation{viewUpdates: a.Update, viewEnters: a.Enter, viewExits: a.Exit, viewShares: a.Share}[e]
	if own == (style.Animation{}) {
		return a.Default
	}
	return own
}

// callback returns the lifecycle callback in p for e.
func (e viewEvent) callback(p *element.ViewTransitionProps) func(types []string) state.Cleanup {
	return [...]func([]string) state.Cleanup{
		viewUpdates: p.OnUpdate, viewEnters: p.OnEnter, viewExits: p.OnExit, viewShares: p.OnShare,
	}[e]
}

func (e viewEvent) change() paint.Change {
	switch e {
	case viewEnters:
		return paint.Enter
	case viewExits:
		return paint.Exit
	}
	return paint.Update
}

// choose selects the animation for e given active transition types. Type-specific
// overrides in p.ByType take precedence; any matching [style.EffectNone]
// disables the transition.
func (e viewEvent) choose(p *element.ViewTransitionProps, types []string) style.Animation {
	how := e.of(&p.Animations)
	found := false
	for _, name := range types {
		byType, ok := p.ByType[name]
		if !ok {
			continue
		}
		special := e.of(&byType)
		if special.Effect == style.EffectNone {
			return special
		}
		if !found && special != (style.Animation{}) {
			how, found = special, true
		}
	}
	if how.Motion == (style.Motion{}) {
		how.Motion = style.Smooth
	}
	return how
}

// viewBox records a view's layout and visible bounds prior to a commit.
type viewBox struct {
	bounds  style.Rect
	visible style.Rect
}

func boxOf(v *fiber.View) (b viewBox) {
	for _, instance := range v.Instances {
		n := instance.(*dom.Node)
		b.bounds, b.visible = b.bounds.Union(n.Bounds()), b.visible.Union(n.Visible())
	}
	return b
}

// before records pre-commit bounds for exiting and staying views while the
// painter still holds the previous frame.
func (a *animations) before(v *fiber.Views) {
	for _, views := range [...][]*fiber.View{v.Exit, v.Stay} {
		for _, view := range views {
			view.Data = boxOf(view)
		}
	}
}

// after matches shared, updated, exiting, and entering views from a commit and
// starts their transitions.
func (a *animations) after(r *Root, v *fiber.Views) {
	named := make(map[string]*fiber.View)
	for _, view := range v.Exit {
		if name := view.Props.(element.ViewTransitionProps).Name; name != "" {
			named[name] = view
		}
	}
	shared := make(map[*fiber.View]*fiber.View) // Maps entering view to its matching exiting twin.
	gone := make(map[*fiber.View]bool)
	for _, view := range v.Enter {
		name := view.Props.(element.ViewTransitionProps).Name
		if twin := named[name]; twin != nil && !gone[twin] {
			shared[view], gone[twin] = twin, true
		}
	}

	for _, view := range v.Stay {
		was, is := view.Data.(viewBox), boxOf(view)
		if view.Mutated || was.bounds != is.bounds {
			a.start(r, view, v.Types, was, is, viewUpdates)
		}
	}
	for _, view := range v.Exit {
		if view.Outermost && !gone[view] {
			was := view.Data.(viewBox)
			a.start(r, view, v.Types, was, was, viewExits)
		}
	}
	for _, view := range v.Enter {
		is := boxOf(view)
		if twin := shared[view]; twin != nil {
			a.start(r, view, v.Types, twin.Data.(viewBox), is, viewShares)
		} else if view.Outermost {
			a.start(r, view, v.Types, is, is, viewEnters)
		}
	}
}

// start begins a view transition unless disabled, instant, or fully off-screen.
func (a *animations) start(r *Root, view *fiber.View, types []string, was, is viewBox, e viewEvent) {
	a.end(r, func(o *animation) bool { return o.view.Fiber == view.Fiber })
	props := view.Props.(element.ViewTransitionProps)
	how := e.choose(&props, types)
	level := r.tree.Root().Theme().Motion
	if e != viewExits && len(view.Instances) > 0 {
		level = view.Instances[0].(*dom.Node).Theme().Motion
	}
	if how.Effect == style.EffectNone || !moves(how.Motion, level) || was.visible.Empty() && is.visible.Empty() {
		return
	}
	n := &animation{
		view: view, how: how, draw: props.Draw, change: e.change(), from: was.visible, to: is.visible,
		old: r.painter.Snapshot(was.visible),
	}
	switch {
	case n.from.Empty(): // View was previously clipped off-screen; treat as an enter.
		n.from, n.change, n.old = n.to, paint.Enter, r.painter.Snapshot(n.to)
	case n.to.Empty():
		n.to, n.change = n.from, paint.Exit
	case n.from != n.to:
		n.behind = r.painter.Snapshot(n.to)
	}
	n.head(1)
	if on := e.callback(&props); on != nil {
		r.fibers.Guard(view.Fiber, func() { n.cleanup = on(types) })
	}
	a.all = append(a.all, n)
}

// step advances active transitions by dt and completes any that have finished.
func (a *animations) step(r *Root, dt time.Duration) {
	a.end(r, func(n *animation) bool { return n.step(n.how.Motion, dt) })
}

// end removes transitions matching match and runs their cleanup callbacks.
func (a *animations) end(r *Root, match func(n *animation) bool) {
	var over []*animation
	a.all = slices.DeleteFunc(a.all, func(n *animation) bool {
		if !match(n) {
			return false
		}
		over = append(over, n)
		return true
	})
	for _, n := range over {
		r.redraw = true
		if n.cleanup != nil {
			r.fibers.Guard(n.view.Fiber, n.cleanup)
		}
	}
}

// show composites active view transitions over the freshly painted frame.
func (a *animations) show(p *paint.Painter) {
	for _, n := range a.all {
		if n.view.Fiber.Visible() && n.change != paint.Exit {
			if is := boxOf(n.view).visible; !is.Empty() && is != n.to {
				n.to = is // Track destination movement caused by concurrent layout changes.
			}
		}
		n.now = p.Snapshot(n.to)
	}
	for _, n := range a.all {
		if n.behind != nil {
			p.Show(n.to.Point, n.behind)
		}
	}
	for _, n := range a.all {
		n.show(p)
	}
}

func (n *animation) show(p *paint.Painter) {
	progress := min(max(n.value, 0), 1)
	between := func(from, to int) int { return from + int(math.Round(float64(to-from)*progress)) }
	r := style.Rect{
		Point: style.Point{X: between(n.from.X, n.to.X), Y: between(n.from.Y, n.to.Y)},
		Size:  style.Size{W: between(n.from.W, n.to.W), H: between(n.from.H, n.to.H)},
	}
	out := p.Snapshot(r)
	if n.draw != nil {
		n.draw(out, n.old, n.now, progress)
	} else {
		p.Animate(out, n.old, n.now, n.how, n.change, progress)
	}
	p.Show(r.Point, out)
}
