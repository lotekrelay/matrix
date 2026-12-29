package paint

import (
	"image"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// Options configures how a frame is painted.
type Options struct {
	// Page sets the backdrop color behind the tree. When unset, unpainted cells
	// use the terminal's default background.
	Page style.Color

	// FG and BG supply the terminal's default foreground and background colors
	// for alpha blending. When unset, the root theme's colors are used instead.
	FG, BG style.Color

	Images ImageKind   // Terminal image capability; [NoImages] forces Text Mode regardless of theme.
	Cell   image.Point // Cell dimensions in pixels; defaults to 10x20 when zero.

	// Colorless indicates a terminal without color support, replacing filled
	// half-block border edges with thin edge lines.
	Colorless bool

	// Rejected reports whether the terminal cannot display img, causing the
	// painter to render that element in cells instead. It is called only when
	// painting an image. A nil function accepts all images.
	Rejected func(img *screen.Image) bool

	Caret    *dom.Node     // Focused node whose text caret should be displayed, or nil.
	Overlays []Overlay     // Top-level overlays painted after the tree, back to front.
	Now      time.Duration // Monotonic timestamp driving skeleton pulses and ripples.
	Full     bool          // Forces a full repaint regardless of tracked damage.
}

// Result summarizes the outcome of painting a frame.
type Result struct {
	Changed bool         // True if the frame differs from the previous one.
	Damage  []style.Rect // Repainted rectangles; valid until the next [Painter.Paint] call.

	// Next is the duration until an animated skeleton or ripple requires another
	// frame, or 0 if none is active. Style transitions are excluded because
	// [dom.Tree.Advance] schedules them separately.
	Next time.Duration
}

// Painter incrementally renders frames of a [dom.Tree]. The zero value is ready
// to use and must only be accessed from the tree's goroutine.
type Painter struct {
	brush

	painted  bool // True after at least one frame has been painted.
	tree     *dom.Tree
	page     style.Color
	caret    screen.Caret
	overlays []Overlay
	frame    *screen.Frame // Most recent output frame, updated if [Painter.Show] cuts images.
	touched  []style.Rect  // Regions overwritten by [Painter.Show] since the last Paint.

	damage   damage
	stale    []*dom.Node // Nodes with stale layer caches to settle after painting.
	released []*dom.Node
}

// Paint updates the retained canvas with changes in the laid-out tree t and
// populates f for a screen of the given size.
//
// The cell buffer and image slice in f are owned by p and remain valid until
// the next call to Paint.
func (p *Painter) Paint(t *dom.Tree, size style.Size, f *screen.Frame, o *Options) Result {
	theme := t.Root().Theme()
	pulse, phase, fg, bg := p.pulse, p.phase, p.fg, p.bg
	kind, cell, colorless := p.kind, p.cell, p.colorless
	p.begin(o, theme)
	p.keeps = true
	page := p.ground(o.Page, isDark(theme))
	size.W, size.H = max(size.W, 0), max(size.H, 0)
	full := o.Full || !p.painted || p.tree != t || p.Size != size || p.page != page || p.fg != fg || p.bg != bg ||
		p.kind != kind || p.cell != cell || p.colorless != colorless

	p.collect(t, o, pulse, phase)
	if full {
		p.epoch++ // Invalidate cached layers after global environment or size changes.
	}
	regions := p.damage.merge(style.Rect{Size: size})
	total := 0
	for _, r := range regions {
		total += area(r)
	}
	if full || 2*total > size.W*size.H || !p.paintRegions(regions, t, o) {
		clear(p.images)
		p.images = p.images[:0]
		resize(&p.Buffer, size)
		p.open(p.whole(), page)
		p.paintTree(t, o)
		p.damage.rects = append(p.damage.rects[:0], p.whole())
	}
	p.settleStale()
	p.painted, p.tree, p.page = true, t, page

	caret := p.caretOf(t, o.Caret, o)
	result := Result{
		Changed: full || len(p.damage.rects) > 0 || caret != p.caret,
		Damage:  p.damage.rects,
	}
	result.Next = p.untilNext(o)
	p.caret = caret
	f.Cells, f.Images, f.Caret = &p.Buffer, p.images, caret
	f.NoScroll = !full && !p.damage.moved
	p.frame = f
	return result
}

// untilNext returns the shortest delay until any visible skeleton or ripple advances, or 0 if none.
func (p *Painter) untilNext(o *Options) (next time.Duration) {
	note := func(st *style.Style) {
		wait := untilRipple(o.Now)
		if st.Material == style.Skeleton {
			wait = untilPulse(o.Now)
		}
		if next == 0 || wait < next {
			next = wait
		}
	}
	for _, n := range p.pulses {
		if !n.Paint.Own.Empty() {
			note(n.Style())
		}
	}
	for i := range o.Overlays {
		if o.Overlays[i].pulses() {
			note(o.Overlays[i].Style)
		}
	}
	return next
}

// collect gathers damage from released nodes, tree changes, overlays, and animations since pulse and phase.
func (p *Painter) collect(t *dom.Tree, o *Options, pulse, phase float64) {
	p.damage.rects, p.damage.moved = p.damage.rects[:0], false
	for _, r := range p.touched {
		p.damage.addText(r)
	}
	p.touched = p.touched[:0]

	p.released = t.TakeReleased(p.released[:0])
	for _, n := range p.released {
		n.Paint.Data = nil
	}
	clear(p.released)
	orphans := len(p.damage.rects)
	p.damage.rects = t.TakeOrphans(p.damage.rects)
	if len(p.damage.rects) > orphans {
		p.damage.moved = true
	}
	p.addTree(t.Root())
	for _, layer := range t.Layers() {
		p.addTree(layer)
	}
	p.addPulses(pulse, phase)
	p.addOverlays(o.Overlays, p.pulse != pulse || p.phase != phase)
}

// paintRegions repaints each dirty region, expanding on clipped graphemes or images.
// It returns false if any region exceeds [maxAttempts], signaling a full repaint.
func (p *Painter) paintRegions(regions []style.Rect, t *dom.Tree, o *Options) bool {
	for i, r := range regions {
		for attempt := 0; ; attempt++ {
			regions[i] = p.open(r, p.page)
			p.paintTree(t, o)
			if !p.isShort() {
				break
			}
			if attempt == maxAttempts {
				return false
			}
			r = p.grow()
		}
	}
	return true
}

// Print renders a laid-out tree t into a standalone frame of the given size
// without mutating any [Painter] state.
func Print(t *dom.Tree, size style.Size, o *Options) screen.Frame {
	var b brush
	theme := t.Root().Theme()
	b.begin(o, theme)
	resize(&b.Buffer, size)
	b.open(b.whole(), b.ground(o.Page, isDark(theme)))
	b.paintTree(t, o)
	cells := graphics.Buffer{Size: b.Size, Cells: b.Cells}
	return screen.Frame{Cells: &cells, Images: b.images, Caret: b.caretOf(t, o.Caret, o)}
}
