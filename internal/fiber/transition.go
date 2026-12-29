package fiber

import (
	"context"
	"slices"
	"sync"
)

// Transition coordinates a batch of non-urgent updates across roots. It claims
// a dedicated transition lane in each updated root and holds those lanes until
// the transition callback and all actions launched via [Go] finish, so all
// updates commit together. Roots created inside the transition do not join it.
type Transition struct {
	mu      sync.Mutex
	running int
	types   []string
	claims  []claim
}

type claim struct {
	root *Root
	lane lanes
}

// lane returns t's held lane in r, claiming one on first use.
func (t *Transition) lane(r *Root) lanes {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range t.claims {
		if c.root == r {
			return c.lane
		}
	}
	c := claim{r, r.holdLane()}
	t.claims = append(t.claims, c)
	return c.lane
}

func (t *Transition) hold() {
	t.mu.Lock()
	t.running++
	t.mu.Unlock()
}

// release decrements t's active count and releases all claimed root lanes when it reaches zero.
func (t *Transition) release() {
	t.mu.Lock()
	t.running--
	if t.running > 0 {
		t.mu.Unlock()
		return
	}
	claims, types := t.claims, t.types
	t.claims = nil
	t.mu.Unlock()
	for _, c := range claims {
		c.root.releaseLane(c.lane, types)
	}
}

// joinTransition returns s's active transition for r (or a new Transition if
// none applies) with an incremented hold count.
func (s *scope) joinTransition(r *Root) *Transition {
	t := s.transitionOf(r)
	if t == nil {
		t = new(Transition)
	}
	t.hold()
	return t
}

// StartTransition runs update in a new transition or joins the current
// goroutine's active transition. Errors from actions launched via [Go] are
// routed to owner, and pending tracks whether the transition is still active.
// Both owner and pending may be nil.
func StartTransition(owner *Fiber, pending *Queue, update func()) {
	outer := currentScope()
	var root *Root
	if owner != nil {
		root = owner.root
	}
	t := outer.joinTransition(root)
	defer t.release()
	if pending != nil {
		pending.count(outer, t)
	}
	s := scope{kind: scopeTransition, transition: t, actor: owner}
	defer s.push().pop()
	update()
}

// AddTransitionType attaches name to the current goroutine's active transition, if any.
func AddTransitionType(name string) {
	s := currentScope().deciding()
	if s == nil || s.kind != scopeTransition {
		return
	}
	t := s.transition
	t.mu.Lock()
	defer t.mu.Unlock()
	if !slices.Contains(t.types, name) {
		t.types = append(slices.Clip(t.types), name)
	}
}

// Go runs action in a new goroutine within the current transition, holding the
// transition open until action returns. If no transition is active, Go starts one.
func Go(action func(ctx context.Context) error) {
	s := currentScope()
	in := s.deciding()
	if in == nil || in.kind != scopeTransition {
		StartTransition(nil, nil, func() { Go(action) })
		return
	}
	t, actor, root := in.transition, in.actor, s.nearestRoot()
	if actor != nil {
		root = actor.root
	}
	t.hold()
	go func() {
		defer t.release()
		if f := t.act(actor, func() error { return action(root.context()) }); f != nil {
			root.report(actor, f)
		}
	}()
}

// act runs action inside t's transition scope and captures any returned error or panic.
func (t *Transition) act(actor *Fiber, action func() error) *failure {
	s := scope{kind: scopeTransition, transition: t, actor: actor}
	defer s.push().pop()
	return attempt(action)
}

// context returns r's lifecycle context for actions, or context.Background() if r is nil.
func (r *Root) context() context.Context {
	if r == nil {
		return context.Background()
	}
	return r.ctx
}
