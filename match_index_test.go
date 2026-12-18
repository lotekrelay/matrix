package matrix

import (
	"context"
	"errors"
	"testing"
)

func TestStreamMatchesAcrossBlockBoundaries(t *testing.T) {
	for _, step := range []int{1, 3, 63, 64, 131, 1000} {
		lines := make([]string, 5000)
		for i := range lines {
			if i%step == 0 {
				lines[i] = "Match"
			}
		}
		s := streamMatches{query: "match"}
		var err error
		for _, n := range []int{63, 64, 65, 189, 256, 4999, 129, 128, 127, 4000, 0, 1, 5000} {
			prev := s
			s, err = s.scan(t.Context(), lines[:n])
			if err != nil {
				t.Fatal(err)
			}
			for _, current := range []streamMatches{s, prev} {
				count := 0
				for i := range current.lines {
					rank, hit := current.index(i)
					if rank != count || hit != (i%step == 0) {
						t.Fatalf("step %d length %d row %d got (%d, %t), want (%d, %t)", step, len(current.lines), i, rank, hit, count, i%step == 0)
					}
					if hit {
						if current.at(rank) != i {
							t.Fatalf("step %d rank %d maps to %d, want %d", step, rank, current.at(rank), i)
						}
						count++
					}
				}
				if current.Len() != count {
					t.Fatalf("step %d length %d got %d matches, want %d", step, len(current.lines), current.Len(), count)
				}
				if r, hit := current.index(-1); r != 0 || hit {
					t.Fatalf("negative index returned (%d, %t)", r, hit)
				}
				if r, hit := current.index(len(current.lines) + 500); r != count || hit {
					t.Fatalf("overshoot index returned (%d, %t), want (%d, false)", r, hit, count)
				}
				if got := current.at(-1); got != -1 {
					t.Fatalf("at(-1) = %d, want -1", got)
				}
				if got := current.at(count); got != -1 {
					t.Fatalf("at(%d) = %d, want -1", count, got)
				}
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (streamMatches{query: "x"}).scan(ctx, make([]string, 5000)); !errors.Is(err, context.Canceled) {
		t.Fatalf("worker ignored cancellation, got %v", err)
	}
}
