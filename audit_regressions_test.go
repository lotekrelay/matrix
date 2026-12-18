package matrix_test

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestBoxRowLayoutSwitchPreservesChildState(t *testing.T) {
	var bump func()
	counter := m.View(func(c *m.Ctx) m.Node {
		n, setN := m.UseState(c, 0)
		bump = func() { setN(n + 1) }
		return m.Text(fmt.Sprintf("count=%d", n))
	})
	render := func(asRow bool) m.Node {
		if asRow {
			return m.Row(m.Props{}, counter())
		}
		return m.Box(m.Props{}, counter())
	}

	h := matrixtest.Render(t, render(false))
	h.ExpectText("count=0")
	h.Root().FlushSync(bump)
	h.ExpectText("count=1")

	h.ReRender(render(true))
	h.ExpectText("count=1")
	h.ReRender(render(false))
	h.ExpectText("count=1")
}

func TestFramebufferEncodePNGStraightAlpha(t *testing.T) {
	fb := m.NewFramebuffer(2, 1)
	fb.SetRGBA(0, 0, 200, 100, 50, 128)
	fb.SetRGBA(1, 0, 255, 255, 255, 255)

	var buf bytes.Buffer
	if err := fb.EncodePNG(&buf); err != nil {
		t.Fatalf("EncodePNG failed: %v", err)
	}
	img, err := png.Decode(&buf)
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	// Go's image/png decodes NRGBA pixel (200, 100, 50, 128) cleanly when
	// EncodePNG writes *image.NRGBA. If EncodePNG mistakenly wrapped straight
	// alpha as *image.RGBA, png.Encoder would corrupt RGB channels where C > A.
	nrgba := m.FramebufferFromImage(img)
	gotR, gotG, gotB, gotA := nrgba.Pix[0], nrgba.Pix[1], nrgba.Pix[2], nrgba.Pix[3]
	if gotR != 200 || gotG != 100 || gotB != 50 || gotA != 128 {
		t.Fatalf("expected straight RGBA (200,100,50,128), got (%d,%d,%d,%d)", gotR, gotG, gotB, gotA)
	}
}

func TestUseSpringStrictMode(t *testing.T) {
	var setTarget func(float64)
	var lastVal float64
	app := m.View(func(c *m.Ctx) m.Node {
		target, set := m.UseState(c, 0.0)
		setTarget = set
		val := m.UseSpring(c, target, m.SpringSnappy)
		lastVal = val
		return m.Text(fmt.Sprintf("v=%.1f", val))
	})

	h := matrixtest.Render(t, m.StrictMode(app()))
	h.ExpectText("v=0.0")
	h.Root().FlushSync(func() { setTarget(10.0) })
	for range 40 {
		h.Advance(16 * time.Millisecond)
	}
	if lastVal < 9.5 || lastVal > 10.5 {
		t.Fatalf("expected UseSpring under StrictMode to settle near 10.0, got %.3f", lastVal)
	}
}

func TestUseStoreNilToNonNilTransition(t *testing.T) {
	store := m.NewStore(42)
	app := m.Component(func(c *m.Ctx, s *m.Store[int]) m.Node {
		v := m.UseStore(c, s)
		return m.Text(fmt.Sprintf("val=%d", v))
	})

	h := matrixtest.Render(t, app(nil))
	h.ExpectText("val=0")
	h.ReRender(app(store))
	h.ExpectText("val=42")
	store.Set(99)
	h.Flush()
	h.ExpectText("val=99")
	h.ReRender(app(nil))
	h.ExpectText("val=0")
}

func TestUseThemeControlsFallbackRespectsThemeContext(t *testing.T) {
	light := m.DefaultLightTheme()
	var gotMode m.ThemeMode
	reader := m.View(func(c *m.Ctx) m.Node {
		tc := m.UseThemeControls(c)
		gotMode = tc.Mode
		return m.Text(tc.Mode.String())
	})

	h := matrixtest.Render(t, m.ThemeContext.Provider(light, reader()))
	h.ExpectText("light")
	if gotMode != m.ModeLight {
		t.Fatalf("expected UseThemeControls fallback to read ThemeContext light mode, got %v", gotMode)
	}
}

