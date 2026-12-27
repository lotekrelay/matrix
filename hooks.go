package matrix

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// OnMount is a dependency sentinel passed to [UseEffect], [UseLayoutEffect], or [UseMemo] to run
// only once when the component mounts.
var OnMount = struct{ mountOnly bool }{mountOnly: true}

// Cleanup is an optional teardown callback returned by [UseEffect], [UseLayoutEffect],
// [UseInsertionEffect], or callback refs.
type Cleanup = func()

// Ref holds a mutable value that persists across renders without scheduling re-renders.
type Ref[T any] struct {
	Current T // Mutable value preserved across renders.
}

// Ctx is the hook execution context passed into every functional component during render.
type Ctx struct {
	reconciler       *reconciler
	current          *fiber
	workInProgress   *fiber
	renderLanes      laneMask
	currentHook      *hook
	workInProgressHk *hook
	isMount          bool
	idCounter        int
	stateChanged     bool
	catchUp          bool
}

// Children returns the child [Node] slice passed to this component by its caller.
func (c *Ctx) Children() []Node {
	if c == nil || c.workInProgress == nil {
		return nil
	}
	return c.workInProgress.PendingChild
}

// AsyncState holds the reactive state of a declarative [UseAsync] task.
type AsyncState[T any] struct {
	Data    T      // Latest resolved value from the loader; a failed load leaves it in place.
	Err     error  // Error returned by the most recent load attempt, if any.
	Loading bool   // Whether a load is currently in flight.
	Reload  func() // Triggers a fresh load attempt.
}

// FocusOpts configures a component's participation in the keyboard focus ring via [UseFocus].
type FocusOpts struct {
	ID        string // Explicit focus target identifier; empty generates a unique ID.
	AutoFocus bool   // Whether to claim focus automatically when mounted.
	Disabled  bool   // Whether to exclude this target from the focus ring.
}

// FocusHandle reports live focus state and allows programmatic and spatial focus movement.
type FocusHandle struct {
	ID string // Registered focus target identifier.
	// Focused reports whether the element has focus and receives keys. Text fields and data
	// views show it: a field always shows where typing goes, a list which pane is active.
	Focused bool
	// Visible reports whether the element should draw a focus indicator (:focus-visible). It
	// is false while Focused only after a pointer press put focus on the element, until the
	// keyboard is used. Buttons and other controls draw their focus ring from it.
	Visible bool
	Focus   func()                        // Moves keyboard focus to this target.
	Blur    func()                        // Clears focus if this target currently holds it.
	Move    func(dir FocusDirection) bool // Moves keyboard focus spatially in dir.
}

// ClipboardHandle provides OSC 52 system and primary selection read/write access. Copied text can be read
// back with Read even when Copy or CopyPrimary returns an error, such as [ErrNoClipboard], because it did
// not reach the terminal.
type ClipboardHandle struct {
	Text        string                               // Latest known system clipboard text.
	Primary     string                               // Latest known primary selection text.
	Copy        func(text string) error              // Writes text to the system clipboard via OSC 52.
	CopyPrimary func(text string) error              // Writes text to the primary selection via OSC 52.
	RequestRead func(primary ...bool)                // Queries the terminal for clipboard or primary selection contents.
	Read        func(primary ...bool) (string, bool) // Returns the latest known clipboard or primary selection text.
}

// AppHandle is the running application as a component reaches it through [UseApp]: the [Root] it
// is mounted in. Behind [RenderString], [Fprint] and [Root.PrintAbove] that is a root which renders
// once and is already stopped: Theme, Capabilities and Clock describe that render, Exec returns
// [context.Canceled] without running cmd, timers set on Clock never fire, and the calls that would
// quit, suspend, print, ring, notify, or change the theme or the focus do nothing. StartTransition
// only runs fn there.
type AppHandle interface {
	Quit()                             // Requests a graceful application exit, consulting [UseBeforeQuit] guards.
	Suspend() error                    // Suspends the process via POSIX job control, or returns [errors.ErrUnsupported].
	Exec(cmd *exec.Cmd) error          // Releases the terminal, runs cmd, and restores the TUI.
	PrintAbove(nodes ...Node)          // Renders nodes above an inline UI block.
	SetTheme(Theme)                    // Replaces the [Theme] of the root; inside a [ThemeProvider] use [UseThemeControls] to change its own.
	Theme() Theme                      // Returns the [Theme] of the root; inside a [ThemeProvider] use [UseTheme] for its own.
	Capabilities() Capabilities        // Returns the detected or configured terminal [Capabilities].
	MoveFocus(dir FocusDirection) bool // Moves keyboard focus spatially in dir.
	SetFocus(id string)                // Moves keyboard focus to the element identified by id.
	Blur()                             // Clears active keyboard focus.
	StartTransition(fn func())         // Runs fn with its state updates on the interruptible transition lane.
	Clock() Clock                      // Returns the active runtime [Clock].
	Bell()                             // Rings the terminal alert bell (BEL, 0x07).
	Notify(Notification)               // Emits a terminal desktop notification.
}

// UseState declares component state of type T with initial value initial, or the result of lazy,
// which runs only when the component mounts. The returned setter is goroutine-safe, keeps a stable
// identity across renders, and skips re-rendering on identical values.
func UseState[T any](c *Ctx, initial T, lazy ...func() T) (T, func(T)) {
	val, set := useStateQueue(c, initial, lazy, nil, func(q *updateQueue) any {
		return func(next T) {
			q.dispatch(func(any) any { return next })
		}
	})
	return val, set.(func(T))
}

// UseUpdater is [UseState] with a setter that takes a pure function from the previous state to the next.
func UseUpdater[T any](c *Ctx, initial T, lazy ...func() T) (T, func(func(T) T)) {
	val, update := useStateQueue(c, initial, lazy, nil, func(q *updateQueue) any {
		return func(updater func(T) T) {
			q.dispatch(func(prev any) any {
				return updater(stateAs[T](prev))
			})
		}
	})
	return val, update.(func(func(T) T))
}

// UseReducer is [UseState] with transitions computed by a pure reducer(state, action) function.
func UseReducer[S, A any](c *Ctx, reducer func(S, A) S, initial S, lazy ...func() S) (S, func(A)) {
	val, dispatch := useStateQueue(c, initial, lazy, reducer, func(q *updateQueue) any {
		return func(action A) {
			q.dispatch(func(prev any) any {
				q.mu.Lock()
				r, _ := q.reducer.(func(S, A) S)
				q.mu.Unlock()
				return r(stateAs[S](prev), action)
			})
		}
	})
	return val, dispatch.(func(A))
}

