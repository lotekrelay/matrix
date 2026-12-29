package screen

import (
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

const (
	minScrollRows = 4  // Minimum contiguous dirty rows required to check for vertical scroll.
	scrollProbes  = 4  // Number of probe rows sampled within a dirty band.
	probeCells    = 12 // Changed columns checked per probe row.
	scrollSamples = 64 // Target column samples per row when estimating scroll savings.
)

// scrollRows detects vertically shifted dirty bands and emits scroll-region commands
// to reuse existing terminal rows.
func (w *Writer) scrollRows() {
	// Skip rows overlapping images because terminal scroll commands move entire rows.
	eligible := func(y int) bool { return w.dirty[y] && !w.hasImage(y, 0, w.front.W) }
	for y := 0; y < w.front.H; y++ {
		top := y
		for y < w.front.H && eligible(y) {
			y++
		}
		if y-top >= minScrollRows {
			if by := w.findShift(top, y); by != 0 {
				w.shift(top, y, by)
			}
		}
	}
}

func cellsOf(b *graphics.Buffer, y int) []graphics.Cell {
	return b.Cells[y*b.W : (y+1)*b.W]
}

// findShift estimates the dominant vertical shift across rows [top, bottom).
// Positive values indicate upward scrolling, negative values indicate downward
// scrolling, and 0 indicates no clear shift.
func (w *Writer) findShift(top, bottom int) int {
	n := bottom - top
	middle := n - 1
	w.votes = slices.Grow(w.votes[:0], 2*n)[:2*middle+1]
	clear(w.votes)

	probes, differing := 0, 0
	for i := range scrollProbes {
		var columns [probeCells]int
		y, found := top+i*n/scrollProbes, 0
		back, front := cellsOf(&w.back, y), cellsOf(&w.front, y)
		for x := range back {
			if back[x] != front[x] {
				if found < probeCells {
					columns[found] = x
					found++
				}
				differing++
			}
		}
		if found == 0 {
			continue
		}
		probes++
		for from := top; from < bottom; from++ {
			moved := cellsOf(&w.front, from)
			if from != y && !slices.ContainsFunc(columns[:found], func(x int) bool { return back[x] != moved[x] }) {
				w.votes[from-y+middle]++
			}
		}
	}
	if probes < 2 || differing*n/probes < 2*w.front.W {
		return 0
	}
	best, most := 0, uint8(1)
	for i, votes := range w.votes {
		by := i - middle
		if votes > most || votes == most && best != 0 && max(by, -by) < max(best, -best) {
			best, most = by, votes
		}
	}
	return best
}

// differing counts mismatched cells between a and b, sampling every stride columns.
func differing(a, b []graphics.Cell, stride int) int32 {
	n := int32(0)
	for x := 0; x < len(a); x += stride {
		if a[x] != b[x] {
			n++
		}
	}
	return n
}

// shift emits a DECSTBM scroll region and DL/IL sequence for the subrange of
// [top, bottom) that matches w.front shifted by by rows, if doing so saves enough
// cell updates.
func (w *Writer) shift(top, bottom, by int) {
	n := bottom - top
	w.costs = slices.Grow(w.costs[:0], 2*n)[:2*n]
	still, moved := w.costs[:n], w.costs[n:]
	stride := max(1, w.front.W/scrollSamples)
	whole := int32((w.front.W + stride - 1) / stride)
	first, last := -1, -1
	for y := top; y < bottom; y++ {
		back := cellsOf(&w.back, y)
		still[y-top] = differing(back, cellsOf(&w.front, y), stride)
		moved[y-top] = whole
		if from := y + by; from >= top && from < bottom {
			moved[y-top] = differing(back, cellsOf(&w.front, from), stride)
			if moved[y-top] < still[y-top] {
				if first < 0 {
					first = y
				}
				last = y
			}
		}
	}
	if first < 0 {
		return
	}

	// Rows [first, last] shift within [regionTop, regionBottom], exposing blank rows [blankTop, blankBottom].
	regionTop, regionBottom, blankTop, blankBottom := first, last+by, last+1, last+by
	if by < 0 {
		regionTop, regionBottom, blankTop, blankBottom = first+by, last, first+by, first-1
	}
	before, after := int32(0), int32(0)
	for y := regionTop; y <= regionBottom; y++ {
		before += still[y-top]
	}
	for y := first; y <= last; y++ {
		after += moved[y-top]
	}
	for y := blankTop; y <= blankBottom; y++ {
		back := cellsOf(&w.back, y)
		for x := 0; x < len(back); x += stride {
			if back[x] != (graphics.Cell{}) {
				after++
			}
		}
	}
	if before-after < whole || after*4 > before*3 {
		return
	}

	w.setInk(style.Ink{}) // Newly exposed blank rows inherit the active background color.
	part := regionTop > 0 || regionBottom < w.front.H-1
	if part {
		w.out = append(w.out, "\x1b["...)
		w.out = strconv.AppendInt(w.out, int64(regionTop)+1, 10)
		w.out = append(w.out, ';')
		w.out = strconv.AppendInt(w.out, int64(regionBottom)+1, 10)
		w.out = append(w.out, 'r')
		w.at = style.Point{X: -1, Y: -1}
	}
	w.moveTo(0, regionTop, false)
	if by > 0 {
		w.out = appendCSI(w.out, by, 'M')
	} else {
		w.out = appendCSI(w.out, -by, 'L')
	}
	if part {
		w.out = append(w.out, resetMargins...)
		w.at = style.Point{X: -1, Y: -1}
	}

	cells, width := w.front.Cells, w.front.W
	copy(cells[first*width:(last+1)*width], cells[(first+by)*width:(last+1+by)*width])
	clear(cells[blankTop*width : (blankBottom+1)*width])
}
