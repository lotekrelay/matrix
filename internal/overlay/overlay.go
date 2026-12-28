// Package overlay lays values over each other, field by field. The zero value of a field means that it is not set.
package overlay

import "maps"

// Set sets dst to over, unless over is not set.
func Set[T comparable](dst *T, over T) {
	var unset T
	if over != unset {
		*dst = over
	}
}

// Slice sets dst to over, unless over is nil.
func Slice[T any](dst *[]T, over []T) {
	if over != nil {
		*dst = over
	}
}

// Each sets those elements of dst that are set in over.
func Each[T comparable](dst *[4]T, over [4]T) {
	for i, v := range over {
		Set(&dst[i], v)
	}
}

// Flags adds over to dst. If over includes reset, it takes away what was in dst. The reset stays in it, to do the same
// to what the result is laid over in turn.
func Flags[T ~uint8](dst *T, over, reset T) {
	if over&reset != 0 {
		*dst = 0
	}
	*dst |= over
}

// Map adds the entries of over to dst, with merge for those that are in both. Neither map is written to, since what
// they come from may share them.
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

// Fold returns values laid over each other from the zero value on, with lay to lay one of them over what there is so
// far.
func Fold[T any](values []T, lay func(dst, over *T)) T {
	var folded T
	for i := range values {
		lay(&folded, &values[i])
	}
	return folded
}
