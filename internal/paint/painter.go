package paint

import (
	"image"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// Options are what a frame depends on beside the tree.
type Options struct {
	// Page is what is behind everything. Not set, it is the terminal's own background.
	Page style.Color

	// FG and BG are what the terminal's own colors are, if that is known. They are only used to mix other colors with
	// them. Otherwise the theme of the root stands in for them.
	FG, BG style.Color

	Images ImageKind   // Where images can be shown. Without it, all is drawn as in Text Mode, whatever the theme says.
	Cell   image.Point // Size of a cell in pixels; not set, it is 10 by 20.
	// Colorless is for a terminal that shows no colors. What a surface is filled with does not show there, so a line
	// stands in for the half cells at its edge.
	Colorless bool
	// Rejected reports whether the terminal does not take an image, which is then drawn in cells. It is only asked when
	// the image is painted. Nil is for a terminal that takes all.
	Rejected func(img *screen.Image) bool

	Caret    *dom.Node     // The node whose text caret shows, if it has one, or nil.
	Overlays []Overlay     // What is above everything else, the topmost last.
	Now      time.Duration // The time on any clock, by which placeholders pulse and ripples run.
	Full     bool          // Paints everything again, whatever has changed.
}

// Result is what painting a frame has come to.
type Result struct {
	Changed bool         // The frame is not the same as the last one.
	Damage  []style.Rect // The parts that were painted again. They are good until the next frame.

	// Next is the time until something will look different without any change to the tree, and so needs another frame.
	// It is 0 if nothing will. Transitions are not in it, since [dom.Tree.Advance] tells about them.
	Next time.Duration
}

// Painter paints the frames of a tree. The zero Painter is ready to use. It belongs to the goroutine of its tree.
type Painter struct {
	brush

	painted  bool // The canvas has the last frame.
	tree     *dom.Tree
	page     style.Color
	caret    screen.Caret
	overlays []Overlay
	frame    *screen.Frame // The last one, whose images [Painter.Show] cuts.
	touched  []style.Rect  // Where [Painter.Show] has drawn over the last frame.

	damage   damage
	stale    []*dom.Node // Nodes whose layer is out of date.
	released []*dom.Node
}

// Paint paints what has changed in t since the last call, and has f show the whole of it on a screen of the given size.
// The tree has to be laid out.
//
// The cells and the images of f belong to the painter and are good until the next call.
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
		p.epoch++ // Layers have been painted on something else.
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

// untilNext returns how long it takes until a placeholder or a ripple that shows looks different, or 0 without any.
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

// collect finds out what has to be painted, where pulse and phase are those of the last frame.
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

// paintRegions paints what is in regions. It reports false if that does not work out, and everything has to be painted.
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

// Print paints t, which has to be laid out, in a frame of the given size. It can be used on a tree that a [Painter]
// paints as well, which takes no notice of it.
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
