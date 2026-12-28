package gfx

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"sync"

	"github.com/lotekrelay/matrix/graphics"
)

const (
	sixelColors  = 256     // Most colors in one image, which is what terminals have registers for.
	sixelTable   = 1024    // Size of the table of exact colors, a power of two.
	sixelBuckets = 1 << 15 // Colors with five bits per channel.
	sixelBand    = 6       // Rows of pixels in one row of sixels.
	sixelVisible = 128     // Least alpha of a pixel that shows, as there is nothing in between.

	keepSixelIndices = 2 << 20
	keepSixelMasks   = 4 << 20
)

// AppendSixel appends fb as Sixel, stretched to size in pixels, or in its own size if size is zero. Pixels that are
// rather transparent leave what is behind them. An image with more than 256 colors gets the 256 that suit it best.
//
// Where the cursor ends up depends on the terminal, and at the bottom of the screen some of them scroll.
func AppendSixel(dst []byte, fb *graphics.Framebuffer, size image.Point) []byte {
	if !valid(fb) || size.X < 0 || size.Y < 0 {
		return dst
	}
	if size != (image.Point{}) && size != fb.Rect.Size() {
		if size.X == 0 || size.Y == 0 {
			return dst
		}
		scaled := graphics.NewFramebuffer(size.X, size.Y)
		scaled.DrawImage(&fb.NRGBA, graphics.FitFill)
		fb = scaled
	}
	px := rgba(fb)
	defer px.release()
	enc := sixelPool.Get().(*sixelEncoder)
	defer enc.release()
	enc.quantize(px)
	if len(enc.palette) == 0 {
		return dst
	}
	return enc.append(dst, px.w, px.h)
}

type rgbColor [3]uint8

// sixelEncoder has what it takes to encode an image, to be used again for the next one.
type sixelEncoder struct {
	palette []rgbColor
	indices []int16 // Colors of the pixels in palette, or -1 for one that does not show.

	// The colors so far, as long as there are few enough: a hash table with linear probing.
	keys [sixelTable]uint32 // A color plus 1, or 0 for an empty slot.
	vals [sixelTable]int16  // Its index in palette.
	used []uint16           // Slots that are not empty.

	// The colors in buckets, if there are too many.
	sums    [sixelBuckets]colorSum
	nearest [sixelBuckets]int16 // The color in palette for a bucket.
	filled  []uint16            // Buckets that are not empty.
	buckets []colorBucket
	boxes   []colorBox

	// The band that is being encoded.
	slots [sixelColors]int16 // Where in band a color is, or -1.
	band  []bandColor
	masks []byte // For every color in band, the sixels of the whole width.
}

// bandColor is a color in a band.
type bandColor struct {
	color int16
	last  int // Last column with that color.
}

// colorSum adds up colors.
type colorSum struct{ r, g, b, n uint64 }

func (s *colorSum) add(o colorSum) {
	s.r += o.r
	s.g += o.g
	s.b += o.b
	s.n += o.n
}

// mean returns the average of the colors, of which there has to be one.
func (s colorSum) mean() rgbColor {
	half := s.n / 2
	return rgbColor{uint8((s.r + half) / s.n), uint8((s.g + half) / s.n), uint8((s.b + half) / s.n)}
}

// colorBucket is a bucket with its place in the cube of colors.
type colorBucket struct {
	key uint16
	at  rgbColor // Five bits per channel.
	sum colorSum
}

// bucketOf returns the bucket of a color.
func bucketOf(r, g, b uint8) uint16 {
	return uint16(r>>3)<<10 | uint16(g>>3)<<5 | uint16(b>>3)
}

// colorBox is a range of buckets that become one color.
type colorBox struct {
	start, end int
	axis       int   // Channel in which they are the furthest apart.
	span       uint8 // How far that is.
	n          uint64
}

var sixelPool = sync.Pool{New: func() any {
	e := new(sixelEncoder)
	for i := range e.slots {
		e.slots[i] = -1
	}
	return e
}}