// UseRef returns a stable mutable [*Ref] persisting for the lifetime of the component.
func UseRef[T any](c *Ctx, initial T) *Ref[T] {
	hk, mounted := c.nextHook()
	if mounted {
		r := &Ref[T]{Current: initial}
		hk.memoizedState = r
		return r
	}
	return hk.memoizedState.(*Ref[T])
}

// UseMemo caches the result of compute and recomputes it only when deps change.
func UseMemo[T any](c *Ctx, compute func() T, deps ...any) T {
	hk, mounted := c.nextHook()
	if mounted {
		val := compute()
		hk.memoizedState = &memoState[T]{value: val, deps: cloneDeps(deps)}
		return val
	}
	prev := hk.memoizedState.(*memoState[T])
	if len(deps) > 0 && depsEqual(prev.deps, deps) {
		return prev.value
	}
	val := compute()
	hk.memoizedState = &memoState[T]{value: val, deps: cloneDeps(deps)}
	return val
}

// UseCallback memoizes a callback function across renders while deps remain equal.
func UseCallback[F any](c *Ctx, fn F, deps ...any) F {
	return UseMemo(c, func() F { return fn }, deps...)
}

// UseEffect schedules a passive side effect to execute asynchronously after paint.
// Omitting deps runs after every commit; pass [OnMount] to run once on mount.
func UseEffect(c *Ctx, create func() Cleanup, deps ...any) {
	pushEffect(c, effectPassive, create, deps)
}

// UseLayoutEffect schedules a synchronous side effect during the commit phase before paint.
func UseLayoutEffect(c *Ctx, create func() Cleanup, deps ...any) {
	pushEffect(c, effectLayout, create, deps)
}

// UseInsertionEffect runs create synchronously during commit before any host mutations or layout effects.
func UseInsertionEffect(c *Ctx, create func() Cleanup, deps ...any) {
	pushEffect(c, effectInsertion, create, deps)
}

// UseTheme returns the active perceptual Neo [Theme] from [ThemeContext] (or the [Root] runtime theme).
func UseTheme(c *Ctx) Theme {
	subscribeContext(c, ThemeContext.id)
	subscribeContext(c, defaultColorsContext.id)
	if c != nil && c.reconciler != nil {
		return *c.reconciler.currentTheme()
	}
	return DefaultDarkTheme()
}

// UseTransition returns (isPending, startTransition) for scheduling interruptible low-priority
// state updates that yield to urgent user input.
func UseTransition(c *Ctx) (bool, func(func())) {
	isPending, setPending := UseState(c, false)
	start := useOnce(c, func() func(func()) {
		rec := c.reconciler
		return func(fn func()) {
			setPending(true)
			rec.StartTransition(func() {
				defer setPending(false)
				fn()
			})
		}
	})
	return isPending, start
}

// UseAsyncTransition runs long-lived async work on a supervised background goroutine while keeping
// isPending true and holding [UseOptimistic] updates until the goroutine finishes. The context is
// cancelled when the component unmounts, and a panic from a cancelled run is dropped.
//
// While the work has optimistic updates showing, state it sets from its own goroutine waits for it to
// finish, for at most 100ms on the active [Root] [Clock], and then commits together with their removal.
// Updates through [FlushSync] or a [Store], and updates from goroutines the work starts, do not wait.
func UseAsyncTransition(c *Ctx) (bool, func(func(context.Context))) {
	pending, begin := useAsyncActions(c)
	life := useOnce(c, func() *atomic.Pointer[context.Context] {
		ctx := context.Background()
		p := new(atomic.Pointer[context.Context])
		p.Store(&ctx)
		return p
	})
	// Only an insertion effect outlives a hidden [Activity] and still ends with the component.
	UseInsertionEffect(c, func() Cleanup {
		ctx, cancel := context.WithCancel(context.Background())
		life.Store(&ctx)
		return cancel
	}, OnMount)
	start := useOnce(c, func() func(func(context.Context)) {
		app := c.app()
		return func(fn func(context.Context)) {
			runAction := begin()
			app.spawnWorker(*life.Load(), func(ctx context.Context) {
				runAction(func() {
					defer func() {
						if ctx.Err() != nil {
							_ = recover()
						}
					}()
					fn(ctx)
				}, nil)
			})
		}
	})
	return pending, start
}

// UseDeferredValue returns a deferred copy of value updated on an interruptible transition lane.
func UseDeferredValue[T any](c *Ctx, value T, initial ...T) T {
	start := value
	if len(initial) > 0 {
		start = initial[0]
	}
	deferred, setDeferred := UseState(c, start)
	target := UseRef(c, start)
	rec := c.reconciler
	UseEffect(c, func() Cleanup {
		// Compare with the last requested value too: a pending transition toward
		// an older value must still be superseded when value returns to deferred.
		if !valuesEqual(deferred, value) || !valuesEqual(target.Current, value) {
			target.Current = value
			rec.StartTransition(func() {
				setDeferred(value)
			})
		}
		return nil
	}, value)
	return deferred
}

// UseID returns a string ID unique within the process and stable for the lifetime of the component
// instance. It does not depend on the position in the tree, so it differs between instances and runs.
func UseID(c *Ctx) string {
	hk, mounted := c.nextHook()
	if mounted {
		c.idCounter++
		id := fmt.Sprintf(":r%d-%d:", c.workInProgress.ID, c.idCounter)
		hk.memoizedState = id
		return id
	}
	return hk.memoizedState.(string)
}

