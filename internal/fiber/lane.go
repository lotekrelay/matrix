package fiber

import (
	"math/bits"
	"time"
)

// lanes is a bitmask of update priorities where lower bits have higher urgency.
type lanes uint32

const (
	noLanes     lanes = 0
	syncLane    lanes = 1 << 0 // Discrete input, layout effects, and stores; rendered immediately.
	defaultLane lanes = 1 << 1 // Standard updates outside discrete input and transitions (e.g., timers).

	firstTransition = 2
	transitionCount = 14

	retryLane     lanes = 1 << 16 // Suspense boundary retries.
	deferredLane  lanes = 1 << 17 // Deferred values catching up to their latest input.
	offscreenLane lanes = 1 << 18 // Hidden children of an Activity.

	laneCount = 19

	transitionLanes lanes = (1<<transitionCount - 1) << firstTransition // One bit per concurrent transition.
	blockingLanes         = syncLane | defaultLane                      // Rendered synchronously without yielding.
	animatedLanes         = transitionLanes | retryLane | deferredLane  // Eligible for ViewTransition animation.
	allLanes        lanes = 1<<laneCount - 1
)

// lowest returns the highest-priority lane bit set in l.
func (l lanes) lowest() lanes { return l & -l }

// index returns the bit index of the lowest set lane in l, which must be non-zero.
func (l lanes) index() int { return bits.TrailingZeros32(uint32(l)) }

// within reports whether l is non-zero and all of its lanes belong to set.
func (l lanes) within(set lanes) bool { return l != noLanes && l&^set == noLanes }

// patience returns the maximum starvation delay before lane l expires and runs
// as blocking work, or 0 if it does not expire.
func patience(l lanes) time.Duration {
	if l&(transitionLanes|deferredLane) != noLanes {
		return 5 * time.Second
	}
	return 0
}

// Priority represents the scheduling urgency of pending work.
type Priority uint8

// Work priorities ordered from lowest to highest urgency.
const (
	PriorityNone       Priority = iota // No pending work.
	PriorityBackground                 // Interruptible work: transitions, deferred values, and hidden subtrees.
	PriorityFrame                      // Standard updates scheduled for the next frame.
	PriorityUrgent                     // Discrete input, layout effects, and stores requiring immediate rendering.
)

func (l lanes) priority() Priority {
	switch {
	case l == noLanes:
		return PriorityNone
	case l&syncLane != noLanes:
		return PriorityUrgent
	case l&defaultLane != noLanes:
		return PriorityFrame
	}
	return PriorityBackground
}

// ready returns pending tree lanes that are neither held nor suspended. Caller must hold r.mu.
func (r *Root) ready() lanes { return r.pending &^ (r.held | r.suspended) }

// waiting returns ready lanes combined with unheld lanes queued in the inbox. Caller must hold r.mu.
func (r *Root) waiting() lanes { return r.ready() | r.inbox.lanes()&^r.held }

// chooseLanes selects the next batch of lanes to render. Caller must hold r.mu.
func (r *Root) chooseLanes() lanes {
	ready := r.ready()
	if urgent := ready & blockingLanes; urgent != noLanes {
		return urgent
	}
	transitions := ready & transitionLanes
	if transitions == noLanes {
		return ready.lowest()
	}
	// Batch transitions together so newer transitions supersede stale ones.
	// Once a batch suspends (marked in r.apart), render transitions individually.
	if together := transitions &^ r.apart; together != noLanes {
		transitions = together
	} else {
		transitions = transitions.lowest()
	}
	return r.withEntangled(transitions)
}

// withEntangled expands l with any pending, unheld lanes entangled with it. Caller must hold r.mu.
func (r *Root) withEntangled(l lanes) lanes {
	all := l
	for rest := l; rest != noLanes; rest &^= rest.lowest() {
		all |= r.entangled[rest.index()]
	}
	return l | all&r.pending&^r.held
}

// entangle links the lanes in l so they always render together, preventing a
// superseded transition on the same state from committing independently.
// Caller must hold r.mu.
func (r *Root) entangle(l lanes) {
	if l == l.lowest() {
		return
	}
	for rest := l; rest != noLanes; rest &^= rest.lowest() {
		l |= r.entangled[rest.index()]
	}
	for rest := l; rest != noLanes; rest &^= rest.lowest() {
		r.entangled[rest.index()] = l
	}
}

// giveUp aborts the active render when it suspends on an unready dependency.
func (r *Root) giveUp() {
	r.aborted = true
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.wipLanes
	if l&r.resumed != noLanes {
		return // Dependency resolved during this render.
	}
	if l.within(transitionLanes) && r.withEntangled(l.lowest())&l != l {
		r.apart |= l
		return
	}
	r.suspended |= l
}

// claimLane allocates a transition lane bit, preferring idle lanes. Caller must hold r.mu.
func (r *Root) claimLane() lanes {
	for _, taken := range [...]lanes{r.pending | r.inbox.lanes() | r.held, r.held, noLanes} {
		for range transitionCount {
			lane := lanes(1) << (firstTransition + r.nextTransition)
			r.nextTransition = (r.nextTransition + 1) % transitionCount
			if lane&taken == noLanes {
				return lane
			}
		}
	}
	return transitionLanes.lowest()
}

// expireLanes records start deadlines for lanes in l and marks any past their
// patience as expired. Caller must hold r.mu.
func (r *Root) expireLanes(l lanes, now time.Time) {
	for ; l != noLanes; l &^= l.lowest() {
		lane := l.lowest()
		wait := patience(lane)
		if wait == 0 {
			continue
		}
		deadline := &r.deadlines[lane.index()]
		if deadline.IsZero() {
			*deadline = now.Add(wait)
		} else if !now.Before(*deadline) {
			r.expired |= lane
		}
	}
}

// finishLanes updates lane tracking state after committing done with remaining
// lanes still pending. Caller must hold r.mu.
func (r *Root) finishLanes(done, remaining lanes) {
	for l := done; l != noLanes; l &^= l.lowest() {
		r.committedSeq[l.index()] = r.passSeqStart
	}
	r.pending = remaining
	remaining |= r.inbox.lanes()
	r.suspended &= remaining
	r.expired &= remaining &^ done
	r.apart &= remaining
	for i := range r.deadlines {
		lane := lanes(1) << i
		if lane&remaining == noLanes || lane&done != noLanes {
			r.deadlines[i] = time.Time{}
		}
		if lane&remaining == noLanes {
			r.entangled[i] = noLanes
		} else {
			r.entangled[i] &= remaining
		}
	}
}
