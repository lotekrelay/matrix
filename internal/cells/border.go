package cells

import (
	"math"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const allSides = style.Top | style.Right | style.Bottom | style.Left

// Border draws border along the inside of r.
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

// defaultTitleInset is how far a title is from the side of its frame if nothing says so: a cell of the line, and the
// space before the title.
const defaultTitleInset = 2

// writeTitle writes the title of border into the top side of r, with a space before and after it. Its text keeps the
// inset of the border from the side that it is aligned to, as far as there is room.
func writeTitle[C ~Cell](size style.Size, cells *[]C, r style.Rect, border *style.Border) {
	left, right := r.X, r.Right() // Between the corners.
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

// frameGlyphs returns the character of frame for each side, and for each two sides that meet in a corner. It reports
// false if frame does not have all eight.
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
			glyphs[side] = " " // Anything else would move what is to the right of it.
		}
	}
	return glyphs, rest == ""
}

// sideAt returns the sides of r that the cell at (x, y) is on, where last is the bottom right cell of r.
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

// oneCorner drops the second of two opposite sides, which a cell is on where the box is a single row or column.
func oneCorner(side style.Side) style.Side {
	if side&style.Top != 0 {
		side &^= style.Bottom
	}
	if side&style.Left != 0 {
		side &^= style.Right
	}
	return side
}

// borderColor returns the color of the border of r at (x, y), which is on side. A corner belongs to its row first.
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

// perimeter returns the number of cells along the inside of a box of size.
func perimeter(size style.Size) int {
	switch {
	case size.W == 1:
		return size.H
	case size.H == 1:
		return size.W
	}
	return 2*(size.W+size.H) - 4
}

// clockwise returns the number of cells from the top left corner of r to (x, y), which is on side.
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
