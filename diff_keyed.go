package matrix

import (
	"math/bits"
	"time"
)

// A terminal with a color-keyed glyph cache ([Capabilities.ColorKeyedGlyphs]) draws a cell
// it has drawn before for nothing and rasterizes every other one: xterm.js spends tens of
// microseconds on each glyph in a pair of colors it has not met, and keeps the result in a
// texture atlas it has to rebuild once full. Text settles on a few pairs. An animated image
// drawn in mosaic glyphs does not, and a frame of it can hold hundreds of new ones, enough
// to keep the terminal busy for longer than the frame lasts.
//
// glyphBudget rations them. A mosaic cell in a pair already sent is always sent. One in a
// new pair is sent while the budget lasts. Past that it is drawn in a stand-in that costs
// the terminal nothing, and sent as painted in a later frame. The stand-in is the same glyph
// with its two colors rounded to glyphRound levels a channel, a pair many cells share and
// so soon one already sent, or failing that a blank in the single color the cell averages
// to. A still image settles within a few frames, and a moving one trades exact color at its
// edges for frame rate.
type glyphBudget struct {
	// seen holds the keys of the cells already sent, in sets of glyphSeenWays. A full set
	// drops one key for the next, so the oldest pairs are forgotten a few at a time, much
	// as the terminal's own cache gives them up.
	seen    []uint64
	evict   uint32
	tokens  float64
	last    time.Time
	started bool
	seq     uint32
	// held counts the cells the frame has met so far that have not been sent as painted, by
	// the contrast between their two colors, and share is the part of those at each
	// contrast, of glyphShareAll, that the frame may send. lacked and learn are the same
	// for the cells whose rounded pair has not been sent either.
	held   [glyphContrasts]int
	share  [glyphContrasts]uint32
	lacked int
	learn  uint32
}

const (
	// glyphBudgetRate is the new cells sent per second of steady animation, and
	// glyphBudgetBurst what a frame may send after a pause, such as an image shown once.
	glyphBudgetRate  = 4000
	glyphBudgetBurst = 8000

	// glyphRound moves a channel by 8 at most, which is hard to see in a cell that is
	// there for a moment and holds an edge.
	glyphRound = 16

	glyphSeenBits = 16
	glyphSeenWays = 4
	glyphShareAll = 1 << 16
	// glyphContrasts is one more than the bit length of the largest [rgbDistSq].
	glyphContrasts = 19
)

// begin opens a frame at now.
func (g *glyphBudget) begin(now time.Time) {
	if !g.started {
		g.started = true
		g.tokens = glyphBudgetBurst
	} else if dt := now.Sub(g.last); dt > 0 {
		g.tokens = min(glyphBudgetBurst, g.tokens+dt.Seconds()*glyphBudgetRate)
	}
	g.last = now
	g.seq++

	// What the frame can afford is judged by what the previous one held.
	total := 0
	for _, n := range g.held {
		total += n
	}
	left := g.tokens
	portion := func(n int) uint32 {
		if float64(n) <= left {
			left -= float64(n)
			return glyphShareAll
		}
		share := uint32(left / float64(n) * glyphShareAll)
		left = 0
		return share
	}
	if float64(total) <= left {
		// Every cell can be sent as painted, and none needs a stand-in.
		g.lacked = 0
	}
	// Otherwise rounded pairs come first: many cells share one, and it is what keeps a cell
	// from falling back to a blank. The rest goes to the cells themselves from the highest
	// contrast down, where a stand-in is furthest off. Where a portion runs short it goes
	// to an even sample of its cells, not to the ones the frame comes to first, which would
	// keep the top of an image sharper than the rest.
	g.learn = portion(g.lacked)
	g.lacked = 0
	for level := glyphContrasts - 1; level >= 0; level-- {
		g.share[level] = portion(g.held[level])
		g.held[level] = 0
	}
}

// sampled reports whether the cell at (x, y) falls in the given share of the frame's cells.
// Samples with different salts are independent.
func (g *glyphBudget) sampled(share uint32, x, y int, salt uint32) bool {
	if share >= glyphShareAll {
		return true
	}
	h := uint32(x)*0x9E3779B1 ^ uint32(y)*0x85EBCA77 ^ (g.seq+salt<<24)*0xC2B2AE3D
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	return h&(glyphShareAll-1) < share
}

