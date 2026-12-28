package edit

import (
	"math"
	"strconv"
	"strings"
)

// Number is what numbers a field takes.
type Number struct {
	Min  float64 // Lowest value.
	Max  float64 // Highest value. If Min and Max are both zero, there is no limit.
	Step float64 // Distance between values. Zero is 1.
}

// limits returns the lowest and the highest number.
func (n Number) limits() (low, high float64) {
	if n.Min == 0 && n.Max == 0 {
		return math.Inf(-1), math.Inf(1)
	}
	return min(n.Min, n.Max), max(n.Min, n.Max)
}

// Clamp returns the number closest to v that is within the limits.
func (n Number) Clamp(v float64) float64 {
	low, high := n.limits()
	return min(max(v, low), high)
}

// Add returns the number that is a number of steps above v, or below it, within the limits. The steps are counted from
// Min, or from zero without one, so a v between two of them first goes to the next.
func (n Number) Add(v float64, steps int) float64 {
	step := math.Abs(n.Step)
	if step == 0 {
		step = 1
	}
	start, _ := n.limits()
	if math.IsInf(start, 0) {
		start = 0
	}
	at := (v - start) / step
	slack := 1e-9 + math.Abs(at)*1e-15 // A v on a step is seldom exactly on it.
	switch {
	case steps > 0:
		at = math.Floor(at + slack)
	case steps < 0:
		at = math.Ceil(at - slack)
	default:
		return n.Clamp(v)
	}
	next := start + (at+float64(steps))*step
	// Steps such as 0.1 add up to numbers such as 0.30000000000000004.
	if scale := math.Pow10(decimals(step, start)); math.Abs(next)*scale < 1<<53 {
		next = math.Round(next*scale) / scale
	}
	return n.Clamp(next)
}

// decimals returns how many decimal places it takes to write all of values.
func decimals(values ...float64) int {
	most := 0
	for _, v := range values {
		_, fraction, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
		most = max(most, len(fraction))
	}
	return most
}

// Format returns v as it is edited. It has an exponent only if there would be a long row of zeros without one, and is
// empty for what is not a number.
func (n Number) Format(v float64) string {
	switch size := math.Abs(v); {
	case math.IsNaN(v), math.IsInf(v, 0):
		return ""
	case size != 0 && (size < 1e-9 || size >= 1e21):
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return strconv.FormatFloat(v+0, 'f', -1, 64)
}

// Parse returns the number that s is. It is false if s is none, or only the start of one. The number can be outside of
// the limits, as one is while it is being typed.
func (n Number) Parse(s string) (v float64, ok bool) {
	s = strings.TrimSpace(s)
	if !n.Partial(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// Partial reports whether s is a number or can become one by typing on. What it refuses is not worth typing: letters,
// or a minus if there are no numbers below zero.
func (n Number) Partial(s string) bool {
	if low, _ := n.limits(); strings.HasPrefix(s, "-") && low >= 0 {
		return false
	}
	s = trimSign(s)
	whole := trimDigits(s)
	rest := whole
	if strings.HasPrefix(rest, ".") {
		rest = trimDigits(rest[1:])
	}
	if rest == "" {
		return true
	}
	if rest[0] != 'e' && rest[0] != 'E' || len(s)-len(rest) == 0 || s[:len(s)-len(rest)] == "." {
		return false
	}
	return trimDigits(trimSign(rest[1:])) == ""
}

func trimSign(s string) string {
	if s != "" && (s[0] == '-' || s[0] == '+') {
		return s[1:]
	}
	return s
}

func trimDigits(s string) string { return strings.TrimLeft(s, "0123456789") }
