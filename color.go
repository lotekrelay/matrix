package matrix

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// NoColor is an unset color sentinel that inherits parent or terminal defaults.
var NoColor = Color{}

// DefaultColor requests the terminal emulator's configured default foreground or background (SGR 39/49).
//
// Color math needs the RGB value of that color. Wherever Matrix draws, and for the tokens of the
// [Theme] that [UseTheme] returns, it is the one the terminal reports or [WindowProps] sets, and until
// one is known a neutral that fits the terminal's dark or light mode. A color function that is given
// DefaultColor itself, with no terminal to ask, counts it as the background of a dark terminal,
// [NeoGrey]; [Capabilities] has the terminal's own colors.
var DefaultColor = Color{kind: colorDefault, A: 255}.drawnAs(NeoGrey)

// Transparent is fully transparent black (oklch(0 0 0 / 0)).
var Transparent = OKLCHA(0, 0, 0, 0)

// Canonical perceptual Neo seed tokens derived from Neo's styles/common/colors.scss.
var (
	NeoWhite       = OKLCH(1.0, 0, 0)
	NeoWhiteSoft   = OKLCH(0.93, 0.009, 280)
	NeoBlack       = OKLCH(0, 0, 0)
	NeoGrey        = OKLCH(0.2768, 0, 0)
	NeoGreyDark    = OKLCH(0.3768, 0, 0)
	NeoBlue        = OKLCH(0.50, 0.302, 264.206)
	NeoBlueDark    = NeoBlue.DeltaL(0.35)
	NeoPurple      = OKLCH(0.50, 0.302, 304.206)
	NeoPurpleLight = NeoPurple.DeltaL(0.35)
	NeoRed         = OKLCH(0.50, 0.302, 26.206)
	NeoRedLight    = NeoRed.DeltaL(0.35)
	NeoOrange      = OKLCH(0.72, 0.177, 65)
	NeoOrangeLight = NeoOrange.DeltaL(0.15)
	NeoGreen       = OKLCH(0.52, 0.177, 142.495)
	NeoGreenLight  = NeoGreen.DeltaL(0.25)
)

// Color is an immutable terminal or perceptual OKLCH color.
//
// Its sRGB channels are fixed when it is made, and everything that draws, mixes or blends reads those. An
// [OKLCH] color outside the sRGB gamut has each linear channel clipped to [0, 1], which can shift its hue.
// Its OKLCH coordinates stay as they were given, for [Color.ToOKLCH], [Color.DeltaL] and [Gradient].
type Color struct {
	kind          colorKind
	R, G, B, A    uint8   // 8-bit sRGB channels and alpha (0..255).
	Index         uint8   // Palette index for ANSI-16 (0..15) and ANSI-256 (0..255) colors.
	l, c, h, aFlt float64 // What an OKLCH color was made with.
}

// RGB constructs an opaque 24-bit sRGB [Color].
func RGB(r, g, b uint8) Color {
	return Color{kind: colorRGB, R: r, G: g, B: b, A: 255}
}

// RGBA constructs a 32-bit sRGB [Color] with alpha a in [0, 255].
func RGBA(r, g, b, a uint8) Color {
	return Color{kind: colorRGB, R: r, G: g, B: b, A: a}
}

// ANSI16 constructs a 4-bit ANSI palette [Color] (index 0..15).
func ANSI16(idx uint8) Color {
	idx &= 0x0F
	c := ansiPaletteRGB(idx)
	return Color{kind: colorANSI16, R: c[0], G: c[1], B: c[2], A: 255, Index: idx}
}

// ANSI256 constructs an 8-bit xterm-256 palette [Color] (index 0..255).
func ANSI256(idx uint8) Color {
	c := ansiPaletteRGB(idx)
	return Color{kind: colorANSI256, R: c[0], G: c[1], B: c[2], A: 255, Index: idx}
}

