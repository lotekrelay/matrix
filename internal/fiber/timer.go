package fiber

import "time"

// UseInterval is state.UseInterval.
func UseInterval(r *Render, d time.Duration, fn func()) {
	useClock(r, d, d > 0, fn, (*Root).Every)
}

// UseTimeout is state.UseTimeout.
func UseTimeout(r *Render, d time.Duration, fn func()) {
	useClock(r, d, d >= 0, fn, (*Root).After)
}

func useClock(
	r *Render, d time.Duration, active bool, fn func(),
	start func(r *Root, owner *Fiber, d time.Duration, fn func()) (stop func()),
) {
	call := UseEffectEvent(r, fn)
	root, owner := r.root, r.fiber
	r.Effect(EffectPassive, func() func() {
		if !active {
			return nil
		}
		return start(root, owner, d, call)
	}, Deps{Kept: true, Values: []any{d}})
}

// UseDebounce is state.UseDebounce.
func UseDebounce[T any](r *Render, value T, d time.Duration) T {
	settled, set := UseState(r, value)
	root, owner := r.root, r.fiber
	r.Effect(EffectPassive, func() func() {
		if d <= 0 {
			set(value)
			return nil
		}
		return root.After(owner, d, func() { set(value) })
	}, Deps{Kept: true, Values: []any{value, d}})
	if d <= 0 {
		return value
	}
	return settled
}

// UseThrottle is state.UseThrottle.
func UseThrottle[T any](r *Render, value T, d time.Duration) T {
	shown, set := UseState(r, value)
	root, owner := r.root, r.fiber
	changed := UseOnce(r, func() *time.Time { return new(time.Time) })
	r.Effect(EffectPassive, func() func() {
		show := func() {
			*changed = root.Now()
			set(value)
		}
		wait := d - root.Now().Sub(*changed)
		if changed.IsZero() || wait <= 0 {
			show()
			return nil
		}
		return root.After(owner, wait, show)
	}, Deps{Kept: true, Values: []any{value, d}})
	if d <= 0 {
		return value
	}
	return shown
}

// TimerOptions is what state.TimerOptions is.
type TimerOptions struct {
	Running bool
	Limit   time.Duration
	Every   time.Duration
}

// Timer is what a timer has measured.
type Timer struct {
	Elapsed   time.Duration
	Remaining time.Duration
	Done      bool
	Reset     *Reset
}

// Reset starts a timer from zero. A nil Reset does nothing.
type Reset struct {
	root *Root
	do   func(timerEvent)
}

// Do does it.
func (r *Reset) Do() {
	if r != nil {
		r.do(timerEvent{timerReset, r.root.Now()})
	}
}

// stopwatch is the time that a timer has measured: what was before, and what has passed since it was started, if it is
// running.
type stopwatch struct {
	before time.Duration
	since  time.Time
	resets int
	ticks  int // Goes up to have the component render.
}

type timerEvent struct {
	kind timerEventKind
	at   time.Time
}

type timerEventKind uint8

const (
	timerStart timerEventKind = iota
	timerStop
	timerReset
	timerTick
)

func (w stopwatch) elapsed(now time.Time) time.Duration {
	if w.since.IsZero() {
		return w.before
	}
	return w.before + now.Sub(w.since)
}

func (w stopwatch) handle(e timerEvent) stopwatch {
	switch e.kind {
	case timerStart:
		w.since = e.at
	case timerStop:
		w.before, w.since = w.elapsed(e.at), time.Time{}
	case timerReset:
		w.before = 0
		w.resets++
		if !w.since.IsZero() {
			w.since = e.at
		}
	case timerTick:
		w.ticks++
	}
	return w
}

// UseTimer is state.UseTimer.
func UseTimer(r *Render, opts TimerOptions) Timer {
	watch, send := UseReducer(r, stopwatch.handle, stopwatch{})
	root, owner := r.root, r.fiber
	reset := UseOnce(r, func() *Reset { return &Reset{root, send} })
	every := opts.Every
	if every <= 0 {
		every = 100 * time.Millisecond
	}
	t := Timer{Elapsed: watch.elapsed(root.Now()), Reset: reset}
	if opts.Limit > 0 {
		t.Elapsed = min(t.Elapsed, opts.Limit)
		t.Remaining = opts.Limit - t.Elapsed
		t.Done = t.Remaining == 0
	}
	runs := opts.Running && !t.Done
	r.Effect(EffectPassive, func() func() {
		if !runs {
			return nil
		}
		send(timerEvent{timerStart, root.Now()})
		return func() { send(timerEvent{timerStop, root.Now()}) }
	}, Deps{Kept: true, Values: []any{runs}})

	left := t.Remaining
	r.Effect(EffectPassive, func() func() {
		if !runs {
			return nil
		}
		tick := func() { send(timerEvent{timerTick, root.Now()}) }
		stop := root.Every(owner, every, tick)
		if opts.Limit <= 0 {
			return stop
		}
		end := root.After(owner, left, tick)
		return func() {
			stop()
			end()
		}
	}, Deps{Kept: true, Values: []any{runs, every, opts.Limit, watch.resets}})
	return t
}
