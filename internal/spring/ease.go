package spring

import "math"

// Easing curve identifiers, matching the numeric values of style.Ease.
const (
	EaseInOut uint8 = iota // Cubic ease-in-out.
	EaseIn                 // Cubic ease-in.
	EaseOut                // Cubic ease-out.
	Linear                 // Constant rate.
)

// Ease evaluates the easing curve at progress t, clamped to [0, 1].
func Ease(curve uint8, t float64) float64 {
	t = min(max(t, 0), 1)
	switch curve {
	case Linear:
		return t
	case EaseIn:
		return t * t * t
	case EaseOut:
		return 1 - math.Pow(1-t, 3)
	}
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(2-2*t, 3)/2
}
