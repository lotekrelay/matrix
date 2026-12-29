package fiber

import (
	"bytes"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
)

type scopeKind uint8

const (
	scopeRender     scopeKind = iota // Component rendering.
	scopeLayout                      // Layout effects, ref attachments, and commit callbacks.
	scopeCallback                    // Passive effects, timers, and continuous events.
	scopeEvent                       // Discrete event handlers.
	scopeFlush                       // FlushSync callbacks.
	scopeTransition                  // Transition update callbacks and actions.
	scopeRun                         // Action dispatches created by Run.
)

// scope tracks the active goroutine's execution context as a nested stack,
// determining update lanes and ambient root/owner context.
type scope struct {
	kind  scopeKind
	outer *scope
	gid   uint64

	root       *Root       // Associated root, or nil if not bound to a specific root.
	owner      *Fiber      // Fiber currently rendering or owning the active effect/handler.
	working    bool        // True while the driver holds the root's active work turn.
	transition *Transition // Active transition for scopeTransition.
	actor      *Fiber      // Error-boundary owner for actions in scopeTransition.
	run        *actionRun  // Pending actionRun for scopeRun until claimed by a dispatch.
	touched    []*Root     // Roots updated during scopeFlush.
}

// scopes maps each active goroutine ID to its innermost scope.
var scopes struct {
	count atomic.Int32
	mu    sync.Mutex
	byGID map[uint64]*scope
}

// push pushes s onto the current goroutine's scope stack and returns s.
func (s *scope) push() *scope {
	s.gid = goroutineID()
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	if scopes.byGID == nil {
		scopes.byGID = make(map[uint64]*scope)
	}
	s.outer = scopes.byGID[s.gid]
	scopes.byGID[s.gid] = s
	scopes.count.Add(1)
	return s
}

func (s *scope) pop() {
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	if s.outer == nil {
		delete(scopes.byGID, s.gid)
	} else {
		scopes.byGID[s.gid] = s.outer
	}
	scopes.count.Add(-1)
}

// currentScope returns the innermost scope for the current goroutine, or nil.
func currentScope() *scope {
	if scopes.count.Load() == 0 {
		return nil
	}
	gid := goroutineID()
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	return scopes.byGID[gid]
}

// deciding walks outward from s past scopeRun frames to find the scope that determines update priority.
func (s *scope) deciding() *scope {
	for s != nil && s.kind == scopeRun {
		s = s.outer
	}
	return s
}

// lane returns the update lane for r when dispatched inside scope s (which may be nil).
func (s *scope) lane(r *Root) lanes {
	if t := s.transitionOf(r); t != nil {
		return t.lane(r)
	}
	return s.urgentLane()
}

// transitionOf returns the active [Transition] for updates to r in scope s, or
// nil if none applies. A nil r returns any transition active in s.
//
// A root ignores transitions that were already active when the root was created
// (r.outside), because the new root has no prior committed UI to keep visible
// and the enclosing action may depend on it rendering.
func (s *scope) transitionOf(r *Root) *Transition {
	s = s.deciding()
	if s == nil || s.kind != scopeTransition || r != nil && slices.Contains(r.outside, s.transition) {
		return nil
	}
	return s.transition
}

// Origin captures the transitions active on a goroutine when a [Root] or its
// owner is created.
type Origin struct {
	transitions []*Transition // Enclosing transitions on the creating goroutine.
}

// Here captures the current goroutine's active transitions as an [Origin].
func Here() (o Origin) {
	for s := currentScope(); s != nil; s = s.outer {
		if s.kind == scopeTransition && !slices.Contains(o.transitions, s.transition) {
			o.transitions = append(o.transitions, s.transition)
		}
	}
	return o
}

// urgentLane returns the non-transition lane for s (syncLane for events,
// flushes, and layout; defaultLane otherwise).
func (s *scope) urgentLane() lanes {
	if s = s.deciding(); s != nil {
		switch s.kind {
		case scopeEvent, scopeFlush, scopeLayout:
			return syncLane
		}
	}
	return defaultLane
}

// touch records r on every enclosing FlushSync scope so it will flush when the callback returns.
func (s *scope) touch(r *Root) {
	for ; s != nil; s = s.outer {
		if s.kind == scopeFlush {
			s.touched = append(s.touched, r)
		}
	}
}

// nearestRoot returns the closest root in s's scope chain, falling back to the
// most recently created live root or nil.
func (s *scope) nearestRoot() *Root {
	for ; s != nil; s = s.outer {
		if s.root != nil {
			return s.root
		}
	}
	liveRoots.mu.Lock()
	defer liveRoots.mu.Unlock()
	if n := len(liveRoots.all); n > 0 {
		return liveRoots.all[n-1]
	}
	return nil
}

// goroutineID parses the current goroutine's ID from runtime.Stack.
func goroutineID() uint64 {
	var buf [40]byte
	head := bytes.TrimPrefix(buf[:runtime.Stack(buf[:], false)], []byte("goroutine "))
	digits, _, _ := bytes.Cut(head, []byte(" "))
	id, _ := strconv.ParseUint(string(digits), 10, 64)
	return id
}

// FlushSync runs update and synchronously renders any roots it modifies.
// If called while this goroutine is already inside a root's work turn (such as
// from an effect), FlushSync runs update without flushing.
func FlushSync(update func()) {
	s := &scope{kind: scopeFlush}
	s.push()
	func() {
		defer s.pop()
		update()
	}()
	for o := s.outer; o != nil; o = o.outer {
		if o.working {
			return
		}
	}
	var done *Root
	for _, r := range s.touched {
		if r != done {
			r.flushSync()
			done = r
		}
	}
}
