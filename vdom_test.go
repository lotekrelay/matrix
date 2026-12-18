package matrix_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestVDOMKeyedReconciliationAndMemoBailout(t *testing.T) {
	var memoRenders atomic.Int32
	type itemProps struct {
		Label string
	}
	expensiveChild := matrix.Memo(func(_ *matrix.Ctx, p itemProps) matrix.Node {
		memoRenders.Add(1)
		return matrix.Text("Memo:" + p.Label)
	})

	type rowProps struct {
		ID string
	}
	statefulRow := matrix.Component(func(c *matrix.Ctx, p rowProps) matrix.Node {
		clicks, setClicks := matrix.UseState(c, 0)
		return matrix.Box(matrix.Props{
			Style: matrix.NewStyle().H(1),
			OnClick: func(*matrix.MouseEvent) {
				setClicks(clicks + 1)
			},
		}, matrix.Textf("%s=%d", p.ID, clicks))
	})

	type appProps struct {
		Order []string
		Tag   string
	}
	app := matrix.Component(func(_ *matrix.Ctx, p appProps) matrix.Node {
		rows := make([]matrix.Node, 0, len(p.Order)+1)
		for _, id := range p.Order {
			rows = append(rows, statefulRow(rowProps{ID: id}).Key(id))
		}
		rows = append(rows, expensiveChild(itemProps{Label: p.Tag}))
		return matrix.Col(matrix.Props{}, rows...)
	})

	h := matrixtest.Render(t, app(appProps{Order: []string{"alpha", "beta", "gamma"}, Tag: "stable"}))
	h.ExpectText("alpha=0")
	h.ExpectText("beta=0")
	h.ExpectText("Memo:stable")
	if got := memoRenders.Load(); got != 1 {
		t.Fatalf("expected 1 initial Memo render, got %d", got)
	}

	// Click row "beta" at y=1 -> increments beta's state to 1.
	h.Click(2, 1)
	h.ExpectText("beta=1")

	// Reorder keyed items: state must travel with key "beta", and Memo child must O(1) bail out!
	h.ReRender(app(appProps{Order: []string{"gamma", "beta", "alpha"}, Tag: "stable"}))
	h.ExpectText("gamma=0")
	h.ExpectText("beta=1")
	h.ExpectText("alpha=0")
	if got := memoRenders.Load(); got != 1 {
		t.Fatalf("expected Memo subtree O(1) bailout (1 render), got %d", got)
	}

	// Changing Memo props triggers re-render.
	h.ReRender(app(appProps{Order: []string{"gamma", "beta", "alpha"}, Tag: "updated"}))
	h.ExpectText("Memo:updated")
	if got := memoRenders.Load(); got != 2 {
		t.Fatalf("expected 2 Memo renders after prop change, got %d", got)
	}
}

func TestHooksLifecycleEffectsStoreAndSpring(t *testing.T) {
	var order []string
	store := matrix.NewStore(10)

	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		val := matrix.UseStore(c, store)
		reduced, dispatch := matrix.UseReducer(c, func(s int, d int) int { return s + d }, 1)
		anim := matrix.UseSpring(c, float64(val), matrix.SpringSnappy)

		matrix.UseInsertionEffect(c, func() matrix.Cleanup {
			order = append(order, "insertion")
			return func() { order = append(order, "cleanup-insertion") }
		}, val)
		matrix.UseLayoutEffect(c, func() matrix.Cleanup {
			order = append(order, "layout")
			return func() { order = append(order, "cleanup-layout") }
		}, val)
		matrix.UseEffect(c, func() matrix.Cleanup {
			order = append(order, "passive")
			return func() { order = append(order, "cleanup-passive") }
		}, val)

		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			if ev.Matches("+") {
				dispatch(4)
			}
		})

		return matrix.Textf("store=%d reduced=%d spring=%.0f", val, reduced, anim)
	})

	h := matrixtest.Render(t, app())

	h.ExpectText("store=10 reduced=1 spring=10")
	if len(order) != 3 || order[0] != "insertion" || order[1] != "layout" || order[2] != "passive" {
		t.Fatalf("unexpected effect order: %v", order)
	}

	h.Press("+")
	h.ExpectText("store=10 reduced=5")

	store.Set(40)
	h.Flush()
	h.ExpectText("store=40")

	// Drive spring animation frames via Root.FlushSync / UseFrame progression.
	sp := matrix.NewSpring(0, matrix.SpringSnappy)
	sp.Target = 100
	for range 120 {
		if _, rest := sp.Step(16 * time.Millisecond); rest {
			break
		}
	}
	if !sp.AtRest() || sp.Value != 100 {
		t.Fatalf("expected spring to settle at 100, got %v (rest=%v)", sp.Value, sp.AtRest())
	}
}

