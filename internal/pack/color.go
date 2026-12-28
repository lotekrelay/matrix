package pack

import "sync"

// A color is a uint64: its kind in the top byte, how far it lets through what is behind it in the next, and its value
// in the 48 bits below. Keeping the transparency rather than the alpha makes a color opaque unless it says otherwise,
// so that a plain 0xRRGGBB is one.
const (
	colorKindShift   = 56
	colorSheerShift  = 48
	colorValueMask   = 1<<colorSheerShift - 1
	colorSheerMask   = 0xFF << colorSheerShift
	colorRGBMask     = 0xFFFFFF
	colorChannelBits = 16
	colorChannelMax  = 1<<colorChannelBits - 1
	colorHueTurn     = 360
)

// ColorKind is what the value of a color is.
type ColorKind uint8

// Kinds of colors. Their numbers are the top byte of the color.
const (
	ColorPlain       ColorKind = iota // sRGB in the low 24 bits, as in 0x7AA2F7. Zero is no color at all.
	ColorRGB                          // sRGB in the low 24 bits, where it has to say so: black, or with alpha.
	ColorDefault                      // The terminal's own foreground or background.
	ColorTransparent                  // Nothing.
	ColorANSI                         // An index into the terminal's palette.
	ColorOKLCH                        // Lightness, chroma and hue, 16 bits each.
	ColorLightDark                    // One of two colors, by the scheme of the theme.
)

var colorPairs struct {
	sync.RWMutex
	entries [][2]uint64
	index   map[[2]uint64]uint64
}

// KindOf returns the kind of c.
func KindOf(c uint64) ColorKind {
	return ColorKind(c >> colorKindShift)
}

// Opacity returns the alpha of c from 0 to 255.
func Opacity(c uint64) uint8 {
	if KindOf(c) == ColorTransparent {
		return 0
	}
	return 255 - uint8(c>>colorSheerShift)
}

// WithOpacity returns c with the alpha a. A plain color turns into a ColorRGB to have it.
func WithOpacity(c uint64, a uint8) uint64 {
	if KindOf(c) == ColorPlain {
		if c == 0 {
			return 0
		}
		c |= uint64(ColorRGB) << colorKindShift
	}
	return c&^colorSheerMask | uint64(255-a)<<colorSheerShift
}

// RGB returns the color with the given sRGB channels: plain, unless it is black.
func RGB(r, g, b uint8) uint64 {
	c := uint64(r)<<16 | uint64(g)<<8 | uint64(b)
	if c == 0 {
		return uint64(ColorRGB) << colorKindShift
	}
	return c
}

// RGBOf returns the sRGB channels of a ColorPlain or a ColorRGB.
func RGBOf(c uint64) (r, g, b uint8) {
	v := c & colorRGBMask
	return uint8(v >> 16), uint8(v >> 8), uint8(v)
}

// ANSI returns the color at index in the terminal's palette.
func ANSI(index uint8) uint64 {
	return uint64(ColorANSI)<<colorKindShift | uint64(index)
}

// ANSIOf returns the palette index of a ColorANSI.
func ANSIOf(c uint64) uint8 {
	return uint8(c)
}

// OKLCH returns the color with lightness l in [0, 1], chroma ch in [0, 1] and hue h in degrees.
func OKLCH(l, ch, h float64) uint64 {
	h -= colorHueTurn * float64(int(h/colorHueTurn))
	if h < 0 {
		h += colorHueTurn
	}
	return uint64(ColorOKLCH)<<colorKindShift |
		quantize(l, 1)<<(2*colorChannelBits) | quantize(ch, 1)<<colorChannelBits | quantize(h, colorHueTurn)
}

// OKLCHOf returns the lightness, chroma and hue of a ColorOKLCH.
func OKLCHOf(c uint64) (l, ch, h float64) {
	return float64(c>>(2*colorChannelBits)&colorChannelMax) / colorChannelMax,
		float64(c>>colorChannelBits&colorChannelMax) / colorChannelMax,
		float64(c&colorChannelMax) / colorChannelMax * colorHueTurn
}

func quantize(v, scale float64) uint64 {
	v = min(max(v/scale, 0), 1)
	return uint64(v*colorChannelMax + 0.5)
}

// LightDark returns the color that is light under a light scheme and dark under a dark one.
func LightDark(light, dark uint64) uint64 {
	pair := [2]uint64{light, dark}
	colorPairs.RLock()
	i, ok := colorPairs.index[pair]
	colorPairs.RUnlock()
	if !ok {
		colorPairs.Lock()
		if i, ok = colorPairs.index[pair]; !ok {
			if colorPairs.index == nil {
				colorPairs.index = make(map[[2]uint64]uint64)
			}
			i = uint64(len(colorPairs.entries))
			colorPairs.entries = append(colorPairs.entries, pair)
			colorPairs.index[pair] = i
		}
		colorPairs.Unlock()
	}
	return uint64(ColorLightDark)<<colorKindShift | i
}

// LightDarkOf returns the two colors of a ColorLightDark.
func LightDarkOf(c uint64) (light, dark uint64) {
	colorPairs.RLock()
	pair := colorPairs.entries[c&colorValueMask]
	colorPairs.RUnlock()
	return pair[0], pair[1]
}

// ForScheme returns c as it is under a dark or a light scheme: the side of a ColorLightDark, with the alpha of c laid
// over its own, and any other color as it is.
func ForScheme(c uint64, dark bool) uint64 {
	for KindOf(c) == ColorLightDark {
		alpha := Opacity(c)
		light, darkSide := LightDarkOf(c)
		if c = light; dark {
			c = darkSide
		}
		if alpha != 255 && c != 0 {
			c = WithOpacity(c, uint8(uint16(Opacity(c))*uint16(alpha)/255))
		}
	}
	return c
}
