package matrix

import (
	"cmp"
	"math"
)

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

// clamp keeps v between lo and hi; lo wins if it is the greater.
func clamp[T cmp.Ordered](v, lo, hi T) T {
	return max(lo, min(hi, v))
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

func fnv64Step(h uint64, v uint8) uint64 {
	return (h ^ uint64(v)) * fnv64Prime
}

func fnv64Mix(h, v uint64) uint64 {
	for range 8 {
		h = fnv64Step(h, uint8(v))
		v >>= 8
	}
	return h
}

func fnv64Rect(h uint64, r pixelRect) uint64 {
	h = fnv64Mix(h, uint64(uint32(r.X))<<32|uint64(uint32(r.Y)))
	return fnv64Mix(h, uint64(uint32(r.W))<<32|uint64(uint32(r.H)))
}