// Hex parses #RGB, #RGBA, #RRGGBB, or #RRGGBBAA (with or without leading #) into a [Color].
// Invalid inputs return [NoColor].
func Hex(s string) Color {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3:
		r, ok1 := parseHexNibble(s[0])
		g, ok2 := parseHexNibble(s[1])
		b, ok3 := parseHexNibble(s[2])
		if !ok1 || !ok2 || !ok3 {
			return NoColor
		}
		return RGB(r*17, g*17, b*17)
	case 4:
		r, ok1 := parseHexNibble(s[0])
		g, ok2 := parseHexNibble(s[1])
		b, ok3 := parseHexNibble(s[2])
		a, ok4 := parseHexNibble(s[3])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return NoColor
		}
		return RGBA(r*17, g*17, b*17, a*17)
	case 6:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return NoColor
		}
		return RGB(uint8(v>>16), uint8(v>>8), uint8(v))
	case 8:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return NoColor
		}
		return RGBA(uint8(v>>24), uint8(v>>16), uint8(v>>8), uint8(v))
	default:
		return NoColor
	}
}

// OKLCH constructs an opaque perceptual OKLCH [Color]
// (lightness l in [0, 1], chroma c >= 0, hue h in degrees [0, 360)).
func OKLCH(l, c, h float64) Color {
	return OKLCHA(l, c, h, 1.0)
}

// OKLCHA constructs a perceptual OKLCH [Color] with explicit alpha a in [0, 1]. See [Color] for
// what becomes of one outside the sRGB gamut.
func OKLCHA(l, c, h, a float64) Color {
	l = normZero(clamp01(l))
	if math.IsNaN(c) || c < 0 {
		c = 0
	}
	c = normZero(c)
	h = normZero(normHue(h))
	a = normZero(clamp01(a))

	sr, sg, sb := oklchToClippedSRGB(l, c, h)
	return Color{
		kind: colorOKLCH,
		R:    srgbFloatToByte(sr),
		G:    srgbFloatToByte(sg),
		B:    srgbFloatToByte(sb),
		A:    srgbFloatToByte(a),
		l:    l,
		c:    c,
		h:    h,
		aFlt: a,
	}
}

// IsSet reports whether c is any configured color (not [NoColor]).
func (c Color) IsSet() bool { return c.kind != colorNone }

// IsDefault reports whether c is [DefaultColor].
func (c Color) IsDefault() bool { return c.kind == colorDefault && c.A == 255 }

// IsOpaque reports whether c is set and completely opaque.
func (c Color) IsOpaque() bool { return c.A == 255 }

// ToOKLCH returns c's perceptual OKLCH coordinates (L, C, H, A).
func (c Color) ToOKLCH() (l, ch, h, a float64) {
	if c.kind == colorOKLCH {
		return c.l, c.c, c.h, c.aFlt
	}
	l, oa, ob := c.toOKLab()
	ch, h = labPolar(oa, ob)
	return l, ch, h, c.floatAlpha()
}

// DeltaL shifts c's OKLCH lightness by dl (CSS oklch(from c calc(l + dl) c h)).
func (c Color) DeltaL(dl float64) Color {
	l, ch, h, a := c.ToOKLCH()
	return OKLCHA(l+dl, ch, h, a)
}

// Alpha returns a copy of c with alpha set to a in [0, 1].
func (c Color) Alpha(a float64) Color {
	switch a = clamp01(a); c.kind {
	case colorNone, colorOKLCH:
		return OKLCHA(c.l, c.c, c.h, a)
	case colorDefault:
		c.A = srgbFloatToByte(a)
		return c
	default:
		return RGBA(c.R, c.G, c.B, srgbFloatToByte(a))
	}
}

