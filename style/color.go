package style

import (
	"image/color"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Color represents a terminal palette color, an sRGB color, or an OKLCH color with alpha.
//
// Plain numeric literals represent opaque RGB colors (for example, FG: 0x7AA2F7). Because zero represents [NoColor],
// use [Black] for opaque black. Color implements [color.Color] and text marshaling/unmarshaling.
type Color uint64

var _ color.Color = NoColor

// Named colors. The high byte encodes the color kind; zero indicates plain RGB.
const (
	NoColor      Color = 0        // Unset: inherit from parent or use component default.
	Black        Color = 1 << 56  // Opaque black (distinct from zero/NoColor).
	White        Color = 0xFFFFFF // Opaque white.
	DefaultColor Color = 2 << 56  // Terminal default foreground or background.
	Transparent  Color = 3 << 56  // Fully transparent; underlying content shows through.
)

// RGB returns an opaque sRGB color.
func RGB(r, g, b uint8) Color {
	return Color(pack.RGB(r, g, b))
}

// OKLCH returns an opaque color from perceptual lightness l in [0, 1], chroma c, and hue h in degrees.
func OKLCH(l, c, h float64) Color {
	return Color(chroma.OKLCH(l, c, h))
}

// ANSI returns the terminal palette color at index (0–15 for terminal theme colors, 16–255 for fixed palette entries).
func ANSI(index uint8) Color {
	return Color(pack.ANSI(index))
}

// LightDark returns an adaptive color that resolves to light under a [Light] theme and dark under a [Dark] theme,
// matching CSS light-dark().
func LightDark(light, dark Color) Color {
	return Color(pack.LightDark(uint64(light), uint64(dark)))
}

// ParseColor parses a color string in [Color.String] format or hex formats (#rgb, #rgba, #rrggbb, #rrggbbaa).
func ParseColor(s string) (Color, error) {
	c, err := chroma.Parse(s)
	return Color(c), err
}

// Mix interpolates between a and b at fraction t in [0, 1].
func Mix(a, b Color, t float64) Color {
	return Color(chroma.Mix(uint64(a), uint64(b), t))
}

// Gradient samples evenly spaced color stops at fraction t in [0, 1].
func Gradient(t float64, stops ...Color) Color {
	return Color(chroma.Gradient(t, stops))
}

// RGBA returns the alpha-premultiplied 16-bit channels of c, implementing [color.Color].
func (c Color) RGBA() (r, g, b, a uint32) {
	return c.NRGBA().RGBA()
}

// NRGBA returns the non-premultiplied 8-bit sRGB channels of c.
func (c Color) NRGBA() color.NRGBA {
	return chroma.NRGBA(uint64(c))
}

// ToOKLCH returns c's perceptual lightness, chroma, hue in degrees, and alpha.
func (c Color) ToOKLCH() (l, ch, h, a float64) {
	return chroma.ToOKLCH(uint64(c))
}

// Alpha returns c with its alpha channel set to a in [0, 1].
func (c Color) Alpha(a float64) Color {
	return Color(chroma.Alpha(uint64(c), a))
}

// DeltaL returns c with its perceptual lightness shifted by dl.
func (c Color) DeltaL(dl float64) Color {
	return Color(chroma.DeltaL(uint64(c), dl))
}

// Luminance returns c's WCAG relative luminance.
func (c Color) Luminance() float64 {
	return chroma.Luminance(uint64(c))
}

// BlendOver composites c over dst.
func (c Color) BlendOver(dst Color) Color {
	return Color(chroma.BlendOver(uint64(c), uint64(dst)))
}

// Hex formats c's sRGB channels as #rrggbb.
func (c Color) Hex() string {
	return chroma.Hex(uint64(c))
}

// String formats c in its source notation, such as "#7aa2f7", "oklch(0.7 0.1 260)", or "ansi(4)".
func (c Color) String() string {
	return chroma.String(uint64(c))
}

// MarshalText encodes c using [Color.String].
func (c Color) MarshalText() ([]byte, error) {
	return []byte(c.String()), nil
}

// UnmarshalText decodes c using [ParseColor].
func (c *Color) UnmarshalText(text []byte) error {
	parsed, err := ParseColor(string(text))
	if err == nil {
		*c = parsed
	}
	return err
}