func TestSelectClickInsideDoesNotDismissBackdrop(t *testing.T) {
	val := "a"
	h := matrixtest.Render(t, m.Select(m.SelectProps[string]{
		ID:        "sel",
		AutoFocus: true,
		Value:     &val,
		Options: []m.Choice[string]{
			{Label: "Alpha", Value: "a"},
			{Label: "DisabledOpt", Value: "b", Disabled: true},
			{Label: "Gamma", Value: "c"},
		},
		OnChange: func(v string) { val = v },
	}), matrixtest.WithSize(40, 12))

	h.Press("enter")
	h.ExpectText("DisabledOpt")

	// Clicking a disabled option inside the menu must not bubble to the backdrop and dismiss the menu.
	x, y := locate(t, h, "DisabledOpt")
	h.Click(x, y)
	h.ExpectText("DisabledOpt")
	if val != "a" {
		t.Fatalf("disabled option should not change value, got %q", val)
	}
}

func TestStyleRadiusAutoAndShrinkMerge(t *testing.T) {
	// Explicit RadiusMD must override RadiusLG via Style.Merge, while zero RadiusAuto does not.
	base := m.NewStyle().Rounded(m.RadiusLG).Fixed()
	keepRadius := base.Merge(m.NewStyle().Bold())
	if keepRadius.SurfaceRadius != m.RadiusLG {
		t.Fatalf("RadiusAuto should not overwrite RadiusLG, got %v", keepRadius.SurfaceRadius)
	}
	overrideMD := base.Merge(m.NewStyle().Rounded(m.RadiusMD))
	if overrideMD.SurfaceRadius != m.RadiusMD {
		t.Fatalf("explicit RadiusMD should override RadiusLG, got %v", overrideMD.SurfaceRadius)
	}

	// Merging Shrink onto a Fixed() style must clear NoShrink.
	shrinkable := base.Merge(m.NewStyle().Shrink(1))
	if shrinkable.NoShrink {
		t.Fatal("expected Style.Merge with Shrink(1) to clear NoShrink from Fixed()")
	}
	if shrinkable.FlexShrink != 1 {
		t.Fatalf("expected FlexShrink=1, got %v", shrinkable.FlexShrink)
	}
}

func TestPageDownScrollsByAncestorHeight(t *testing.T) {
	var rows []m.Node
	for i := range 30 {
		rows = append(rows, m.Text(fmt.Sprintf("row-%02d", i), m.NewStyle().H(1).Fixed()))
	}
	var scrolled m.ScrollOffset
	h := matrixtest.Render(t, m.Box(m.Props{
		Style:    m.NewStyle().W(20).H(6).Col().Scroll(),
		OnScroll: func(off m.ScrollOffset) { scrolled = off },
	},
		// Focusable 1-row child inside a 6-row scroll container.
		m.Button(m.ButtonProps{ID: "child", Label: "Top", Compact: true, AutoFocus: true}),
		m.Col(m.Props{}, rows...),
	), matrixtest.WithSize(24, 12))

	h.Press("pgdown")
	// Ancestor viewport height is 6 -> page step is max(1, 6-1) = 5, not child height 1.
	if scrolled.Y != 5 {
		t.Fatalf("expected PageDown to scroll by ancestor page height 5, got %d", scrolled.Y)
	}
}

func TestToastHandleStableAcrossToastUpdates(t *testing.T) {
	var consumerRenders atomic.Int32
	var toast m.ToastHandle
	consumer := m.Memo(func(c *m.Ctx, _ struct{}) m.Node {
		consumerRenders.Add(1)
		toast = m.UseToast(c)
		return m.Text("consumer")
	}, func(_, _ struct{}) bool { return true })

	h := matrixtest.Render(t, m.ToastProvider(m.ToastProviderProps{}, consumer(struct{}{})))
	h.ExpectText("consumer")
	if got := consumerRenders.Load(); got != 1 {
		t.Fatalf("expected 1 initial render, got %d", got)
	}

	h.Root().FlushSync(func() { toast.Info("Saved", "Changes written") })
	h.ExpectText("Saved")
	if got := consumerRenders.Load(); got != 1 {
		t.Fatalf("expected memoized UseToast consumer not to re-render on toast push, got %d renders", got)
	}
}