func (g *glyphBudget) set(key uint64) []uint64 {
	if g.seen == nil {
		g.seen = make([]uint64, glyphSeenWays<<glyphSeenBits)
	}
	i := (key >> (64 - glyphSeenBits)) * glyphSeenWays
	return g.seen[i : i+glyphSeenWays]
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

// spend takes one new cell out of the budget.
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
	g.evict++
	set[g.evict%glyphSeenWays] = key
	return true
}

// place decides how the mosaic cell c at (x, y), which has not been sent, is drawn in this
// frame. It returns c itself and true, or the cell that stands in for it.
func (g *glyphBudget) place(c *Cell, key uint64, x, y int) (Cell, bool) {
	fg, bg := [3]uint8{c.FG.R, c.FG.G, c.FG.B}, [3]uint8{c.BG.R, c.BG.G, c.BG.B}
	contrast := bits.Len32(uint32(rgbDistSq(fg, bg)))
	g.held[contrast]++
	if g.sampled(g.share[contrast], x, y, 0) && g.spend(key) {
		return *c, true
	}

	// A rounding that leaves the two colors equal is no pair.
	if rf, rb := roundRGB(fg), roundRGB(bg); rf != rb {
		rounded := *c
		rounded.FG, rounded.BG = RGB(rf[0], rf[1], rf[2]), RGB(rb[0], rb[1], rb[2])
		rk := mosaicKey(c.Rune, rounded.FG, rounded.BG)
		if g.known(rk) {
			return rounded, false
		}
		g.lacked++
		if g.sampled(g.learn, x, y, 1) && g.spend(rk) {
			return rounded, false
		}
	}

	num, den, _ := mosaicCoverage(c.Rune)
	mix := func(f, b uint8) uint8 {
		return uint8((uint32(f)*num + uint32(b)*(den-num) + den/2) / den)
	}
	return blankCell(RGB(mix(fg[0], bg[0]), mix(fg[1], bg[1]), mix(fg[2], bg[2]))), false
}

// roundRGB rounds each channel of c to the nearest of glyphRound evenly spaced values.
func roundRGB(c [3]uint8) [3]uint8 {
	const top = glyphRound - 1
	round := func(v uint8) uint8 { return uint8((uint16(v)*top + 127) / 255 * 255 / top) }
	return [3]uint8{round(c[0]), round(c[1]), round(c[2])}
}

// rationed reports whether c is a cell the glyph budget rations, a mosaic glyph in two
// plain colors, and the key a color-keyed cache stores it under.
func rationed(c *Cell) (key uint64, ok bool) {
	if c.Grapheme != "" || c.Width != 1 || c.Attrs != 0 || c.linkID != 0 ||
		c.FG.kind != colorRGB || c.BG.kind != colorRGB || c.UnderlineColor.IsSet() {
		return 0, false
	}
	if _, _, ok := mosaicCoverage(c.Rune); !ok {
		return 0, false
	}
	return mosaicKey(c.Rune, c.FG, c.BG), true
}

func mosaicKey(r rune, fg, bg Color) uint64 {
	k := uint64(uint16(r))<<48 |
		uint64(fg.R)<<40 | uint64(fg.G)<<32 | uint64(fg.B)<<24 |
		uint64(bg.R)<<16 | uint64(bg.G)<<8 | uint64(bg.B)
	k *= 0x9E3779B97F4A7C15
	k ^= k >> 32
	return k | 1
}

var quadrantCoverage = func() (t [0x20]uint8) {
	for mask, r := range quadrantGlyphs {
		if r >= 0x2580 && r < 0x2580+rune(len(t)) {
			t[r-0x2580] = uint8(bits.OnesCount8(uint8(mask)))
		}
	}
	return t
}()

// mosaicCoverage reports the share of its cell, as num parts of den, that a glyph a pixel
// blitter draws fills with the foreground color. ok is false for every other rune,
// including the full block and the blank, which show a single color.
func mosaicCoverage(r rune) (num, den uint32, ok bool) {
	switch {
	case r == '▀' || r == '▄':
		return 1, 2, true
	case r >= 0x2580 && r <= 0x259F:
		if n := quadrantCoverage[r-0x2580]; n > 0 && n < 4 {
			return uint32(n), 4, true
		}
	case r >= 0x1FB00 && r <= 0x1FB3B:
		// Sextants are numbered by their mask, leaving out the two half blocks.
		m := uint8(r-0x1FB00) + 1
		if m >= 0x15 {
			m++
		}
		if m >= 0x2A {
			m++
		}
		return uint32(bits.OnesCount8(m)), 6, true
	}
	return 0, 0, false
}