// UseSyncExternalStore subscribes a component to a mutable store that lives outside the tree and
// returns getSnapshot's value. A change the store reports renders on the urgent lane, even when
// the store was written inside a transition, so no component keeps an old snapshot on screen until
// the transition commits. The snapshot is checked again at commit, so a change that arrived during
// the render renders before the frame is painted. equal decides whether a snapshot changed; nil
// compares the snapshots themselves. Without deps the subscription is renewed whenever subscribe
// itself changes.
func UseSyncExternalStore[T any](
	c *Ctx,
	subscribe func(onStoreChange func()) Cleanup,
	getSnapshot func() T,
	equal func(a, b T) bool,
	deps ...any,
) T {
	value := getSnapshot()
	rec := c.reconciler
	_, forceUpdate := UseUpdater(c, uint64(0))
	st := useOnce(c, func() *syncStoreState[T] {
		st := &syncStoreState[T]{}
		st.check = func() {
			st.mu.Lock()
			snapFn := st.getSnapshot
			eqFn := st.equal
			prev := st.value
			st.mu.Unlock()

			if snapFn == nil {
				return
			}
			next := snapFn()
			same := false
			if eqFn != nil {
				same = eqFn(prev, next)
			} else {
				same = valuesEqual(prev, next)
			}
			if !same {
				rec.RunWithUrgentLane(func() { forceUpdate(incrementCounter) })
			}
		}
		return st
	})

	UseLayoutEffect(c, func() Cleanup {
		st.mu.Lock()
		st.value = value
		st.getSnapshot = getSnapshot
		st.equal = equal
		st.mu.Unlock()
		st.check()
		return nil
	})

	effDeps := deps
	if len(effDeps) == 0 {
		// Without deps, resubscribe whenever subscribe itself changes, as React does.
		effDeps = []any{subscribe}
	}

	UseLayoutEffect(c, func() Cleanup {
		if subscribe == nil {
			return nil
		}
		unsub := subscribe(st.check)
		st.check()
		return unsub
	}, effDeps...)

	return value
}

// UseAsync runs load on a supervised background goroutine whenever deps change (or Reload is called),
// cancelling any prior in-flight request automatically on re-run or component unmount.
func UseAsync[T any](c *Ctx, load func(ctx context.Context) (T, error), deps ...any) AsyncState[T] {
	snap, setSnap := UseUpdater(c, asyncSnap[T]{loading: load != nil})
	epoch, bumpEpoch := UseUpdater(c, uint64(0))
	lastGen := useOnce(c, func() *atomic.Uint64 { return new(atomic.Uint64) })
	loadFn := UseEffectEvent(c, func(ctx context.Context) (T, error) {
		if load == nil {
			var zero T
			return zero, nil
		}
		return load(ctx)
	})
	app := c.app()

	effDeps := make([]any, 0, len(deps)+1)
	effDeps = append(effDeps, epoch)
	if len(deps) == 0 {
		effDeps = append(effDeps, OnMount)
	} else {
		effDeps = append(effDeps, deps...)
	}

	UseEffect(c, func() Cleanup {
		if load == nil {
			setSnap(func(asyncSnap[T]) asyncSnap[T] { return asyncSnap[T]{} })
			return nil
		}
		gen := lastGen.Add(1)
		setSnap(func(s asyncSnap[T]) asyncSnap[T] { return asyncSnap[T]{data: s.data, loading: true} })
		taskCtx, cancel := context.WithCancel(context.Background())
		run := func(parentCtx context.Context) {
			mergedCtx, mergedCancel := context.WithCancel(taskCtx)
			defer mergedCancel()
			stop := context.AfterFunc(parentCtx, mergedCancel)
			defer stop()

			data, err := runResourceLoader(mergedCtx, loadFn)
			if mergedCtx.Err() != nil || lastGen.Load() != gen {
				return
			}
			setSnap(func(s asyncSnap[T]) asyncSnap[T] {
				if err != nil {
					return asyncSnap[T]{data: s.data, err: err}
				}
				return asyncSnap[T]{data: data}
			})
		}
		app.spawnWorker(taskCtx, run)
		return func() {
			lastGen.Add(1)
			cancel()
		}
	}, effDeps...)

	reload := useOnce(c, func() func() { return func() { bumpEpoch(incrementCounter) } })
	return AsyncState[T]{
		Data:    snap.data,
		Err:     snap.err,
		Loading: snap.loading,
		Reload:  reload,
	}
}

// UseStream subscribes to values arriving on ch and returns the latest received value (starting at initial).
// Bursts drain into a single replaceable slot with at most one pending update per commit, and changing
// or closing ch retains the last committed value until the next receive.
func UseStream[T any](c *Ctx, ch <-chan T, initial T) T {
	last := UseRef(c, initial)
	slot := UseMemo(c, func() *streamSlot[T] {
		return &streamSlot[T]{value: last.Current}
	}, ch)
	value := slot.read(c, ch != nil, func(ctx context.Context, notify func()) {
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case v, ok := <-ch:
				if !ok {
					return
				}
				slot.publish(v, notify)
			}
		}
	})
	UseLayoutEffect(c, func() Cleanup {
		last.Current = value
		return nil
	})
	return value
}

// UseMeasure returns a stable callback ref (assignable to [Props.Ref]) and the host element's
// latest committed layout [Rect], re-rendering automatically whenever its geometry changes.
func UseMeasure(c *Ctx) (func(*HostNode) Cleanup, Rect) {
	rect, setRect := UseState(c, Rect{})
	ref := useOnce(c, func() func(*HostNode) Cleanup {
		return func(node *HostNode) Cleanup {
			if node == nil {
				return nil
			}
			return node.observeLayout(setRect)
		}
	})
	return ref, rect
}

// UseWindowSize subscribes to terminal viewport dimensions and re-renders on resize.
func UseWindowSize(c *Ctx) Rect {
	app := c.app()
	return useRootValue(c, &app.sizeSubs, app.WindowSize)
}

// UseWindowFocus reports whether the host terminal window currently has OS focus (DECSET 1004).
func UseWindowFocus(c *Ctx) bool {
	app := c.app()
	return useRootValue(c, &app.winFocusSubs, app.WindowFocused)
}

// UseTyping reports whether the focused element shows a text caret, and re-renders when that changes. While it is true the
// keys the user presses are text for that element, so a bar of key hints can leave out the keys that would only type.
func UseTyping(c *Ctx) bool {
	app := c.app()
	return useRootValue(c, &app.typingSubs, app.Typing)
}

// UseFocus registers a focusable target with the runtime focus manager and re-renders when its
// focused state flips.
func UseFocus(c *Ctx, opts ...FocusOpts) FocusHandle {
	var o FocusOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	autoID := UseID(c)
	id := o.ID
	if id == "" {
		id = autoID
	}
	app := c.app()
	focusFn := func() {}
	blurFn := func() {}
	moveFn := func(FocusDirection) bool { return false }
	if !o.Disabled {
		focusFn = func() { app.SetFocus(id) }
		blurFn = func() {
			if app.ActiveFocusID() == id {
				app.Blur()
			}
		}
		moveFn = app.MoveFocus
	}
	type focusState struct{ focused, visible bool }
	state := UseSyncExternalStore(c, func(onChange func()) Cleanup {
		if o.Disabled {
			return nil
		}
		unreg := app.registerFocus(id, o.AutoFocus)
		unsub := subscribeLocked(&app.focus.mu, &app.focus.subs, onChange)
		return func() {
			unsub()
			unreg()
		}
	}, func() focusState {
		focused := !o.Disabled && app.ActiveFocusID() == id
		return focusState{focused, focused && app.FocusVisible()}
	}, nil, id, o.AutoFocus, o.Disabled)
	return FocusHandle{ID: id, Focused: state.focused, Visible: state.visible, Focus: focusFn, Blur: blurFn, Move: moveFn}
}

