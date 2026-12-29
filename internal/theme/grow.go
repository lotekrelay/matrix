package theme

import (
	"math"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Contrast by WCAG that colors have at the least against what is behind them.
const (
	textContrast = 4.5 // Text.
	markContrast = 3.0 // Accents, which show as rules, rings, marks and large labels.
)

// whitish is the lightness from which on a page is too light for panels that are lighter.
const whitish = 0.95

// DefaultDepth is the Depth of a theme that does not set one.
const DefaultDepth = 0.06

// builtin is the colors that a theme has where its seed sets none.
type builtin struct {
	page, text                   uint64
	primary, secondary           uint64
	success, warning, danger     uint64
	pageLightness, textLightness float64
}

var (
	darkColors = builtin{
		page:      chroma.DarkPage,
		text:      0xE6E7EE,
		primary:   0x64BBFF,
		secondary: 0xFB88FF,
		success:   0x69D062,
		warning:   0xFFB93B,
		danger:    0xFF5557,

		pageLightness: 0.2768,
		textLightness: 0.93,
	}
	lightColors = builtin{
		page:      0xE6E7EE,
		text:      0x414141,
		primary:   0x0134FF,
		secondary: 0x8D00E9,
		success:   0x008000,
		warning:   0xEE8800,
		danger:    0xDE0000,

		pageLightness: 0.93,
		textLightness: 0.3768,
	}
)

// builtins returns the built-in colors of a scheme.
func builtins(light bool) *builtin {
	if light {
		return &lightColors
	}
	return &darkColors
}

// Grow turns the theme with the colors in refs, which has grown from seed under was, into what it is with now and with
// the seeds that are given. If it has no colors yet, they grow from those seeds alone.
//
// Colors that are not what seed gives were set by hand, and outlast it: in the same scheme as they are, unless there is
// a new seed for them, and in the other one with the lightness that suits it.
func Grow[C ~uint64](refs Refs[C], seed *Seed, was, now Look, given Seed) {
	colors := refs.load()
	if colors != (Colors{}) {
		if was.Depth <= 0 {
			was.Depth = DefaultDepth
		}
		if given == (Seed{}) && was == now {
			return
		}
		colors.regrow(seed, was, now, given)
	} else {
		*seed = given
		colors = grow(now, given)
	}
	refs.store(&colors)
}

func (c *Colors) regrow(seed *Seed, was, now Look, given Seed) {
	grown := grow(was, *seed)
	flip := was.Light != now.Light
	for _, s := range [...]struct {
		seed  *uint64
		index int
		given uint64
	}{
		{&seed.Page, BG, given.Page},
		{&seed.Text, FG, given.Text},
		{&seed.Primary, Primary, given.Primary},
		{&seed.Secondary, Secondary, given.Secondary},
	} {
		if color := &c[s.index]; flip && *color != grown[s.index] && *color != 0 {
			*s.seed, *color = *color, grown[s.index]
		}
		if s.given != 0 {
			*s.seed, c[s.index] = s.given, grown[s.index]
		}
	}
	if was.Depth != now.Depth {
		c[ShadowLight], c[ShadowDark] = grown[ShadowLight], grown[ShadowDark]
	}

	next := grow(now, *seed)
	page := drawnAs(next[BG], builtins(now.Light).page)
	for i, color := range c {
		switch {
		case color == grown[i] || color == 0:
		case !flip || isTerminals(color) || pack.KindOf(color) == pack.ColorLightDark:
			next[i] = color
		case i >= Success:
			next[i] = chroma.Legible(color, page, markContrast)
		default:
			l, ch, h, a := chroma.ToOKLCH(color)
			l = mirrored(l, darkColors.pageLightness, lightColors.pageLightness)
			next[i] = chroma.Alpha(chroma.OKLCH(l, ch, h), a)
		}
	}
	*c = next
}

// grow returns the colors that a seed gives.
func grow(look Look, seed Seed) (c Colors) {
	own := builtins(look.Light)
	pick := func(seed, own uint64) uint64 {
		if seed = pack.ForScheme(seed, !look.Light); seed != 0 {
			return seed
		}
		return own
	}

	c[BG] = pageFor(pick(seed.Page, own.page), look.Light)
	bg := drawnAs(c[BG], own.page)
	c[FG] = legible(textFor(pick(seed.Text, own.text), look.Light), bg, textContrast)
	fg := drawnAs(c[FG], own.text)

	c[Primary] = legible(pick(seed.Primary, own.primary), bg, markContrast)
	c[Secondary] = legible(pick(seed.Secondary, own.secondary), bg, markContrast)
	c[Success] = legible(own.success, bg, markContrast)
	c[Warning] = legible(own.warning, bg, markContrast)
	c[Danger] = legible(own.danger, bg, markContrast)
	primary := drawnAs(c[Primary], fg)

	if look.Light {
		c[BGSecondary] = groundFor(fg, bg, chroma.White, 0.30)
		if lightness(bg) > whitish {
			c[BGSecondary] = groundFor(fg, bg, chroma.Black, 0.03) // Nothing can be lighter than the page.
		}
		c[BGInset] = groundFor(fg, bg, chroma.Black, 0.08)
		c[Backdrop] = chroma.Alpha(fg, 0.46)
		c[FGHighlight] = chroma.Flat(chroma.DeltaL(fg, -0.15))
		c[FGSecondary] = chroma.Mix(fg, chroma.White, 0.20)
		c[ShadowLight] = chroma.Flat(chroma.DeltaL(bg, look.Depth))
		c[ShadowDark] = chroma.Flat(chroma.DeltaL(bg, -look.Depth-0.03))
	} else {
		c[BGSecondary] = groundFor(fg, bg, chroma.White, 0.05)
		c[BGInset] = groundFor(fg, bg, chroma.Black, 0.40) // A well has to show on the page by its fill alone.
		c[Backdrop] = chroma.Alpha(bg, 0.76)
		c[FGHighlight] = chroma.Flat(chroma.DeltaL(fg, 0.15))
		c[FGSecondary] = chroma.Mix(fg, chroma.Black, 0.20)
		c[ShadowLight] = chroma.Flat(chroma.DeltaL(bg, look.Depth+0.03))
		c[ShadowDark] = chroma.Flat(chroma.DeltaL(bg, -look.Depth-0.015))
	}
	c[FGSecondary] = chroma.Legible(c[FGSecondary], bg, textContrast)
	c[FGDisabled] = chroma.Mix(bg, fg, disabledShare(look.Light))
	c[Selection] = groundFor(fg, bg, primary, selectedWash(look.Light))
	c[Border] = chroma.Alpha(fg, lineAlpha)
	c[BorderFocused] = focusEdge(chroma.Alpha(fg, edgeAlpha), primary, look.Light)
	c[Scrollbar] = chroma.Mix(bg, fg, 0.16)
	return c
}

// legible returns c without alpha and with enough contrast over ground, or as it is if that is up to the terminal.
func legible(c, ground uint64, want float64) uint64 {
	if isTerminals(c) {
		return c
	}
	return chroma.Legible(chroma.Opaque(c), ground, want)
}

// pageFor returns seed as the color of a page: as it is if it suits the scheme, and otherwise its counterpart with the
// same hue. A light surface reads as tinted with about half the chroma of a dark one.
func pageFor(seed uint64, light bool) uint64 {
	if isTerminals(seed) {
		return seed
	}
	const lightChroma = 0.55 // Part of the chroma that is left at the lightness of the built-in light page.
	low, high := darkColors.pageLightness, lightColors.pageLightness
	mid := (low + high) / 2
	l, ch, h, _ := chroma.ToOKLCH(seed)
	if (l >= mid) == light {
		return chroma.Opaque(seed)
	}
	// Less of it changes toward the middle, which does not move.
	keep := 1 - (1-lightChroma)*min(math.Abs(l-mid)/(mid-low), 1)
	if light {
		ch *= keep
	} else {
		ch /= keep
	}
	return chroma.Flat(chroma.OKLCH(mirrored(l, low, high), ch, h))
}

// textFor returns seed as the color of text: as it is if it suits the scheme, and otherwise its counterpart.
func textFor(seed uint64, light bool) uint64 {
	if isTerminals(seed) {
		return seed
	}
	low, high := lightColors.textLightness, darkColors.textLightness
	l, ch, h, _ := chroma.ToOKLCH(seed)
	if (l > (low+high)/2) == !light {
		return chroma.Opaque(seed)
	}
	return chroma.Flat(chroma.OKLCH(mirrored(l, low, high), ch, h))
}

// mirrored maps a lightness to the other side of a dark and a light one: these two onto each other, black onto white,
// and what is halfway between them onto itself. Applied twice, it returns l.
func mirrored(l, dark, light float64) float64 {
	switch {
	case l <= dark:
		return 1 - l/dark*(1-light)
	case l >= light:
		return dark * (1 - l) / (1 - light)
	}
	return dark + light - l
}

// groundFor returns the opaque bg with a share of c in it, or as much of that as leaves ink legible.
func groundFor(ink, bg, c uint64, share float64) uint64 {
	const parts = 5
	for i := range parts {
		ground := chroma.Mix(bg, c, share*float64(parts-i)/parts)
		if chroma.Contrast(ink, ground) >= textContrast {
			return ground
		}
	}
	return bg
}
