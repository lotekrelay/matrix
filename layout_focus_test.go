package matrix_test

import (
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestFocusRevealsThroughNestedScrollParents(t *testing.T) {
	var outer, inner m.Ref[*m.HostNode]
	var requested []m.ScrollOffset
	st := m.NewStyle().WPct(100)
	group := m.View(func(c *m.Ctx) m.Node {
		scroll, setScroll := m.UseState(c, m.ScrollOffset{})
		return m.Col(m.Props{Style: st.H(6).Scroll().WithLayer(), Ref: &outer},
			m.Button(m.ButtonProps{ID: "start", Label: "Start", AutoFocus: true, Compact: true}),
			m.Box(m.Props{Style: st.H(12)}),
			m.Row(m.Props{
				Ref: &inner, Style: st.H(3).Scroll(), Scroll: &scroll,
				OnScroll: func(next m.ScrollOffset) {
					requested = append(requested, next)
					setScroll(next)
				},
			},
				m.Box(m.Props{Style: m.NewStyle().W(40)}),
				m.Input(m.InputProps{ID: "edit", DefaultValue: "Input", Style: m.NewStyle().W(16)}),
			),
		)
	})
	h := matrixtest.Render(t, group(), matrixtest.WithSize(24, 6))
	h.ExpectText("Start")
	h.Press("tab")
	h.ExpectText("Input")
	if len(requested) != 1 || requested[0] != (m.ScrollOffset{X: 32}) {
		t.Fatalf("inner controlled scroll requests %v", requested)
	}
	if _, top := outer.Current.ScrollOffset(); top == 0 {
		t.Fatal("outer scroll offset did not change")
	}
	h.Type("X")
	h.ExpectText("InputX")
	h.Press("shift+tab")
	h.ExpectText("Start")
	if _, top := outer.Current.ScrollOffset(); top != 0 {
		t.Fatalf("Shift+Tab left the top at %d", top)
	}
	if x, _ := inner.Current.ScrollOffset(); x != 32 {
		t.Fatalf("inner scroll changed when its parent lost focus, got %d", x)
	}
}

func TestFocusFollowsKeyboardNotManualScroll(t *testing.T) {
	view := func(bannerH int) m.Node {
		return m.Col(m.Props{Style: m.NewStyle().WPct(100).HPct(100)},
			m.Box(m.Props{Style: m.NewStyle().H(bannerH)}),
			m.Col(m.Props{Style: m.NewStyle().W(28).H(4).Scroll()},
				m.Input(m.InputProps{ID: "target", DefaultValue: "Field", AutoFocus: true}),
				m.Box(m.Props{Style: m.NewStyle().H(12)}),
			),
		)
	}
	h := matrixtest.Render(t, view(0), matrixtest.WithSize(28, 10))
	h.ExpectText("Field")
	h.Wheel(5, 2, m.MouseWheelDown)
	h.Flush()
	if h.Contains("Field") {
		t.Fatal("focus cancelled a deliberate wheel scroll")
	}
	// Shifting the scrollport itself on screen must not cancel manual scroll.
	h.ReRender(view(2))
	h.Flush()
	if h.Contains("Field") {
		t.Fatal("external sibling shift cancelled a deliberate wheel scroll")
	}
	h.Paste("123")
	h.ExpectText("Field123")
	h.Wheel(5, 4, m.MouseWheelDown)
	h.Type("X")
	h.ExpectText("Field123X")
}

func TestFocusRespectsControlledScrollOwner(t *testing.T) {
	calls := 0
	h := matrixtest.Render(t, m.Col(m.Props{
		Style: m.NewStyle().W(24).H(4).Scroll(), Scroll: &m.ScrollOffset{},
		OnScroll: func(off m.ScrollOffset) {
			calls++
			if off.Y != 9 {
				t.Fatalf("requested offset %+v", off)
			}
		},
	}, m.Box(m.Props{Style: m.NewStyle().H(12)}),
		m.Input(m.InputProps{AutoFocus: true, DefaultValue: "locked"}),
	), matrixtest.WithSize(24, 4))
	h.Flush()
	if h.Contains("locked") || calls != 1 {
		t.Fatalf("controlled owner was overridden or asked to scroll %d times", calls)
	}
}

func TestFocusRevealsCaretWhenEditorExceedsViewport(t *testing.T) {
	h := matrixtest.Render(t, m.Col(m.Props{Style: m.NewStyle().W(18).H(3).Scroll()},
		m.Box(m.Props{Style: m.NewStyle().H(7)}),
		m.Col(m.Props{ID: "edit", AutoFocus: true, Focusable: true, Style: m.NewStyle().H(10)},
			m.Box(m.Props{Style: m.NewStyle().H(8)}),
			m.Box(m.Props{Style: m.NewStyle().H(1), Cursor: m.Cursor{Active: true}}, m.Text("insertion point")),
		),
	), matrixtest.WithSize(18, 3))
	h.ExpectText("insertion point")
}

func TestFocusRevealsOnPaneResizeAndClearsStickyHeader(t *testing.T) {
	view := func(height int) m.Node {
		return m.Col(m.Props{Style: m.NewStyle().W(20).H(height).Scroll()},
			m.Box(m.Props{Style: m.NewStyle().H(1).Sticky().TopOffset(0)}, m.Text("Choices")),
			m.Button(m.ButtonProps{ID: "first", Label: "First", Compact: true}),
			m.Box(m.Props{Style: m.NewStyle().H(7)}),
			m.Button(m.ButtonProps{ID: "last", Label: "Last", Compact: true, AutoFocus: true}),
		)
	}
	h := matrixtest.Render(t, view(12), matrixtest.WithSize(40, 20))
	h.ExpectText("First")
	h.ExpectText("Last")
	h.ReRender(view(3))
	h.ExpectText("Choices")
	h.ExpectText("Last")
	h.Press("shift+tab")
	h.ExpectText("Choices")
	h.ExpectText("First")
}

func TestPointerFocusSurvivesPaneResize(t *testing.T) {
	view := func(height int) m.Node {
		return m.Col(m.Props{Style: m.NewStyle().W(22).H(height).Scroll()},
			m.Input(m.InputProps{ID: "first", DefaultValue: "A"}),
			m.Box(m.Props{Style: m.NewStyle().H(8)}),
			m.Input(m.InputProps{ID: "last", DefaultValue: "Visible"}),
		)
	}
	h := matrixtest.Render(t, view(12), matrixtest.WithSize(45, 18))
	h.Click(3, 9)
	if h.Root().ActiveFocusID() != "last" {
		t.Fatalf("pointer press did not focus last control")
	}
	h.ReRender(view(3))
	h.ExpectText("Visible")
	if h.Root().FocusVisible() {
		t.Fatal("resize changed pointer focus indication")
	}
}