// UseKey subscribes fn to every key event that reaches the root in phase, [KeyPhaseBubble] when
// omitted. The newest subscriber runs first, and calling [KeyEvent.StopPropagation] keeps the key
// from everything after it.
func UseKey(c *Ctx, fn func(*KeyEvent), phase ...KeyPhase) {
	at := KeyPhaseBubble
	if len(phase) > 0 {
		at = phase[0]
	}
	useRootEvent(c, fn, &c.app().keySubs[at], at)
}

// UsePaste subscribes fn to every bracketed paste event that reaches the root (newest subscriber first).
func UsePaste(c *Ctx, fn func(*PasteEvent)) { useRootEvent(c, fn, &c.app().pasteSubs) }

// UseIdle reports whether at least threshold has elapsed since the most recent keyboard, mouse,
// or paste input event. It returns false when threshold <= 0.
func UseIdle(c *Ctx, threshold time.Duration) bool {
	app := c.app()
	clk := app.Clock()
	idle, setIdle := UseState(c, threshold > 0 && clk.Now().Sub(app.LastInputAt()) >= threshold)
	if threshold <= 0 {
		idle = false
	}
	UseLayoutEffect(c, func() Cleanup {
		if threshold <= 0 {
			setIdle(false)
			return nil
		}
		var (
			mu     sync.Mutex
			cancel Cleanup
			gen    uint64
			closed bool
		)
		var schedule func()
		schedule = func() {
			mu.Lock()
			if cancel != nil {
				cancel()
				cancel = nil
			}
			if closed {
				mu.Unlock()
				return
			}
			elapsed := clk.Now().Sub(app.LastInputAt())
			if elapsed >= threshold {
				gen++
				setIdle(true)
				mu.Unlock()
				return
			}
			gen++
			myGen := gen
			setIdle(false)
			wait := threshold - elapsed
			cancel = clk.AfterFunc(wait, func() {
				mu.Lock()
				if closed || gen != myGen {
					mu.Unlock()
					return
				}
				rem := threshold - clk.Now().Sub(app.LastInputAt())
				if rem <= 0 {
					cancel = nil
					setIdle(true)
					mu.Unlock()
					return
				}
				mu.Unlock()
				schedule()
			})
			mu.Unlock()
		}

		unsub := subscribeLocked(&app.mu, &app.activitySubs, schedule)
		schedule()

		return func() {
			unsub()
			mu.Lock()
			closed = true
			gen++
			if cancel != nil {
				cancel()
				cancel = nil
			}
			mu.Unlock()
		}
	}, threshold)
	return idle
}

// UseClipboard exposes OSC 52 terminal clipboard read/write operations to components,
// automatically updating Text and Primary when OSC 52 clipboard replies arrive from the terminal.
func UseClipboard(c *Ctx) ClipboardHandle {
	app := c.app()
	initSys, _ := app.readClipboard(false)
	initPri, _ := app.readClipboard(true)
	text, setText := UseState(c, initSys)
	primary, setPrimary := UseState(c, initPri)

	UseLayoutEffect(c, func() Cleanup {
		return subscribeLocked(&app.mu, &app.clipboardSubs, func(val string, isPrimary bool) {
			if isPrimary {
				setPrimary(val)
			} else {
				setText(val)
			}
		})
	}, OnMount)

	return ClipboardHandle{
		Text:    text,
		Primary: primary,
		Copy: func(s string) error {
			setText(s)
			return app.copyClipboard(s, false)
		},
		CopyPrimary: func(s string) error {
			setPrimary(s)
			return app.copyClipboard(s, true)
		},
		RequestRead: func(pri ...bool) { app.requestClipboardRead(len(pri) > 0 && pri[0]) },
		Read: func(pri ...bool) (string, bool) {
			isPri := len(pri) > 0 && pri[0]
			if txt, ok := app.readClipboard(isPri); ok {
				return txt, true
			}
			if isPri && primary != "" {
				return primary, true
			}
			if !isPri && text != "" {
				return text, true
			}
			return "", false
		},
	}
}

// UseBeforeQuit registers a quit guard that runs when Quit or Ctrl+C is triggered; returning
// false vetoes quitting (allowing unsaved-changes confirmation dialogs). Like an event handler it runs on
// the goroutine that renders, wherever Quit was called, so it may read refs and component state.
func UseBeforeQuit(c *Ctx, guard func() bool) {
	useRootEvent(c, func() bool { return guard == nil || guard() }, &c.app().quitGuards)
}

// UseResume runs fn whenever the terminal session resumes after [Root.Suspend] (Ctrl+Z / SIGCONT)
// or an interactive [Root.Exec] subprocess.
func UseResume(c *Ctx, fn func()) { useRootEvent(c, fn, &c.app().resumeSubs) }

// UseApp returns the [AppHandle] of the runtime the component is mounted in.
func UseApp(c *Ctx) AppHandle { return c.app() }

// UseFrame registers fn to run before VDOM reconciliation on every active frame tick, receiving
// elapsed duration dt so state updates inside fn reconcile and commit smoothly on that frame.
func UseFrame(c *Ctx, active bool, fn func(dt time.Duration)) {
	onFrame := UseEffectEvent(c, fn)
	app := c.app()
	UseEffect(c, func() Cleanup {
		if !active {
			return nil
		}
		return app.registerFrame(onFrame)
	}, active)
}

// UseInterval runs fn repeatedly every d on the active [Root] [Clock] while mounted and d > 0.
func UseInterval(c *Ctx, d time.Duration, fn func()) {
	useClockTimer(c, d, false, fn, Clock.Every)
}

// UseTimeout schedules fn to run once after d on the active [Root] [Clock] while mounted and d >= 0.
func UseTimeout(c *Ctx, d time.Duration, fn func()) {
	useClockTimer(c, d, true, fn, Clock.AfterFunc)
}

// UseStopwatch measures the time spent running, re-rendering every interval (default 100ms) on
// the active [Clock] while it runs. Pausing keeps the time measured so far. It returns the
// elapsed duration and a reset callback that starts it again from zero.
func UseStopwatch(c *Ctx, running bool, interval ...time.Duration) (elapsed time.Duration, reset func()) {
	return useElapsed(c, running, interval, -1)
}

