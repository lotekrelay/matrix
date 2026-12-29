package paint

import (
	"cmp"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Snapshot copies the cells in r from the last painted frame, including any
// buffers stamped by [Painter.Show]. Cells outside the frame (or before the
// first paint) are blank.
func (p *Painter) Snapshot(r style.Rect) *graphics.Buffer {
	b := graphics.NewBuffer(r.Size)
	inside := r.Intersect(p.whole())
	for y := inside.Y; y < inside.Bottom(); y++ {
		from, to := p.row(y), b.Cells[(y-r.Y)*b.W:]
		copy(to[inside.X-r.X:], from[inside.X:inside.Right()])
		if reachesAcross(from, inside.X) {
			to[inside.X-r.X] = half(to[inside.X-r.X])
		}
		if last := inside.Right() - 1; isWide(&from[last]) {
			to[last-r.X] = half(to[last-r.X])
		}
	}
	return b
}

// half returns a blank cell preserving cell.BG for a split wide grapheme.
func half(cell graphics.Cell) graphics.Cell {
	return graphics.Cell{Ink: style.Ink{BG: cell.BG}}
}

// Show temporarily stamps b onto the last frame at origin at for view
// transitions, hiding intersecting terminal images until the next
// [Painter.Paint] repaints the region.
func (p *Painter) Show(at style.Point, b *graphics.Buffer) {
	r := style.Rect{Point: at, Size: b.Size}.Intersect(p.whole())
	if r.Empty() {
		return
	}
	dark := p.tree == nil || isDark(p.tree.Root().Theme())
	// Expand damage by 1 column on each side to repaint wide graphemes split at the edge.
	p.touched = append(p.touched, style.Rect{
		Point: style.Point{X: r.X - 1, Y: r.Y}, Size: style.Size{W: r.W + 2, H: r.H},
	})
	p.region, p.clip = p.whole(), r
	p.fill(r, p.page)
	p.stamp(b, at, style.NoColor, dark)
	if p.frame != nil {
		p.frame.Images = p.images
	}
}

// Change describes a view's role in a transition animation.
type Change uint8

// Change values for [Painter.Animate].
const (
	Update Change = iota // View changed in place; old and now are both snapshots of the view.
	Enter                // View is appearing; old is the backdrop without the view.
	Exit                 // View is disappearing; now is the backdrop without the view.
)

// Animate blends a view transition from old to now into out at progress in [0, 1].
// All three buffers share the same top-left origin. Cells outside both old and
// now are left untouched in out, so out should hold the underlying backdrop.
//
// Slide moves an entering view in from how.Side, moves an exiting view out toward
// how.Side, and pushes old out with now on an update. Wipe reveals from how.Side
// on enter or update and conceals toward how.Side on exit. A zero side defaults
// to [style.Right]; combining two sides animates diagonally.
//
// All colors in old and now must be opaque, as produced by [Painter.Snapshot].
func (p *Painter) Animate(out, old, now *graphics.Buffer, how style.Animation, change Change, progress float64) {
	if how.Effect == style.EffectNone || !(progress < 1) {
		progress = 1
	}
	if progress <= 0 {
		paste(out, old, style.Point{}, style.Rect{Size: old.Size})
		return
	}
	if progress == 1 {
		paste(out, now, style.Point{}, style.Rect{Size: now.Size})
		return
	}
	side := how.Side
	if side == 0 {
		side = style.Right
	}
	switch how.Effect {
	case style.Slide:
		slide(out, old, now, side, change, progress)
	case style.Wipe:
		wipe(out, old, now, side, change, progress)
	default:
		p.fade(out, old, now, progress)
	}
}

// paste copies the region part of b into out shifted by offset by, splitting cut wide graphemes.
func paste(out, b *graphics.Buffer, by style.Point, part style.Rect) {
	part = part.Intersect(style.Rect{Size: b.Size})
	r := part.Add(by).Intersect(style.Rect{Size: out.Size})
	for y := r.Y; y < r.Bottom(); y++ {
		row, from := out.Cells[y*out.W:(y+1)*out.W], b.Cells[(y-by.Y)*b.W:(y-by.Y+1)*b.W]
		split(row, r.X)
		split(row, r.Right())
		copy(row[r.X:r.Right()], from[r.X-by.X:])
		if reachesAcross(from, r.X-by.X) {
			row[r.X] = half(row[r.X])
		}
		if last := r.Right() - 1; isWide(&row[last]) {
			row[last] = half(row[last])
		}
	}
}

// towards returns the cell offset of share*size in the direction of side.
func towards(side style.Side, size style.Size, share float64) (by style.Point) {
	w, h := int(math.Round(float64(size.W)*share)), int(math.Round(float64(size.H)*share))
	if side.Has(style.Right) {
		by.X += w
	}
	if side.Has(style.Left) {
		by.X -= w
	}
	if side.Has(style.Bottom) {
		by.Y += h
	}
	if side.Has(style.Top) {
		by.Y -= h
	}
	return by
}

func slide(out, old, now *graphics.Buffer, side style.Side, change Change, progress float64) {
	all := style.Rect{Size: style.Size{W: max(old.W, now.W), H: max(old.H, now.H)}}
	switch change {
	case Enter:
		paste(out, old, style.Point{}, all)
		paste(out, now, towards(side, now.Size, 1-progress), all)
	case Exit:
		paste(out, now, style.Point{}, all)
		paste(out, old, towards(side, old.Size, progress), all)
	default:
		// Place old immediately ahead of now so now pushes old off-screen.
		in, whole := towards(side, all.Size, 1-progress), towards(side, all.Size, 1)
		paste(out, old, in.Add(style.Point{X: -whole.X, Y: -whole.Y}), all)
		paste(out, now, in, all)
	}
}

func wipe(out, old, now *graphics.Buffer, side style.Side, change Change, progress float64) {
	view, behind, share := now, old, progress
	if change == Exit {
		view, behind, share = old, now, 1-progress
	}
	paste(out, behind, style.Point{}, style.Rect{Size: behind.Size})
	part := style.Rect{Size: view.Size}
	away := towards(side, view.Size, 1-share)
	paste(out, view, style.Point{}, part.Add(away))
}

// fade cross-fades backgrounds between old and now. Matching graphemes interpolate
// foreground colors directly; changing graphemes fade into the blended background
// during the first half and emerge during the second half.
func (p *Painter) fade(out, old, now *graphics.Buffer, progress float64) {
	size := style.Size{W: min(max(old.W, now.W), out.W), H: min(max(old.H, now.H), out.H)}
	for y := range size.H {
		row := out.Cells[y*out.W : (y+1)*out.W]
		for x := range size.W {
			at := style.Point{X: x, Y: y}
			from, to := row[x], row[x]
			if x < old.W && y < old.H {
				from = old.At(at)
			}
			if x < now.W && y < now.H {
				to = now.At(at)
			}
			bg := from.BG
			if from.BG != to.BG {
				bg = style.Mix(cmp.Or(from.BG, p.bg), cmp.Or(to.BG, p.bg), progress)
			}
			fg, ground := cmp.Or(from.FG, p.fg), cmp.Or(bg, p.bg)
			var cell graphics.Cell
			switch {
			case from.Text == to.Text && from.Width == to.Width:
				cell = to
				if cell.FG = from.FG; from.FG != to.FG {
					cell.FG = style.Mix(fg, cmp.Or(to.FG, p.fg), progress)
				}
			case progress < 0.5:
				cell = from
				cell.FG = style.Mix(fg, ground, 2*progress)
			default:
				cell = to
				cell.FG = style.Mix(ground, cmp.Or(to.FG, p.fg), 2*progress-1)
			}
			cell.BG, cell.UnderlineColor = bg, style.NoColor // Let underline inherit the fading foreground color.
			row[x] = cell
		}
	}
	for y := range size.H { // Blank any wide grapheme left incomplete where old or now ended inside out.
		row := out.Cells[y*out.W : (y+1)*out.W]
		for x := range row {
			if isWide(&row[x]) && (x+1 == len(row) || row[x+1].Text != "") {
				row[x] = half(row[x])
			}
		}
	}
}
