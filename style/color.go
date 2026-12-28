package style

// Sentinel colors for unset, terminal-default, and transparent slots.
var (
	NoColor      Color // Unset color; inherits from parent or terminal defaults.
	DefaultColor Color // Terminal default foreground or background (SGR 39/49).
	Transparent  Color // Fully transparent color.
)

// Default seed palette colors used to derive built-in themes.
var (
	NeoWhite       Color // Pure white seed.
	NeoWhiteSoft   Color // Soft off-white seed.
	NeoBlack       Color // Pure black seed.
	NeoGrey        Color // Base grey seed.
	NeoGreyDark    Color // Secondary grey seed.
	NeoBlue        Color // Primary blue seed.
	NeoBlueDark    Color // Dark-surface blue seed.
	NeoPurple      Color // Base purple seed.
	NeoPurpleLight Color // Lightened purple seed.
	NeoRed         Color // Base red seed.
	NeoRedLight    Color // Lightened red seed.
	NeoOrange      Color // Base orange seed.
	NeoOrangeLight Color // Lightened orange seed.
	NeoGreen       Color // Base green seed.
	NeoGreenLight  Color // Lightened green seed.
)

// Color represents a terminal color in sRGB, ANSI palette, or OKLCH form.
type Color struct {
	R     uint8 // Red channel.
	G     uint8 // Green channel.
	B     uint8 // Blue channel.
	A     uint8 // Alpha channel in [0, 255].
	Index uint8 // Palette index for ANSI16 or ANSI256 colors.
}

// RGB returns an opaque 24-bit sRGB Color.
func RGB(r, g, b uint8) Color {
	panic("not implemented")
}

// RGBA returns a 32-bit sRGB Color with alpha a.
func RGBA(r, g, b, a uint8) Color {
	panic("not implemented")
}

// ANSI16 returns a 4-bit ANSI palette Color for idx in [0, 15].
func ANSI16(idx uint8) Color {
	panic("not implemented")
}

// ANSI256 returns an 8-bit xterm-256 palette Color for idx.
func ANSI256(idx uint8) Color {
	panic("not implemented")
}

// Hex parses a #RGB, #RGBA, #RRGGBB, or #RRGGBBAA string, returning NoColor on invalid input.
func Hex(s string) Color {
	panic("not implemented")
}

// OKLCH returns an opaque Color from OKLCH lightness, chroma, and hue degrees.
func OKLCH(l, c, h float64) Color {
	panic("not implemented")
}

// OKLCHA returns a Color from OKLCH coordinates and alpha in [0, 1].
func OKLCHA(l, c, h, a float64) Color {
	panic("not implemented")
}

// IsSet reports whether c is configured rather than NoColor.
func (c Color) IsSet() bool {
	panic("not implemented")
}

// IsDefault reports whether c represents the opaque terminal default color.
func (c Color) IsDefault() bool {
	panic("not implemented")
}

// IsOpaque reports whether c has full alpha (255).
func (c Color) IsOpaque() bool {
	panic("not implemented")
}

// ToOKLCH converts c to OKLCH lightness, chroma, hue degrees, and alpha.
func (c Color) ToOKLCH() (l, ch, h, a float64) {
	panic("not implemented")
}

// DeltaL returns c with its OKLCH lightness shifted by dl.
func (c Color) DeltaL(dl float64) Color {
	panic("not implemented")
}

// Alpha returns a copy of c with alpha clamped to [0, 1].
func (c Color) Alpha(a float64) Color {
	panic("not implemented")
}

// Luminance returns the WCAG relative linear sRGB luminance of c.
func (c Color) Luminance() float64 {
	panic("not implemented")
}

// BlendOver composites c over dst using straight-alpha source-over blending.
func (c Color) BlendOver(dst Color) Color {
	panic("not implemented")
}

// HexString formats the RGB channels of c as lowercase #rrggbb.
func (c Color) HexString() string {
	panic("not implemented")
}

// String returns a human-readable representation of c.
func (c Color) String() string {
	panic("not implemented")
}

// Mix interpolates a toward b by ratio in [0, 1].
func Mix(a, b Color, ratio float64) Color {
	panic("not implemented")
}

// Gradient evaluates an evenly spaced multi-stop gradient at t in [0, 1].
func Gradient(t float64, stops ...Color) Color {
	panic("not implemented")
}
