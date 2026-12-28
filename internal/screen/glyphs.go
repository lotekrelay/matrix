package screen

import (
	"math/bits"
	"time"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// A terminal with KeyedGlyphs draws a cell that it has drawn before for nothing, and rasterizes every other one:
// xterm.js spends tens of microseconds on each glyph in a pair of colors that it has not met, and keeps the result in a
// texture that it has to rebuild once it is full. Text settles on a few pairs. A moving picture drawn with characters
// does not, and one frame of it can have hundreds of new ones, enough to keep the terminal busy for longer than the
// frame lasts.
//
// glyphBudget rations them. A glyph in a pair that has been sent is always sent. One in a new pair is sent while the
// budget lasts. After that another cell stands in for it that costs the terminal nothing, and it is sent as painted in
// a later frame. The other cell is the same glyph with its colors rounded, a pair that many cells share and that so has
// often been sent already, or else a blank in the mean of the two colors. A picture that stands still settles within a
// few frames, and a moving one trades exact colors at its edges for its frame rate.
type glyphBudget struct {
	// seen has the keys of the cells that have been sent, in sets of seenWays. A full set drops one for the next, so
	// that old pairs are forgotten a few at a time, much as the terminal forgets them.
	seen    []uint64
	evicted uint32
	tokens  float64
	last    time.Time
	started bool
	frame   uint32

	// waiting counts the cells of this frame that had not been sent as painted, by the contrast between their colors.
	// The part of them that this frame may send, out of shareAll, is in share. The other two are the same for cells
	// whose rounded pair had not been sent either.
	waiting      [contrastLevels]int
	share        [contrastLevels]uint32
	waitingRound int
	shareRound   uint32
}

const (
	glyphRate  = 4000 // New cells to send per second.
	glyphBurst = 8000 // New cells to send at once after a pause, such as for a picture that is shown once.

	// colorSteps is how many values of a channel rounding leaves. It moves a channel by 8 at the most, which is hard to
	// see at an edge that is there for a moment.
	colorSteps = 16

	seenBits       = 16
	seenWays       = 4
	shareAll       = 1 << 16
	contrastLevels = 19 // One more than the bits of the largest distance.
)

// begin opens a frame at now.
func (g *glyphBudget) begin(now time.Time) {
	if !g.started {
		g.started, g.tokens = true, glyphBurst
	} else if passed := now.Sub(g.last); passed > 0 {
		g.tokens = min(glyphBurst, g.tokens+passed.Seconds()*glyphRate)
	}
	g.last = now
	g.frame++

	// What the frame can afford is judged by what the last one had.
	total := 0
	for _, n := range g.waiting {
		total += n
	}
	left := g.tokens
	portion := func(n int) uint32 {
		if float64(n) <= left {
			left -= float64(n)
			return shareAll
		}
		share := uint32(left / float64(n) * shareAll)
		left = 0
		return share
	}
	if float64(total) <= left {
		g.waitingRound = 0 // Every cell can be sent as painted.
	}
	// Otherwise rounded pairs come first, as many cells share one, and as they keep cells from turning into blanks. The
	// rest goes to the cells themselves, from the highest contrast down, where the other cell is the furthest off. Where
	// it runs short it goes to an even sample, not to those that come first, or the top of a picture would be sharper
	// than the rest.
	g.shareRound = portion(g.waitingRound)
	g.waitingRound = 0
	for level := contrastLevels - 1; level >= 0; level-- {
		g.share[level] = portion(g.waiting[level])
		g.waiting[level] = 0
	}
}

// sampled reports whether the cell at p is in the given share of all cells. Samples with another salt are independent.
func (g *glyphBudget) sampled(share uint32, p style.Point, salt uint32) bool {
	if share >= shareAll {
		return true
	}
	h := uint32(p.X)*0x9E3779B1 ^ uint32(p.Y)*0x85EBCA77 ^ (g.frame+salt<<24)*0xC2B2AE3D
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	return h%shareAll < share
}

func (g *glyphBudget) set(key uint64) []uint64 {
	if g.seen == nil {
		g.seen = make([]uint64, seenWays<<seenBits)
	}
	i := key >> (64 - seenBits) * seenWays
	return g.seen[i : i+seenWays]
}

// known reports whether the cell with this key has been sent.
func (g *glyphBudget) known(key uint64) bool {
	for _, k := range g.set(key) {
		if k == key {
			return true
		}
	}
	return false
}

// spend takes a new cell out of the budget, if there is any left.
func (g *glyphBudget) spend(key uint64) bool {
	if g.tokens < 1 {
		return false
	}
	g.tokens--
	set := g.set(key)
	for i, k := range set {
		if k == 0 {
			set[i] = key
			return true
		}
	}
	g.evicted++
	set[g.evicted%seenWays] = key
	return true
}

// place decides how to draw c at p, which has not been sent before. It returns c itself and true, or the cell that
// stands in for it.
func (g *glyphBudget) place(c *graphics.Cell, key uint64, p style.Point) (graphics.Cell, bool) {
	fg, bg := c.FG.NRGBA(), c.BG.NRGBA()
	contrast := bits.Len(uint(distance(fg, bg)))
	g.waiting[contrast]++
	if g.sampled(g.share[contrast], p, 0) && g.spend(key) {
		return *c, true
	}

	other := *c
	other.FG, other.BG = rounded(c.FG), rounded(c.BG)
	if other.FG != other.BG {
		roundKey, _ := pictureKey(&other)
		if g.known(roundKey) {
			return other, false
		}
		g.waitingRound++
		if g.sampled(g.shareRound, p, 1) && g.spend(roundKey) {
			return other, false
		}
	}

	r, _ := utf8.DecodeRuneInString(c.Text)
	n, of, _ := coverage(r)
	mean := func(f, b uint8) uint8 { return uint8((int(f)*n + int(b)*(of-n) + of/2) / of) }
	blend := style.RGB(mean(fg.R, bg.R), mean(fg.G, bg.G), mean(fg.B, bg.B))
	return graphics.Cell{Ink: style.Ink{BG: blend}}, false
}

// rounded returns c with each channel at the closest of colorSteps values.
func rounded(c style.Color) style.Color {
	const top = colorSteps - 1
	round := func(v uint8) uint8 { return uint8((int(v)*top + 127) / 255 * 255 / top) }
	r, g, b := pack.RGBOf(uint64(c))
	return style.RGB(round(r), round(g), round(b))
}

// pictureKey returns what the terminal knows c by. It is false unless c is one of the glyphs that pictures are drawn
// with, in two colors and nothing else.
func pictureKey(c *graphics.Cell) (key uint64, ok bool) {
	r, size := utf8.DecodeRuneInString(c.Text)
	if _, _, ok := coverage(r); !ok || size < len(c.Text) || c.Attrs != 0 || c.Underline != 0 ||
		c.Link != "" || !isRGB(c.FG) || !isRGB(c.BG) {
		return 0, false
	}
	key = uint64(uint16(r))<<48 | uint64(c.FG)&0xFFFFFF<<24 | uint64(c.BG)&0xFFFFFF
	key *= 0x9E3779B97F4A7C15
	key ^= key >> 32
	return key | 1, true // Not 0, which is an empty slot.
}

func isRGB(c style.Color) bool {
	return c != style.NoColor && pack.KindOf(uint64(c)) <= pack.ColorRGB
}

// quarters is how many quarters of their cell the block elements from U+2596 on fill.
var quarters = [...]uint8{1, 1, 1, 3, 2, 3, 3, 1, 2, 3}

// coverage returns the part of its cell, as n out of so many, that a glyph fills which pictures are drawn with. It is
// false for every other one, and for those of a single color.
func coverage(r rune) (n, of int, ok bool) {
	switch {
	case r == '▀' || r == '▄' || r == '▌' || r == '▐':
		return 1, 2, true
	case r >= 0x2596 && r <= 0x259F:
		return int(quarters[r-0x2596]), 4, true
	case r >= 0x1FB00 && r <= 0x1FB3B:
		// Sextants are in the order of the bits of what they fill, without the left and the right half.
		mask := uint(r-0x1FB00) + 1
		if mask >= 0x15 {
			mask++
		}
		if mask >= 0x2A {
			mask++
		}
		return bits.OnesCount(mask), 6, true
	}
	return 0, 0, false
}
