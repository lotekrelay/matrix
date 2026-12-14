package matrix_test

import (
	"bytes"
	"fmt"
	"image/png"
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