func TestResourceRead(t *testing.T) {
	ch := make(chan string)
	res := matrix.NewResource(context.Background(), func(context.Context) (string, error) {
		return <-ch, nil
	})

	if val, ready, err := res.Read(); ready || err != nil || val != "" {
		t.Fatalf("pending Read() = (%q, %v, %v), want (\"\", false, nil)", val, ready, err)
	}

	ch <- "ok"
	deadline := time.Now().Add(time.Second)
	for {
		val, ready, err := res.Read()
		if ready {
			if err != nil || val != "ok" {
				t.Fatalf("resolved Read() = (%q, %v, %v), want (\"ok\", true, nil)", val, ready, err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for Resource.Read to report ready")
		}
		time.Sleep(time.Millisecond)
	}

	wantErr := errors.New("load failed")
	failRes := matrix.NewResource(context.Background(), func(context.Context) (int, error) {
		return 0, wantErr
	})
	deadline = time.Now().Add(time.Second)
	for {
		val, ready, err := failRes.Read()
		if ready {
			if !errors.Is(err, wantErr) || val != 0 {
				t.Fatalf("failed Read() = (%d, %v, %v), want (0, true, %v)", val, ready, err, wantErr)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for failed Resource.Read to report ready")
		}
		time.Sleep(time.Millisecond)
	}

	nilRes := matrix.NewResource[string](context.Background(), nil)
	if val, ready, err := nilRes.Read(); !ready || err == nil || val != "" {
		t.Fatalf("nil-loader Read() = (%q, %v, %v), want (\"\", true, non-nil error)", val, ready, err)
	}
}

func TestSuspenseActivityErrorBoundaryAndStrictMode(t *testing.T) {
	readyCh := make(chan string, 1)
	res := matrix.NewResource(context.Background(), func(context.Context) (string, error) {
		return <-readyCh, nil
	})
	asyncView := matrix.View(func(c *matrix.Ctx) matrix.Node {
		msg := matrix.Use(c, res)
		return matrix.Text("Loaded:" + msg)
	})

	h := matrixtest.Render(t, matrix.Suspense(matrix.Text("Waiting..."), asyncView()))
	h.ExpectText("Waiting...")

	readyCh <- "MatrixReady"
	h.WaitFor(func() bool { return h.Contains("Loaded:MatrixReady") }, time.Second)

	// Activity offscreen preservation: hidden component preserves its hook state while hidden.
	counter := matrix.View(func(c *matrix.Ctx) matrix.Node {
		n, setN := matrix.UseState(c, 0)
		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			if ev.Matches("space") {
				setN(n + 1)
			}
		})
		return matrix.Textf("Count=%d", n)
	})
	toggleApp := matrix.Component(func(_ *matrix.Ctx, show bool) matrix.Node {
		return matrix.Col(matrix.Props{},
			matrix.Text("Header"),
			matrix.Activity(show, counter()),
		)
	})

	h2 := matrixtest.Render(t, toggleApp(true))
	h2.Press("space")
	h2.ExpectText("Count=1")

	h2.ReRender(toggleApp(false))
	if h2.Contains("Count=1") {
		t.Fatalf("expected hidden Activity content to not paint while hidden")
	}
	h2.ReRender(toggleApp(true))
	h2.ExpectText("Count=1")

	// ErrorBoundary catches render panics and recovers when reset() is called.
	shouldFail := true
	var doReset func()
	boom := matrix.View(func(*matrix.Ctx) matrix.Node {
		if shouldFail {
			panic(errors.New("kaboom"))
		}
		return matrix.Text("Healthy")
	})
	boundary := matrix.ErrorBoundary(func(err error, _ string, reset func()) matrix.Node {
		doReset = reset
		return matrix.Text("Caught:" + err.Error())
	}, boom())
	h3 := matrixtest.Render(t, matrix.StrictMode(boundary))
	h3.ExpectText("Caught:kaboom")
	shouldFail = false
	if doReset == nil {
		t.Fatalf("expected ErrorBoundary reset callback")
	}
	h3.Root().FlushSync(doReset)
	h3.ExpectText("Healthy")
}

func TestPixelsDeclarativeMemoizationAndTransitions(t *testing.T) {
	var draws atomic.Int32
	pixelView := matrix.Component(func(c *matrix.Ctx, frame int) matrix.Node {
		deferred := matrix.UseDeferredValue(c, frame)
		state, dispatch, pending := matrix.UseActionState(c, func(_ context.Context, prev int, add int) int {
			return prev + add
		}, 0)
		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			if ev.Matches("a") {
				dispatch(7)
			}
		})
		return matrix.Col(matrix.Props{},
			matrix.Textf("frame=%d deferred=%d act=%d pend=%v", frame, deferred, state, pending),
			matrix.Pixels(frame, matrix.Props{Style: matrix.NewStyle().W(6).H(2)}, func(fb *matrix.Framebuffer, d int) {
				draws.Add(1)
				fb.Clear(matrix.RGB(uint8(d*10), 80, 160))
			}),
		)
	})

	h := matrixtest.Render(t, pixelView(1))
	h.ExpectText("frame=1")
	firstDraws := draws.Load()
	if firstDraws != 1 {
		t.Fatalf("expected 1 initial Pixels draw, got %d", firstDraws)
	}

	// Re-rendering with identical data D=1 must NOT re-rasterize Pixels!
	h.ReRender(pixelView(1))
	if got := draws.Load(); got != 1 {
		t.Fatalf("expected Pixels draw to memoize when data is unchanged, got %d", got)
	}

	// Changing data D=2 re-rasterizes cleanly.
	h.ReRender(pixelView(2))
	if got := draws.Load(); got != 2 {
		t.Fatalf("expected Pixels draw on data change, got %d", got)
	}

	h.Press("a")
	h.WaitFor(func() bool { return h.Contains("act=7") }, time.Second)
}

