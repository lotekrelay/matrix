package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
)

// UseEvents attaches root-level event listeners while the component is mounted.
func UseEvents(c *state.Ctx, listeners event.Listeners) {
	r, owner := Of(c), usable.Render(c).Fiber()
	latest := state.UseMemo(c, func() *event.Listeners { return new(event.Listeners) }, state.OnMount)
	state.UseLayoutEffect(c, func() state.Cleanup {
		*latest = listeners
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup { return r.events.AddRoot(owner, latest) }, state.OnMount)
}

// UseBeforeQuit registers allow to run before the program exits. Returning
// false cancels the quit.
func UseBeforeQuit(c *state.Ctx, allow func() bool) {
	r, owner := Of(c), usable.Render(c).Fiber()
	latest := state.UseEffectEvent(c, func() bool { return allow == nil || allow() })
	state.UseLayoutEffect(c, func() state.Cleanup {
		return r.guards.add(func() (ok bool) {
			r.fibers.Discrete(owner, func() { ok = latest() })
			return ok
		})
	}, state.OnMount)
}

// UseResume registers fn to run when the program regains control of the
// terminal after a suspend, exec, or release.
func UseResume(c *state.Ctx, fn func()) {
	r, owner := Of(c), usable.Render(c).Fiber()
	latest := state.UseEffectEvent(c, func() {
		if fn != nil {
			fn()
		}
	})
	state.UseLayoutEffect(c, func() state.Cleanup {
		return r.resumes.add(func() { r.fibers.Guard(owner, latest) })
	}, state.OnMount)
}

// UseFrame calls fn before each frame with the elapsed time since the previous
// frame while active is true.
func UseFrame(c *state.Ctx, active bool, fn func(dt time.Duration)) {
	r, owner := Of(c), usable.Render(c).Fiber()
	latest := state.UseEffectEvent(c, func(dt time.Duration) {
		if fn != nil {
			fn(dt)
		}
	})
	state.UseEffect(c, func() state.Cleanup {
		if !active {
			return nil
		}
		return r.frames.add(func(dt time.Duration) { r.fibers.Guard(owner, func() { latest(dt) }) })
	}, state.On(active))
}