// Luminance returns c's relative WCAG sRGB luminance in [0, 1].
func (c Color) Luminance() float64 {
	r, g, b := c.toLinear()
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// BlendOver composites c over dst with Porter-Duff source-over on 8-bit gamma-encoded sRGB channels.
// Over [NoColor] there is nothing to blend with, and c keeps its alpha.
func (c Color) BlendOver(dst Color) Color {
	switch {
	case c.A == 0:
		return dst
	case c.A == 255 || !dst.IsSet():
		return c
	}
	return RGBA(overStraight(c.R, c.G, c.B, c.A, dst.R, dst.G, dst.B, dst.A))
}

// HexString formats c as #rrggbb.
func (c Color) HexString() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// String formats c for diagnostics.
func (c Color) String() string {
	switch {
	case !c.IsSet():
		return "none"
	case c.IsDefault():
		return "default"
	case c.kind == colorANSI16:
		return fmt.Sprintf("ansi16(%d)", c.Index)
	case c.kind == colorANSI256:
		return fmt.Sprintf("ansi256(%d)", c.Index)
	case c.kind == colorOKLCH:
		return fmt.Sprintf("oklch(%.4f %.4f %.2f / %.2f)", c.l, c.c, c.h, c.aFlt)
	case c.A < 255:
		return fmt.Sprintf("rgba(%d,%d,%d,%d)", c.R, c.G, c.B, c.A)
	default:
		return c.HexString()
	}
}

// Mix interpolates from a to b by ratio in [0, 1] in gamma-encoded sRGB with premultiplied alpha,
// as CSS color-mix(in srgb, a, b <ratio*100>%) does with two colors inside the sRGB gamut.
func Mix(a, b Color, ratio float64) Color {
	t := clamp01(ratio)
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	ar, ag, ab, aa := premultipliedSRGB(a)
	br, bg, bb, ba := premultipliedSRGB(b)
	alpha := lerpF(aa, ba, t)
	if alpha <= 1e-7 {
		return Transparent
	}
	l, oa, ob := linearSRGBToOKLab(
		srgbToLinear(lerpF(ar, br, t)/alpha),
		srgbToLinear(lerpF(ag, bg, t)/alpha),
		srgbToLinear(lerpF(ab, bb, t)/alpha),
	)
	return fromOKLab(l, oa, ob, alpha)
}

// Gradient returns the color at position t in [0, 1] along stops, which are spread evenly from
// 0 to 1. It interpolates in perceptual OKLab with premultiplied alpha, so a fade to a transparent
// stop keeps its hue instead of darkening. Two stops make a plain perceptual blend.
func Gradient(t float64, stops ...Color) Color {
	g := make(okLabGradient, 0, 8)
	for _, c := range stops {
		g = append(g, toOKLabStop(c))
	}
	return g.at(t)
}

type colorKind uint8

const (
	colorNone colorKind = iota
	colorDefault
	colorANSI16
	colorANSI256
	colorRGB
	colorOKLCH
)

func parseHexNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

// fromOKLab constructs an OKLCH color from rectangular OKLab coordinates and alpha.
func fromOKLab(l, a, b, alpha float64) Color {
	ch, h := labPolar(a, b)
	return OKLCHA(l, ch, h, alpha)
}

// drawnAs gives [DefaultColor], at any alpha, the RGB value of def, which the terminal draws it in. It
// stays a default color. Any other color is returned as it is.
func (c Color) drawnAs(def Color) Color {
	if c.kind == colorDefault {
		c.R, c.G, c.B = def.R, def.G, def.B
	}
	return c
}

func (c Color) floatAlpha() float64 {
	if c.kind == colorOKLCH {
		return c.aFlt
	}
	return float64(c.A) / 255.0
}

// toSRGB returns c's gamma-encoded sRGB channels and alpha in [0, 1].
func (c Color) toSRGB() (r, g, b, a float64) {
	return float64(c.R) / 255.0, float64(c.G) / 255.0, float64(c.B) / 255.0, float64(c.A) / 255.0
}

func premultipliedSRGB(c Color) (r, g, b, a float64) {
	r, g, b, a = c.toSRGB()
	return r * a, g * a, b * a, a
}

func (c Color) toLinear() (r, g, b float64) {
	r, g, b, _ = c.toSRGB()
	return srgbToLinear(r), srgbToLinear(g), srgbToLinear(b)
}

// toOKLab returns c's rectangular OKLab coordinates.
func (c Color) toOKLab() (l, a, b float64) {
	if c.kind == colorOKLCH {
		a, b = oklchLabAB(c.c, c.h)
		return c.l, a, b
	}
	return linearSRGBToOKLab(c.toLinear())
}

type okLabStop struct {
	color          Color
	l, a, b, alpha float64
}

func toOKLabStop(c Color) okLabStop {
	l, a, b := c.toOKLab()
	return okLabStop{color: c, l: l, a: a, b: b, alpha: c.floatAlpha()}
}

// okLabGradient is the stops of a [Gradient].
type okLabGradient []okLabStop

func (g okLabGradient) at(t float64) Color {
	if len(g) == 0 {
		return NoColor
	}
	seg, t := math.Modf(clamp01(t) * float64(len(g)-1))
	from := &g[int(seg)]
	if t <= 1e-9 {
		return from.color
	}
	to := &g[int(seg)+1]
	if t >= 1-1e-9 {
		return to.color
	}
	// Weigh each stop by its alpha, as CSS does: a transparent stop then gives no color of its
	// own to the blend, only its transparency.
	wf, wt := from.alpha*(1-t), to.alpha*t
	alpha := wf + wt
	if alpha <= 0 {
		wf, wt = 1-t, t
	}
	n := wf + wt
	return fromOKLab((from.l*wf+to.l*wt)/n, (from.a*wf+to.a*wt)/n, (from.b*wf+to.b*wt)/n, alpha)
}

// over8 composites channel s with alpha a over channel d of an opaque pixel.
func over8(s, d, a uint8) uint8 {
	return uint8((uint32(s)*uint32(a) + uint32(d)*uint32(255-a) + 127) / 255)
}

// overStraight composites a straight-alpha RGBA pixel s over d.
func overStraight(sr, sg, sb, sa, dr, dg, db, da uint8) (r, g, b, a uint8) {
	switch {
	case sa == 0:
		return dr, dg, db, da
	case sa == 255 || da == 0:
		return sr, sg, sb, sa
	case da == 255:
		return over8(sr, dr, sa), over8(sg, dg, sa), over8(sb, db, sa), 255
	}
	ws, wd := uint32(sa)*255, uint32(da)*uint32(255-sa)
	outA := uint32(sa) + (wd+127)/255
	denom := outA * 255
	ch := func(s, d uint8) uint8 {
		return uint8(min(255, (uint32(s)*ws+uint32(d)*wd+denom/2)/denom))
	}
	return ch(sr, dr), ch(sg, dg), ch(sb, db), uint8(outA)
}

// blendOverToCell is [Color.BlendOver] for the cells of a terminal that draws [DefaultColor] in backdrop,
// giving a canonical terminal cell color.
func (c Color) blendOverToCell(dst, backdrop *Color) Color {
	if c.A == 0 || c.A == 255 || !dst.IsSet() {
		return c.BlendOver(*dst).toCellColor()
	}
	if dst.IsDefault() {
		dst = backdrop
	}
	return RGBA(overStraight(c.R, c.G, c.B, c.A, dst.R, dst.G, dst.B, dst.A))
}

// toCellColor normalizes c into its canonical terminal cell representation so OKLCH and RGB
// colors producing identical terminal SGR sequences compare equal (==) inside [Buffer].
func (c Color) toCellColor() Color {
	switch {
	case c.IsDefault():
		return DefaultColor
	case c.kind == colorOKLCH || c.kind == colorDefault:
		return RGBA(c.R, c.G, c.B, c.A)
	default:
		return c
	}
}

func (c Color) toANSI16() uint8 {
	if c.kind == colorANSI16 {
		return c.Index & 0x0F
	}
	return nearestANSI16(c)
}

func (c Color) toANSI256() uint8 {
	if c.kind == colorANSI16 || c.kind == colorANSI256 {
		return c.Index
	}
	return nearestANSI256(c.R, c.G, c.B)
}

func oklchLabAB(ch, h float64) (a, b float64) {
	if ch == 0 {
		return 0, 0
	}
	if math.IsNaN(h) || math.IsInf(h, 0) {
		h = 0
	}
	rad := h * (math.Pi / 180.0)
	return ch * math.Cos(rad), ch * math.Sin(rad)
}

// labPolar returns the chroma and hue of rectangular OKLab a and b.
func labPolar(a, b float64) (ch, h float64) {
	if ch = math.Hypot(a, b); ch > 1e-7 {
		h = normHue(math.Atan2(b, a) * (180.0 / math.Pi))
	}
	return ch, h
}

// oklchToClippedSRGB converts to gamma-encoded sRGB, clipping each linear channel to [0, 1].
func oklchToClippedSRGB(l, ch, h float64) (r, g, b float64) {
	L := clamp01(l)
	if L <= 0 {
		return 0, 0, 0
	}
	if L >= 1 {
		return 1, 1, 1
	}
	oa, ob := oklchLabAB(ch, h)
	lr, lg, lb := oklabToLinearSRGB(L, oa, ob)
	return linearToSRGB(clamp01(lr)), linearToSRGB(clamp01(lg)), linearToSRGB(clamp01(lb))
}

func oklabToLinearSRGB(L, a, b float64) (lr, lg, lb float64) {
	l_ := L + 0.3963377774*a + 0.2158037573*b
	m_ := L - 0.1055613458*a - 0.0638541728*b
	s_ := L - 0.0894841775*a - 1.2914855480*b

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_

	lr = +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	lg = -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	lb = -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	return lr, lg, lb
}

func linearSRGBToOKLab(r, g, b float64) (L, oa, ob float64) {
	l := 0.4122214708*r + 0.5363325363*g + 0.0514459929*b
	m := 0.2119034982*r + 0.6806995451*g + 0.1073969566*b
	s := 0.0883024619*r + 0.2817188376*g + 0.6299787005*b

	l_ := math.Cbrt(l)
	m_ := math.Cbrt(m)
	s_ := math.Cbrt(s)

	L = 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_
	oa = 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_
	ob = 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_
	return L, oa, ob
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func normHue(h float64) float64 {
	if math.IsNaN(h) || math.IsInf(h, 0) {
		return 0
	}
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	if math.Abs(h-360.0) < 1e-9 {
		h = 0
	}
	return h
}

func normZero(v float64) float64 {
	if v == 0 || math.IsNaN(v) {
		return 0
	}
	return v
}

func srgbFloatToByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

var ansi16Table = [16][3]uint8{
	{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0},
	{0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
	{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
	{0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
}

var cubeSteps = [6]uint8{0, 95, 135, 175, 215, 255}

func ansiPaletteRGB(idx uint8) [3]uint8 {
	if idx < 16 {
		return ansi16Table[idx]
	}
	if idx >= 232 {
		v := 8 + (idx-232)*10
		return [3]uint8{v, v, v}
	}
	n := idx - 16
	return [3]uint8{cubeSteps[n/36], cubeSteps[(n/6)%6], cubeSteps[n%6]}
}

// A 16-color terminal draws each palette entry in its own shade, so contrast between two
// entries is judged on the palettes most of them ship: VGA and the legacy Windows console,
// xterm, and the Linux console. A pair that reads on all three reads on most terminals.
var ansi16Palettes = [...][16][3]uint8{
	ansi16Table,
	{
		{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0},
		{0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
		{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
		{92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	},
	{
		{0, 0, 0}, {170, 0, 0}, {0, 170, 0}, {170, 85, 0},
		{0, 0, 170}, {170, 0, 170}, {0, 170, 170}, {170, 170, 170},
		{85, 85, 85}, {255, 85, 85}, {85, 255, 85}, {255, 255, 85},
		{85, 85, 255}, {255, 85, 255}, {85, 255, 255}, {255, 255, 255},
	},
}

// ansi16Lab holds the OKLab coordinates of each palette entry, averaged over ansi16Palettes.
var ansi16Lab = func() (lab [16][3]float64) {
	for i := range lab {
		for _, pal := range ansi16Palettes {
			l, a, b := RGB(pal[i][0], pal[i][1], pal[i][2]).toOKLab()
			lab[i][0] += l / float64(len(ansi16Palettes))
			lab[i][1] += a / float64(len(ansi16Palettes))
			lab[i][2] += b / float64(len(ansi16Palettes))
		}
	}
	return lab
}()

// ansi16Contrast[f][b] is the lowest WCAG contrast of entry f against entry b on any of
// ansi16Palettes.
var ansi16Contrast = func() (t [16][16]float64) {
	for f := range t {
		for b := range t[f] {
			t[f][b] = math.Inf(1)
			for _, pal := range ansi16Palettes {
				cf, cb := pal[f], pal[b]
				t[f][b] = min(t[f][b], contrastRatio(RGB(cf[0], cf[1], cf[2]), RGB(cb[0], cb[1], cb[2])))
			}
		}
	}
	return t
}()

// ansi16Neutrals are the palette's greys, darkest first.
var ansi16Neutrals = [4]uint8{0, 8, 7, 15}

func ansi16IsNeutral(idx uint8) bool { return idx == 0 || idx == 7 || idx == 8 || idx == 15 }

// A color maps to one of the palette's twelve hues only when it is clearly a color: at least
// ansi16HueChroma of OKLCH chroma, and lighter than ansi16HueLightness. The palette's hues are
// fully saturated, so a tinted grey such as a navy page background belongs with the greys,
// and so does anything close to black.
const (
	ansi16HueChroma    = 0.065
	ansi16HueLightness = 0.25
)

// nearestANSI16 maps the sRGB value of c to one of the 16 palette entries. A grey or tinted grey
// takes the closest of the four greys. A color takes the perceptually closest hue, so that
// an accent stays the color it was and light and dark variants keep their order.
func nearestANSI16(c Color) uint8 {
	l, a, b := linearSRGBToOKLab(c.toLinear())
	if l >= ansi16HueLightness && math.Hypot(a, b) >= ansi16HueChroma {
		best, bestDist := uint8(1), math.Inf(1)
		for i := range uint8(16) {
			if ansi16IsNeutral(i) {
				continue
			}
			p := ansi16Lab[i]
			dl, da, db := l-p[0], a-p[1], b-p[2]
			if d := dl*dl + da*da + db*db; d < bestDist {
				best, bestDist = i, d
			}
		}
		return best
	}
	rgb := [3]uint8{c.R, c.G, c.B}
	best, bestDist := uint8(0), int(1<<30)
	for _, i := range ansi16Neutrals {
		if d := rgbDistSq(rgb, ansi16Table[i]); d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

// ansi16TextContrast is the contrast text must keep on a 16-color terminal, given the
// contrast its colors had in full color: body text stays clear, secondary text stays
// legible, and decoration that was faint to begin with is left alone.
func ansi16TextContrast(fg, bg Color) float64 {
	switch src := contrastRatio(fg, bg); {
	case src >= 7:
		return 4.5
	case src >= 4.5:
		return 3
	case src >= 3:
		return 2
	default:
		return 0
	}
}

// ansi16TextIndex returns the palette entry for text drawn in fg over bg, given the entries
// fi and bi the two colors map to on their own. Text that read clearly in full color keeps
// enough contrast to read on a 16-color terminal: a hue moves between its dim and bright
// entry, and a grey moves toward black or white.
//
// Many 16-color terminals draw bold text in the bright variant of entries 0 to 7. plain
// reports whether the text must be sent without bold to stay readable there.
func ansi16TextIndex(fg, bg Color, fi, bi uint8, bold bool) (idx uint8, plain bool) {
	want := ansi16TextContrast(fg, bg)
	if want == 0 {
		return fi, false
	}
	idx = ansi16TextEntry(fg, fi, bi, want)
	plain = bold && idx < 8 && ansi16Contrast[idx|8][bi] < min(want, 3)
	return idx, plain
}

func ansi16TextEntry(fg Color, fi, bi uint8, want float64) uint8 {
	if !ansi16IsNeutral(fi) {
		// Moving between a hue's dim and bright entry keeps the hue, so a hue takes
		// whichever of the two reads better unless the nearer one is already clear. A hue
		// carries meaning, so it is kept while it can be made out at all.
		best := fi
		if alt := fi ^ 8; ansi16Contrast[fi][bi] < 4.5 && ansi16Contrast[alt][bi] > ansi16Contrast[fi][bi] {
			best = alt
		}
		if ansi16Contrast[best][bi] >= 2 {
			return best
		}
	} else if ansi16Contrast[fi][bi] >= want {
		return fi
	}
	l, _, _ := fg.toOKLab()
	best, bestDist := fi, math.Inf(1)
	for _, n := range ansi16Neutrals {
		if d := math.Abs(l - ansi16Lab[n][0]); ansi16Contrast[n][bi] >= want && d < bestDist {
			best, bestDist = n, d
		}
	}
	if !math.IsInf(bestDist, 1) {
		return best
	}
	for _, n := range ansi16Neutrals {
		if ansi16Contrast[n][bi] > ansi16Contrast[best][bi] {
			best = n
		}
	}
	return best
}

func cubeComponent(v uint8) int {
	if v < 48 {
		return 0
	}
	if v < 115 {
		return 1
	}
	return min(5, int(v-35)/40)
}

func nearestANSI256(r, g, b uint8) uint8 {
	rgb := [3]uint8{r, g, b}
	ir, ig, ib := cubeComponent(r), cubeComponent(g), cubeComponent(b)
	cubeIdx := uint8(16 + 36*ir + 6*ig + ib)
	bestIdx, bestDist := cubeIdx, rgbDistSq(rgb, ansiPaletteRGB(cubeIdx))

	avg := (int(r) + int(g) + int(b)) / 3
	graySlot := min(23, max(0, (avg-3)/10))
	grayIdx := uint8(232 + graySlot)
	if rgbDistSq(rgb, ansiPaletteRGB(grayIdx)) < bestDist {
		bestIdx = grayIdx
	}
	return bestIdx
}
