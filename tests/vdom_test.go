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

	var profileCalls int
	h := matrixtest.Render(t, matrix.Profiler("root", func(id, phase string, _, _ time.Duration) {
		if id == "root" && (phase == "mount" || phase == "update") {
			profileCalls++
		}
	}, app()))

	h.ExpectText("store=10 reduced=1 spring=10")
	if len(order) != 3 || order[0] != "insertion" || order[1] != "layout" || order[2] != "passive" {
		t.Fatalf("unexpected effect order: %v", order)
	}
	if profileCalls == 0 {
		t.Fatalf("expected Profiler callback on mount")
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