func TestStoreUpdatePanicUnlocksAndSurvivesErrorBoundary(t *testing.T) {
	store := matrix.NewStore(7)
	if got := store.Update(nil); got != 7 {
		t.Fatalf("expected Store.Update(nil) to return current value 7, got %d", got)
	}
	if got := store.Get(); got != 7 {
		t.Fatalf("expected Store.Get() after Update(nil) to return 7, got %d", got)
	}

	consumer := matrix.View(func(c *matrix.Ctx) matrix.Node {
		val := matrix.UseStore(c, store)
		matrix.UseEffect(c, func() matrix.Cleanup {
			store.Update(func(int) int {
				panic("boom")
			})
			return nil
		}, matrix.OnMount)
		return matrix.Textf("Store=%d", val)
	})

	boundary := matrix.ErrorBoundary(func(err error, _ string, _ func()) matrix.Node {
		return matrix.Text("Caught:" + err.Error())
	}, consumer())

	h := matrixtest.Render(t, boundary)
	h.Flush()
	h.ExpectText("Caught:boom")

	if got := store.Get(); got != 7 {
		t.Fatalf("expected Store.Get() to retain 7 after panicked Update, got %d", got)
	}
	store.Set(42)
	if got := store.Get(); got != 42 {
		t.Fatalf("expected Store.Get() to return 42 after Set(42), got %d", got)
	}
}

