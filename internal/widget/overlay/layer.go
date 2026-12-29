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

// toastLevel is the ZIndex of toasts, which are above whatever else there is.
const toastLevel = 1 << 20

// surroundings is what an overlay has to know about the one that it is in.
type surroundings struct {
	level   int  // The ZIndex of its layer. What opens inside is not below that.
	leaving bool // It is on its way out, and all that is open inside closes with it.
	holds   bool // Its panel is a card already for what is in it.
}

var around = state.NewContext(surroundings{})

// layer is the props of a layer over all of the screen.
type layer struct {
	style   style.Style                     // How it lays out its panel, and the color of the veil.
	level   int                             // Place among the layers.
	lets    bool                            // Lets the focus and the mouse go to what is behind it.
	leaving bool                            // It only shows. Nothing in it takes any input.
	holds   bool                            // What is in it is on a panel with a surface.
	ref     *state.RefObject[*element.Host] // Gets hold of the box, if it is not nil.
	resized func(element.Layout)            // Called when the box has another size.
	onClose func()                          // Called by Escape and a click beside the panel.
}

// element returns the layer with panel in it.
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
	// A press on the panel that is let go of beside it, as when text is selected, is no click beside it.
	box.Capture.OnMouseDown = func(ev *event.MouseEvent) { pressed.Current = ev.Target == ev.CurrentTarget }
	box.OnClick = func(ev *event.MouseEvent) {
		ev.StopPropagation() // What the overlay is declared in is not what was clicked.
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

// closeBy closes an overlay because of a key. One that is held down closes no more than one of them.
func closeBy(ev *event.KeyEvent, onClose func()) {
	widget.Take(ev)
	if !ev.Repeat {
		onClose()
	}
}

// isInView reports whether nothing between n and outer, which it is in, cuts it off.
func isInView(n, outer *dom.Node) bool {
	for up := n.Parent(); up != nil && up != outer; up = up.Parent() {
		if up.Clips() && up.Content().Intersect(n.Bounds()) != n.Bounds() {
			return false
		}
	}
	return true
}

// isCovered reports whether a layer that keeps the focus is above the one that n is in.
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

// useEntry moves the focus into the panel at ref when it opens. An AutoFocus in it comes first, and then whatever is
// below its header, since the close button is hardly what someone has come for. What the panel would have to scroll for
// does not count: it opens at its beginning.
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

// body is the content of a panel. It scrolls if there is no room for it.
type body struct {
	widget.Scroller
	content style.Style // How the children are laid out.
}

// useBody returns the body of a panel whose content is laid out as content says, and the props of the panel with the
// keys that scroll it. They work from anywhere in the panel, so the body itself takes no focus. With grows it takes up
// what is left over in the panel.
func useBody(
	c *state.Ctx, panel widget.Props, content style.Style, padding style.Edges, grows bool, told func(element.Layout),
) (body, widget.Props) {
	outer := style.Style{MinHeight: style.Zero}
	if grows {
		outer.FlexGrow = 1
	}
	if padding.Right != style.Zero {
		outer.Margin.Right = -1 // The scrollbar goes into the padding of the panel.
	}
	s := widget.UseScroller(c, widget.Props{Style: outer, Scroll: panel.Scroll, OnLayout: told},
		widget.ScrollOptions{Tag: "Body", KeepKeys: true, NoFocus: true})
	panel.Scroll = nil
	panel.OnKeyDown = widget.Then(panel.OnKeyDown, func(ev *event.KeyEvent) { s.Key(ev) })

	// The children get no more than the view has. So what scrolls by itself gets lower where there is little room, and
	// keeps in view what it has to, while all else is as high as it is and scrolls here.
	content.Overflow = style.OverflowUnset
	content.FlexGrow, content.MinHeight, content.MaxHeight = 1, style.Zero, style.Full
	return body{s, content}, panel
}

// element returns the body with children in it.
func (b *body) element(children ...element.Node) *element.Element {
	return b.Element(widget.Host("Content", widget.Props{Style: b.content}, children...))
}

// atMost returns the length d, but no more than most. One that is not set stays so.
func atMost(d, most style.Dimension) style.Dimension {
	if d == style.Auto {
		return d
	}
	return style.Clamp(style.Auto, d, most)
}

// fit keeps the size that st sets within a room of the given lengths.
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
