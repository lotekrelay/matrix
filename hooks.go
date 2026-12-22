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
	Data    T      // Latest resolved value from the loader.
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

// ClipboardHandle provides OSC 52 system and primary selection read/write access.
type ClipboardHandle struct {
	Text        string                               // Latest known system clipboard text.
	Primary     string                               // Latest known primary selection text.
	Copy        func(text string)                    // Writes text to the system clipboard via OSC 52.
	CopyPrimary func(text string)                    // Writes text to the primary selection via OSC 52.
	RequestRead func(primary ...bool)                // Queries the terminal for clipboard or primary selection contents.
	Read        func(primary ...bool) (string, bool) // Returns the latest known clipboard or primary selection text.
}

// AppHandle provides access to application-level runtime controls from any component via [UseApp].
type AppHandle struct {
	Quit         func()                        // Requests a graceful application exit, consulting [UseBeforeQuit] guards.
	Suspend      func() error                  // Suspends the process via POSIX job control (SIGTSTP).
	Exec         func(cmd *exec.Cmd) error     // Releases the terminal, runs cmd, and restores the TUI.
	PrintAbove   func(nodes ...Node)           // Renders nodes above an inline UI block.
	SetTheme     func(Theme)                   // Switches the active runtime [Theme].
	Theme        func() Theme                  // Returns the active runtime [Theme].
	Capabilities func() Capabilities           // Returns the detected or configured terminal [Capabilities].
	MoveFocus    func(dir FocusDirection) bool // Moves keyboard focus spatially in dir.
	SetFocus     func(id string)               // Moves keyboard focus to the element identified by id.
	Blur         func()                        // Clears active keyboard focus.
	Clock        func() Clock                  // Returns the active runtime [Clock].
	Bell         func()                        // Rings the terminal alert bell (BEL, 0x07).
	Notify       func(Notification)            // Emits a terminal desktop notification.
}

// UseState declares component state of type T with initial value initial. The returned setter is
// goroutine-safe, keeps a stable identity across renders, and skips re-rendering on identical values.
func UseState[T any](c *Ctx, initial T) (T, func(T)) {
	return useState(c, initial, nil)
}

// UseStateInit is [UseState] with a lazy initializer evaluated only when the component mounts.
func UseStateInit[T any](c *Ctx, init func() T) (T, func(T)) {
	var zero T
	return useState(c, zero, init)
}

// UseUpdater declares component state paired with a pure functional updater func(prev T) T.
func UseUpdater[T any](c *Ctx, initial T) (T, func(func(T) T)) {
	return useUpdater(c, initial, nil)
}

// UseUpdaterInit is [UseUpdater] with a lazy initializer evaluated only on mount.
func UseUpdaterInit[T any](c *Ctx, init func() T) (T, func(func(T) T)) {
	var zero T
	return useUpdater(c, zero, init)
}

// UseReducer manages state transitions via a pure reducer(state, action) function.
func UseReducer[S, A any](c *Ctx, reducer func(S, A) S, initial S) (S, func(A)) {
	return useReducer(c, reducer, initial, nil)
}

// UseReducerInit is [UseReducer] with a lazy initial state init(initialArg) evaluated on mount.
func UseReducerInit[S, A, I any](c *Ctx, reducer func(S, A) S, initialArg I, init func(I) S) (S, func(A)) {
	var zero S
	return useReducer(c, reducer, zero, func() S { return init(initialArg) })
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

// UseContext reads the nearest ancestor [Context.Provider] value for key (or [Context.DefaultValue]),
// subscribing the component so Provider updates pierce [Memo] bailouts.
func UseContext[T any](c *Ctx, key Context[T]) T {
	subscribeContext(c, key.id)
	if c != nil && c.reconciler != nil {
		if val, ok := c.reconciler.readContext(key.id); ok {
			if typed, ok2 := val.(T); ok2 {
				return typed
			}
		}
	}
	return key.DefaultValue()
}

// UseTheme returns the active perceptual Neo [Theme] from [ThemeContext] (or the [Root] runtime theme).
func UseTheme(c *Ctx) Theme {
	subscribeContext(c, ThemeContext.id)
	if c != nil && c.reconciler != nil {
		return c.reconciler.currentTheme()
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
				fn()
				setPending(false)
			})
		}
	})
	return isPending, start
}

