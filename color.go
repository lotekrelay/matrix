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
var DefaultColor = Color{kind: colorDefault, A: 255, aFlt: 1}

// Transparent is fully transparent black (oklch(0 0 0 / 0)).
var Transparent = OKLCHA(0, 0, 0, 0)

// Canonical perceptual Neo seed tokens derived from Neo's styles/common/colors.scss.
var (
	NeoWhite       = OKLCH(1.0, 0, 0)
	NeoWhiteSoft   = OKLCH(0.93, 0.009, 280)
	NeoBlack       = OKLCH(0, 0, 0)
	NeoGrey        = OKLCH(0.2768, 0, 0)
	NeoGreyDark    = OKLCH(0.3768, 0, 0)
	NeoGreyLight   = OKLCH(0.4768, 0, 0)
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

// Color represents an immutable terminal and perceptual CSS Color 4 OKLCH color.
// Colors constructed via [OKLCH] and [OKLCHA] retain full float64 perceptual coordinates
// (including out-of-gamut chroma prior to sRGB mixing or compositing) while caching precomputed
// 8-bit sRGB channels for zero-cost terminal cell painting and SGR diffing.
type Color struct {
	kind          colorKind
	R, G, B, A    uint8 // Precomputed 8-bit sRGB channels and alpha (0..255).
	Index         uint8 // Palette index for ANSI-16 (0..15) and ANSI-256 (0..255) colors.
	l, c, h, aFlt float64
}

// RGB constructs an opaque 24-bit sRGB [Color].
func RGB(r, g, b uint8) Color {
	return Color{kind: colorRGB, R: r, G: g, B: b, A: 255, aFlt: 1}
}

// RGBA constructs a 32-bit sRGB [Color] with alpha a in [0, 255].
func RGBA(r, g, b, a uint8) Color {
	return Color{kind: colorRGB, R: r, G: g, B: b, A: a, aFlt: normZero(float64(a) / 255.0)}
}

// ANSI16 constructs a 4-bit ANSI palette [Color] (index 0..15).
func ANSI16(idx uint8) Color {
	idx &= 0x0F
	c := ansiPaletteRGB(idx)
	return Color{kind: colorANSI16, R: c[0], G: c[1], B: c[2], A: 255, Index: idx, aFlt: 1}
}

// ANSI256 constructs an 8-bit xterm-256 palette [Color] (index 0..255).
func ANSI256(idx uint8) Color {
	c := ansiPaletteRGB(idx)
	return Color{kind: colorANSI256, R: c[0], G: c[1], B: c[2], A: 255, Index: idx, aFlt: 1}
}

// Hex parses #RGB, #RGBA, #RRGGBB, or #RRGGBBAA (with or without leading #) into a [Color].
// Invalid inputs return [NoColor].
func Hex(s string) Color {
	s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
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

// OKLCH constructs an opaque perceptual CSS Color 4 OKLCH [Color]
// (lightness l in [0, 1], chroma c >= 0, hue h in degrees [0, 360)).
func OKLCH(l, c, h float64) Color {
	return OKLCHA(l, c, h, 1.0)
}

// OKLCHA constructs a perceptual CSS Color 4 OKLCH [Color] with explicit alpha a in [0, 1].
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

// FromOKLab constructs an OKLCH [Color] from rectangular OKLab (l, a, b) coordinates and alpha.
func FromOKLab(l, a, b, alpha float64) Color {
	ch := math.Hypot(a, b)
	h := 0.0
	if ch > 1e-7 {
		h = normHue(math.Atan2(b, a) * (180.0 / math.Pi))
	}
	return OKLCHA(l, ch, h, alpha)
}

// FromSRGB constructs an OKLCH [Color] from normalized [0, 1] gamma-encoded sRGB + alpha channels.
func FromSRGB(r, g, b, a float64) Color {
	L, oa, ob := linearSRGBToOKLab(
		srgbToLinear(clamp01(r)),
		srgbToLinear(clamp01(g)),
		srgbToLinear(clamp01(b)),
	)
	return FromOKLab(L, oa, ob, a)
}

// IsSet reports whether c is any configured color (not [NoColor]).
func (c Color) IsSet() bool { return c.kind != colorNone }

// IsDefault reports whether c is [DefaultColor].
func (c Color) IsDefault() bool { return c.kind == colorDefault }

// IsOpaque reports whether c is set and completely opaque (alpha == 1).
func (c Color) IsOpaque() bool {
	if !c.IsSet() {
		return false
	}
	if c.kind == colorOKLCH {
		return c.aFlt >= 1.0-1e-7
	}
	return c.A == 255
}

// BlendOverBackdrop composites c over dst, substituting backdrop when dst is unset or [DefaultColor].
func (c Color) BlendOverBackdrop(dst, backdrop Color) Color {
	if !dst.IsSet() || dst.IsDefault() {
		dst = backdrop
	}
	return c.BlendOver(dst)
}

// IsANSI16 reports whether c is a 4-bit ANSI palette color.
func (c Color) IsANSI16() bool { return c.kind == colorANSI16 }

// IsANSI256 reports whether c is an 8-bit xterm-256 palette color.
func (c Color) IsANSI256() bool { return c.kind == colorANSI256 }

// ResolveRGB returns c's 8-bit sRGB channels.
func (c Color) ResolveRGB() (uint8, uint8, uint8) {
	return c.R, c.G, c.B
}

// FloatAlpha returns c's alpha channel in [0, 1].
func (c Color) FloatAlpha() float64 {
	if c.kind == colorNone {
		return 0
	}
	if c.kind == colorOKLCH {
		return c.aFlt
	}
	return float64(c.A) / 255.0
}

// ToOKLCH returns c's perceptual OKLCH coordinates (L, C, H, A).
func (c Color) ToOKLCH() (l, ch, h, a float64) {
	if c.kind == colorOKLCH {
		return c.l, c.c, c.h, c.aFlt
	}
	if !c.IsSet() {
		return 0, 0, 0, 0
	}
	ok := FromSRGB(float64(c.R)/255.0, float64(c.G)/255.0, float64(c.B)/255.0, c.FloatAlpha())
	return ok.l, ok.c, ok.h, ok.aFlt
}

// ToOKLab returns c's rectangular OKLab coordinates (L, a, b).
func (c Color) ToOKLab() (l, a, b float64) {
	L, ch, h, _ := c.ToOKLCH()
	oa, ob := oklchLabAB(ch, h)
	return L, oa, ob
}

// InGamut reports whether c maps inside the [0, 1] linear sRGB cube.
func (c Color) InGamut() bool {
	r, g, b := c.toLinearSRGBRaw()
	const eps = -1e-6
	const hi = 1.0 + 1e-6
	return r >= eps && r <= hi && g >= eps && g <= hi && b >= eps && b <= hi
}

// ToSRGB converts c to clipped [0, 1] gamma-encoded sRGB channels plus alpha in [0, 1].
func (c Color) ToSRGB() (r, g, b, a float64) {
	if c.kind == colorOKLCH {
		sr, sg, sb := oklchToClippedSRGB(c.l, c.c, c.h)
		return sr, sg, sb, c.aFlt
	}
	if !c.IsSet() {
		return 0, 0, 0, 0
	}
	return float64(c.R) / 255.0, float64(c.G) / 255.0, float64(c.B) / 255.0, c.FloatAlpha()
}

// WithLightness returns c in OKLCH space with lightness replaced by l (clamped to [0, 1]).
func (c Color) WithLightness(l float64) Color {
	_, ch, h, a := c.ToOKLCH()
	return OKLCHA(l, ch, h, a)
}

// DeltaL shifts c's OKLCH lightness by dl (CSS oklch(from c calc(l + dl) c h)).
func (c Color) DeltaL(dl float64) Color {
	l, ch, h, a := c.ToOKLCH()
	return OKLCHA(l+dl, ch, h, a)
}

// WithChroma returns c in OKLCH space with chroma replaced by ch (>= 0).
func (c Color) WithChroma(ch float64) Color {
	l, _, h, a := c.ToOKLCH()
	return OKLCHA(l, ch, h, a)
}

// DeltaC shifts c's OKLCH chroma by dc.
func (c Color) DeltaC(dc float64) Color {
	l, ch, h, a := c.ToOKLCH()
	return OKLCHA(l, ch+dc, h, a)
}

// WithHue returns c in OKLCH space with hue replaced by h (degrees normalized to [0, 360)).
func (c Color) WithHue(h float64) Color {
	l, ch, _, a := c.ToOKLCH()
	return OKLCHA(l, ch, h, a)
}

// DeltaH rotates c's OKLCH hue by dh degrees.
func (c Color) DeltaH(dh float64) Color {
	l, ch, h, a := c.ToOKLCH()
	return OKLCHA(l, ch, h+dh, a)
}

// Alpha returns a copy of c with alpha set to a in [0, 1].
func (c Color) Alpha(a float64) Color {
	if !c.IsSet() {
		return OKLCHA(0, 0, 0, a)
	}
	if c.kind == colorOKLCH {
		return OKLCHA(c.l, c.c, c.h, a)
	}
	ca := clamp01(a)
	return RGBA(c.R, c.G, c.B, srgbFloatToByte(ca))
}

// Luminance returns c's relative WCAG sRGB luminance in [0, 1].
func (c Color) Luminance() float64 {
	r, g, b, _ := c.ToSRGB()
	return 0.2126*srgbToLinear(r) + 0.7152*srgbToLinear(g) + 0.0722*srgbToLinear(b)
}

// BlendOver composites c over dst using Porter-Duff source-over in CSS Color 4 sRGB space.
func (c Color) BlendOver(dst Color) Color {
	if !c.IsSet() {
		return dst
	}
	sa := c.FloatAlpha()
	if sa >= 1.0-1e-7 {
		return c
	}
	if sa <= 1e-7 {
		return dst
	}
	if !dst.IsSet() || dst.IsDefault() {
		return c.Alpha(1)
	}
	if c.kind == colorOKLCH || dst.kind == colorOKLCH {
		sr, sg, sb, sa := c.toSRGBRaw()
		dr, dg, db, da := dst.toSRGBRaw()
		inv := 1.0 - sa
		outA := sa + da*inv
		if outA <= 1e-7 {
			return Transparent
		}
		outR := (clamp01(sr*sa) + dr*da*inv) / outA
		outG := (clamp01(sg*sa) + dg*da*inv) / outA
		outB := (clamp01(sb*sa) + db*da*inv) / outA
		return fromSRGBRaw(outR, outG, outB, outA)
	}
	da := dst.FloatAlpha()
	inv := 1.0 - sa
	outA := sa + da*inv
	if outA <= 1e-7 {
		return RGBA(0, 0, 0, 0)
	}
	sr, sg, sb := byteToUnitFloat[c.R], byteToUnitFloat[c.G], byteToUnitFloat[c.B]
	dr, dg, db := byteToUnitFloat[dst.R], byteToUnitFloat[dst.G], byteToUnitFloat[dst.B]
	return RGBA(
		srgbFloatToByte((sr*sa+dr*da*inv)/outA),
		srgbFloatToByte((sg*sa+dg*da*inv)/outA),
		srgbFloatToByte((sb*sa+db*da*inv)/outA),
		srgbFloatToByte(outA),
	)
}

// HexString formats c as #rrggbb.
func (c Color) HexString() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// String formats c for diagnostics.
func (c Color) String() string {
	switch c.kind {
	case colorNone:
		return "none"
	case colorDefault:
		return "default"
	case colorANSI16:
		return fmt.Sprintf("ansi16(%d)", c.Index)
	case colorANSI256:
		return fmt.Sprintf("ansi256(%d)", c.Index)
	case colorOKLCH:
		return fmt.Sprintf("oklch(%.4f %.4f %.2f / %.2f)", c.l, c.c, c.h, c.aFlt)
	default:
		if c.A < 255 {
			return fmt.Sprintf("rgba(%d,%d,%d,%d)", c.R, c.G, c.B, c.A)
		}
		return c.HexString()
	}
}

// Downgrade maps c down to profile when writing to 256-color, 16-color, or monochrome terminals.
func (c Color) Downgrade(profile ColorProfile) Color {
	if !c.IsSet() || c.IsDefault() {
		return c
	}
	switch profile {
	case ProfileNone, ProfilePlain:
		return NoColor
	case ProfileANSI16:
		if c.kind == colorANSI16 {
			return c
		}
		return ANSI16(c.toANSI16())
	case ProfileANSI256:
		if c.kind == colorANSI16 || c.kind == colorANSI256 {
			return c
		}
		return ANSI256(c.toANSI256())
	default:
		return c
	}
}

// Mix interpolates from a to b in unclamped premultiplied sRGB by ratio in [0, 1],
// matching CSS color-mix(in srgb, a, b <ratio*100>%).
func Mix(a, b Color, ratio float64) Color {
	t := clamp01(ratio)
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	ar, ag, ab, aa := a.toSRGBRaw()
	br, bg, bb, ba := b.toSRGBRaw()
	return mixRawSRGB(ar, ag, ab, aa, br, bg, bb, ba, t)
}

// LerpOKLCH interpolates from a to b directly in perceptual OKLab/OKLCH space by t in [0, 1].
func LerpOKLCH(a, b Color, t float64) Color {
	t = clamp01(t)
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return lerpOKLabPrecomputed(a, b, toOKLabStop(a), toOKLabStop(b), t)
}

// Blend1D computes a perceptual multi-stop OKLCH 1D gradient of length steps across stops.
func Blend1D(steps int, stops ...Color) []Color {
	if steps <= 0 || len(stops) == 0 {
		return nil
	}
	out := make([]Color, steps)
	if len(stops) == 1 || steps == 1 {
		for i := range out {
			out[i] = stops[0]
		}
		return out
	}
	var g okLabGradient
	g.init(stops)
	inv := 1.0 / float64(steps-1)
	for i := range out {
		out[i] = g.at(float64(i) * inv)
	}
	return out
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

// toLinearSRGBRaw returns c's unclamped linear sRGB channels using the CSS Color 4 OKLab matrix.
func (c Color) toLinearSRGBRaw() (r, g, b float64) {
	L, oa, ob := c.ToOKLab()
	return oklabToLinearSRGB(L, oa, ob)
}

func (c Color) toSRGBRaw() (r, g, b, a float64) {
	if c.kind == colorOKLCH {
		oa, ob := oklchLabAB(c.c, c.h)
		lr, lg, lb := oklabToLinearSRGB(c.l, oa, ob)
		return linearToSRGBExt(lr), linearToSRGBExt(lg), linearToSRGBExt(lb), c.aFlt
	}
	if !c.IsSet() {
		return 0, 0, 0, 0
	}
	return float64(c.R) / 255.0, float64(c.G) / 255.0, float64(c.B) / 255.0, c.FloatAlpha()
}

func fromSRGBRaw(r, g, b, a float64) Color {
	L, oa, ob := linearSRGBToOKLab(srgbToLinearExt(r), srgbToLinearExt(g), srgbToLinearExt(b))
	return FromOKLab(L, oa, ob, a)
}

func mixRawSRGB(ar, ag, ab, aa, br, bg, bb, ba, t float64) Color {
	w1 := 1.0 - t
	w2 := t
	outA := aa*w1 + ba*w2
	if outA <= 1e-7 {
		return Transparent
	}
	outR := (ar*aa*w1 + br*ba*w2) / outA
	outG := (ag*aa*w1 + bg*ba*w2) / outA
	outB := (ab*aa*w1 + bb*ba*w2) / outA
	return fromSRGBRaw(outR, outG, outB, outA)
}

type srgbMix struct {
	a, b           Color
	ar, ag, ab, aa float64
	br, bg, bb, ba float64
}

func newSRGBMix(a, b Color) srgbMix {
	m := srgbMix{a: a, b: b}
	m.ar, m.ag, m.ab, m.aa = a.toSRGBRaw()
	m.br, m.bg, m.bb, m.ba = b.toSRGBRaw()
	return m
}

func (m *srgbMix) at(ratio float64) Color {
	t := clamp01(ratio)
	if t <= 0 {
		return m.a
	}
	if t >= 1 {
		return m.b
	}
	return mixRawSRGB(m.ar, m.ag, m.ab, m.aa, m.br, m.bg, m.bb, m.ba, t)
}

type okLabStop struct {
	l, a, b, alpha float64
}

func toOKLabStop(c Color) okLabStop {
	l, a, b := c.ToOKLab()
	return okLabStop{l: l, a: a, b: b, alpha: c.FloatAlpha()}
}

func lerpOKLabPrecomputed(a, b Color, sa, sb okLabStop, t float64) Color {
	t = clamp01(t)
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return FromOKLab(
		sa.l+(sb.l-sa.l)*t,
		sa.a+(sb.a-sa.a)*t,
		sa.b+(sb.b-sa.b)*t,
		sa.alpha+(sb.alpha-sa.alpha)*t,
	)
}

type okLabGradient struct {
	colors []Color
	stops  []okLabStop
	inline [8]okLabStop
}

func (g *okLabGradient) init(colors []Color) {
	g.colors = colors
	if len(colors) <= 1 {
		g.stops = nil
		return
	}
	if len(colors) <= len(g.inline) {
		g.stops = g.inline[:len(colors)]
	} else {
		g.stops = make([]okLabStop, len(colors))
	}
	for i, c := range colors {
		g.stops[i] = toOKLabStop(c)
	}
}

func (g *okLabGradient) at(t float64) Color {
	n := len(g.colors)
	if n == 0 {
		return NoColor
	}
	if n == 1 {
		return g.colors[0]
	}
	t = clamp01(t)
	if t <= 1e-12 {
		return g.colors[0]
	}
	if t >= 1-1e-12 {
		return g.colors[n-1]
	}
	scaled := t * float64(n-1)
	seg := int(scaled)
	if seg >= n-1 {
		return g.colors[n-1]
	}
	return lerpOKLabPrecomputed(g.colors[seg], g.colors[seg+1], g.stops[seg], g.stops[seg+1], scaled-float64(seg))
}

var byteToUnitFloat = func() (t [256]float64) {
	for i := range t {
		t[i] = float64(i) / 255.0
	}
	return t
}()

// blendOverToCell composites c over dst (substituting backdrop when dst is DefaultColor)
// directly into a canonical terminal cell color, bypassing the OKLCH round-trip whenever
// the composited sRGB channels remain inside the [0, 1] sRGB cube.
func (c Color) blendOverToCell(dst, backdrop Color) Color {
	if !c.IsSet() {
		return dst.toCellColor()
	}
	sa := c.FloatAlpha()
	if sa <= 1e-7 {
		return dst.toCellColor()
	}
	if sa >= 1.0-1e-7 {
		return c.toCellColor()
	}
	if !dst.IsSet() {
		return c.toCellColor()
	}
	if dst.IsDefault() {
		dst = backdrop
	}
	if !dst.IsSet() || dst.IsDefault() {
		return c.Alpha(1).toCellColor()
	}
	if c.kind != colorOKLCH && dst.kind != colorOKLCH && dst.A == 255 {
		saInt := uint32(c.A)
		invInt := 255 - saInt
		return RGB(
			uint8((uint32(c.R)*saInt+uint32(dst.R)*invInt+127)/255),
			uint8((uint32(c.G)*saInt+uint32(dst.G)*invInt+127)/255),
			uint8((uint32(c.B)*saInt+uint32(dst.B)*invInt+127)/255),
		)
	}
	sr, sg, sb, sa := c.toSRGBRaw()
	var dr, dg, db, da float64
	if dst.kind == colorOKLCH {
		dr, dg, db, da = dst.toSRGBRaw()
	} else {
		dr, dg, db, da = byteToUnitFloat[dst.R], byteToUnitFloat[dst.G], byteToUnitFloat[dst.B], byteToUnitFloat[dst.A]
	}
	inv := 1.0 - sa
	psr, psg, psb := clamp01(sr*sa), clamp01(sg*sa), clamp01(sb*sa)
	if da >= 1.0-1e-7 {
		outR := psr + dr*inv
		outG := psg + dg*inv
		outB := psb + db*inv
		if outR >= 0 && outR <= 1 && outG >= 0 && outG <= 1 && outB >= 0 && outB <= 1 {
			return RGB(srgbFloatToByte(outR), srgbFloatToByte(outG), srgbFloatToByte(outB))
		}
		return fromSRGBRaw(outR, outG, outB, 1).toCellColor()
	}
	outA := sa + da*inv
	if outA <= 1e-7 {
		return RGBA(0, 0, 0, 0)
	}
	outR := (psr + dr*da*inv) / outA
	outG := (psg + dg*da*inv) / outA
	outB := (psb + db*da*inv) / outA
	if outR >= 0 && outR <= 1 && outG >= 0 && outG <= 1 && outB >= 0 && outB <= 1 {
		return RGBA(srgbFloatToByte(outR), srgbFloatToByte(outG), srgbFloatToByte(outB), srgbFloatToByte(outA))
	}
	return fromSRGBRaw(outR, outG, outB, outA).toCellColor()
}

// cellTint precomputes premultiplied sRGB source terms for compositing a uniform translucent
// tint across many cells in Buffer.fillRect without per-cell OKLCH conversions.
type cellTint struct {
	src           Color
	srcCell       Color
	srcOpaqueCell Color
	backdrop      Color
	psr, psg, psb float64
	sa, inv       float64
	saInt, invInt uint32
	rInt, gInt    uint32
	bInt          uint32
	intRGB        bool
	inGamutOpaque bool
	noop          bool
	opaque        bool
}

func newCellTint(src, backdrop Color) cellTint {
	ct := cellTint{
		src:      src,
		srcCell:  src.toCellColor(),
		backdrop: backdrop.toCellColor(),
	}
	if !src.IsSet() {
		ct.noop = true
		return ct
	}
	sa := src.FloatAlpha()
	if sa <= 1e-7 {
		ct.noop = true
		return ct
	}
	if sa >= 1.0-1e-7 {
		ct.opaque = true
		return ct
	}
	ct.srcOpaqueCell = src.Alpha(1).toCellColor()
	if src.kind != colorOKLCH {
		ct.intRGB = true
		ct.saInt = uint32(src.A)
		ct.invInt = 255 - ct.saInt
		ct.rInt = uint32(src.R) * ct.saInt
		ct.gInt = uint32(src.G) * ct.saInt
		ct.bInt = uint32(src.B) * ct.saInt
	}
	sr, sg, sb, sa := src.toSRGBRaw()
	ct.sa = sa
	ct.inv = 1.0 - sa
	ct.psr = clamp01(sr * sa)
	ct.psg = clamp01(sg * sa)
	ct.psb = clamp01(sb * sa)
	ct.inGamutOpaque = ct.psr >= 0 && ct.psg >= 0 && ct.psb >= 0 &&
		ct.psr+ct.inv <= 1.0 && ct.psg+ct.inv <= 1.0 && ct.psb+ct.inv <= 1.0
	return ct
}

func (ct *cellTint) composite(dst Color) Color {
	if ct.noop {
		return dst.toCellColor()
	}
	if ct.opaque || !dst.IsSet() {
		return ct.srcCell
	}
	d := dst
	if d.IsDefault() {
		d = ct.backdrop
		if !d.IsSet() || d.IsDefault() {
			return ct.srcOpaqueCell
		}
	}
	if d.kind != colorOKLCH && d.A == 255 {
		if ct.intRGB {
			return RGB(
				uint8((ct.rInt+uint32(d.R)*ct.invInt+127)/255),
				uint8((ct.gInt+uint32(d.G)*ct.invInt+127)/255),
				uint8((ct.bInt+uint32(d.B)*ct.invInt+127)/255),
			)
		}
		outR := ct.psr + byteToUnitFloat[d.R]*ct.inv
		outG := ct.psg + byteToUnitFloat[d.G]*ct.inv
		outB := ct.psb + byteToUnitFloat[d.B]*ct.inv
		if ct.inGamutOpaque || (outR >= 0 && outR <= 1 && outG >= 0 && outG <= 1 && outB >= 0 && outB <= 1) {
			return RGB(srgbFloatToByte(outR), srgbFloatToByte(outG), srgbFloatToByte(outB))
		}
		return fromSRGBRaw(outR, outG, outB, 1).toCellColor()
	}
	return ct.src.blendOverToCell(dst, ct.backdrop)
}

// toCellColor normalizes c into its canonical terminal cell representation so OKLCH and RGB
// colors producing identical terminal SGR sequences compare equal (==) inside [Buffer].
func (c Color) toCellColor() Color {
	switch c.kind {
	case colorNone:
		return NoColor
	case colorDefault:
		return DefaultColor
	case colorANSI16:
		return Color{kind: colorANSI16, R: c.R, G: c.G, B: c.B, A: 255, Index: c.Index, aFlt: 1}
	case colorANSI256:
		return Color{kind: colorANSI256, R: c.R, G: c.G, B: c.B, A: 255, Index: c.Index, aFlt: 1}
	default:
		return Color{kind: colorRGB, R: c.R, G: c.G, B: c.B, A: c.A, aFlt: normZero(float64(c.A) / 255.0)}
	}
}

func (c Color) toANSI16() uint8 {
	if c.kind == colorANSI16 {
		return c.Index & 0x0F
	}
	return nearestANSI16(c.R, c.G, c.B)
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

func linearToSRGBExt(c float64) float64 {
	if c < 0 {
		return -linearToSRGB(-c)
	}
	return linearToSRGB(c)
}

func srgbToLinearExt(c float64) float64 {
	if c < 0 {
		return -srgbToLinear(-c)
	}
	return srgbToLinear(c)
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
			c := pal[i]
			l, a, b := linearSRGBToOKLab(srgbToLinear(float64(c[0])/255), srgbToLinear(float64(c[1])/255), srgbToLinear(float64(c[2])/255))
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

// nearestANSI16 maps an sRGB color to one of the 16 palette entries. A grey or tinted grey
// takes the closest of the four greys. A color takes the perceptually closest hue, so that
// an accent stays the color it was and light and dark variants keep their order.
func nearestANSI16(r, g, b uint8) uint8 {
	l, a, bb := linearSRGBToOKLab(srgbToLinear(float64(r)/255), srgbToLinear(float64(g)/255), srgbToLinear(float64(b)/255))
	if l >= ansi16HueLightness && math.Hypot(a, bb) >= ansi16HueChroma {
		best, bestDist := uint8(1), math.Inf(1)
		for i := range uint8(16) {
			if ansi16IsNeutral(i) {
				continue
			}
			p := ansi16Lab[i]
			dl, da, db := l-p[0], a-p[1], bb-p[2]
			if d := dl*dl + da*da + db*db; d < bestDist {
				best, bestDist = i, d
			}
		}
		return best
	}
	rgb := [3]uint8{r, g, b}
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
	l, _, _ := fg.ToOKLab()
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