// UseCountdown counts down from duration while running, re-rendering every interval (default
// 100ms) on the active [Clock]. It returns the remaining duration (never below zero), whether the
// countdown has reached zero, and a reset callback restoring remaining to duration.
func UseCountdown(c *Ctx, duration time.Duration, running bool, interval ...time.Duration) (remaining time.Duration, timedOut bool, reset func()) {
	duration = max(0, duration)
	elapsed, reset := useElapsed(c, running, interval, duration)
	return duration - elapsed, elapsed >= duration, reset
}

// elapsedRun is the time a stopwatch has measured: banked by the runs that ended, plus the run
// that began at since when one is under way.
type elapsedRun struct {
	banked time.Duration
	since  time.Time
}

// useElapsed measures running time up to limit (negative for none) and stops ticking there.
func useElapsed(c *Ctx, running bool, interval []time.Duration, limit time.Duration) (time.Duration, func()) {
	every := 100 * time.Millisecond
	if len(interval) > 0 && interval[0] > 0 {
		every = interval[0]
	}
	clk := c.clock()
	run, setRun := UseUpdater(c, elapsedRun{})
	elapsed := run.banked
	if !run.since.IsZero() {
		elapsed += clk.Now().Sub(run.since)
	}
	if limit >= 0 {
		elapsed = min(elapsed, limit)
	}
	active := running && (limit < 0 || elapsed < limit)
	UseEffect(c, func() Cleanup {
		if !active {
			return nil
		}
		began := clk.Now()
		setRun(func(r elapsedRun) elapsedRun { r.since = began; return r })
		return func() {
			ended := clk.Now()
			setRun(func(r elapsedRun) elapsedRun {
				if !r.since.IsZero() {
					r.banked, r.since = r.banked+ended.Sub(r.since), time.Time{}
				}
				return r
			})
		}
	}, active)
	_, tick := UseUpdater(c, uint64(0))
	if !active {
		every = 0
	}
	UseInterval(c, every, func() { tick(incrementCounter) })
	reset := useOnce(c, func() func() {
		return func() {
			now := clk.Now()
			setRun(func(r elapsedRun) elapsedRun {
				r.banked = 0
				if !r.since.IsZero() {
					r.since = now
				}
				return r
			})
		}
	})
	return elapsed, reset
}

// UseDebounce delays propagating changes to value until delay has elapsed without another change.
func UseDebounce[T any](c *Ctx, value T, delay time.Duration) T {
	debounced, setDebounced := UseState(c, value)
	clk := c.clock()
	UseEffect(c, func() Cleanup {
		if delay <= 0 {
			setDebounced(value)
			return nil
		}
		return clk.AfterFunc(delay, func() { setDebounced(value) })
	}, value, delay)
	return debounced
}

// UseThrottle propagates changes to value at most once per interval, emitting a trailing update when needed.
func UseThrottle[T any](c *Ctx, value T, interval time.Duration) T {
	throttled, setThrottled := UseState(c, value)
	clk := c.clock()
	// The trailing timer runs on its own goroutine. It emits under gate.mu, so once cleanup has
	// closed its run it cannot put an old value over a newer one.
	gate := useOnce(c, func() *throttleGate { return new(throttleGate) })
	UseEffect(c, func() Cleanup {
		now := clk.Now()
		gate.mu.Lock()
		wait := interval - now.Sub(gate.last)
		if gate.last.IsZero() || wait <= 0 {
			gate.last = now
			gate.mu.Unlock()
			setThrottled(value)
			return nil
		}
		gate.mu.Unlock()
		closed := false
		stop := clk.AfterFunc(wait, func() {
			gate.mu.Lock()
			defer gate.mu.Unlock()
			if !closed {
				gate.last = clk.Now()
				setThrottled(value)
			}
		})
		return func() {
			stop()
			gate.mu.Lock()
			closed = true
			gate.mu.Unlock()
		}
	}, value, interval)
	return throttled
}

// UseImperativeHandle assigns the result of create to [Ref.Current] during commit and resets it on unmount.
func UseImperativeHandle[T any](c *Ctx, ref *Ref[T], create func() T, deps ...any) {
	if len(deps) > 0 {
		deps = append(deps[:len(deps):len(deps)], ref)
	}
	UseLayoutEffect(c, func() Cleanup {
		if ref == nil {
			return nil
		}
		ref.Current = create()
		return func() {
			var zero T
			ref.Current = zero
		}
	}, deps...)
}

// UseActionState runs asynchronous actions off the render goroutine one at a time, in the order
// they were dispatched, each receiving the state the one before it produced. It returns
// (state, dispatch, isPending).
func UseActionState[S, P any](c *Ctx, action func(ctx context.Context, prev S, payload P) S, initial S) (S, func(P), bool) {
	state, setState := UseState(c, initial)
	pending, begin := useAsyncActions(c)
	run := UseEffectEvent(c, action)
	app := c.app()
	dispatch := useOnce(c, func() func(P) {
		as := &actionState[S]{latest: initial}
		return func(p P) {
			runAction := begin()
			start := as.push(func(ctx context.Context) {
				var next S
				runAction(func() { next = run(ctx, as.latest, p) }, func() {
					as.latest = next
					setState(next)
				})
			})
			if start {
				app.spawnWorker(context.Background(), as.drain)
			}
		}
	})
	return state, dispatch, pending
}

// UseOptimistic overlays optimistic updates onto passthrough by replaying them through reducer. An
// update made inside a [UseAsyncTransition] or [UseActionState] action lasts until that action ends;
// any other lasts until the enclosing transition, or the next one, commits. When passthrough advances
// the updates still in flight are replayed over the new value.
//
// An action that sets its confirmed state last and returns replaces its optimistic update in one
// commit, because state it sets waits for the action to end. The wait is at most 100ms on the active
// [Root] [Clock]; an action that has not returned by then shows both the confirmed and the optimistic
// value until it ends. Only updates from the action's own goroutine wait: confirmed state set from a
// goroutine the action starts, through [FlushSync] or in a [Store] shows both in the same way.
func UseOptimistic[T, A any](c *Ctx, passthrough T, reducer func(current T, optimistic A) T) (T, func(A)) {
	items, setItems := UseUpdater(c, []optimisticItem[A](nil))
	add := useOnce(c, func() func(A) {
		rec, key := c.reconciler, new(byte)
		return func(a A) {
			act := rec.currentAsyncAction()
			settle := func() {
				setItems(func(items []optimisticItem[A]) []optimisticItem[A] {
					return slices.DeleteFunc(slices.Clone(items), func(it optimisticItem[A]) bool { return it.owner == act })
				})
			}
			rec.RunWithUrgentLane(func() {
				setItems(func(items []optimisticItem[A]) []optimisticItem[A] {
					return append(slices.Clip(items), optimisticItem[A]{action: a, owner: act})
				})
			})
			switch {
			case act != nil:
				// Settle with the async action that made the update.
				rec.onAsyncEnd(act, key, settle)
			case rec.inTransition():
				settle()
			default:
				// Nothing encloses the update, so it settles on the next transition.
				rec.StartTransition(settle)
			}
		}
	})
	value := passthrough
	for _, it := range items {
		value = reducer(value, it.action)
	}
	return value, add
}

