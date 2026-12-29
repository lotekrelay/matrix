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
	sixelColors  = 256     // Maximum Sixel color registers supported by terminals.
	sixelTable   = 1024    // Hash table size for exact palette lookup (must be a power of two).
	sixelBuckets = 1 << 15 // 5-bit-per-channel RGB histogram size.
	sixelBand    = 6       // Pixel rows per Sixel band.
	sixelVisible = 128     // Alpha threshold for binary visibility (Sixel has no partial alpha).

	keepSixelIndices = 2 << 20
	keepSixelMasks   = 4 << 20
)

// AppendSixel appends fb encoded as a Sixel image, scaled to size in pixels or
// kept at its native size if size is zero. Pixels with alpha below 128 are
// left transparent. Images with more than 256 colors are quantized to a
// 256-color palette via median cut.
//
// Post-draw cursor position is terminal-dependent, and drawing at the bottom
// row may scroll the screen.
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

// sixelEncoder holds reusable scratch buffers for quantizing and encoding Sixel images.
type sixelEncoder struct {
	palette []rgbColor
	indices []int16 // Palette index per pixel, or -1 for transparent pixels.

	// Linear-probing hash table for exact quantization (up to sixelColors unique colors).
	keys [sixelTable]uint32 // Packed RGB+1, or 0 for an empty slot.
	vals [sixelTable]int16  // Palette index for the color in keys.
	used []uint16           // Occupied slot indices to reset on release.

	// Median-cut histogram state used when the image exceeds sixelColors unique colors.
	sums    [sixelBuckets]colorSum
	nearest [sixelBuckets]int16 // Assigned palette index per histogram bucket.
	filled  []uint16            // Non-empty bucket keys to reset on release.
	buckets []colorBucket
	boxes   []colorBox

	// Active 6-row Sixel band state.
	slots [sixelColors]int16 // Index into band for each palette color, or -1 if unused in this band.
	band  []bandColor
	masks []byte // Per-band-color bitmasks across the full image width.
}

type bandColor struct {
	color int16
	last  int // Rightmost column containing this color.
}

type colorSum struct{ r, g, b, n uint64 }

func (s *colorSum) add(o colorSum) {
	s.r += o.r
	s.g += o.g
	s.b += o.b
	s.n += o.n
}

// mean returns the rounded average color. s.n must be positive.
func (s colorSum) mean() rgbColor {
	half := s.n / 2
	return rgbColor{uint8((s.r + half) / s.n), uint8((s.g + half) / s.n), uint8((s.b + half) / s.n)}
}

type colorBucket struct {
	key uint16
	at  rgbColor // 5-bit-per-channel RGB coordinates.
	sum colorSum
}

// bucketOf maps an 8-bit RGB triple to its 15-bit histogram key.
func bucketOf(r, g, b uint8) uint16 {
	return uint16(r>>3)<<10 | uint16(g>>3)<<5 | uint16(b>>3)
}

// colorBox represents a slice of buckets to be collapsed into one palette color.
type colorBox struct {
	start, end int
	axis       int   // RGB channel with the widest range.
	span       uint8 // Range along axis.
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

// quantize builds e.palette and maps every pixel in px to e.indices.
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

// exact maps each visible color directly into e.palette, returning false if more than sixelColors unique colors exist.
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

// splitBoxes partitions e.buckets into up to sixelColors boxes via median cut,
// repeatedly splitting the box with the widest channel span at its pixel median.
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

		// Default to splitting before the last bucket so a dominant trailing bucket
		// gets isolated in one cut rather than peeling off leading buckets one by one.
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

// box computes bounding metadata for e.buckets[start:end].
func (e *sixelEncoder) box(start, end int) colorBox {
	box := colorBox{start: start, end: end}
	low, high := rgbColor{31, 31, 31}, rgbColor{}
	for _, b := range e.buckets[start:end] {
		for i, v := range b.at {
			low[i], high[i] = min(low[i], v), max(high[i], v)
		}
		box.n += b.sum.n
	}
	// Break equal-span ties by perceptual sensitivity: green, then red, then blue.
	for _, axis := range [...]int{1, 0, 2} {
		if span := high[axis] - low[axis]; span > box.span {
			box.axis, box.span = axis, span
		}
	}
	return box
}

// append encodes the quantized w-by-h image as a Sixel DCS sequence.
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

// appendBand encodes one 6-row Sixel band. e.masks must be zeroed on entry and is zeroed on return.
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

// appendRuns encodes Sixel bitmasks using RLE (!<count><char>) for runs longer than 3.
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
