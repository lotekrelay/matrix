package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
)

// UseEvents listens at the root while the component is mounted.
func UseEvents(c *state.Ctx, listeners event.Listeners) {
	r, owner := Of(c), usable.Render(c).Fiber()
	latest := state.UseMemo(c, func() *event.Listeners { return new(event.Listeners) }, state.OnMount)
	state.UseLayoutEffect(c, func() state.Cleanup {
		*latest = listeners
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup { return r.events.AddRoot(owner, latest) }, state.OnMount)
}

// UseBeforeQuit calls allow before the program quits. If it returns false, the program goes on.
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

// UseResume calls fn when the program gets the terminal back.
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

// UseFrame calls fn before every frame as long as active is true, with the time since the last one.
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