// UseEffectEvent returns a stable function wrapper that always invokes the latest committed fn.
func UseEffectEvent[F any](c *Ctx, fn F) F {
	switch f := any(fn).(type) {
	case func():
		return any(useEventWrapper(c, f, func(latest *atomic.Pointer[func()]) func() {
			return func() {
				if fn := *latest.Load(); fn != nil {
					fn()
				}
			}
		})).(F)
	case func(time.Duration):
		return any(useEventWrapper(c, f, eventWithArg[time.Duration])).(F)
	case func(*KeyEvent):
		return any(useEventWrapper(c, f, eventWithArg[*KeyEvent])).(F)
	case func(*PasteEvent):
		return any(useEventWrapper(c, f, eventWithArg[*PasteEvent])).(F)
	}
	t := reflect.TypeOf(fn)
	if t == nil || t.Kind() != reflect.Func {
		panic("matrix: UseEffectEvent needs a function")
	}
	return useEventWrapper(c, fn, func(latest *atomic.Pointer[F]) F {
		return reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
			var cur reflect.Value
			if ptr := latest.Load(); ptr != nil {
				cur = reflect.ValueOf(*ptr)
			}
			if !cur.IsValid() || cur.IsNil() {
				out := make([]reflect.Value, t.NumOut())
				for i := range out {
					out[i] = reflect.Zero(t.Out(i))
				}
				return out
			}
			if t.IsVariadic() {
				return cur.CallSlice(args)
			}
			return cur.Call(args)
		}).Interface().(F)
	})
}

// FlushSync runs fn with every state update it dispatches marked urgent, so they commit ahead of
// transitions in the next frame. It returns before they render, and is what a component calls.
// [Root.FlushSync] also asks the root for that frame, and draws it before returning when no event
// loop runs.
func FlushSync(c *Ctx, fn func()) { c.reconciler.RunWithUrgentLane(fn) }

type effectKind uint8

const (
	effectPassive effectKind = iota
	effectLayout
	effectInsertion
)

type effectState struct {
	destroy Cleanup
	active  bool
	cleaned bool
}

type effect struct {
	kind              effectKind
	create            func() Cleanup
	state             *effectState
	deps              []any
	strictDoubleMount bool
	fiber             *fiber
	queuedPass        uint64
}

type hook struct {
	memoizedState any
	baseState     any
	queue         *updateQueue
	next          *hook
}

type stateUpdate struct {
	lane         laneMask
	action       func(prev any) any
	seq          uint64
	eager        any
	hasEager     bool
	eagerReducer unsafe.Pointer
}

func (u *stateUpdate) appliesTo(r *reconciler, lanes laneMask, catchUp bool) bool {
	if u.lane == noLanes || isSubsetOfLanes(lanes, u.lane) {
		return true
	}
	return catchUp && u.seq <= r.laneCommitSeq[laneIndex(u.lane)]
}

type updateQueue struct {
	mu                sync.Mutex
	pending           []stateUpdate
	lastRenderedState any
	gen               uint64
	fiber             *fiber
	reconciler        *reconciler
	dead              bool

	dispatchFn any
	reducer    any

	passSeq          uint64
	processedN       int
	processedLanes   laneMask
	processedCatchUp bool
}

func (q *updateQueue) dispatch(action func(prev any) any) {
	lane := q.reconciler.RequestUpdateLane()
	if !q.reconciler.holdForAction(heldUpdate{q, action, lane}) {
		q.enqueue(action, lane, true)
	}
}

// enqueue adds an update on lane. eager computes the next state at once, which drops an update that
// changes nothing but runs action on the calling goroutine.
func (q *updateQueue) enqueue(action func(prev any) any, lane laneMask, eager bool) {
	q.mu.Lock()
	if q.dead {
		q.mu.Unlock()
		return
	}
	u := stateUpdate{action: action, lane: lane}
	if eager && len(q.pending) == 0 {
		base, gen, reducer := q.lastRenderedState, q.gen, funcIdentity(q.reducer)
		q.mu.Unlock()
		next, ok := tryUpdate(action, base)
		q.mu.Lock()
		if q.dead {
			q.mu.Unlock()
			return
		}
		if ok && q.gen == gen && len(q.pending) == 0 {
			if identicalState(base, next) {
				q.mu.Unlock()
				return
			}
			u.eager, u.hasEager, u.eagerReducer = next, true, reducer
		}
	}
	rec := q.reconciler
	u.seq = rec.updateSeq.Add(1)
	q.pending = append(q.pending, u)
	q.gen++
	f := q.fiber
	q.mu.Unlock()

	if f != nil {
		rec.scheduleUpdate(scheduledUpdate{fiber: f, lane: lane})
	}
}

func tryUpdate(action func(prev any) any, base any) (next any, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return action(base), true
}

func (q *updateQueue) commitProcessed() {
	q.mu.Lock()
	n := min(q.processedN, len(q.pending))
	lanes, catchUp := q.processedLanes, q.processedCatchUp
	out := q.pending[:0]
	skipped := false
	for i := 0; i < n; i++ {
		u := q.pending[i]
		switch {
		case !u.appliesTo(q.reconciler, lanes, catchUp):
			skipped = true
			out = append(out, u)
		case skipped:
			u.lane = noLanes
			out = append(out, u)
		}
	}
	out = append(out, q.pending[n:]...)
	clear(q.pending[len(out):])
	q.pending = out
	q.gen++
	q.processedN = 0
	q.mu.Unlock()
}

func (q *updateQueue) kill() {
	q.mu.Lock()
	q.dead = true
	q.fiber = nil
	clear(q.pending)
	q.pending = nil
	q.gen++
	q.mu.Unlock()
}

