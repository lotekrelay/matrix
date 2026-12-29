package pack

import "sync"

// Packed color layout (uint64):
//   - bits 56..63: [ColorKind]
//   - bits 48..55: transparency (255 - alpha), so 0 is opaque and bare 0xRRGGBB literals are opaque
//   - bits  0..47: kind-specific payload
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

// ColorKind identifies the encoding stored in a packed color value.
type ColorKind uint8

// Supported color encodings, stored in the high byte of a packed color.
const (
	ColorPlain       ColorKind = iota // Opaque sRGB in the low 24 bits (e.g., 0x7AA2F7); zero means unset.
	ColorRGB                          // Explicit sRGB in the low 24 bits (used for black or non-opaque alpha).
	ColorDefault                      // Terminal's default foreground or background.
	ColorTransparent                  // Fully transparent.
	ColorANSI                         // Index into the terminal's ANSI palette.
	ColorOKLCH                        // Lightness, chroma, and hue quantized to 16 bits each.
	ColorLightDark                    // Index into interned light/dark theme color pairs.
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

// Opacity returns the alpha channel of c in the range [0, 255].
func Opacity(c uint64) uint8 {
	if KindOf(c) == ColorTransparent {
		return 0
	}
	return 255 - uint8(c>>colorSheerShift)
}

// WithOpacity returns c with alpha set to a, promoting a non-zero [ColorPlain] value to [ColorRGB].
func WithOpacity(c uint64, a uint8) uint64 {
	if KindOf(c) == ColorPlain {
		if c == 0 {
			return 0
		}
		c |= uint64(ColorRGB) << colorKindShift
	}
	return c&^colorSheerMask | uint64(255-a)<<colorSheerShift
}

// RGB packs an opaque sRGB color, using [ColorPlain] for non-black colors and [ColorRGB] for black.
func RGB(r, g, b uint8) uint64 {
	c := uint64(r)<<16 | uint64(g)<<8 | uint64(b)
	if c == 0 {
		return uint64(ColorRGB) << colorKindShift
	}
	return c
}

// RGBOf extracts the sRGB channels from a [ColorPlain] or [ColorRGB] value.
func RGBOf(c uint64) (r, g, b uint8) {
	v := c & colorRGBMask
	return uint8(v >> 16), uint8(v >> 8), uint8(v)
}

// ANSI packs an index into the terminal's ANSI color palette.
func ANSI(index uint8) uint64 {
	return uint64(ColorANSI)<<colorKindShift | uint64(index)
}

// ANSIOf extracts the palette index from a [ColorANSI] value.
func ANSIOf(c uint64) uint8 {
	return uint8(c)
}

// OKLCH packs a color with lightness l in [0, 1], chroma ch in [0, 1], and hue h in degrees.
func OKLCH(l, ch, h float64) uint64 {
	h -= colorHueTurn * float64(int(h/colorHueTurn))
	if h < 0 {
		h += colorHueTurn
	}
	return uint64(ColorOKLCH)<<colorKindShift |
		quantize(l, 1)<<(2*colorChannelBits) | quantize(ch, 1)<<colorChannelBits | quantize(h, colorHueTurn)
}

// OKLCHOf extracts the lightness, chroma, and hue from a [ColorOKLCH] value.
func OKLCHOf(c uint64) (l, ch, h float64) {
	return float64(c>>(2*colorChannelBits)&colorChannelMax) / colorChannelMax,
		float64(c>>colorChannelBits&colorChannelMax) / colorChannelMax,
		float64(c&colorChannelMax) / colorChannelMax * colorHueTurn
}

func quantize(v, scale float64) uint64 {
	v = min(max(v/scale, 0), 1)
	return uint64(v*colorChannelMax + 0.5)
}

// LightDark interns and packs a color pair that resolves to light or dark depending on the theme scheme.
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

// LightDarkOf returns the light and dark colors of a [ColorLightDark] value.
func LightDarkOf(c uint64) (light, dark uint64) {
	colorPairs.RLock()
	pair := colorPairs.entries[c&colorValueMask]
	colorPairs.RUnlock()
	return pair[0], pair[1]
}

// ForScheme resolves any nested [ColorLightDark] values for a dark or light
// scheme, multiplying outer alpha into the chosen color. Non-adaptive colors
// are returned unchanged.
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