func TestErrorBoundaryCatchesUnmountCleanupAndRefDetachPanics(t *testing.T) {
	t.Run("UseEffectCleanup", func(t *testing.T) {
		child := matrix.View(func(c *matrix.Ctx) matrix.Node {
			matrix.UseEffect(c, func() matrix.Cleanup {
				return func() { panic("effect-cleanup-boom") }
			}, matrix.OnMount)
			return matrix.Text("EffectChild")
		})
		render := func(show bool) matrix.Node {
			var body matrix.Node = matrix.Text("Unmounted")
			if show {
				body = child()
			}
			return matrix.ErrorBoundary(func(err error, _ string, _ func()) matrix.Node {
				return matrix.Text("Caught:" + err.Error())
			}, body)
		}

		h := matrixtest.Render(t, render(true))
		h.ExpectText("EffectChild")
		h.ReRender(render(false))
		h.Flush()
		h.ExpectText("Caught:effect-cleanup-boom")
	})

	t.Run("UseLayoutEffectCleanup", func(t *testing.T) {
		child := matrix.View(func(c *matrix.Ctx) matrix.Node {
			matrix.UseLayoutEffect(c, func() matrix.Cleanup {
				return func() { panic("layout-cleanup-boom") }
			}, matrix.OnMount)
			return matrix.Text("LayoutChild")
		})
		render := func(show bool) matrix.Node {
			var body matrix.Node = matrix.Text("Unmounted")
			if show {
				body = child()
			}
			return matrix.ErrorBoundary(func(err error, _ string, _ func()) matrix.Node {
				return matrix.Text("Caught:" + err.Error())
			}, body)
		}

		h := matrixtest.Render(t, render(true))
		h.ExpectText("LayoutChild")
		h.ReRender(render(false))
		h.Flush()
		h.ExpectText("Caught:layout-cleanup-boom")
	})

	t.Run("RefDetachCleanup", func(t *testing.T) {
		child := matrix.View(func(*matrix.Ctx) matrix.Node {
			return matrix.Box(matrix.Props{
				Ref: func(*matrix.HostNode) matrix.Cleanup {
					return func() { panic("ref-detach-boom") }
				},
			}, matrix.Text("RefChild"))
		})
		render := func(show bool) matrix.Node {
			var body matrix.Node = matrix.Text("Unmounted")
			if show {
				body = child()
			}
			return matrix.ErrorBoundary(func(err error, _ string, _ func()) matrix.Node {
				return matrix.Text("Caught:" + err.Error())
			}, body)
		}

		h := matrixtest.Render(t, render(true))
		h.ExpectText("RefChild")
		h.ReRender(render(false))
		h.Flush()
		h.ExpectText("Caught:ref-detach-boom")
	})
}

func TestErrorBoundaryUsesLatestOnErrorForLongLivedInterval(t *testing.T) {
	var shouldPanic atomic.Bool
	childWithInterval := matrix.View(func(c *matrix.Ctx) matrix.Node {
		matrix.UseInterval(c, 50*time.Millisecond, func() {
			if shouldPanic.Load() {
				panic("interval-boom")
			}
		})
		return matrix.Text("IntervalRunning")
	})

	fb := func(err error, _ string, _ func()) matrix.Node {
		return matrix.Text("IntervalCaught:" + err.Error())
	}

	h := matrixtest.Render(t, matrix.ErrorBoundaryWith(fb, nil, childWithInterval()))
	h.ExpectText("IntervalRunning")

	var gotErr error
	var onErrCalls atomic.Int32
	onErr2 := func(err error, _ string) {
		onErrCalls.Add(1)
		gotErr = err
	}

	h.ReRender(matrix.ErrorBoundaryWith(fb, onErr2, childWithInterval()))
	h.ExpectText("IntervalRunning")

	shouldPanic.Store(true)
	h.Advance(60 * time.Millisecond)

	h.ExpectText("IntervalCaught:interval-boom")
	if got := onErrCalls.Load(); got != 1 {
		t.Fatalf("expected updated onError callback to be called once, got %d", got)
	}
	if gotErr == nil || gotErr.Error() != "interval-boom" {
		t.Fatalf("expected onError to receive interval-boom, got %v", gotErr)
	}
}

