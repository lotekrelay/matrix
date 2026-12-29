package screen

import (
	"math/bits"
	"time"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// glyphBudget rate-limits new glyph+color pairs for terminals with KeyedGlyphs
// (such as xterm.js). Those terminals cache rasterized glyphs keyed by (glyph, FG, BG)
// in a texture atlas; unseen combinations cost tens of microseconds to rasterize and
// trigger atlas rebuilds when full. Normal text reuses a small set of color pairs,
// whereas animated block and sextant graphics can introduce hundreds of new pairs
// per frame and stall rendering.
//
// Cached (glyph, FG, BG) pairs are always emitted immediately. Unseen pairs spend
// from a token bucket. Once the budget is exhausted, glyphBudget substitutes a cheaper
// cell—either the same glyph with quantized colors (shared across many cells) or a
// blank cell filled with the coverage-weighted mean color—and defers the exact cell
// to a later frame. Static images converge within a few frames; animations trade
// edge color precision for frame rate.
type glyphBudget struct {
	// seen is a set-associative cache (seenWays per set) of recently emitted glyph keys.
	// Full sets evict entries round-robin to mirror gradual eviction in the terminal's atlas.
	seen    []uint64
	evicted uint32
	tokens  float64
	last    time.Time
	started bool
	frame   uint32

	// waiting counts unseen exact cells requested in the previous frame, bucketed by FG/BG contrast;
	// share holds the admission probability (out of shareAll) for each bucket in the current frame.
	// waitingRound and shareRound track the same for unseen quantized-color substitute pairs.
	waiting      [contrastLevels]int
	share        [contrastLevels]uint32
	waitingRound int
	shareRound   uint32
}

const (
	glyphRate  = 4000 // Sustained new glyph pairs per second.
	glyphBurst = 8000 // Token bucket capacity for bursts after idle periods.

	// colorSteps is the number of quantization levels per RGB channel (max error <= 8).
	colorSteps = 16

	seenBits       = 16
	seenWays       = 4
	shareAll       = 1 << 16
	contrastLevels = 19 // bits.Len(max squared RGB distance) + 1.
)

// begin refills tokens for time now and computes per-bucket admission shares from
// the previous frame's demand.
func (g *glyphBudget) begin(now time.Time) {
	if !g.started {
		g.started, g.tokens = true, glyphBurst
	} else if passed := now.Sub(g.last); passed > 0 {
		g.tokens = min(glyphBurst, g.tokens+passed.Seconds()*glyphRate)
	}
	g.last = now
	g.frame++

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
		g.waitingRound = 0 // Budget covers all exact cells.
	}
	// Allocate tokens to shared quantized pairs first so cells avoid degrading to flat
	// blanks, then allocate the remainder to exact cells from highest to lowest contrast
	// (where approximations are most visible). Partial buckets use spatial sampling so
	// sharpness spreads evenly rather than favoring top rows.
	g.shareRound = portion(g.waitingRound)
	g.waitingRound = 0
	for level := contrastLevels - 1; level >= 0; level-- {
		g.share[level] = portion(g.waiting[level])
		g.waiting[level] = 0
	}
}

// sampled deterministically admits p with probability share/shareAll for the current frame.
// Distinct salt values produce independent spatial samples.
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

// known reports whether key is present in the seen cache.
func (g *glyphBudget) known(key uint64) bool {
	for _, k := range g.set(key) {
		if k == key {
			return true
		}
	}
	return false
}

// spend consumes one token and records key in the seen cache, returning false if no tokens remain.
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

// place chooses how to render an unseen cell c at p. It returns either c and true,
// or a cheaper substitute cell (quantized colors or blended blank) and false.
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

// rounded quantizes each RGB channel of c to the nearest of colorSteps uniform levels.
func rounded(c style.Color) style.Color {
	const top = colorSteps - 1
	round := func(v uint8) uint8 { return uint8((int(v)*top + 127) / 255 * 255 / top) }
	r, g, b := pack.RGBOf(uint64(c))
	return style.RGB(round(r), round(g), round(b))
}

// pictureKey hashes a two-color block or sextant graphics cell with RGB colors and
// no extra attributes or links. It returns ok == false for all other cells.
func pictureKey(c *graphics.Cell) (key uint64, ok bool) {
	r, size := utf8.DecodeRuneInString(c.Text)
	if _, _, ok := coverage(r); !ok || size < len(c.Text) || c.Attrs != 0 || c.Underline != 0 ||
		c.Link != "" || !isRGB(c.FG) || !isRGB(c.BG) {
		return 0, false
	}
	key = uint64(uint16(r))<<48 | uint64(c.FG)&0xFFFFFF<<24 | uint64(c.BG)&0xFFFFFF
	key *= 0x9E3779B97F4A7C15
	key ^= key >> 32
	return key | 1, true // Reserve 0 for empty cache slots.
}

func isRGB(c style.Color) bool {
	return c != style.NoColor && pack.KindOf(uint64(c)) <= pack.ColorRGB
}

// quarters maps U+2596..U+259F quadrant block elements to their filled-quadrant count.
var quarters = [...]uint8{1, 1, 1, 3, 2, 3, 3, 1, 2, 3}

// coverage returns the foreground area fraction n/of for two-color half-block,
// quadrant, and sextant glyphs. It returns ok == false for all other runes.
func coverage(r rune) (n, of int, ok bool) {
	switch {
	case r == '▀' || r == '▄' || r == '▌' || r == '▐':
		return 1, 2, true
	case r >= 0x2596 && r <= 0x259F:
		return int(quarters[r-0x2596]), 4, true
	case r >= 0x1FB00 && r <= 0x1FB3B:
		// Unicode sextant code points follow a 6-bit cell bitmask, skipping the all-empty (0),
		// left-half (0x15), right-half (0x2A), and all-full (0x3F) patterns.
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
