package chroma

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/internal/pack"
)

// Steps that a packed color divides the range of its values into, which is how exactly its notation has to give them.
const (
	channelSteps = 1<<16 - 1
	alphaSteps   = 255
)

// String returns c in the notation it was made in, as Parse reads it. An alpha other than 1 follows a slash, as in CSS,
// except in hex.
func String(c uint64) string {
	alpha := ""
	if a := pack.Opacity(c); a != 255 {
		alpha = " / " + shortest(float64(a)/alphaSteps, 1, alphaSteps)
	}
	switch pack.KindOf(c) {
	case pack.ColorDefault:
		if alpha != "" {
			// In parentheses, so that inside a light-dark() it is not taken for the alpha of the whole.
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

// Parse reads a color in the notation of String, or as #rgb, #rgba, #rrggbb or #rrggbbaa.
func Parse(s string) (uint64, error) {
	c, ok := readColor(s)
	if !ok {
		return 0, fmt.Errorf("style: invalid color %q", s)
	}
	return c, nil
}

// shortest returns v with as few decimals as it takes to be the same step on the way to whole again.
func shortest(v, whole, steps float64) string {
	step := func(v float64) float64 { return math.Floor(v/whole*steps + 0.5) }
	for scale := 1.0; ; scale *= 10 {
		if short := math.Round(v*scale) / scale; step(short) == step(v) {
			return strconv.FormatFloat(short, 'f', -1, 64)
		}
	}
}

// readColor reads s in the notation of a color.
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

// readHex reads the digits of a color, one or two to a channel.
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

// cutAlpha takes the alpha after a slash off s, which is opaque without one.
func cutAlpha(s string) (rest string, alpha uint8, ok bool) {
	slash := outside(s, '/')
	if slash < 0 {
		return s, 255, true
	}
	a, ok := readFloat(s[slash+1:])
	return s[:slash], toByte(a), ok
}

// outside returns the index of the first sep in s that is not inside of parentheses, or -1.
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
