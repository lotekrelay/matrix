package fiber

import "slices"

// EffectKind specifies the commit phase in which an effect runs.
type EffectKind uint8

// Effect timing phases.
const (
	EffectPassive   EffectKind = iota // Runs after commit via [Root.FlushEffects].
	EffectLayout                      // Runs synchronously after host layout and ref attachment.
	EffectInsertion                   // Runs synchronously before host mutations.
)

// Deps holds dependency values for an effect or memoized hook.
// A zero Deps (Kept == false) never matches another Deps.
type Deps struct {
	Kept   bool  // Enables dependency comparison; empty Values with Kept true always match.
	Values []any // Dependency values compared with [Equal].
}

// Same reports whether d and next both have Kept set and equal Values.
func (d Deps) Same(next Deps) bool {
	return d.Kept && next.Kept && slices.EqualFunc(d.Values, next.Values, Equal)
}

// effect holds a single render's effect declaration.
type effect struct {
	kind   EffectKind
	create func() func()
	deps   Deps
	fiber  *Fiber
	life   *effectLife
	twice  bool // Run create/destroy once extra on initial mount in strict mode.
}

// effectLife tracks an effect's lifecycle state across renders.
type effectLife struct {
	destroy func()
	active  bool   // Effect setup ran and has not been torn down.
	cleaned bool   // Effect was torn down and must not run even if already queued.
	staged  bool   // Effect has been staged in at least one commit.
	pass    uint64 // Render pass that last staged this effect.
}

// Effect registers a component effect that runs on mount and whenever deps change.
func (r *Render) Effect(kind EffectKind, create func() func(), deps Deps) {
	h, mount := r.Hook(HookEffect)
	var life *effectLife
	if mount {
		life = new(effectLife)
	} else {
		last := h.State.(*effect)
		life = last.life
		if life.staged && last.kind == kind && last.deps.Same(deps) {
			return
		}
	}
	e := &effect{kind: kind, create: create, deps: deps, fiber: r.fiber, life: life}
	e.twice = !life.staged && r.fiber.mode&modeStrict != 0
	h.State = e
	w := r.work
	w.effects = append(w.effects, e)
	w.flags |= flagEffect
	if kind == EffectInsertion {
		w.flags |= flagInsertion
	}
}

// stage queues e to run in the appropriate phase of the current commit.
func (r *Root) stage(e *effect) {
	e.life.cleaned, e.life.staged, e.life.pass = false, true, r.pass
	switch e.kind {
	case EffectLayout:
		r.commit.layout = append(r.commit.layout, e)
	case EffectPassive:
		r.commit.passive = append(r.commit.passive, e)
	}
}

// runEffects runs previous cleanups for effects, then invokes their create functions.
func (r *Root) runEffects(effects []*effect) {
	for _, e := range effects {
		destroy := e.life.destroy
		e.life.destroy, e.life.active = nil, false
		r.runFor(e.fiber, destroy)
	}
	for _, e := range effects {
		r.setUp(e)
	}
}

func (r *Root) setUp(e *effect) {
	if e.life.cleaned || e.create == nil {
		return
	}
	var destroy func()
	create := func() { destroy = e.create() }
	if e.twice {
		e.twice = false
		if !r.runFor(e.fiber, create) {
			return
		}
		r.runFor(e.fiber, destroy)
	}
	if r.runFor(e.fiber, create) {
		e.life.destroy, e.life.active = destroy, true
	}
}

// runFor runs fn under r.guard while temporarily setting the root's scope owner to owner.
func (r *Root) runFor(owner *Fiber, fn func()) bool {
	outer := r.scope.owner
	r.scope.owner = owner
	ok := r.guard(owner, fn)
	r.scope.owner = outer
	return ok
}

// cleanup pairs a queued effect teardown callback with its owning fiber.
type cleanup struct {
	owner *Fiber
	fn    func()
}

// cleanUp marks e inactive and queues its destroy callback for the appropriate commit phase.
func (r *Root) cleanUp(e *effect) {
	destroy := e.life.destroy
	e.life.destroy, e.life.active, e.life.cleaned = nil, false, true
	if destroy == nil {
		return
	}
	if e.kind == EffectPassive {
		r.commit.passiveCleanups = append(r.commit.passiveCleanups, cleanup{e.fiber, destroy})
	} else {
		r.commit.layoutCleanups = append(r.commit.layoutCleanups, cleanup{e.fiber, destroy})
	}
}

func (r *Root) runCleanups(cleanups []cleanup) {
	for _, c := range cleanups {
		r.runFor(c.owner, c.fn)
	}
}

// HasEffects reports whether passive effects or cleanups are waiting to flush.
func (r *Root) HasEffects() bool {
	return len(r.commit.passive)+len(r.commit.passiveCleanups) > 0
}

// FlushEffects runs queued passive effect cleanups and callbacks.
// Any unflushed passive effects run automatically before the next [Root.Work].
func (r *Root) FlushEffects() {
	if r.HasEffects() && r.begin(scopeCallback) {
		defer r.end()
		r.flushEffects()
	}
}

func (r *Root) flushEffects() {
	c := &r.commit
	if !r.HasEffects() {
		return
	}
	kind := r.scope.kind
	r.scope.kind = scopeCallback
	cleanups, effects := c.passiveCleanups, c.passive
	c.passiveCleanups, c.passive = nil, nil
	r.runCleanups(cleanups)
	r.runEffects(effects)
	clear(cleanups)
	clear(effects)
	c.passiveCleanups, c.passive = cleanups[:0], effects[:0]
	r.scope.kind = kind
}