// UseAsyncTransition runs long-lived async work on a supervised background goroutine while keeping
// isPending true and holding [UseOptimistic] updates until the goroutine finishes.
func UseAsyncTransition(c *Ctx) (bool, func(func(context.Context))) {
	pending, setPending := UseUpdater(c, 0)
	start := useOnce(c, func() func(func(context.Context)) {
		rec, services, owner := c.reconciler, c.services(), c.workInProgress
		return func(fn func(context.Context)) {
			setPending(func(n int) int { return n + 1 })
			act := rec.beginAsyncTransition()
			spawnTask(context.Background(), services, func(ctx context.Context) {
				rec.runAsyncAction(act, owner, func() { fn(ctx) })
				rec.StartTransition(func() {
					setPending(func(n int) int { return n - 1 })
					rec.endAsyncTransition(act)
				})
			})
		}
	})
	return pending > 0, start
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

// UseID returns a deterministic unique string ID stable for the lifetime of the component instance.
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

// UseSyncExternalStore subscribes a component to an external mutable store with zero-tearing semantics.
func UseSyncExternalStore[T any](
	c *Ctx,
	subscribe func(onStoreChange func()) Cleanup,
	getSnapshot func() T,
	deps ...any,
) T {
	return UseSyncExternalStoreWithEqual(c, subscribe, getSnapshot, nil, deps...)
}

// UseSyncExternalStoreWithEqual is [UseSyncExternalStore] with a custom snapshot equality predicate.
func UseSyncExternalStoreWithEqual[T any](
	c *Ctx,
	subscribe func(onStoreChange func()) Cleanup,
	getSnapshot func() T,
	equal func(a, b T) bool,
	deps ...any,
) T {
	value := getSnapshot()
	rec := c.reconciler
	_, forceUpdate := UseUpdater(c, uint64(0))
	stRef := UseRef(c, (*syncStoreState[T])(nil))
	if stRef.Current == nil {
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
				forceUpdate(incrementCounter)
			}
		}
		stRef.Current = st
	}
	st := stRef.Current

	UseLayoutEffect(c, func() Cleanup {
		st.mu.Lock()
		st.value = value
		st.getSnapshot = getSnapshot
		st.equal = equal
		st.mu.Unlock()
		rec.RunWithUrgentLane(st.check)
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
		rec.RunWithUrgentLane(st.check)
		return unsub
	}, effDeps...)

	return value
}

