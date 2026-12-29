package fiber

import (
	"context"
	"slices"
	"sync"
)

// Transition is work that gives way to anything urgent. It has a lane of its own in every root that it updates, which
// is not rendered while the function that started it or one of its actions still runs. So all of it shows at once. Only
// the roots that are made in the meantime are no part of it.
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

// lane returns the lane that t has in r.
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

// release undoes a hold. The last one lets t be rendered.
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

// joinTransition returns the transition that s is in, or a new one, with a hold on it. It is for something in r, or in
// no root in particular if that is nil.
func (s *scope) joinTransition(r *Root) *Transition {
	t := s.transitionOf(r)
	if t == nil {
		t = new(Transition)
	}
	t.hold()
	return t
}

// StartTransition runs update as a transition, or as part of the one that this goroutine is in. The component owner is
// told of errors in actions that update starts with [Go], and pending counts the transition for as long as it goes on.
// Both may be nil.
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

// AddTransitionType adds name to the types of the transition that this goroutine is in, if any.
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

// Go runs action on a goroutine of its own, as part of the transition that this goroutine is in. That lasts until
// action has returned. Without one it starts a transition for it.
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

// act runs one action of t on this goroutine.
func (t *Transition) act(actor *Fiber, action func() error) *failure {
	s := scope{kind: scopeTransition, transition: t, actor: actor}
	defer s.push().pop()
	return attempt(action)
}

// context returns the context of actions, which ends with r. A nil root has one that does not end.
func (r *Root) context() context.Context {
	if r == nil {
		return context.Background()
	}
	return r.ctx
}