func (c *Ctx) processQueue(hk *hook) {
	q := hk.queue
	rec := c.reconciler

	q.mu.Lock()
	// Updates that arrived after the pass began wait for the next one, so a pass sees all of an
	// atomic group of updates or none of it.
	n := len(q.pending)
	for n > 0 && q.pending[n-1].seq > rec.passStartSeq {
		n--
		c.workInProgress.Lanes = mergeLanes(c.workInProgress.Lanes, q.pending[n].lane)
	}
	if n == 0 {
		q.mu.Unlock()
		return
	}
	rec.updateScratch = append(rec.updateScratch[:0], q.pending[:n]...)
	reducer := funcIdentity(q.reducer)
	q.mu.Unlock()

	lanes := c.renderLanes
	if c.catchUp {
		lanes = rec.wipRenderLanes
	}
	state := hk.baseState
	newBase := state
	skippedAny := false
	var skippedLanes laneMask
	for i := range rec.updateScratch {
		u := &rec.updateScratch[i]
		if !u.appliesTo(rec, lanes, c.catchUp) {
			if !skippedAny {
				skippedAny = true
				newBase = state
			}
			skippedLanes = mergeLanes(skippedLanes, u.lane)
			continue
		}
		if i == 0 && u.hasEager && u.eagerReducer == reducer {
			state = u.eager
		} else {
			state = u.action(state)
		}
	}
	clear(rec.updateScratch)
	if !skippedAny {
		newBase = state
	}

	if !identicalState(hk.memoizedState, state) {
		c.stateChanged = true
	}
	hk.memoizedState = state
	hk.baseState = newBase

	q.mu.Lock()
	q.lastRenderedState = state
	q.gen++
	q.mu.Unlock()
	q.processedN = n
	q.processedLanes = lanes
	q.processedCatchUp = c.catchUp
	if q.passSeq != rec.passSeq {
		q.passSeq = rec.passSeq
		rec.passQueues = append(rec.passQueues, q)
	}
	if skippedLanes != noLanes {
		c.workInProgress.Lanes = mergeLanes(c.workInProgress.Lanes, skippedLanes)
	}
}

// app is the root the component is mounted in, which for [RenderString] is one that renders once.
func (c *Ctx) app() *Root { return c.reconciler.app }

func (c *Ctx) clock() Clock { return c.app().Clock() }

// useOnce returns the value init made when the component mounted.
func useOnce[T any](c *Ctx, init func() T) T {
	return UseMemo(c, init, OnMount)
}

// A supplied value belongs to the parent, including zero values. Without
// one, the default seeds local state once and changes still notify the parent.
func useControlValue[T any](c *Ctx, value *T, initial T, onChange func(T)) (T, func(T)) {
	local, set := UseState(c, initial)
	if value != nil {
		local = *value
	}
	return local, func(next T) {
		if value == nil {
			set(next)
		}
		if onChange != nil {
			onChange(next)
		}
	}
}

func (c *Ctx) nextHook() (*hook, bool) {
	if c.isMount {
		c.workInProgress.hookCount++
		hk := &hook{}
		if c.workInProgressHk == nil {
			c.workInProgress.memoizedState = hk
		} else {
			c.workInProgressHk.next = hk
		}
		c.workInProgressHk = hk
		return hk, true
	}

	var cur *hook
	if c.currentHook == nil {
		if c.current != nil {
			cur = c.current.memoizedState
		}
	} else {
		cur = c.currentHook.next
	}
	if cur == nil {
		panic("matrix: rendered more hooks than during the previous render (hooks must be called unconditionally in the same order)")
	}
	c.currentHook = cur

	var clone *hook
	idx := c.workInProgress.hookCount
	c.workInProgress.hookCount++
	if idx < len(c.workInProgress.hookBuf) {
		clone = &c.workInProgress.hookBuf[idx]
	} else {
		clone = &hook{}
	}
	*clone = hook{
		memoizedState: cur.memoizedState,
		baseState:     cur.baseState,
		queue:         cur.queue,
	}
	if clone.queue != nil {
		clone.queue.mu.Lock()
		clone.queue.fiber = c.workInProgress
		clone.queue.mu.Unlock()
	}
	if c.workInProgressHk == nil {
		c.workInProgress.memoizedState = clone
	} else {
		c.workInProgressHk.next = clone
	}
	c.workInProgressHk = clone
	return clone, false
}

func useStateQueue[T any](c *Ctx, initial T, lazy []func() T, reducer any, makeDispatch func(*updateQueue) any) (T, any) {
	hk, mounted := c.nextHook()
	if mounted {
		if len(lazy) > 0 && lazy[0] != nil {
			initial = lazy[0]()
		}
		q := &updateQueue{
			lastRenderedState: initial,
			fiber:             c.workInProgress,
			reconciler:        c.reconciler,
			reducer:           reducer,
		}
		q.dispatchFn = makeDispatch(q)
		hk.memoizedState = initial
		hk.baseState = initial
		hk.queue = q
	} else {
		if reducer != nil {
			hk.queue.mu.Lock()
			hk.queue.reducer = reducer
			hk.queue.mu.Unlock()
		}
		c.processQueue(hk)
	}
	return stateAs[T](hk.memoizedState), hk.queue.dispatchFn
}

func stateAs[T any](v any) T {
	if v == nil {
		var zero T
		return zero
	}
	return v.(T)
}

type memoState[T any] struct {
	value T
	deps  []any
}

func pushEffect(c *Ctx, kind effectKind, create func() Cleanup, deps []any) {
	hk, mounted := c.nextHook()
	var prevEff *effect
	if !mounted && hk.memoizedState != nil {
		prevEff = hk.memoizedState.(*effect)
	}

	changed := mounted || len(deps) == 0 || !depsEqual(prevEff.deps, deps)
	if !changed && prevEff != nil && prevEff.kind == kind {
		return
	}
	var st *effectState
	if prevEff != nil && prevEff.state != nil {
		st = prevEff.state
	} else {
		st = &effectState{}
	}
	eff := &effect{
		kind:              kind,
		create:            create,
		state:             st,
		deps:              cloneDeps(deps),
		strictDoubleMount: mounted && c.workInProgress != nil && c.workInProgress.Mode&modeStrict != 0,
		fiber:             c.workInProgress,
	}
	hk.memoizedState = eff

	if changed {
		c.workInProgress.effects = append(c.workInProgress.effects, eff)
		if kind == effectInsertion {
			c.workInProgress.Flags |= flagInsertion
		} else {
			c.workInProgress.Flags |= flagEffect
		}
	}
}

