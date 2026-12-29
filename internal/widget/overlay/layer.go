package overlay

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// toastLevel is the ZIndex used for toasts so they stack above all other overlays.
const toastLevel = 1 << 20

// surroundings propagates enclosing overlay context to nested overlays.
type surroundings struct {
	level   int  // Minimum ZIndex for nested overlays.
	leaving bool // Enclosing overlay is closing; nested overlays close with it.
	holds   bool // Enclosing overlay already provides a panel surface.
}

var around = state.NewContext(surroundings{})

// layer configures a fullscreen portal container for an overlay.
type layer struct {
	style   style.Style                     // Panel positioning and backdrop style.
	level   int                             // Portal ZIndex.
	lets    bool                            // Non-modal: allow focus and pointer events to pass through.
	leaving bool                            // Animating out: disable focus trap and pointer input.
	holds   bool                            // Signal to descendants that the layer provides a panel surface.
	ref     *state.RefObject[*element.Host] // Optional ref attached to the fullscreen host.
	resized func(element.Layout)            // Layout callback for viewport resizes.
	onClose func()                          // Invoked on Escape or outside click.
}

func (p layer) element(panel element.Node) *element.Element {
	return widget.Render("Layer", "", renderLayer, p, panel)
}

func renderLayer(c *state.Ctx, p layer) element.Node {
	in := state.Use(c, around)
	pressed := state.UseRef(c, false)
	is := surroundings{level: max(p.level, in.level), leaving: p.leaving, holds: p.holds}

	look := style.Style{Width: style.Full, Height: style.Full, Overflow: style.OverflowHidden}
	if p.lets || p.leaving {
		look.PointerEvents = style.PointerNone
	}
	box := widget.Props{Style: style.Merge(look, p.style), OnLayout: p.resized}
	if p.ref != nil {
		box.Ref = p.ref
	}
	// Require the press to start on the backdrop so drags off the panel (e.g. text selection) do not dismiss.
	box.Capture.OnMouseDown = func(ev *event.MouseEvent) { pressed.Current = ev.Target == ev.CurrentTarget }
	box.OnClick = func(ev *event.MouseEvent) {
		ev.StopPropagation() // Keep portal clicks from bubbling into the declaring tree.
		if pressed.Current && ev.Target == ev.CurrentTarget && !ev.DefaultPrevented() {
			p.onClose()
		}
	}
	box.OnDoubleClick = func(ev *event.MouseEvent) { ev.StopPropagation() }
	box.OnKeyDown = func(ev *event.KeyEvent) {
		if !p.leaving && widget.IsKey(ev, event.KeyEscape) && !ev.DefaultPrevented() {
			closeBy(ev, p.onClose)
		}
	}
	return element.Portal(element.PortalProps{ZIndex: is.level, FocusTrap: !p.lets && !p.leaving},
		element.Provide(around, is, widget.Host("Layer", box, element.Children(c)...)))
}

// closeBy consumes a dismissal key event and invokes onClose, ignoring key
// repeats so holding Escape closes only one layer.
func closeBy(ev *event.KeyEvent, onClose func()) {
	widget.Take(ev)
	if !ev.Repeat {
		onClose()
	}
}

// isInView reports whether n is fully visible within all clipping ancestors up to outer.
func isInView(n, outer *dom.Node) bool {
	for up := n.Parent(); up != nil && up != outer; up = up.Parent() {
		if up.Clips() && up.Content().Intersect(n.Bounds()) != n.Bounds() {
			return false
		}
	}
	return true
}

// isCovered reports whether a focus-trapping portal layer stacks above n.
func isCovered(n *dom.Node) bool {
	above := false
	for _, container := range n.Tree().Layers() {
		if above && container.Portal().FocusTrap {
			return true
		}
		above = above || container.Contains(n)
	}
	return false
}

// useEntry moves focus into the panel referenced by ref when it opens.
// Descendants with AutoFocus take precedence; otherwise focus goes to the first
// visible focusable element outside the Header (avoiding the close button and
// off-screen scrolled items).
func useEntry(c *state.Ctx, ref *state.RefObject[*element.Host], open bool) {
	root := runtime.Of(c)
	state.UseLayoutEffect(c, func() state.Cleanup {
		panel := handle.NodeOf(ref.Current)
		if !open || panel == nil || root.Static() {
			return nil
		}
		var first *dom.Node
		asked := false
		panel.Walk(func(n *dom.Node) bool {
			a := n.Attrs()
			if !a.Focusable || a.Disabled() {
				return a.Tag != "Header" && !a.Disabled()
			}
			asked = asked || a.AutoFocus
			if first == nil && a.TabIndex >= 0 && isInView(n, panel) {
				first = n
			}
			return true
		})
		if first != nil && !asked {
			root.Focus(first)
		}
		return nil
	}, state.On(open))
}

// body wraps scrollable panel content.
type body struct {
	widget.Scroller
	content style.Style
}

// useBody sets up a scrollable panel body and attaches scroll key handling to
// panel so scrolling works from anywhere inside it without making the body
// focusable. When grows is true, the body expands to fill remaining panel space.
func useBody(
	c *state.Ctx, panel widget.Props, content style.Style, padding style.Edges, grows bool, told func(element.Layout),
) (body, widget.Props) {
	outer := style.Style{MinHeight: style.Zero}
	if grows {
		outer.FlexGrow = 1
	}
	if padding.Right != style.Zero {
		outer.Margin.Right = -1 // Place the scrollbar inside the panel's right padding.
	}
	s := widget.UseScroller(c, widget.Props{Style: outer, Scroll: panel.Scroll, OnLayout: told},
		widget.ScrollOptions{Tag: "Body", KeepKeys: true, NoFocus: true})
	panel.Scroll = nil
	panel.OnKeyDown = widget.Then(panel.OnKeyDown, func(ev *event.KeyEvent) { s.Key(ev) })

	// Constrain content to the viewport height without clipping: self-scrolling
	// children shrink to fit and scroll internally, while taller non-shrinking
	// content overflows and scrolls via the outer scroller.
	content.Overflow = style.OverflowUnset
	content.FlexGrow, content.MinHeight, content.MaxHeight = 1, style.Zero, style.Full
	return body{s, content}, panel
}

func (b *body) element(children ...element.Node) *element.Element {
	return b.Element(widget.Host("Content", widget.Props{Style: b.content}, children...))
}

// atMost clamps d to at most most, preserving style.Auto.
func atMost(d, most style.Dimension) style.Dimension {
	if d == style.Auto {
		return d
	}
	return style.Clamp(style.Auto, d, most)
}

// fit constrains st's width and height dimensions to fit within width and height.
func fit(st *style.Style, width, height style.Dimension) {
	st.Width, st.Height = atMost(st.Width, width), atMost(st.Height, height)
	st.MinWidth, st.MinHeight = atMost(st.MinWidth, width), atMost(st.MinHeight, height)
	if st.MaxWidth = atMost(st.MaxWidth, width); st.MaxWidth == style.Auto {
		st.MaxWidth = width
	}
	if st.MaxHeight = atMost(st.MaxHeight, height); st.MaxHeight == style.Auto {
		st.MaxHeight = height
	}
}
