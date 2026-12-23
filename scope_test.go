package matrix_test

import (
	"slices"
	"testing"

	m "github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
)

// An update takes its priority from the scope its own goroutine dispatches it in: the innermost
// one wins, leaving a scope restores the one around it, and a worker started inside a scope
// inherits none of them.
func TestLaneOwnership(t *testing.T) {
	// Lanes render in separate passes, most urgent first, so the pass a state cell first shows
	// up in is the lane its update was dispatched on.
	const urgent, normal, transition = 1, 2, 3
	want := []int{transition, urgent, normal, transition, urgent, transition, normal}

	var ctx *m.Ctx
	set := make([]func(bool), len(want))
	var passes [][]bool
	app := m.View(func(c *m.Ctx) m.Node {
		ctx = c
		seen := make([]bool, len(set))
		for i := range set {
			seen[i], set[i] = m.UseState(c, false)
		}
		passes = append(passes, seen)
		return m.Text("lanes")
	})
	h := matrixtest.Render(t, app())

	h.Root().StartTransition(func() {
		set[0](true)
		m.FlushSync(ctx, func() {
			set[1](true)
			worker := make(chan struct{})
			go func() {
				defer close(worker)
				set[2](true)
			}()
			<-worker
			h.Root().StartTransition(func() { set[3](true) })
			set[4](true)
		})
		set[5](true)
	})
	set[6](true)
	h.Flush()

	got := make([]int, len(want))
	for pass, seen := range passes[1:] {
		for i, on := range seen {
			if on && got[i] == 0 {
				got[i] = pass + 1
			}
		}
	}
	if len(passes) != 1+transition || !slices.Equal(got, want) {
		t.Fatalf("updates first rendered in passes %v of %d, want %v of %d", got, len(passes)-1, want, transition)
	}
}
