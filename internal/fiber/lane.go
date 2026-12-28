package fiber

import (
	"math/bits"
	"time"
)

// lanes is a set of priorities. The lowest bit is the most urgent one.
type lanes uint32

const (
	noLanes     lanes = 0
	syncLane    lanes = 1 << 0 // Input, layout effects and stores. It is on the screen with the next frame.
	defaultLane lanes = 1 << 1 // Everything that is set outside of input and transitions, such as by a timer.

	firstTransition = 2
	transitionCount = 14

	retryLane     lanes = 1 << 16 // A Suspense boundary whose content may be there.
	deferredLane  lanes = 1 << 17 // A deferred value that catches up.
	offscreenLane lanes = 1 << 18 // The hidden children of an Activity.

	laneCount = 19

	transitionLanes lanes = (1<<transitionCount - 1) << firstTransition // Every transition has one to itself.
	blockingLanes         = syncLane | defaultLane                      // Rendered without a break.
	animatedLanes         = transitionLanes | retryLane | deferredLane  // Animated by a ViewTransition.
	allLanes        lanes = 1<<laneCount - 1
)

// lowest returns the most urgent lane of l.
func (l lanes) lowest() lanes { return l & -l }

// index returns the number of the most urgent lane of l, which must have one.
func (l lanes) index() int { return bits.TrailingZeros32(uint32(l)) }

// within reports whether l has lanes, all of which are in set.
func (l lanes) within(set lanes) bool { return l != noLanes && l&^set == noLanes }

// patience returns how long work in lane l may be put off by more urgent work, or zero if that does not matter.
func patience(l lanes) time.Duration {
	if l&(transitionLanes|deferredLane) != noLanes {
		return 5 * time.Second
	}
	return 0
}

// Priority is how urgent work is.
type Priority uint8

// Priorities, from the least urgent on.
const (
	PriorityNone       Priority = iota // There is no work.
	PriorityBackground                 // It gives way to input: transitions, deferred values and hidden children.
	PriorityFrame                      // It belongs into the next frame.
	PriorityUrgent                     // It comes from input or from a layout effect, and is expected at once.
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

// ready returns the lanes with work in the tree that can be done now. The caller must hold r.mu.
func (r *Root) ready() lanes { return r.pending &^ (r.held | r.suspended) }

// waiting is ready with what is in the inbox. The caller must hold r.mu.
func (r *Root) waiting() lanes { return r.ready() | r.inbox.lanes()&^r.held }

// chooseLanes returns the lanes to render next. The caller must hold r.mu.
func (r *Root) chooseLanes() lanes {
	ready := r.ready()
	if urgent := ready & blockingLanes; urgent != noLanes {
		return urgent
	}
	transitions := ready & transitionLanes
	if transitions == noLanes {
		return ready.lowest()
	}
	// Transitions render together, so that one that has been overtaken by the next is skipped. Once that has had to
	// wait for something, each goes on its own.
	if together := transitions &^ r.apart; together != noLanes {
		transitions = together
	} else {
		transitions = transitions.lowest()
	}
	return r.withEntangled(transitions)
}

// withEntangled adds the lanes that must render together with one of l. The caller must hold r.mu.
func (r *Root) withEntangled(l lanes) lanes {
	all := l
	for rest := l; rest != noLanes; rest &^= rest.lowest() {
		all |= r.entangled[rest.index()]
	}
	return l | all&r.pending&^r.held
}

// entangle has the lanes of l render together from now on. Transitions that change the same state do, as otherwise one
// that has been overtaken could still show. The caller must hold r.mu.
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

// giveUp ends the render that is going on, as it can only be finished when something that it waits for is there.
func (r *Root) giveUp() {
	r.aborted = true
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.wipLanes
	if l&r.resumed != noLanes {
		return // It is there already.
	}
	if l.within(transitionLanes) && r.withEntangled(l.lowest())&l != l {
		r.apart |= l
		return
	}
	r.suspended |= l
}

// claimLane returns a lane for a new transition. The caller must hold r.mu.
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

// expireLanes notes since when lanes of l have been waiting, and which have waited too long. The caller must hold r.mu.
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

// finishLanes brings the bookkeeping up to date after a commit of done, with remaining still to do in the tree. The
// caller must hold r.mu.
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
