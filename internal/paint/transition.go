package paint

import (
	"cmp"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Snapshot returns a copy of the cells in r as the last frame has them, with what [Painter.Show] has drawn over it
// since. It is blank outside of the frame, and before the first one.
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

// half returns what is left of a wide grapheme in one of its cells.
func half(cell graphics.Cell) graphics.Cell {
	return graphics.Cell{Ink: style.Ink{BG: cell.BG}}
}

// Show draws b over the last frame with its corner at the point at, until the next [Painter.Paint] draws what is
// there again. It is for the pictures of a view transition. They have no images in them, so those that are there do
// not show for as long.
func (p *Painter) Show(at style.Point, b *graphics.Buffer) {
	r := style.Rect{Point: at, Size: b.Size}.Intersect(p.whole())
	if r.Empty() {
		return
	}
	dark := p.tree == nil || isDark(p.tree.Root().Theme())
	// A wide character that the picture covers one half of loses the other one as well.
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

// Change is what happens to a view in a transition.
type Change uint8

// Changes.
const (
	Update Change = iota // It has looked different, or been somewhere else. Both pictures are of the view.
	Enter                // It appears. The picture of before is of what was there without it.
	Exit                 // It goes. The picture of after is of what is there without it.
)

// Animate draws into out how a view gets from the picture old to the picture now, at a progress from 0 to 1. The three
// begin at the same corner. Where neither of the pictures reaches, out stays as it is, so it has to have what is behind
// the view there.
//
// Slide moves a view that enters in from a side, and one that exits out past it. What updates comes in from the side
// and pushes what was there out on the other one. Wipe uncovers from the side on, and an exit covers up towards it.
// Without a side they take the right one, and a corner is two sides at once.
//
// The colors in the pictures have to be opaque, as they are in those of [Painter.Snapshot].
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

// paste copies the part of b that is in part to out, moved by the given cells.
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

// towards returns how far a share of size is in the direction of side.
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
		// The one is right behind the other.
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

// fade mixes the backgrounds of two pictures. A character that both have at the same place changes its color, and any
// other sinks into the background before the new one comes out of it.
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
			cell.BG, cell.UnderlineColor = bg, style.NoColor // The line fades with the text.
			row[x] = cell
		}
	}
	for y := range size.H { // A picture that ends in the middle of out may have cut a wide character there.
		row := out.Cells[y*out.W : (y+1)*out.W]
		for x := range row {
			if isWide(&row[x]) && (x+1 == len(row) || row[x+1].Text != "") {
				row[x] = half(row[x])
			}
		}
	}
}