func TestUnifiedVectorButtonAndCommandPaletteTopGuard(t *testing.T) {
	clicked := 0
	h := matrixtest.Render(t, m.HStack(
		m.Button(m.ButtonProps{ID: "vec", VectorIcon: m.IconPlus, OnClick: func() { clicked++ }}),
		m.Button(m.ButtonProps{ID: "inline", VectorIcon: m.IconCheck, Label: "Apply", HoverRole: m.RoleSuccess}),
	).Gap(1), matrixtest.WithSize(40, 6))
	h.ExpectText("Apply")
	h.Root().SetFocus("vec")
	h.Flush()
	h.Press("enter")
	if clicked != 1 {
		t.Fatalf("expected vector Button click count 1, got %d", clicked)
	}

	// When a newer CommandPalette is open above an older one, arrow keys must only
	// move the topmost palette and leave the background palette's selection unchanged.
	var picked string
	renderPalettes := func(topOpen bool) m.Node {
		return m.Fragment(
			m.CommandPalette(m.CommandPaletteProps{
				Open: true,
				Commands: []m.CommandItem{
					m.Command("a", "First", func() { picked = "a" }),
					m.Command("b", "Second", func() { picked = "b" }),
				},
			}),
			m.CommandPalette(m.CommandPaletteProps{
				Open: topOpen,
				Commands: []m.CommandItem{
					m.Command("top1", "TopOne", func() {}),
					m.Command("top2", "TopTwo", func() {}),
				},
			}),
		)
	}
	h2 := matrixtest.Render(t, renderPalettes(true), matrixtest.WithSize(60, 20))
	h2.ExpectText("TopOne")
	h2.Press("down")
	h2.ReRender(renderPalettes(false))
	h2.ExpectText("First")
	h2.Press("enter")
	if picked != "a" {
		t.Fatalf("background CommandPalette moved selection while covered: picked %q, want %q", picked, "a")
	}
}

