package style

import (
	"image/color"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Color is one of the terminal's own colors, or any sRGB or OKLCH color with alpha.
//
// A plain number is an RGB color, so FG: 0x7AA2F7 needs no constructor. Zero is [NoColor], so black is written
// [Black]. A Color is a [color.Color], and reads and writes as text, so images and config files take it as it is.
type Color uint64

var _ color.Color = NoColor

// Named colors. The top byte of a Color tells its kind; without one it is plain RGB.
const (
	NoColor      Color = 0        // Not set: inherited, or left to the component.
	Black        Color = 1 << 56  // Black, where a plain 0 would be NoColor.
	White        Color = 0xFFFFFF // White.
	DefaultColor Color = 2 << 56  // The terminal's own foreground or background.
	Transparent  Color = 3 << 56  // Nothing: what is behind shows through.
)

// RGB returns an opaque color from its sRGB channels.
func RGB(r, g, b uint8) Color {
	return Color(pack.RGB(r, g, b))
}

// OKLCH returns an opaque color from its perceptual lightness in [0, 1], chroma, and hue in degrees.
func OKLCH(l, c, h float64) Color {
	return Color(chroma.OKLCH(l, c, h))
}

// ANSI returns a color of the terminal's palette: its 16 own colors, then the fixed ones from 16 on.
func ANSI(index uint8) Color {
	return Color(pack.ANSI(index))
}

// LightDark returns a color that turns into light under a [Light] theme and into dark under a [Dark] one, like CSS
// light-dark().
func LightDark(light, dark Color) Color {
	return Color(pack.LightDark(uint64(light), uint64(dark)))
}

// ParseColor reads a color in the notation of [Color.String], or as #rgb, #rgba, #rrggbb or #rrggbbaa.
func ParseColor(s string) (Color, error) {
	c, err := chroma.Parse(s)
	return Color(c), err
}

// Mix returns the color a share t in [0, 1] of the way from a to b.
func Mix(a, b Color, t float64) Color {
	return Color(chroma.Mix(uint64(a), uint64(b), t))
}

// Gradient returns the color at t in [0, 1] along evenly spaced stops.
func Gradient(t float64, stops ...Color) Color {
	return Color(chroma.Gradient(t, stops))
}

// RGBA returns the premultiplied 16-bit channels of c, as [color.Color] has them.
func (c Color) RGBA() (r, g, b, a uint32) {
	return c.NRGBA().RGBA()
}

// NRGBA returns the 8-bit sRGB channels of c.
func (c Color) NRGBA() color.NRGBA {
	return chroma.NRGBA(uint64(c))
}

// ToOKLCH returns the perceptual lightness, chroma, hue in degrees, and alpha of c.
func (c Color) ToOKLCH() (l, ch, h, a float64) {
	return chroma.ToOKLCH(uint64(c))
}

// Alpha returns c with alpha a in [0, 1].
func (c Color) Alpha(a float64) Color {
	return Color(chroma.Alpha(uint64(c), a))
}

// DeltaL returns c with its perceptual lightness moved by dl.
func (c Color) DeltaL(dl float64) Color {
	return Color(chroma.DeltaL(uint64(c), dl))
}

// Luminance returns the relative luminance of c as WCAG contrast is computed from.
func (c Color) Luminance() float64 {
	return chroma.Luminance(uint64(c))
}

// BlendOver returns c laid over dst.
func (c Color) BlendOver(dst Color) Color {
	return Color(chroma.BlendOver(uint64(c), uint64(dst)))
}

// Hex returns the sRGB channels of c as #rrggbb.
func (c Color) Hex() string {
	return chroma.Hex(uint64(c))
}

// String returns c in the notation it was made in, such as "#7aa2f7", "oklch(0.7 0.1 260)" or "ansi(4)".
func (c Color) String() string {
	return chroma.String(uint64(c))
}

// MarshalText writes c as [Color.String] does.
func (c Color) MarshalText() ([]byte, error) {
	return []byte(c.String()), nil
}

// UnmarshalText reads c as [ParseColor] does.
func (c *Color) UnmarshalText(text []byte) error {
	parsed, err := ParseColor(string(text))
	if err == nil {
		*c = parsed
	}
	return err
}
