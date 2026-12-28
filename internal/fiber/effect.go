package fiber

import "slices"

// EffectKind is when an effect runs.
type EffectKind uint8

// Kinds of effects.
const (
	EffectPassive   EffectKind = iota // Once the frame is on the screen, see [Root.FlushEffects].
	EffectLayout                      // When everything is laid out and refs are attached.
	EffectInsertion                   // Before anything changes.
)

// Deps are the values that something depends on. The zero Deps is never the same as another.
type Deps struct {
	Kept   bool  // It lasts as long as Values are equal, which without any is forever.
	Values []any // The values.
}

// Same reports whether what has come from d is still good for next.
func (d Deps) Same(next Deps) bool {
	return d.Kept && next.Kept && slices.EqualFunc(d.Values, next.Values, Equal)
}

// effect is an effect as one render has it.
type effect struct {
	kind   EffectKind
	create func() func()
	deps   Deps
	fiber  *Fiber
	life   *effectLife
	twice  bool // Set it up twice, in strict mode.
}

// effectLife is what an effect is up to, for all renders.
type effectLife struct {
	destroy func()
	active  bool   // It was set up.
	cleaned bool   // It is not to be set up, even if it waits for its turn.
	staged  bool   // It was set up or has waited for its turn at least once.
	pass    uint64 // Pass whose commit has it wait for its turn.
}

// Effect declares an effect of the component. It runs when it is new and whenever deps are others than the last time.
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

// stage has e run in its turn of this commit.
func (r *Root) stage(e *effect) {
	e.life.cleaned, e.life.staged, e.life.pass = false, true, r.pass
	switch e.kind {
	case EffectLayout:
		r.commit.layout = append(r.commit.layout, e)
	case EffectPassive:
		r.commit.passive = append(r.commit.passive, e)
	}
}

// runEffects cleans up and then sets up effects.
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

// runFor is guard for the middle of work: owner is what the scope of the root belongs to in the meantime.
func (r *Root) runFor(owner *Fiber, fn func()) bool {
	outer := r.scope.owner
	r.scope.owner = owner
	ok := r.guard(owner, fn)
	r.scope.owner = outer
	return ok
}

// cleanup is the cleanup of an effect that waits for its turn.
type cleanup struct {
	owner *Fiber
	fn    func()
}

// cleanUp takes down e. Its cleanup waits for its turn.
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

// HasEffects reports whether effects wait for the frame to be on the screen.
func (r *Root) HasEffects() bool {
	return len(r.commit.passive)+len(r.commit.passiveCleanups) > 0
}

// FlushEffects runs the effects that wait for the frame to be on the screen. If it is not called, they run ahead of the
// next [Root.Work].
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