func TestHiddenActivityPreRenderDoesNotCollapseVisibleSuspense(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	readyCh := make(chan string, 1)
	pendingRes := matrix.NewResource(ctx, func(ctx context.Context) (string, error) {
		select {
		case v := <-readyCh:
			return v, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	var asyncResolvedRenders atomic.Int32
	asyncChild := matrix.View(func(c *matrix.Ctx) matrix.Node {
		msg := matrix.Use(c, pendingRes)
		asyncResolvedRenders.Add(1)
		return matrix.Text("Async:" + msg)
	})

	renderTree := func(showAsync bool) matrix.Node {
		return matrix.Suspense(
			matrix.Text("Loading"),
			matrix.Col(matrix.Props{},
				matrix.Text("Visible"),
				matrix.Activity(showAsync, asyncChild()),
			),
		)
	}

	h := matrixtest.Render(t, renderTree(false))
	h.Flush()
	h.ExpectText("Visible")
	if h.Contains("Loading") {
		t.Fatalf("hidden Activity pre-render collapsed visible ancestor Suspense into fallback:\n%s", h.PlainText())
	}

	// Resolving pendingRes resumes offscreenLane pre-rendering without disturbing visible UI.
	readyCh <- "Done"
	h.WaitFor(func() bool { return asyncResolvedRenders.Load() == 1 }, time.Second)
	h.ExpectText("Visible")
	if h.Contains("Loading") {
		t.Fatalf("unexpected Suspense fallback after hidden resource resolved:\n%s", h.PlainText())
	}
	h.ReRender(renderTree(true))
	h.ExpectText("Visible")
	h.ExpectText("Async:Done")
	if h.Contains("Loading") {
		t.Fatalf("expected pre-rendered Activity to reveal without Suspense fallback:\n%s", h.PlainText())
	}

	// Nested Activity(false) inside an outer Activity transitioning false -> true
	// must defer off the urgent syncLane pass until offscreenLane runs.
	var innerRenders atomic.Int32
	var innerAtSyncCommit atomic.Int32
	innerCounter := matrix.View(func(_ *matrix.Ctx) matrix.Node {
		innerRenders.Add(1)
		return matrix.Text("InnerHidden")
	})
	nestedApp := matrix.Component(func(c *matrix.Ctx, outerVis bool) matrix.Node {
		matrix.UseLayoutEffect(c, func() matrix.Cleanup {
			if outerVis {
				innerAtSyncCommit.Store(innerRenders.Load())
			}
			return nil
		}, outerVis)
		return matrix.Activity(outerVis,
			matrix.Col(matrix.Props{},
				matrix.Text("OuterVisible"),
				matrix.Activity(false, innerCounter()),
			),
		)
	})

	h2 := matrixtest.Render(t, nestedApp(false))
	if got := innerRenders.Load(); got != 1 {
		t.Fatalf("expected 1 initial offscreen pre-render of nested Activity(false), got %d", got)
	}

	h2.ReRender(nestedApp(true))
	h2.ExpectText("OuterVisible")
	if h2.Contains("InnerHidden") {
		t.Fatalf("expected nested Activity(false) content to remain hidden:\n%s", h2.PlainText())
	}
	if got := innerAtSyncCommit.Load(); got != 1 {
		t.Fatalf("expected nested Activity(false) to defer off syncLane pass (want 1 render at sync commit, got %d)", got)
	}
	if got := innerRenders.Load(); got != 2 {
		t.Fatalf("expected deferred offscreenLane pass to render nested Activity(false) (want 2 total renders, got %d)", got)
	}
}

func TestMemoCustomComparatorNilInterfaceProp(t *testing.T) {
	type cmpCall struct {
		prev error
		next error
	}
	var renders atomic.Int32
	var calls []cmpCall

	memoErr := matrix.Memo(
		func(_ *matrix.Ctx, err error) matrix.Node {
			renders.Add(1)
			if err == nil {
				return matrix.Text("Err:none")
			}
			return matrix.Text("Err:" + err.Error())
		},
		func(prev, next error) bool {
			calls = append(calls, cmpCall{prev: prev, next: next})
			if prev == nil && next == nil {
				return true
			}
			if prev == nil || next == nil {
				return false
			}
			return prev.Error() == next.Error()
		},
	)

	h := matrixtest.Render(t, memoErr(nil))
	h.ExpectText("Err:none")
	if got := renders.Load(); got != 1 {
		t.Fatalf("expected 1 initial render, got %d", got)
	}
	if len(calls) != 0 {
		t.Fatalf("expected 0 comparator calls on mount, got %d", len(calls))
	}

	// Re-render twice with nil: comparator must run with (nil, nil) and bail out both times.
	h.ReRender(memoErr(nil))
	h.ReRender(memoErr(nil))
	h.ExpectText("Err:none")
	if got := renders.Load(); got != 1 {
		t.Fatalf("expected Memo bailout to keep render count at 1, got %d", got)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 comparator calls for two nil re-renders, got %d", len(calls))
	}
	for i, c := range calls {
		if c.prev != nil || c.next != nil {
			t.Fatalf("call %d: expected (nil, nil), got (%v, %v)", i, c.prev, c.next)
		}
	}

	// Re-render with a non-nil error: must update.
	boom := errors.New("boom")
	h.ReRender(memoErr(boom))
	h.ExpectText("Err:boom")
	if got := renders.Load(); got != 2 {
		t.Fatalf("expected 2 renders after non-nil error prop, got %d", got)
	}
	if last := calls[len(calls)-1]; last.prev != nil || last.next != boom {
		t.Fatalf("expected comparator call (nil, boom), got (%v, %v)", last.prev, last.next)
	}

	// Re-render with an equal error value: custom comparator bails out.
	h.ReRender(memoErr(errors.New("boom")))
	h.ExpectText("Err:boom")
	if got := renders.Load(); got != 2 {
		t.Fatalf("expected custom comparator bailout on equivalent error, got %d", got)
	}

	// Re-render back to nil: must update.
	h.ReRender(memoErr(nil))
	h.ExpectText("Err:none")
	if got := renders.Load(); got != 3 {
		t.Fatalf("expected 3 renders after returning to nil error prop, got %d", got)
	}
	if last := calls[len(calls)-1]; last.prev == nil || last.prev.Error() != "boom" || last.next != nil {
		t.Fatalf("expected comparator call (boom, nil), got (%v, %v)", last.prev, last.next)
	}

	// Re-render once more with nil: bails out again.
	h.ReRender(memoErr(nil))
	h.ExpectText("Err:none")
	if got := renders.Load(); got != 3 {
		t.Fatalf("expected bailout after returning to nil, got %d", got)
	}
}

func TestUseStoreSelectNilToNonNilSelectorTransition(t *testing.T) {
	type appState struct {
		Count int
		Other string
	}
	store := matrix.NewStore(appState{Count: 1, Other: "init"})
	var renders atomic.Int32

	view := matrix.Component(func(c *matrix.Ctx, sel func(appState) int) matrix.Node {
		renders.Add(1)
		v := matrix.UseStoreSelect(c, store, sel)
		return matrix.Textf("Selected=%d", v)
	})

	// Mount with nil selector: returns zero value and stays unsubscribed.
	h := matrixtest.Render(t, view(nil))
	h.ExpectText("Selected=0")
	if got := renders.Load(); got != 1 {
		t.Fatalf("expected 1 initial render, got %d", got)
	}

	store.Set(appState{Count: 5, Other: "while-nil"})
	h.Flush()
	h.ExpectText("Selected=0")
	if got := renders.Load(); got != 1 {
		t.Fatalf("expected no re-render while selector is nil, got %d", got)
	}

	// Transition selector nil -> non-nil on the same store: subscribes and shows current value.
	selectCount := func(s appState) int { return s.Count }
	h.ReRender(view(selectCount))
	h.ExpectText("Selected=5")
	rendersAfterSub := renders.Load()

	// Updating an unselected field must not trigger a re-render.
	store.Set(appState{Count: 5, Other: "ignored"})
	h.Flush()
	h.ExpectText("Selected=5")
	if got := renders.Load(); got != rendersAfterSub {
		t.Fatalf("expected no re-render when selected slice is unchanged, got %d (was %d)", got, rendersAfterSub)
	}

	// Updating the selected field must trigger a re-render cleanly.
	store.Set(appState{Count: 42, Other: "updated"})
	h.Flush()
	h.ExpectText("Selected=42")
	if got := renders.Load(); got != rendersAfterSub+1 {
		t.Fatalf("expected 1 re-render after selected value change, got %d (was %d)", got, rendersAfterSub)
	}

	// Transition selector non-nil -> nil: returns zero value and unsubscribes.
	h.ReRender(view(nil))
	h.ExpectText("Selected=0")
	rendersAfterUnsub := renders.Load()

	store.Set(appState{Count: 99, Other: "after-nil"})
	h.Flush()
	h.ExpectText("Selected=0")
	if got := renders.Load(); got != rendersAfterUnsub {
		t.Fatalf("expected no re-render after transitioning selector back to nil, got %d (was %d)", got, rendersAfterUnsub)
	}
}
