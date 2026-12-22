package matrix

import "strings"

// SelectableProps configures a [Selectable] text-selection wrapper around read-only content.
type SelectableProps struct {
	ID            string       // Optional element identifier.
	CopyOnRelease bool         // Automatically copy the selected text to the clipboard on mouse release.
	OnSelect      func(string) // Invoked when the selected text changes.
	OnCopy        func(string) // Invoked when selected text is copied to the clipboard.
	Style         Style        // Wrapper layout style.
}

// Selectable wraps read-only children with click-and-drag text selection, visual highlight
// feedback, clipboard copying via Ctrl+C or [SelectableProps.CopyOnRelease], and Escape clearing.
func Selectable(props SelectableProps, children ...Node) *Element {
	return selectableComp(props, children...)
}

type textSelection struct {
	active bool
	ax, ay int
	ex, ey int
}

var selectableComp = Component(func(c *Ctx, p SelectableProps) Node {
	th := UseTheme(c)
	clip := UseClipboard(c)
	services := c.services()
	ref, bounds := UseMeasure(c)

	style := p.Style
	if style.MouseShape == MouseShapeAuto {
		style.MouseShape = MouseShapeText
	}
	content := bounds.Inset(style.Padding).Inset(style.borderInsetsAt(bounds.W, bounds.H))
	contentRef := UseRef(c, content)
	if !content.Empty() {
		contentRef.Current = content
	}

	sel, setSel := UseState(c, textSelection{})
	selRef := UseRef(c, sel)
	selRef.Current = sel
	dragging := UseRef(c, false)
	lastSelected := UseRef(c, "")

	reportSelect := func(text string) {
		if text == lastSelected.Current {
			return
		}
		lastSelected.Current = text
		if p.OnSelect != nil {
			p.OnSelect(text)
		}
	}

	currentText := func(s textSelection, area Rect) string {
		if !s.active {
			return ""
		}
		sp, ok := services.(screenProvider)
		if !ok {
			return ""
		}
		return extractSelectionText(sp.Screen(), area, s.ax, s.ay, s.ex, s.ey)
	}

	activeArea := func(ev *MouseEvent) Rect {
		if ev != nil && ev.CurrentTarget != nil {
			if cr := ev.CurrentTarget.ContentRect(); !cr.Empty() {
				contentRef.Current = cr
				return cr
			}
		}
		return contentRef.Current
	}

	onKey := UseEffectEvent(c, func(ev *KeyEvent) {
		cur := selRef.Current
		if !cur.active {
			return
		}
		switch {
		case ev.Matches("ctrl+c"):
			text := currentText(cur, contentRef.Current)
			if text == "" {
				return
			}
			clip.Copy(text)
			if p.OnCopy != nil {
				p.OnCopy(text)
			}
			ev.StopPropagation()
			ev.PreventDefault()
		case ev.Key == KeyEscape && ev.Mod == ModNone:
			dragging.Current = false
			cleared := textSelection{}
			selRef.Current = cleared
			setSel(cleared)
			reportSelect("")
			ev.StopPropagation()
		}
	})
	// Re-subscribing when a selection activates places Selectable at the front of the
	// global key stack so Ctrl+C / Escape take precedence over ancestor shortcuts.
	UseLayoutEffect(c, func() Cleanup {
		if services == nil {
			return nil
		}
		return services.subscribeKey(onKey)
	}, sel.active)

	boxProps := Props{
		ID:    p.ID,
		Ref:   ref,
		Style: style,
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button != MouseLeft {
				return
			}
			area := activeArea(ev)
			if area.Empty() {
				return
			}
			x := min(area.W-1, max(0, ev.LocalX))
			y := min(area.H-1, max(0, ev.LocalY))
			dragging.Current = true
			next := textSelection{active: false, ax: x, ay: y, ex: x, ey: y}
			selRef.Current = next
			setSel(next)
			reportSelect("")
		},
		OnMouseMove: func(ev *MouseEvent) {
			if !dragging.Current || ev.Action != MouseDrag {
				return
			}
			area := activeArea(ev)
			if area.Empty() {
				return
			}
			x := min(area.W-1, max(0, ev.LocalX))
			y := min(area.H-1, max(0, ev.LocalY))
			cur := selRef.Current
			next := textSelection{active: true, ax: cur.ax, ay: cur.ay, ex: x, ey: y}
			selRef.Current = next
			setSel(next)
			reportSelect(currentText(next, area))
		},
		OnMouseUp: func(ev *MouseEvent) {
			if !dragging.Current {
				return
			}
			dragging.Current = false
			cur := selRef.Current
			if !cur.active {
				return
			}
			area := activeArea(ev)
			text := currentText(cur, area)
			reportSelect(text)
			if p.CopyOnRelease && text != "" {
				clip.Copy(text)
				if p.OnCopy != nil {
					p.OnCopy(text)
				}
			}
		},
	}

	children := c.Children()
	kids := make([]Node, 0, len(children)+3)
	kids = append(kids, children...)
	if sel.active && !content.Empty() {
		kids = append(kids, selectionOverlays(bounds, content, sel, th.Primary.Alpha(0.32))...)
	}
	return Box(boxProps, kids...)
})

