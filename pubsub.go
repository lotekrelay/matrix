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

func (l *subList[F]) remove(id uint64) {
	for i := range l.entries {
		if l.entries[i].id == id {
			l.entries = slices.Delete(l.entries, i, i+1)
			return
		}
	}
}

func (l *subList[F]) len() int { return len(l.entries) }

// snapshot copies the subscribers into dst, which may be nil, and returns it.
func (l *subList[F]) snapshot(dst []F) []F {
	dst = slices.Grow(dst[:0], len(l.entries))
	for i := range l.entries {
		dst = append(dst, l.entries[i].fn)
	}
	return dst
}

// subscribeLocked adds fn to l under mu. The [Cleanup] removes it and may run more than once.
func subscribeLocked[F any](mu sync.Locker, l *subList[F], fn F) Cleanup {
	mu.Lock()
	id := l.add(fn)
	mu.Unlock()
	return func() {
		mu.Lock()
		l.remove(id)
		mu.Unlock()
	}
}

// deliverNewestFirst passes ev to the subscribers of l until one of them stops its propagation.
func deliverNewestFirst[E interface{ PropagationStopped() bool }](mu *sync.Mutex, l *subList[func(E)], ev E) {
	mu.Lock()
	subs := l.snapshot(nil)
	mu.Unlock()
	for i := len(subs) - 1; i >= 0 && !ev.PropagationStopped(); i-- {
		subs[i](ev)
	}
}
