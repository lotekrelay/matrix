package chroma

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/internal/pack"
)

// Quantization steps for packed OKLCH channels and 8-bit alpha, used to pick
// the shortest round-tripping decimal notation.
const (
	channelSteps = 1<<16 - 1
	alphaSteps   = 255
)

// String formats c in the color notation accepted by [Parse]. Non-opaque alpha
// values follow a slash as in CSS, except in hex notation (#rrggbbaa).
func String(c uint64) string {
	alpha := ""
	if a := pack.Opacity(c); a != 255 {
		alpha = " / " + shortest(float64(a)/alphaSteps, 1, alphaSteps)
	}
	switch pack.KindOf(c) {
	case pack.ColorDefault:
		if alpha != "" {
			// Wrap in parentheses so a trailing alpha inside light-dark() is not parsed as the outer alpha.
			return "default(" + alpha[1:] + ")"
		}
		return "default"
	case pack.ColorTransparent:
		return "transparent"
	case pack.ColorANSI:
		return "ansi(" + strconv.Itoa(int(pack.ANSIOf(c))) + alpha + ")"
	case pack.ColorOKLCH:
		l, ch, h := pack.OKLCHOf(c)
		return "oklch(" + shortest(l, 1, channelSteps) + " " + shortest(ch, 1, channelSteps) + " " +
			shortest(h, 360, channelSteps) + alpha + ")"
	case pack.ColorLightDark:
		light, dark := pack.LightDarkOf(c)
		return "light-dark(" + String(light) + ", " + String(dark) + alpha + ")"
	}
	if c == 0 {
		return "none"
	}
	if alpha != "" {
		return fmt.Sprintf("%s%02x", Hex(c), pack.Opacity(c))
	}
	return Hex(c)
}

// Hex returns the sRGB channels of c as #rrggbb.
func Hex(c uint64) string {
	n := NRGBA(c)
	return fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B)
}

// Parse decodes a color formatted by [String] or a #rgb, #rgba, #rrggbb, or #rrggbbaa hex string.
func Parse(s string) (uint64, error) {
	c, ok := readColor(s)
	if !ok {
		return 0, fmt.Errorf("style: invalid color %q", s)
	}
	return c, nil
}

// shortest formats v with the fewest decimal digits that quantize to the same
// bucket in [0, whole] divided into steps.
func shortest(v, whole, steps float64) string {
	step := func(v float64) float64 { return math.Floor(v/whole*steps + 0.5) }
	for scale := 1.0; ; scale *= 10 {
		if short := math.Round(v*scale) / scale; step(short) == step(v) {
			return strconv.FormatFloat(short, 'f', -1, 64)
		}
	}
}

func readColor(s string) (c uint64, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "", "none":
		return 0, true
	case "default":
		return terminals, true
	case "transparent":
		return transparent, true
	}
	if digits, isHex := strings.CutPrefix(s, "#"); isHex {
		return readHex(digits)
	}
	name, args, _ := strings.Cut(s, "(")
	args, closed := strings.CutSuffix(args, ")")
	args, alpha, alphaOK := cutAlpha(args)
	if !closed || !alphaOK {
		return 0, false
	}
	switch name {
	case "default":
		c, ok = terminals, strings.TrimSpace(args) == ""
	case "oklch":
		c, ok = readOKLCH(args)
	case "ansi":
		index, err := strconv.ParseUint(strings.TrimSpace(args), 10, 8)
		c, ok = pack.ANSI(uint8(index)), err == nil
	case "light-dark":
		c, ok = readLightDark(args)
	}
	return withOpacity(c, alpha), ok
}

// readHex parses 3-, 4-, 6-, or 8-digit hex color strings (without a leading '#').
func readHex(digits string) (c uint64, ok bool) {
	v, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return 0, false
	}
	switch len(digits) {
	case 3:
		v = v<<4 | 0xF
		fallthrough
	case 4:
		r, g, b, a := uint8(v>>12), uint8(v>>8&0xF), uint8(v>>4&0xF), uint8(v&0xF)
		return withOpacity(pack.RGB(r*17, g*17, b*17), a*17), true
	case 6:
		v = v<<8 | 0xFF
		fallthrough
	case 8:
		return withOpacity(pack.RGB(uint8(v>>24), uint8(v>>16), uint8(v>>8)), uint8(v)), true
	}
	return 0, false
}

func readFloat(s string) (v float64, ok bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func readOKLCH(args string) (c uint64, ok bool) {
	parts := strings.Fields(args)
	if len(parts) != 3 {
		return 0, false
	}
	l, lOK := readFloat(parts[0])
	ch, chOK := readFloat(parts[1])
	h, hOK := readFloat(parts[2])
	return OKLCH(l, ch, h), lOK && chOK && hOK
}

func readLightDark(args string) (c uint64, ok bool) {
	comma := outside(args, ',')
	if comma < 0 {
		return 0, false
	}
	light, lightOK := readColor(args[:comma])
	dark, darkOK := readColor(args[comma+1:])
	return pack.LightDark(light, dark), lightOK && darkOK
}

// cutAlpha splits an optional top-level "/ alpha" suffix from s, defaulting to 255.
func cutAlpha(s string) (rest string, alpha uint8, ok bool) {
	slash := outside(s, '/')
	if slash < 0 {
		return s, 255, true
	}
	a, ok := readFloat(s[slash+1:])
	return s[:slash], toByte(a), ok
}

// outside returns the index of the first sep in s outside parentheses, or -1.
func outside(s string, sep byte) int {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