func normalizeSelection(ax, ay, ex, ey int) (sx, sy, tx, ty int) {
	if ay < ey || (ay == ey && ax <= ex) {
		return ax, ay, ex, ey
	}
	return ex, ey, ax, ay
}

func extractSelectionText(buf *Buffer, area Rect, ax, ay, ex, ey int) string {
	if buf == nil || area.Empty() {
		return ""
	}
	sx, sy, tx, ty := normalizeSelection(ax, ay, ex, ey)
	sy = min(area.H-1, max(0, sy))
	ty = min(area.H-1, max(0, ty))
	sx = min(area.W-1, max(0, sx))
	tx = min(area.W-1, max(0, tx))
	if sy > ty || (sy == ty && sx > tx) {
		return ""
	}

	var sb strings.Builder
	var line strings.Builder
	for row := sy; row <= ty; row++ {
		if row > sy {
			sb.WriteByte('\n')
		}
		x0 := 0
		if row == sy {
			x0 = sx
		}
		x1 := area.W - 1
		if row == ty {
			x1 = tx
		}
		line.Reset()
		screenY := area.Y + row
		for col := x0; col <= x1; col++ {
			c := buf.At(area.X+col, screenY)
			if c.Width == 0 {
				continue
			}
			if c.Grapheme != "" {
				line.WriteString(c.Grapheme)
			} else if c.Rune <= 0 {
				line.WriteByte(' ')
			} else {
				line.WriteRune(c.Rune)
			}
		}
		sb.WriteString(strings.TrimRight(line.String(), " "))
	}
	return sb.String()
}

func selectionOverlays(bounds, content Rect, sel textSelection, tint Color) []Node {
	if !sel.active || content.Empty() {
		return nil
	}
	sx, sy, tx, ty := normalizeSelection(sel.ax, sel.ay, sel.ex, sel.ey)
	sy = min(content.H-1, max(0, sy))
	ty = min(content.H-1, max(0, ty))
	sx = min(content.W-1, max(0, sx))
	tx = min(content.W-1, max(0, tx))
	if sy > ty || (sy == ty && sx > tx) {
		return nil
	}
	dx := content.X - bounds.X
	dy := content.Y - bounds.Y
	base := NewStyle().Absolute().IgnorePointer().BGColor(tint)
	if sy == ty {
		return []Node{
			Box(Props{
				Key:   "__matrix_sel_top",
				Style: base.LeftOffset(dx + sx).TopOffset(dy + sy).W(tx - sx + 1).H(1),
			}),
		}
	}
	overlays := make([]Node, 0, 3)
	overlays = append(overlays, Box(Props{
		Key:   "__matrix_sel_top",
		Style: base.LeftOffset(dx + sx).TopOffset(dy + sy).W(content.W - sx).H(1),
	}))
	if midH := ty - sy - 1; midH > 0 {
		overlays = append(overlays, Box(Props{
			Key:   "__matrix_sel_mid",
			Style: base.LeftOffset(dx).TopOffset(dy + sy + 1).W(content.W).H(midH),
		}))
	}
	overlays = append(overlays, Box(Props{
		Key:   "__matrix_sel_bot",
		Style: base.LeftOffset(dx).TopOffset(dy + ty).W(tx + 1).H(1),
	}))
	return overlays
}