func subscribeContext(c *Ctx, id uint64) {
	if c == nil || c.workInProgress == nil {
		return
	}
	if !slices.Contains(c.workInProgress.ContextDeps, id) {
		c.workInProgress.ContextDeps = append(c.workInProgress.ContextDeps, id)
	}
	c.workInProgress.contextMask |= contextBit(id)
}

type syncStoreState[T any] struct {
	mu          sync.Mutex
	value       T
	getSnapshot func() T
	equal       func(a, b T) bool
	check       func()
}

type asyncSnap[T any] struct {
	data    T
	err     error
	loading bool
}

func incrementCounter(n uint64) uint64 { return n + 1 }

// useRootValue returns what get reads from the root, rendering again when the subscribers of l are told
// that it changed.
func useRootValue[T any](c *Ctx, l *subList[func()], get func() T) T {
	app := c.app()
	return UseSyncExternalStore(c, func(onChange func()) Cleanup {
		return subscribeLocked(&app.mu, l, onChange)
	}, get, nil, OnMount)
}

// useRootEvent keeps the latest fn subscribed to l, one of the root's event lists, while mounted. A
// change of deps subscribes it again, as the newest subscriber.
func useRootEvent[F any](c *Ctx, fn F, l *subList[F], deps ...any) {
	on, app := UseEffectEvent(c, fn), c.app()
	UseLayoutEffect(c, func() Cleanup { return subscribeLocked(&app.mu, l, on) }, append(deps, OnMount)...)
}

func useClockTimer(c *Ctx, d time.Duration, allowZero bool, fn func(), schedule func(Clock, time.Duration, func()) Cleanup) {
	onFire := UseEffectEvent(c, fn)
	clk := c.clock()
	rec, owner := c.reconciler, c.workInProgress
	UseEffect(c, func() Cleanup {
		if d < 0 || (!allowZero && d == 0) {
			return nil
		}
		// A panicking tick reaches the nearest ErrorBoundary like an effect panic.
		return schedule(clk, d, func() { rec.callGuarded(owner, onFire) })
	}, d)
}

// useAsyncActions reports whether any async action of the component is under way. begin counts one as
// pending and returns its runAction, which a worker calls once: it runs work as the action, sends a
// panic to the nearest [ErrorBoundary], and ends the action in one commit with the updates of settle,
// which is skipped when work panicked.
func useAsyncActions(c *Ctx) (pending bool, begin func() (runAction func(work, settle func()))) {
	running, setRunning := UseUpdater(c, 0)
	begin = useOnce(c, func() func() func(work, settle func()) {
		rec, owner := c.reconciler, c.workInProgress
		return func() func(work, settle func()) {
			setRunning(func(n int) int { return n + 1 })
			act := rec.beginAsyncTransition()
			return func(work, settle func()) {
				done := rec.runAsyncAction(act, owner, work)
				rec.endAsyncTransition(act, func() {
					if done && settle != nil {
						settle()
					}
					setRunning(func(n int) int { return n - 1 })
				})
			}
		}
	})
	return running > 0, begin
}

// actionState is the queue behind [UseActionState]. One worker drains it at a time, so latest
// belongs to that worker alone.
type actionState[S any] struct {
	mu       sync.Mutex
	queue    []func(context.Context)
	draining bool
	latest   S
}

// push queues job and reports whether the caller has to start a worker on drain.
func (as *actionState[S]) push(job func(context.Context)) (start bool) {
	as.mu.Lock()
	defer as.mu.Unlock()
	as.queue = append(as.queue, job)
	start, as.draining = !as.draining, true
	return start
}

func (as *actionState[S]) drain(ctx context.Context) {
	for {
		as.mu.Lock()
		if len(as.queue) == 0 {
			as.draining = false
			as.mu.Unlock()
			return
		}
		job := as.queue[0]
		as.queue = as.queue[1:]
		as.mu.Unlock()
		job(ctx)
	}
}

// optimisticItem is one update of [UseOptimistic]. owner is the async action that made it, nil for
// an update made outside any.
type optimisticItem[A any] struct {
	action A
	owner  *asyncAction
}

// throttleGate holds the time of the last value [UseThrottle] emitted.
type throttleGate struct {
	mu   sync.Mutex
	last time.Time
}

// Keep the callable stable across renders. Publish the new implementation at
// commit so interrupted renders cannot leak into input or timer callbacks.
func useEventWrapper[F any](c *Ctx, fn F, wrap func(*atomic.Pointer[F]) F) F {
	latest := useOnce(c, func() *atomic.Pointer[F] {
		p := new(atomic.Pointer[F])
		p.Store(&fn)
		return p
	})
	stable := useOnce(c, func() F { return wrap(latest) })
	UseInsertionEffect(c, func() Cleanup {
		latest.Store(&fn)
		return nil
	})
	return stable
}

func eventWithArg[A any](latest *atomic.Pointer[func(A)]) func(A) {
	return func(arg A) {
		if f := *latest.Load(); f != nil {
			f(arg)
		}
	}
}

type streamSlot[T any] struct {
	reader   sync.Mutex
	mu       sync.Mutex
	value    T
	revision uint64
	pending  bool
}

func (s *streamSlot[T]) publish(value T, notify func()) {
	s.mu.Lock()
	s.value = value
	s.revision++
	needWake := !s.pending
	s.pending = true
	s.mu.Unlock()
	if needWake {
		notify()
	}
}

func (s *streamSlot[T]) acknowledge(revision uint64, notify func()) {
	s.mu.Lock()
	if !s.pending {
		s.mu.Unlock()
		return
	}
	retry := revision != s.revision
	s.pending = retry
	s.mu.Unlock()
	if retry {
		notify()
	}
}

func (s *streamSlot[T]) read(c *Ctx, enabled bool, worker func(context.Context, func())) T {
	_, advance := UseUpdater(c, uint64(0))
	notify := func() { advance(incrementCounter) }
	app := c.app()
	s.mu.Lock()
	value, revision := s.value, s.revision
	s.mu.Unlock()

	UseLayoutEffect(c, func() Cleanup {
		if !enabled {
			return nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		app.spawnWorker(ctx, func(ctx context.Context) {
			s.reader.Lock()
			defer s.reader.Unlock()
			worker(ctx, notify)
		})
		return cancel
	}, s, enabled)

	// Acknowledge at commit keyed on revision so interrupted renders or
	// coalesced updates never miss a final value when ch closes.
	UseLayoutEffect(c, func() Cleanup {
		if revision != 0 {
			s.acknowledge(revision, notify)
		}
		return nil
	}, s, revision)
	return value
}