// UseAsync runs load on a supervised background goroutine whenever deps change (or Reload is called),
// cancelling any prior in-flight request automatically on re-run or component unmount.
func UseAsync[T any](c *Ctx, load func(ctx context.Context) (T, error), deps ...any) AsyncState[T] {
	snap, setSnap := UseState(c, asyncSnap[T]{loading: load != nil})
	epoch, bumpEpoch := UseUpdater(c, uint64(0))
	genRef := UseRef(c, (*atomic.Uint64)(nil))
	if genRef.Current == nil {
		genRef.Current = new(atomic.Uint64)
	}
	loadFn := UseEffectEvent(c, func(ctx context.Context) (T, error) {
		if load == nil {
			var zero T
			return zero, nil
		}
		return load(ctx)
	})
	services := c.services()

	effDeps := make([]any, 0, len(deps)+1)
	effDeps = append(effDeps, epoch)
	if len(deps) == 0 {
		effDeps = append(effDeps, OnMount)
	} else {
		effDeps = append(effDeps, deps...)
	}

	UseEffect(c, func() Cleanup {
		if load == nil {
			var zero T
			setSnap(asyncSnap[T]{data: zero, loading: false})
			return nil
		}
		gen := genRef.Current.Add(1)
		setSnap(asyncSnap[T]{data: snap.data, loading: true})
		taskCtx, cancel := context.WithCancel(context.Background())
		run := func(parentCtx context.Context) {
			mergedCtx, mergedCancel := context.WithCancel(taskCtx)
			defer mergedCancel()
			stop := context.AfterFunc(parentCtx, mergedCancel)
			defer stop()

			data, err := runResourceLoader(mergedCtx, loadFn)
			if mergedCtx.Err() != nil || genRef.Current.Load() != gen {
				return
			}
			setSnap(asyncSnap[T]{data: data, err: err, loading: false})
		}
		spawnTask(taskCtx, services, run)
		return func() {
			genRef.Current.Add(1)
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
	return useRuntimeState(c, Rect{W: 80, H: 24}, runtimeServices.WindowSize, runtimeServices.subscribeWindowSize)
}

// UseWindowFocus reports whether the host terminal window currently has OS focus (DECSET 1004).
func UseWindowFocus(c *Ctx) bool {
	return useRuntimeState(c, true, runtimeServices.WindowFocused, runtimeServices.subscribeWindowFocus)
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
	services := c.services()
	focused := false
	visible := false
	focusFn := func() {}
	blurFn := func() {}
	moveFn := func(FocusDirection) bool { return false }
	if services != nil && !o.Disabled {
		focused = services.ActiveFocusID() == id
		visible = focused && services.FocusVisible()
		focusFn = func() { services.SetFocus(id) }
		blurFn = func() {
			if services.ActiveFocusID() == id {
				services.Blur()
			}
		}
		moveFn = services.MoveFocus
	}
	reportFocused := useLiveBool(c, focused, func() bool {
		return services != nil && !o.Disabled && services.ActiveFocusID() == id
	})
	reportVisible := useLiveBool(c, visible, func() bool {
		return services != nil && !o.Disabled && services.ActiveFocusID() == id && services.FocusVisible()
	})
	UseLayoutEffect(c, func() Cleanup {
		if services == nil || o.Disabled {
			reportFocused(false)
			reportVisible(false)
			return nil
		}
		unreg := services.registerFocus(id, o.AutoFocus)
		unsub := services.subscribeFocus(func(activeID string) {
			f := activeID == id
			reportFocused(f)
			reportVisible(f && services.FocusVisible())
		})
		f := services.ActiveFocusID() == id
		reportFocused(f)
		reportVisible(f && services.FocusVisible())
		return func() {
			if unsub != nil {
				unsub()
			}
			unreg()
		}
	}, id, o.AutoFocus, o.Disabled)
	return FocusHandle{ID: id, Focused: focused, Visible: visible, Focus: focusFn, Blur: blurFn, Move: moveFn}
}

// UseKey subscribes fn to every key event that reaches the root (newest subscriber first).
func UseKey(c *Ctx, fn func(*KeyEvent)) {
	onKey := UseEffectEvent(c, fn)
	useServiceLayoutSub(c, func(s runtimeServices) Cleanup { return s.subscribeKey(onKey) })
}

// UseKeyUp subscribes handler to every key release event that reaches the root (newest subscriber first).
func UseKeyUp(c *Ctx, handler func(*KeyEvent)) {
	onKeyUp := UseEffectEvent(c, handler)
	useServiceLayoutSub(c, func(s runtimeServices) Cleanup {
		if ext, ok := s.(inputLifecycleServices); ok {
			return ext.subscribeKeyUp(onKeyUp)
		}
		return nil
	})
}

// UsePaste subscribes handler to every bracketed paste event that reaches the root (newest subscriber first).
func UsePaste(c *Ctx, handler func(*PasteEvent)) {
	onPaste := UseEffectEvent(c, handler)
	useServiceLayoutSub(c, func(s runtimeServices) Cleanup {
		if ext, ok := s.(inputLifecycleServices); ok {
			return ext.subscribePaste(onPaste)
		}
		return nil
	})
}

// UseIdle reports whether at least threshold has elapsed since the most recent keyboard, mouse,
// or paste input event. It returns false when threshold <= 0.
func UseIdle(c *Ctx, threshold time.Duration) bool {
	services := c.services()
	var clk Clock
	if services != nil {
		clk = services.Clock()
	}
	ext, _ := services.(inputLifecycleServices)
	initial := threshold > 0 && ext != nil && clk != nil && clk.Now().Sub(ext.LastInputAt()) >= threshold
	idle, setIdle := UseState(c, initial)
	if threshold <= 0 {
		idle = false
	}
	UseLayoutEffect(c, func() Cleanup {
		if threshold <= 0 || ext == nil || clk == nil {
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
			elapsed := clk.Now().Sub(ext.LastInputAt())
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
				rem := threshold - clk.Now().Sub(ext.LastInputAt())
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

		unsub := ext.subscribeActivity(schedule)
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
	services := c.services()
	initSys, initPri := "", ""
	if services != nil {
		if txt, ok := services.readClipboard(false); ok {
			initSys = txt
		}
		if txt, ok := services.readClipboard(true); ok {
			initPri = txt
		}
	}
	text, setText := UseState(c, initSys)
	primary, setPrimary := UseState(c, initPri)

	UseLayoutEffect(c, func() Cleanup {
		if services == nil {
			return nil
		}
		return services.subscribeClipboard(func(val string, isPrimary bool) {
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
		Copy: func(s string) {
			if services != nil {
				services.copyClipboard(s, false)
			}
			setText(s)
		},
		CopyPrimary: func(s string) {
			if services != nil {
				services.copyClipboard(s, true)
			}
			setPrimary(s)
		},
		RequestRead: func(pri ...bool) {
			if services != nil {
				services.requestClipboardRead(len(pri) > 0 && pri[0])
			}
		},
		Read: func(pri ...bool) (string, bool) {
			isPri := len(pri) > 0 && pri[0]
			if services != nil {
				if txt, ok := services.readClipboard(isPri); ok {
					return txt, true
				}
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
// false vetoes quitting (allowing unsaved-changes confirmation dialogs).
func UseBeforeQuit(c *Ctx, guard func() bool) {
	onGuard := UseEffectEvent(c, func() bool {
		if guard == nil {
			return true
		}
		return guard()
	})
	useServiceLayoutSub(c, func(s runtimeServices) Cleanup { return s.registerBeforeQuit(onGuard) })
}

// UseResume runs fn whenever the terminal session resumes after [Root.Suspend] (Ctrl+Z / SIGCONT)
// or an interactive [Root.Exec] subprocess.
func UseResume(c *Ctx, fn func()) {
	onResume := UseEffectEvent(c, fn)
	useServiceLayoutSub(c, func(s runtimeServices) Cleanup { return s.subscribeResume(onResume) })
}

// UseApp returns an [AppHandle] wired to the active [Root].
func UseApp(c *Ctx) AppHandle {
	if services := c.services(); services != nil {
		return services.appHandle()
	}
	return noopAppHandle
}

// UseFrame registers fn to run before VDOM reconciliation on every active frame tick, receiving
// elapsed duration dt so state updates inside fn reconcile and commit smoothly on that frame.
func UseFrame(c *Ctx, active bool, fn func(dt time.Duration)) {
	onFrame := UseEffectEvent(c, fn)
	services := c.services()
	UseEffect(c, func() Cleanup {
		if !active || services == nil {
			return nil
		}
		return services.registerFrame(onFrame)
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

// UseDebounce delays propagating changes to value until delay has elapsed without another change.
func UseDebounce[T any](c *Ctx, value T, delay time.Duration) T {
	debounced, setDebounced := UseState(c, value)
	clk := c.clock()
	UseEffect(c, func() Cleanup {
		if delay <= 0 || clk == nil {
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
	// The time of the last emission is written by the trailing timer on its own
	// goroutine and read by the effect on the render loop.
	last := useOnce(c, func() *atomic.Pointer[time.Time] { return new(atomic.Pointer[time.Time]) })
	UseEffect(c, func() Cleanup {
		if interval <= 0 || clk == nil {
			setThrottled(value)
			return nil
		}
		now := clk.Now()
		prev := last.Load()
		if prev == nil || now.Sub(*prev) >= interval {
			last.Store(&now)
			setThrottled(value)
			return nil
		}
		return clk.AfterFunc(interval-now.Sub(*prev), func() {
			fired := clk.Now()
			last.Store(&fired)
			setThrottled(value)
		})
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

// UseActionState serializes asynchronous actions off the render goroutine, returning (state, dispatch, isPending).
func UseActionState[S, P any](c *Ctx, action func(ctx context.Context, prev S, payload P) S, initial S) (S, func(P), bool) {
	state, setState := UseState(c, initial)
	pending, setPending := UseUpdater(c, 0)
	holder := UseRef(c, (*actionState[S, P])(nil))
	if holder.Current == nil {
		as := &actionState[S, P]{latest: initial}
		rec, services, owner := c.reconciler, c.services(), c.workInProgress
		as.dispatch = func(p P) {
			setPending(func(n int) int { return n + 1 })
			act := rec.beginAsyncTransition()
			run := func(ctx context.Context) {
				as.mu.Lock()
				defer as.mu.Unlock()
				next, ok := as.latest, false
				rec.runAsyncAction(act, owner, func() {
					next = as.currentAction()(ctx, as.latest, p)
					ok = true
				})
				if ok {
					as.latest = next
				}
				rec.StartTransition(func() {
					if ok {
						setState(next)
					}
					setPending(func(n int) int { return n - 1 })
					rec.endAsyncTransition(act)
				})
			}
			spawnTask(context.Background(), services, run)
		}
		holder.Current = as
	}
	holder.Current.setAction(action)
	return state, holder.Current.dispatch, pending > 0
}

// UseOptimistic overlays temporary optimistic updates onto passthrough through reducer until the
// enclosing transition settles or passthrough advances.
func UseOptimistic[T, A any](c *Ctx, passthrough T, reducer func(current T, optimistic A) T) (T, func(A)) {
	st, setSt := UseUpdater(c, optimisticState[T, A]{})
	holder := UseRef(c, (*optimisticHolder[T, A])(nil))
	if holder.Current == nil {
		holder.Current = newOptimisticHolder(c.reconciler, passthrough, setSt)
	}
	h := holder.Current
	h.setLatest(passthrough)
	value := passthrough
	if len(st.items) > 0 && valuesEqual(st.base, passthrough) {
		for _, a := range st.items {
			value = reducer(value, a)
		}
	}
	return value, h.add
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

// UseDebugValue records a custom hook debug label in its hook slot.
func UseDebugValue(c *Ctx, value any, _ ...func(any) any) {
	hk, _ := c.nextHook()
	hk.memoizedState = value
}

// StartTransition marks all state updates dispatched inside fn as an interruptible transition.
func StartTransition(c *Ctx, fn func()) { c.reconciler.StartTransition(fn) }

// FlushSync marks all state updates dispatched inside fn as urgent so they commit ahead of transitions.
func FlushSync(c *Ctx, fn func()) { c.reconciler.RunWithUrgentLane(fn) }

type effectKind uint8

const (
	effectPassive effectKind = iota
	effectLayout
	effectInsertion
)

type effectState struct {
	mu      sync.Mutex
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
	q.mu.Lock()
	if q.dead {
		q.mu.Unlock()
		return
	}
	u := stateUpdate{action: action}
	if len(q.pending) == 0 {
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
	u.lane = rec.RequestUpdateLane()
	u.seq = rec.updateSeq.Add(1)
	q.pending = append(q.pending, u)
	q.gen++
	f := q.fiber
	lane := u.lane
	q.mu.Unlock()

	if f != nil {
		rec.ScheduleUpdateOnFiber(f, lane)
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
	n := len(q.pending)
	if n == 0 {
		q.mu.Unlock()
		return
	}
	rec.updateScratch = append(rec.updateScratch[:0], q.pending...)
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

type runtimeServices interface {
	WindowSize() Rect
	subscribeWindowSize(fn func(Rect)) Cleanup
	WindowFocused() bool
	subscribeWindowFocus(fn func(bool)) Cleanup
	registerFocus(id string, autoFocus bool) Cleanup
	subscribeFocus(fn func(activeID string)) Cleanup
	ActiveFocusID() string
	FocusVisible() bool
	SetFocus(id string)
	Blur()
	MoveFocus(dir FocusDirection) bool
	hasOtherFocusable(id string) bool
	subscribeKey(fn func(*KeyEvent)) Cleanup
	registerFrame(fn func(dt time.Duration)) Cleanup
	registerBeforeQuit(guard func() bool) Cleanup
	subscribeResume(fn func()) Cleanup
	spawnWorker(ctx context.Context, fn func(context.Context))
	Clock() Clock
	Capabilities() Capabilities
	copyClipboard(text string, primary bool)
	requestClipboardRead(primary bool)
	readClipboard(primary bool) (string, bool)
	subscribeClipboard(fn func(text string, primary bool)) Cleanup
	SetTheme(th Theme)
	Theme() Theme
	PrintAbove(nodes ...Node)
	Suspend() error
	Exec(cmd *exec.Cmd) error
	quit()
	appHandle() AppHandle
	overlays() *overlayState
}

type inputLifecycleServices interface {
	subscribeKeyUp(fn func(*KeyEvent)) Cleanup
	subscribePaste(fn func(*PasteEvent)) Cleanup
	subscribeActivity(fn func()) Cleanup
	LastInputAt() time.Time
}

type attentionServices interface {
	Bell()
	Notify(n Notification)
}

type screenProvider interface {
	Screen() *Buffer
}

func (c *Ctx) services() runtimeServices {
	if c == nil || c.reconciler == nil {
		return nil
	}
	return c.reconciler.Services
}

func (c *Ctx) overlays() *overlayState {
	if s := c.services(); s != nil {
		return s.overlays()
	}
	return nil
}

func (c *Ctx) clock() Clock {
	if s := c.services(); s != nil {
		return s.Clock()
	}
	return nil
}

func spawnTask(ctx context.Context, services runtimeServices, run func(context.Context)) {
	if services != nil {
		services.spawnWorker(ctx, run)
	} else {
		go run(ctx)
	}
}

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

func useStateQueue[T any](c *Ctx, initial T, lazy func() T, reducer any, makeDispatch func(*updateQueue) any) (T, any) {
	hk, mounted := c.nextHook()
	if mounted {
		if lazy != nil {
			initial = lazy()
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

func useState[T any](c *Ctx, initial T, lazy func() T) (T, func(T)) {
	val, fn := useStateQueue(c, initial, lazy, nil, func(q *updateQueue) any {
		return func(next T) {
			q.dispatch(func(any) any { return next })
		}
	})
	return val, fn.(func(T))
}

func useUpdater[T any](c *Ctx, initial T, lazy func() T) (T, func(func(T) T)) {
	val, fn := useStateQueue(c, initial, lazy, nil, func(q *updateQueue) any {
		return func(updater func(T) T) {
			q.dispatch(func(prev any) any {
				return updater(stateAs[T](prev))
			})
		}
	})
	return val, fn.(func(func(T) T))
}

func stateAs[T any](v any) T {
	if v == nil {
		var zero T
		return zero
	}
	return v.(T)
}

func useReducer[S, A any](c *Ctx, reducer func(S, A) S, initial S, lazy func() S) (S, func(A)) {
	val, fn := useStateQueue(c, initial, lazy, reducer, func(q *updateQueue) any {
		return func(action A) {
			q.dispatch(func(prev any) any {
				q.mu.Lock()
				r, _ := q.reducer.(func(S, A) S)
				q.mu.Unlock()
				return r(stateAs[S](prev), action)
			})
		}
	})
	return val, fn.(func(A))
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

func useRuntimeState[T any](c *Ctx, fallback T, read func(runtimeServices) T, sub func(runtimeServices, func(T)) Cleanup) T {
	services := c.services()
	initial := fallback
	if services != nil {
		initial = read(services)
	}
	val, setVal := UseState(c, initial)
	UseLayoutEffect(c, func() Cleanup {
		if services == nil {
			return nil
		}
		unsub := sub(services, setVal)
		setVal(read(services))
		return unsub
	}, OnMount)
	return val
}

func useLiveBool(c *Ctx, rendered bool, read func() bool) (report func(now bool)) {
	_, bump := UseUpdater(c, uint64(0))
	ref := UseRef(c, (*liveBool)(nil))
	lb := ref.Current
	if lb == nil {
		lb = &liveBool{}
		lb.report = func(now bool) {
			if lb.shown.Swap(now) != now {
				bump(incrementCounter)
			}
		}
		ref.Current = lb
	}
	UseLayoutEffect(c, func() Cleanup {
		lb.shown.Store(rendered)
		lb.report(read())
		return nil
	})
	return lb.report
}

type liveBool struct {
	shown  atomic.Bool
	report func(bool)
}

func incrementCounter(n uint64) uint64 { return n + 1 }

func useServiceLayoutSub(c *Ctx, sub func(runtimeServices) Cleanup) {
	services := c.services()
	UseLayoutEffect(c, func() Cleanup {
		if services == nil {
			return nil
		}
		return sub(services)
	}, OnMount)
}

var noopAppHandle = AppHandle{
	Quit:         func() {},
	Suspend:      func() error { return nil },
	Exec:         func(*exec.Cmd) error { return nil },
	PrintAbove:   func(...Node) {},
	SetTheme:     func(Theme) {},
	Theme:        DefaultDarkTheme,
	Capabilities: func() Capabilities { return Capabilities{} },
	MoveFocus:    func(FocusDirection) bool { return false },
	SetFocus:     func(string) {},
	Blur:         func() {},
	Clock:        func() Clock { return nil },
	Bell:         func() {},
	Notify:       func(Notification) {},
}

func newAppHandle(s runtimeServices) AppHandle {
	bell := func() {}
	notify := func(Notification) {}
	if att, ok := s.(attentionServices); ok {
		bell = att.Bell
		notify = att.Notify
	}
	return AppHandle{
		Quit:       s.quit,
		Suspend:    s.Suspend,
		Exec:       s.Exec,
		PrintAbove: s.PrintAbove,
		SetTheme:   s.SetTheme,
		Theme: func() Theme {
			if th := s.Theme(); th.initialized {
				return th
			}
			return DefaultDarkTheme()
		},
		Capabilities: s.Capabilities,
		MoveFocus:    s.MoveFocus,
		SetFocus:     s.SetFocus,
		Blur:         s.Blur,
		Clock:        s.Clock,
		Bell:         bell,
		Notify:       notify,
	}
}

func useClockTimer(c *Ctx, d time.Duration, allowZero bool, fn func(), schedule func(Clock, time.Duration, func()) Cleanup) {
	onFire := UseEffectEvent(c, fn)
	clk := c.clock()
	rec, owner := c.reconciler, c.workInProgress
	UseEffect(c, func() Cleanup {
		if clk == nil || d < 0 || (!allowZero && d == 0) {
			return nil
		}
		// A panicking tick reaches the nearest ErrorBoundary like an effect panic.
		return schedule(clk, d, func() { rec.callGuarded(owner, onFire) })
	}, d)
}

type actionState[S, P any] struct {
	mu       sync.Mutex
	latest   S
	amu      sync.Mutex
	action   func(context.Context, S, P) S
	dispatch func(P)
}

func (as *actionState[S, P]) setAction(fn func(context.Context, S, P) S) {
	as.amu.Lock()
	as.action = fn
	as.amu.Unlock()
}

func (as *actionState[S, P]) currentAction() func(context.Context, S, P) S {
	as.amu.Lock()
	defer as.amu.Unlock()
	return as.action
}

type optimisticState[T, A any] struct {
	base   T
	items  []A
	owners []*asyncAction
}

type optimisticHolder[T, A any] struct {
	mu     sync.Mutex
	latest T
	setSt  func(func(optimisticState[T, A]) optimisticState[T, A])
	rec    *reconciler
}

func newOptimisticHolder[T, A any](rec *reconciler, passthrough T, setSt func(func(optimisticState[T, A]) optimisticState[T, A])) *optimisticHolder[T, A] {
	return &optimisticHolder[T, A]{latest: passthrough, setSt: setSt, rec: rec}
}

// revert drops the optimistic items that act added (nil: those added outside
// any async action).
func (h *optimisticHolder[T, A]) revert(act *asyncAction) {
	h.setSt(func(s optimisticState[T, A]) optimisticState[T, A] {
		out := optimisticState[T, A]{base: s.base}
		for i, a := range s.items {
			if s.owners[i] != act {
				out.items = append(out.items, a)
				out.owners = append(out.owners, s.owners[i])
			}
		}
		return out
	})
}

func (h *optimisticHolder[T, A]) setLatest(v T) {
	h.mu.Lock()
	h.latest = v
	h.mu.Unlock()
}

func (h *optimisticHolder[T, A]) getLatest() T {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.latest
}

func (h *optimisticHolder[T, A]) add(a A) {
	act := h.rec.currentAsyncAction()
	inTransition := act == nil && h.rec.inTransition()
	h.rec.RunWithUrgentLane(func() {
		h.setSt(func(s optimisticState[T, A]) optimisticState[T, A] {
			if latest := h.getLatest(); len(s.items) == 0 || !valuesEqual(s.base, latest) {
				s = optimisticState[T, A]{base: latest}
			}
			s.items = append(slices.Clone(s.items), a)
			s.owners = append(slices.Clone(s.owners), act)
			return s
		})
	})
	switch {
	case act != nil:
		// Settle with the async action that made the update.
		h.rec.onAsyncEnd(act, h, func() { h.revert(act) })
	case inTransition:
		h.revert(nil)
	default:
		// Nothing encloses the update, so it settles on the next transition.
		h.rec.StartTransition(func() { h.revert(nil) })
	}
}

// Keep the callable stable across renders. Publish the new implementation at
// commit so interrupted renders cannot leak into input or timer callbacks.
func useEventWrapper[F any](c *Ctx, fn F, wrap func(*atomic.Pointer[F]) F) F {
	latest := UseMemo(c, func() *atomic.Pointer[F] { return new(atomic.Pointer[F]) }, OnMount)
	stable := UseMemo(c, func() F {
		latest.Store(&fn)
		return wrap(latest)
	}, OnMount)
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
	services := c.services()
	s.mu.Lock()
	value, revision := s.value, s.revision
	s.mu.Unlock()

	UseLayoutEffect(c, func() Cleanup {
		if !enabled {
			return nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		spawnTask(ctx, services, func(ctx context.Context) {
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
