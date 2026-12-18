package matrix

import (
	"slices"
	"sync"
)

type subEntry[F any] struct {
	id uint64
	fn F
}

// subList is an insertion-ordered, ID-keyed subscriber list synchronized externally by its owner.
type subList[F any] struct {
	seq     uint64
	entries []subEntry[F]
}

func (l *subList[F]) add(fn F) uint64 {
	l.seq++
	id := l.seq
	l.entries = append(l.entries, subEntry[F]{id: id, fn: fn})
	return id
}

func (l *subList[F]) remove(id uint64) bool {
	for i := range l.entries {
		if l.entries[i].id == id {
			l.entries = slices.Delete(l.entries, i, i+1)
			return true
		}
	}
	return false
}

func (l *subList[F]) len() int { return len(l.entries) }

func (l *subList[F]) snapshot(dst []F) []F {
	dst = dst[:0]
	for i := range l.entries {
		dst = append(dst, l.entries[i].fn)
	}
	return dst
}

func (l *subList[F]) clone() []F {
	if len(l.entries) == 0 {
		return nil
	}
	out := make([]F, len(l.entries))
	for i := range l.entries {
		out[i] = l.entries[i].fn
	}
	return out
}

func subscribeLocked[F any](mu *sync.Mutex, l *subList[F], fn F) Cleanup {
	mu.Lock()
	id := l.add(fn)
	mu.Unlock()
	return func() {
		mu.Lock()
		l.remove(id)
		mu.Unlock()
	}
}
