package spring

import "math"

// Curves of a timed movement. Their numbers are those of style.Ease.
const (
	EaseInOut uint8 = iota // Slow at both ends.
	EaseIn                 // Slow at the start.
	EaseOut                // Slow at the end.
	Linear                 // The same speed throughout.
)

// Ease returns how far a movement on a curve has got after the share t of its time.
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
