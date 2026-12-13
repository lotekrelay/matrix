package matrix

import "testing"

func TestLaneOwnership(t *testing.T) {
	r := new(reconciler)
	check := func(want laneMask) {
		t.Helper()
		if got := r.RequestUpdateLane(); got != want {
			t.Fatalf("lane %v, want %v", got, want)
		}
	}
	r.StartTransition(func() {
		outer := r.RequestUpdateLane()
		if !includesSomeLane(outer, allTransitionLanes) {
			t.Fatal("missing transition")
		}
		r.RunWithUrgentLane(func() {
			check(syncLane)
			worker := make(chan laneMask, 1)
			go func() { worker <- r.RequestUpdateLane() }()
			if got := <-worker; got != defaultLane {
				t.Fatalf("worker got lane %v", got)
			}
			r.StartTransition(func() { check(outer) })
			check(syncLane)
		})
		check(outer)
	})
	check(defaultLane)
}
