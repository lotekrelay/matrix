package edit

import (
	"math"
	"strconv"
	"strings"
)

// Number defines range and step constraints for a numeric input field.
type Number struct {
	Min  float64 // Lower bound.
	Max  float64 // Upper bound; when both Min and Max are zero, values are unbounded.
	Step float64 // Increment step size; 0 defaults to 1.
}

// limits returns the ordered [low, high] bounds, or (-Inf, +Inf) when unbounded.
func (n Number) limits() (low, high float64) {
	if n.Min == 0 && n.Max == 0 {
		return math.Inf(-1), math.Inf(1)
	}
	return min(n.Min, n.Max), max(n.Min, n.Max)
}

// Clamp constrains v to [Min, Max] when bounded.
func (n Number) Clamp(v float64) float64 {
	low, high := n.limits()
	return min(max(v, low), high)
}

// Add advances v by steps multiples of Step, clamped to the configured bounds.
// Steps align to Min (or 0 when unbounded), so an off-grid v snaps to the next
// step in the requested direction before counting further steps.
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
	slack := 1e-9 + math.Abs(at)*1e-15 // Tolerance for floating-point drift on exact step boundaries.
	switch {
	case steps > 0:
		at = math.Floor(at + slack)
	case steps < 0:
		at = math.Ceil(at - slack)
	default:
		return n.Clamp(v)
	}
	next := start + (at+float64(steps))*step
	// Round to the step's decimal precision to eliminate IEEE-754 artifacts like 0.30000000000000004.
	if scale := math.Pow10(decimals(step, start)); math.Abs(next)*scale < 1<<53 {
		next = math.Round(next*scale) / scale
	}
	return n.Clamp(next)
}

// decimals returns the maximum number of fractional digits needed to represent values in decimal.
func decimals(values ...float64) int {
	most := 0
	for _, v := range values {
		_, fraction, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
		most = max(most, len(fraction))
	}
	return most
}

// Format converts v to a string for text editing, using fixed-point notation unless its magnitude
// requires scientific notation (< 1e-9 or >= 1e21). It returns "" for NaN and infinite values.
func (n Number) Format(v float64) string {
	switch size := math.Abs(v); {
	case math.IsNaN(v), math.IsInf(v, 0):
		return ""
	case size != 0 && (size < 1e-9 || size >= 1e21):
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return strconv.FormatFloat(v+0, 'f', -1, 64)
}

// Parse decodes s as a finite number allowed by [Number.Partial]. It returns ok == false for
// invalid or incomplete input. Parsed values are not clamped so callers can validate out-of-range input.
func (n Number) Parse(s string) (v float64, ok bool) {
	s = strings.TrimSpace(s)
	if !n.Partial(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// Partial reports whether s is a valid number or an incomplete prefix of one (such as "-", ".", or "1e-").
// It rejects leading minus signs when the lower bound is non-negative.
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
