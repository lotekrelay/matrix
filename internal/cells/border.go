package cells

import (
	"math"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const allSides = style.Top | style.Right | style.Bottom | style.Left

// Border draws border along the inside edges of r.
func Border[C ~Cell](size style.Size, cells *[]C, r style.Rect, border style.Border) {
	glyphs, ok := frameGlyphs(border.Frame)
	r.W, r.H = min(r.W, math.MaxInt32), min(r.H, math.MaxInt32)
	visible := r.Intersect(style.Rect{Size: size})
	if !ok || visible.Empty() {
		return
	}
	if border.Sides == 0 {
		border.Sides = allSides
	}
	last := style.Point{X: r.Right() - 1, Y: r.Bottom() - 1}
	draw := func(row []C, x, y int) {
		if side := sideAt(r, last, x, y) & border.Sides; side != 0 {
			side = oneCorner(side)
			put(row, x, glyphs[side], 1, &style.Ink{FG: borderColor(&border, r, side, x, y)})
		}
	}
	for y := visible.Y; y < visible.Bottom(); y++ {
		row := rowAt(size, cells, y)
		if y == r.Y || y == last.Y {
			for x := visible.X; x < visible.Right(); x++ {
				draw(row, x, y)
			}
			continue
		}
		if r.X >= 0 {
			draw(row, r.X, y)
		}
		if last.X != r.X && last.X < size.W {
			draw(row, last.X, y)
		}
	}
	if border.Title != "" && border.Sides&style.Top != 0 {
		writeTitle(size, cells, r, &border)
	}
}

// defaultTitleInset is the default cell offset from the frame corner to the
// first character of a border title (one border cell plus one padding space).
const defaultTitleInset = 2

// writeTitle renders border.Title onto the top edge of r, padded by one space
// on each side and aligned according to border.TitleAlign and border.TitleInset.
func writeTitle[C ~Cell](size style.Size, cells *[]C, r style.Rect, border *style.Border) {
	left, right := r.X, r.Right() // Horizontal bounds excluding drawn corners.
	if border.Sides&style.Left != 0 {
		left++
	}
	if border.Sides&style.Right != 0 {
		right--
	}
	title, _, _ := strings.Cut(border.Title, "\n")
	title = printable(title)
	if title == "" || right-left < 3 {
		return
	}
	title = " " + text.Truncate(title, right-left-2, "…") + " "
	ink := style.Ink{FG: border.Color, Attrs: style.Bold}
	if border.Colors[0] != style.NoColor {
		ink.FG = border.Colors[0]
	}
	spans, dir := text.Reorder([]text.Span{{Text: title, Ink: ink}}, style.DirAuto)

	width := uni.Width(title)
	inset, ok := border.TitleInset.Resolve(right - left)
	if !ok {
		inset = defaultTitleInset
	}
	x := left + inset - 1
	switch {
	case border.TitleAlign == style.Center:
		x = left + (right-left-width)/2
	case border.TitleAlign == style.End, border.TitleAlign == style.AlignAuto && dir == style.DirRTL:
		x = right - inset - width + 1
	}
	Write(size, cells, style.Point{X: max(left, min(x, right-width)), Y: r.Y}, spans)
}

// frameGlyphs splits frame into its eight border glyphs indexed by side mask.
// It returns false if frame does not contain exactly eight grapheme clusters.
func frameGlyphs(frame style.Frame) (glyphs [allSides]string, ok bool) {
	order := [...]style.Side{
		style.Top | style.Left, style.Top, style.Top | style.Right,
		style.Left, style.Right,
		style.Bottom | style.Left, style.Bottom, style.Bottom | style.Right,
	}
	rest, state := string(frame), -1
	for _, side := range order {
		if rest == "" {
			return glyphs, false
		}
		var width int
		glyphs[side], rest, width, state = uni.NextCluster(rest, state)
		if width != 1 {
			glyphs[side] = " " // Only single-cell glyphs keep border columns aligned.
		}
	}
	return glyphs, rest == ""
}

// sideAt returns the bitmask of edges of r that contain (x, y), where last is
// r's bottom-right cell.
func sideAt(r style.Rect, last style.Point, x, y int) (side style.Side) {
	if y == r.Y {
		side |= style.Top
	}
	if y == last.Y {
		side |= style.Bottom
	}
	if x == r.X {
		side |= style.Left
	}
	if x == last.X {
		side |= style.Right
	}
	return side
}

// oneCorner resolves opposite-side overlap on single-row or single-column
// rectangles by preferring top over bottom and left over right.
func oneCorner(side style.Side) style.Side {
	if side&style.Top != 0 {
		side &^= style.Bottom
	}
	if side&style.Left != 0 {
		side &^= style.Right
	}
	return side
}

// borderColor resolves the border color at (x, y) on side.
// Corner cells prefer top and bottom colors over left and right colors.
func borderColor(border *style.Border, r style.Rect, side style.Side, x, y int) style.Color {
	for _, i := range [...]int{0, 2, 3, 1} {
		if c := border.Colors[i]; side&(1<<i) != 0 && c != style.NoColor {
			return c
		}
	}
	if len(border.Gradient) == 0 {
		return border.Color
	}
	around := perimeter(r.Size)
	at := (clockwise(r, side, x, y) + border.GradientOffset) % around
	if at < 0 {
		at += around
	}
	return style.Gradient(float64(at)/float64(max(1, around-1)), border.Gradient...)
}

// perimeter returns the number of border cells around a rectangle of size.
func perimeter(size style.Size) int {
	switch {
	case size.W == 1:
		return size.H
	case size.H == 1:
		return size.W
	}
	return 2*(size.W+size.H) - 4
}

// clockwise returns the clockwise distance in cells along r's perimeter from
// the top-left corner to (x, y).
func clockwise(r style.Rect, side style.Side, x, y int) int {
	right, down := r.W-1, r.H-1
	switch {
	case r.H == 1 || side&style.Top != 0:
		return x - r.X
	case r.W == 1:
		return y - r.Y
	case side&style.Right != 0:
		return right + y - r.Y
	case side&style.Bottom != 0:
		return right + down + right - (x - r.X)
	}
	return right + down + right + down - (y - r.Y)
}