func TestSuspenseListTransitionDoesNotLivelock(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	readyCh := make(chan string, 1)
	res := m.NewResource(ctx, func(ctx context.Context) (string, error) {
		select {
		case v := <-readyCh:
			return v, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	pendingChild := m.View(func(c *m.Ctx) m.Node {
		return m.Text("loaded1:" + m.Use(c, res))
	})
	readyChild := m.View(func(_ *m.Ctx) m.Node {
		return m.Text("ready2")
	})

	var setTabMu sync.Mutex
	var setTab func(int)
	app := m.View(func(c *m.Ctx) m.Node {
		tab, set := m.UseState(c, 1)
		setTabMu.Lock()
		setTab = set
		setTabMu.Unlock()
		if tab == 1 {
			return m.Text("tab1")
		}
		return m.Col(m.Props{},
			m.SuspenseList(m.RevealForwards,
				m.Suspense(m.Text("fb1"), pendingChild()),
				m.Suspense(m.Text("fb2"), readyChild()),
			),
			m.Text("footer"),
		)
	})

	clk := matrixtest.NewClock(time.Time{})
	live := matrixtest.Run(t, app(),
		matrixtest.WithClock(clk),
		matrixtest.WithSize(40, 10),
		matrixtest.WithRootOptions(
			m.WithTimeSlice(4*time.Millisecond),
			m.WithoutSignals(),
		),
	)
	live.WaitText("tab1")

	setTabMu.Lock()
	switchTab := setTab
	setTabMu.Unlock()
	if switchTab == nil {
		t.Fatal("expected state setter to be initialized")
	}

	// Switch to Tab 2 via transitionLane with a positive time slice and a frozen
	// virtual clock (so transitionLane cannot rescue a livelock via 3s expiration).
	live.Root().StartTransition(func() {
		switchTab(2)
	})

	live.WaitFor(func() bool {
		screen := live.Screen().Text()
		return strings.Contains(screen, "fb1") &&
			strings.Contains(screen, "fb2") &&
			strings.Contains(screen, "footer")
	}, 2*time.Second)
	if screen := live.Screen().Text(); strings.Contains(screen, "ready2") {
		t.Fatalf("expected RevealForwards to gate ready2 while first boundary is pending:\n%s", screen)
	}

	readyCh <- "ok"
	live.WaitFor(func() bool {
		screen := live.Screen().Text()
		return strings.Contains(screen, "loaded1:ok") &&
			strings.Contains(screen, "ready2") &&
			strings.Contains(screen, "footer")
	}, 2*time.Second)
	if screen := live.Screen().Text(); strings.Contains(screen, "fb1") || strings.Contains(screen, "fb2") {
		t.Fatalf("expected Suspense fallbacks to clear once resource resolved:\n%s", screen)
	}
}

func TestPortalFocusTrapToggleUpdatesFocus(t *testing.T) {
	render := func(trapped bool) m.Node {
		return m.Col(m.Props{},
			m.Button(m.ButtonProps{ID: "outside", Label: "Out", AutoFocus: true}),
			m.PortalWith(m.PortalProps{ZIndex: 100, FocusTrap: trapped},
				m.Button(m.ButtonProps{ID: "inside", Label: "In"}),
			),
		)
	}

	h := matrixtest.Render(t, render(false))
	if got := h.Root().ActiveFocusID(); got != "outside" {
		t.Fatalf("expected initial focus on %q, got %q", "outside", got)
	}

	h.ReRender(render(true))
	if got := h.Root().ActiveFocusID(); got != "inside" {
		t.Fatalf("expected focus to move inside trapped portal %q, got %q", "inside", got)
	}

	h.ReRender(render(false))
	if got := h.Root().ActiveFocusID(); got != "outside" {
		t.Fatalf("expected focus to return to %q after untrapping portal, got %q", "outside", got)
	}
}

func TestUseEffectEventTypedNilFuncNoPanic(t *testing.T) {
	type props struct {
		onMsg  func(string)
		lookup func(int) (string, bool)
	}
	var mountMsg func(string)
	var mountLookup func(int) (string, bool)
	var mountText string
	var mountOK bool

	app := m.Component(func(c *m.Ctx, p props) m.Node {
		onMsg := m.UseEffectEvent(c, p.onMsg)
		lookup := m.UseEffectEvent(c, p.lookup)
		m.UseEffect(c, func() m.Cleanup {
			mountMsg = onMsg
			mountLookup = lookup
			onMsg("mount")
			mountText, mountOK = lookup(1)
			return nil
		}, m.OnMount)
		return m.Text("ok")
	})

	h := matrixtest.Render(t, app(props{}))
	h.ExpectText("ok")
	if mountText != "" || mountOK {
		t.Fatalf("expected zero return values on mount with typed nil func, got (%q, %v)", mountText, mountOK)
	}
	if mountMsg == nil || mountLookup == nil {
		t.Fatal("expected UseEffectEvent to return non-nil wrapper functions")
	}

	var seen string
	h.ReRender(app(props{
		onMsg: func(s string) { seen = s },
		lookup: func(n int) (string, bool) {
			return fmt.Sprintf("v=%d", n), true
		},
	}))
	mountMsg("hello")
	if seen != "hello" {
		t.Fatalf("expected non-nil UseEffectEvent handler to receive %q, got %q", "hello", seen)
	}
	if gotStr, gotOK := mountLookup(7); gotStr != "v=7" || !gotOK {
		t.Fatalf("expected (%q, true) from non-nil UseEffectEvent, got (%q, %v)", "v=7", gotStr, gotOK)
	}

	seen = ""
	h.ReRender(app(props{}))
	mountMsg("ignored")
	if seen != "" {
		t.Fatalf("expected typed nil UseEffectEvent handler to no-op, got %q", seen)
	}
	if gotStr, gotOK := mountLookup(9); gotStr != "" || gotOK {
		t.Fatalf("expected zero return values after reverting to typed nil func, got (%q, %v)", gotStr, gotOK)
	}
}