func (e *sixelEncoder) release() {
	e.palette = e.palette[:0]
	for _, slot := range e.used {
		e.keys[slot] = 0
	}
	e.used = e.used[:0]
	for _, key := range e.filled {
		e.sums[key] = colorSum{}
	}
	e.filled = e.filled[:0]
	if cap(e.indices) > keepSixelIndices {
		e.indices = nil
	}
	if cap(e.masks) > keepSixelMasks {
		e.masks = nil
	}
	sixelPool.Put(e)
}

// quantize sets the palette and the indices for px.
func (e *sixelEncoder) quantize(px pixels) {
	n := px.w * px.h
	if cap(e.indices) < n {
		e.indices = make([]int16, n)
	}
	e.indices = e.indices[:n]
	if e.exact(px.pix) {
		return
	}
	e.fillBuckets(px.pix)
	e.splitBoxes()
	e.palette = e.palette[:0]
	for i, box := range e.boxes {
		var sum colorSum
		for _, b := range e.buckets[box.start:box.end] {
			sum.add(b.sum)
			e.nearest[b.key] = int16(i)
		}
		e.palette = append(e.palette, sum.mean())
	}
	for i := range e.indices {
		c := px.pix[i*4:][:4]
		if c[3] < sixelVisible {
			e.indices[i] = -1
		} else {
			e.indices[i] = e.nearest[bucketOf(c[0], c[1], c[2])]
		}
	}
}

// exact gives every color a place in the palette, and reports whether there was one for each.
func (e *sixelEncoder) exact(pix []byte) bool {
	for i := range e.indices {
		c := pix[i*4:][:4]
		if c[3] < sixelVisible {
			e.indices[i] = -1
			continue
		}
		key := uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2])
		slot := key * 2654435761 >> 22
		for e.keys[slot] != 0 && e.keys[slot] != key+1 {
			slot = (slot + 1) % sixelTable
		}
		if e.keys[slot] == 0 {
			if len(e.palette) == sixelColors {
				return false
			}
			e.keys[slot] = key + 1
			e.vals[slot] = int16(len(e.palette))
			e.used = append(e.used, uint16(slot))
			e.palette = append(e.palette, rgbColor{c[0], c[1], c[2]})
		}
		e.indices[i] = e.vals[slot]
	}
	return true
}

func (e *sixelEncoder) fillBuckets(pix []byte) {
	for ; len(pix) >= 4; pix = pix[4:] {
		if pix[3] < sixelVisible {
			continue
		}
		key := bucketOf(pix[0], pix[1], pix[2])
		sum := &e.sums[key]
		if sum.n == 0 {
			e.filled = append(e.filled, key)
		}
		sum.add(colorSum{uint64(pix[0]), uint64(pix[1]), uint64(pix[2]), 1})
	}
	slices.Sort(e.filled)
	e.buckets = e.buckets[:0]
	for _, key := range e.filled {
		at := rgbColor{uint8(key >> 10), uint8(key >> 5 & 31), uint8(key & 31)}
		e.buckets = append(e.buckets, colorBucket{key: key, at: at, sum: e.sums[key]})
	}
}

// splitBoxes puts the buckets into as many boxes as there can be colors. It starts with one for all, and goes on
// splitting the one with the largest span into halves with about as many pixels.
func (e *sixelEncoder) splitBoxes() {
	e.boxes = append(e.boxes[:0], e.box(0, len(e.buckets)))
	for len(e.boxes) < sixelColors {
		widest := 0
		for i, box := range e.boxes {
			w := e.boxes[widest]
			if box.span > w.span || box.span == w.span && box.n > w.n {
				widest = i
			}
		}
		box := e.boxes[widest]
		if box.span == 0 {
			return
		}
		inside := e.buckets[box.start:box.end]
		slices.SortStableFunc(inside, func(a, b colorBucket) int { return cmp.Compare(a.at[box.axis], b.at[box.axis]) })

		// If the last bucket outweighs all others, the cut is right ahead of it. A cut behind the first one would take
		// off one bucket at a time, and use up the palette without ever dividing the colors that matter.
		mid := box.end - 1
		var n uint64
		for i, b := range inside[:len(inside)-1] {
			n += b.sum.n
			if n >= box.n/2 {
				mid = box.start + i + 1
				break
			}
		}
		e.boxes[widest] = e.box(box.start, mid)
		e.boxes = append(e.boxes, e.box(mid, box.end))
	}
}

