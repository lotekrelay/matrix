package runtime

import "slices"

// registry has functions in the order in which they were added. It belongs to the goroutine of the root.
type registry[F any] struct {
	last  uint64
	items []registered[F]
}

type registered[F any] struct {
	id uint64
	fn F
}

// add adds fn until remove is called.
func (g *registry[F]) add(fn F) (remove func()) {
	g.last++
	id := g.last
	// Whoever is going through the list goes on with the old one.
	g.items = append(slices.Clip(g.items), registered[F]{id, fn})
	return func() {
		g.items = slices.DeleteFunc(slices.Clone(g.items), func(o registered[F]) bool { return o.id == id })
	}
}

func (g *registry[F]) empty() bool { return len(g.items) == 0 }
