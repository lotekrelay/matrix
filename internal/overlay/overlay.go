// Package overlay provides helpers for merging values field by field,
// treating zero values as unset.
package overlay

import "maps"

// Set assigns over to *dst when over is non-zero.
func Set[T comparable](dst *T, over T) {
	var unset T
	if over != unset {
		*dst = over
	}
}

// Slice assigns over to *dst when over is non-nil.
func Slice[T any](dst *[]T, over []T) {
	if over != nil {
		*dst = over
	}
}

// Each copies each non-zero element of over into the corresponding slot of *dst.
func Each[T comparable](dst *[4]T, over [4]T) {
	for i, v := range over {
		Set(&dst[i], v)
	}
}

// Flags merges bit flags from over into *dst.
// If over includes reset, *dst is cleared first; the reset bit is preserved in *dst
// so subsequent overlays on the merged result also clear prior flags.
func Flags[T ~uint8](dst *T, over, reset T) {
	if over&reset != 0 {
		*dst = 0
	}
	*dst |= over
}

// Map merges entries from over into *dst, calling merge on key collisions.
// Neither input map is mutated because callers may share them.
func Map[M ~map[K]V, K comparable, V any](dst *M, over M, merge func(...V) V) {
	switch {
	case len(over) == 0:
		return
	case len(*dst) == 0:
		*dst = over
		return
	}
	merged := make(M, len(*dst)+len(over))
	maps.Copy(merged, *dst)
	for k, v := range over {
		if under, ok := merged[k]; ok {
			v = merge(under, v)
		}
		merged[k] = v
	}
	*dst = merged
}

// Fold merges values in order starting from the zero value of T, calling lay
// to apply each element onto the accumulated result.
func Fold[T any](values []T, lay func(dst, over *T)) T {
	var folded T
	for i := range values {
		lay(&folded, &values[i])
	}
	return folded
}
