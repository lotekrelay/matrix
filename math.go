package matrix

import "math"

const (
	fnv32Offset uint32 = 2166136261
	fnv32Prime  uint32 = 16777619
	fnv64Offset uint64 = 14695981039346656037
	fnv64Prime  uint64 = 1099511628211
)

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func clampInt(v, lo, hi int) int {
	return min(hi, max(lo, v))
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if hi < lo {
		hi = lo
	}
	return min(hi, max(lo, v))
}

func lerpF(a, b, t float64) float64 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return a + (b-a)*t
}

func fnv32Step(h, v uint32) uint32 {
	return (h ^ v) * fnv32Prime
}

func fnv64Mix(h, v uint64) uint64 {
	for range 8 {
		h ^= v & 0xFF
		h *= fnv64Prime
		v >>= 8
	}
	return h
}
