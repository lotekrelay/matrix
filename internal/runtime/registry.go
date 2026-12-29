package runtime

import "slices"

// registry stores callbacks in insertion order using copy-on-write slices so
// iteration is safe against concurrent additions and removals. It must only be
// accessed on the root's goroutine.
type registry[F any] struct {
	last  uint64
	items []registered[F]
}

type registered[F any] struct {
	id uint64
	fn F
}

// add appends fn and returns a function that removes it.
func (g *registry[F]) add(fn F) (remove func()) {
	g.last++
	id := g.last
	// Clip forces a fresh backing array so in-progress iterations see a stable snapshot.
	g.items = append(slices.Clip(g.items), registered[F]{id, fn})
	return func() {
		g.items = slices.DeleteFunc(slices.Clone(g.items), func(o registered[F]) bool { return o.id == id })
	}
}

func (g *registry[F]) empty() bool { return len(g.items) == 0 }
