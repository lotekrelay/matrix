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
	scopeRender     scopeKind = iota // Components render.
	scopeLayout                      // Layout effects, refs and callbacks of a commit.
	scopeCallback                    // Other effects, timers and events that are not urgent.
	scopeEvent                       // An event handler.
	scopeFlush                       // The function that FlushSync runs.
	scopeTransition                  // The function that starts a transition, or an action.
	scopeRun                         // The dispatch that Run makes.
)

// scope is what a goroutine is doing. It decides in which lane its updates are made, and it takes the place of an
// argument for functions that have none. Scopes nest.
type scope struct {
	kind  scopeKind
	outer *scope
	gid   uint64

	root       *Root       // Root that this happens in, unless it is none in particular.
	owner      *Fiber      // Fiber that is rendering, or that the effect or event handler belongs to.
	working    bool        // The root is in the middle of its work, so that no other can be done.
	transition *Transition // For scopeTransition.
	actor      *Fiber      // For scopeTransition: the component that errors of its actions belong to.
	run        *actionRun  // For scopeRun, until a dispatch has taken it.
	touched    []*Root     // For scopeFlush: roots with an update.
}

// scopes has the innermost scope of every goroutine that is in one.
var scopes struct {
	count atomic.Int32
	mu    sync.Mutex
	byGID map[uint64]*scope
}

// push enters s on this goroutine, until pop.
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

// currentScope returns the innermost scope that this goroutine is in, or nil.
func currentScope() *scope {
	if scopes.count.Load() == 0 {
		return nil
	}
	gid := goroutineID()
	scopes.mu.Lock()
	defer scopes.mu.Unlock()
	return scopes.byGID[gid]
}

// deciding returns the scope from s outward that decides the lane of an update, or nil.
func (s *scope) deciding() *scope {
	for s != nil && s.kind == scopeRun {
		s = s.outer
	}
	return s
}

// lane returns the lane for an update of r that is made in s, which may be nil.
func (s *scope) lane(r *Root) lanes {
	if t := s.transitionOf(r); t != nil {
		return t.lane(r)
	}
	return s.urgentLane()
}

// transitionOf returns the transition that an update of r is part of when it is made in s, or nil. With a nil r it is
// whatever transition s is in.
//
// A root is no part of the transitions that it was made in. Nothing of it is on the screen that could stay there until
// they end, and an action may well wait for what it shows, or run it as a program.
func (s *scope) transitionOf(r *Root) *Transition {
	s = s.deciding()
	if s == nil || s.kind != scopeTransition || r != nil && slices.Contains(r.outside, s.transition) {
		return nil
	}
	return s.transition
}

// Origin is where a root was made.
type Origin struct {
	transitions []*Transition // All that the goroutine was in.
}

// Here returns the origin of what this goroutine makes now.
func Here() (o Origin) {
	for s := currentScope(); s != nil; s = s.outer {
		if s.kind == scopeTransition && !slices.Contains(o.transitions, s.transition) {
			o.transitions = append(o.transitions, s.transition)
		}
	}
	return o
}

// urgentLane returns the lane for an update that must show before the transition that s may be in.
func (s *scope) urgentLane() lanes {
	if s = s.deciding(); s != nil {
		switch s.kind {
		case scopeEvent, scopeFlush, scopeLayout:
			return syncLane
		}
	}
	return defaultLane
}

// touch tells every FlushSync around s that r has an update.
func (s *scope) touch(r *Root) {
	for ; s != nil; s = s.outer {
		if s.kind == scopeFlush {
			s.touched = append(s.touched, r)
		}
	}
}

// nearestRoot returns the root that s belongs to, or the one created last, or nil if there is none.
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

// goroutineID returns the number of this goroutine, which the runtime tells only in a stack trace.
func goroutineID() uint64 {
	var buf [40]byte
	head := bytes.TrimPrefix(buf[:runtime.Stack(buf[:], false)], []byte("goroutine "))
	digits, _, _ := bytes.Cut(head, []byte(" "))
	id, _ := strconv.ParseUint(string(digits), 10, 64)
	return id
}

// FlushSync runs update, and then renders the roots that it has updated. While one of them is in the middle of its work
// on this goroutine, as when an effect calls this, it only runs update.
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