// box returns the box of the buckets from start to end.
func (e *sixelEncoder) box(start, end int) colorBox {
	box := colorBox{start: start, end: end}
	low, high := rgbColor{31, 31, 31}, rgbColor{}
	for _, b := range e.buckets[start:end] {
		for i, v := range b.at {
			low[i], high[i] = min(low[i], v), max(high[i], v)
		}
		box.n += b.sum.n
	}
	// Of channels with the same span the eye tells green best and blue worst.
	for _, axis := range [...]int{1, 0, 2} {
		if span := high[axis] - low[axis]; span > box.span {
			box.axis, box.span = axis, span
		}
	}
	return box
}

// append appends the quantized image of w by h pixels.
func (e *sixelEncoder) append(dst []byte, w, h int) []byte {
	dst = append(dst, "\x1bP0;1;0q\"1;1;"...)
	dst = strconv.AppendInt(dst, int64(w), 10)
	dst = append(dst, ';')
	dst = strconv.AppendInt(dst, int64(h), 10)
	for i, c := range e.palette {
		dst = append(dst, '#')
		dst = strconv.AppendInt(dst, int64(i), 10)
		dst = append(dst, ";2"...)
		for _, v := range c {
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, (int64(v)*100+127)/255, 10)
		}
	}
	if n := len(e.palette) * w; cap(e.masks) < n {
		e.masks = make([]byte, n)
	} else {
		e.masks = e.masks[:n]
	}
	for y := 0; y < h; y += sixelBand {
		if y > 0 {
			dst = append(dst, '-')
		}
		dst = e.appendBand(dst, e.indices[y*w:min(y+sixelBand, h)*w], w)
	}
	return append(dst, stringEnd...)
}

// appendBand appends one row of sixels, color after color. masks is all zero before and after.
func (e *sixelEncoder) appendBand(dst []byte, indices []int16, w int) []byte {
	e.band = e.band[:0]
	for i, color := range indices {
		if color < 0 {
			continue
		}
		x, bit := i%w, byte(1)<<(i/w)
		slot := e.slots[color]
		if slot < 0 {
			slot = int16(len(e.band))
			e.slots[color] = slot
			e.band = append(e.band, bandColor{color: color})
		}
		e.band[slot].last = max(e.band[slot].last, x)
		e.masks[int(slot)*w+x] |= bit
	}
	for i, c := range e.band {
		if i > 0 {
			dst = append(dst, '$')
		}
		dst = append(dst, '#')
		dst = strconv.AppendInt(dst, int64(c.color), 10)
		masks := e.masks[i*w:][:c.last+1]
		dst = appendRuns(dst, masks)
		clear(masks)
		e.slots[c.color] = -1
	}
	return dst
}

// appendRuns appends sixels, with a count in place of those that repeat.
func appendRuns(dst, masks []byte) []byte {
	for len(masks) > 0 {
		n := 1
		for n < len(masks) && masks[n] == masks[0] {
			n++
		}
		sixel := '?' + masks[0]
		if n > 3 {
			dst = append(dst, '!')
			dst = strconv.AppendInt(dst, int64(n), 10)
			dst = append(dst, sixel)
		} else {
			for range n {
				dst = append(dst, sixel)
			}
		}
		masks = masks[n:]
	}
	return dst
}
