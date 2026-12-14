package matrix

import (
	"sort"
	"strings"
)

// VirtualViewportProps describes immutable items measured in terminal rows.
// ItemKey enables scroll anchoring across insertion, deletion and reordering.
// Group supplies the sticky heading for the first visible item.
type VirtualViewportProps[T any] struct {
	Items      []T
	ItemKey    func(T) string
	ItemHeight func(T) int
	Group      func(T) string
	RenderItem func(T, int) Node
	ID         string
	AutoFocus  bool
	Style      Style
	OnScroll   func(first, offset int)
}

type rowIndex struct {
	offsets []int
	keys    []string
	byKey   map[string]int
}

func indexRows[T any](p VirtualViewportProps[T]) *rowIndex {
	ix := &rowIndex{offsets: make([]int, len(p.Items)+1)}
	if p.ItemKey != nil {
		ix.byKey = make(map[string]int, len(p.Items))
		ix.keys = make([]string, len(p.Items))
	}
	for i, item := range p.Items {
		h := 1
		if p.ItemHeight != nil {
			h = max(1, p.ItemHeight(item))
		}
		ix.offsets[i+1] = ix.offsets[i] + h
		if p.ItemKey != nil {
			k := p.ItemKey(item)
			ix.keys[i] = k
			ix.byKey[k] = i
		}
	}
	return ix
}

func (ix *rowIndex) at(top int) int {
	return sort.Search(len(ix.offsets)-1, func(i int) bool { return ix.offsets[i+1] > top })
}

type viewportAnchor struct {
	index *rowIndex
	top   int
}

func (a viewportAnchor) resolve(ix *rowIndex) int {
	if old := a.index; old != nil && old != ix && len(old.keys) > 0 {
		i := old.at(a.top)
		if j, ok := ix.byKey[old.keys[i]]; ok {
			return min(ix.offsets[j]+a.top-old.offsets[i], ix.offsets[j+1]-1)
		}
	}
	return a.top
}

// VirtualViewport renders variable-height rows. Indexing costs O(n) when
// items or sizing callbacks change. Scrolling costs O(log n + visible rows).
func VirtualViewport[T any](props VirtualViewportProps[T]) *Element {
	return genericComponent("VirtualViewport", props, func(c *Ctx, p VirtualViewportProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		ref, r := UseMeasure(c)
		ix := UseMemo(c, func() *rowIndex { return indexRows(p) }, p.Items, p.ItemKey, p.ItemHeight)
		anchor, setAnchor := UseState(c, viewportAnchor{})
		page := max(1, r.H)
		grouped := p.Group != nil && page > 1 && len(p.Items) > 0
		if grouped {
			page--
		}
		total := ix.offsets[len(p.Items)]
		clamp := func(n int) int { return max(0, min(n, total-page)) }
		top := clamp(anchor.resolve(ix))
		first := ix.at(top)
		if anchor.index != ix || anchor.top != top {
			setAnchor(viewportAnchor{ix, top})
		}
		move := func(y int) {
			y = clamp(y)
			if y == top {
				return
			}
			setAnchor(viewportAnchor{ix, y})
			if p.OnScroll != nil {
				i := ix.at(y)
				p.OnScroll(i, y-ix.offsets[i])
			}
		}
		keys := func(ev *KeyEvent) {
			switch ev.Key {
			case KeyUp:
				move(top - 1)
			case KeyDown:
				move(top + 1)
			case KeyPageUp:
				move(top - page)
			case KeyPageDown:
				move(top + page)
			case KeyHome:
				move(0)
			case KeyEnd:
				move(total)
			default:
				return
			}
			ev.StopPropagation()
			ev.PreventDefault()
		}
		var heading Node
		if grouped {
			heading = Text(p.Group(p.Items[first]), NewStyle().H(1).Fixed().Truncate().Bold().FGColor(th.Primary))
		}
		rows := make([]Node, 0, min(page, len(p.Items)))
		for i := first; i < len(p.Items) && ix.offsets[i] < top+page; i++ {
			val := p.Items[i]
			var child Node
			if p.RenderItem != nil {
				child = p.RenderItem(val, i)
			} else {
				child = Text(toLabel(val))
			}
			st := NewStyle().Absolute().TopOffset(ix.offsets[i] - top).H(ix.offsets[i+1] - ix.offsets[i]).WPct(100).Clip()
			rows = append(rows, Box(Props{Style: st, Key: rowKey(p.ItemKey, val, i)}, child))
		}
		return Col(Props{Style: fillStyle(p.Style), ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, Ref: ref, OnKeyDown: keys,
			OnWheel: wheelRows(func(delta int) { move(top + delta) })}, heading,
			Row(Props{Style: NewStyle().WPct(100).Grow(1).Clip()}, rowBody(rows, nil), useScrollbar(c, page, page, total, top, move)))
	})
}

// StreamProps describes an append-only sequence of single-line records.
type StreamProps struct {
	Lines     []string
	ID        string
	AutoFocus bool
	Style     Style
	OnSelect  func(first, last int)
	OnCopy    func(text string)
}

// Stream follows new lines until the user scrolls back. Select with the
// mouse or arrows, extend with Shift, copy with y and resume with End.
func Stream(props StreamProps) *Element { return streamComp(props) }

var streamComp = Component(func(c *Ctx, p StreamProps) Node {
	th := UseTheme(c)
	clipboard := UseClipboard(c)
	start, setStart := UseState(c, -1)
	end, setEnd := UseState(c, -1)
	extend := UseRef(c, false)
	lo, hi := min(start, end), max(start, end)
	valid := lo >= 0 && hi < len(p.Lines)
	keys := func(ev *KeyEvent) {
		extend.Current = ev.Mod.Has(ModShift)
		if ev.Matches("y") && valid {
			ev.StopPropagation()
			ev.PreventDefault()
			text := strings.Join(p.Lines[lo:hi+1], "\n")
			if p.OnCopy != nil {
				p.OnCopy(text)
			} else {
				clipboard.Copy(text)
			}
		}
	}
	return Box(Props{Style: fillStyle(p.Style), OnKeyDownCapture: keys, OnClickCapture: func(ev *MouseEvent) { extend.Current = ev.Mod.Has(ModShift) }},
		VirtualList(VirtualListProps[string]{Items: p.Lines, AutoFocus: p.AutoFocus, ID: p.ID, FollowEnd: true,
			OnSelect: func(i int, _ string) {
				from := start
				if !extend.Current || !valid {
					from = i
					setStart(i)
				}
				setEnd(i)
				if p.OnSelect != nil {
					p.OnSelect(min(from, i), max(from, i))
				}
			},
			RenderItem: func(line string, i int, selected, focused bool) Node {
				st := NewStyle().WPct(100).H(1).Truncate().CursorShape(MouseShapeText).FGColor(th.FG)
				meta := th.FGSecondary
				switch {
				case valid && i >= lo && i <= hi:
					st, meta = st.BGColor(th.FGHighlightBG).FGColor(th.FGHighlight), th.Primary
				case i == len(p.Lines)-1:
					st, meta = st.BGColor(th.BGTinted), th.Primary
				}
				if selected && focused {
					st = st.Bold()
				}
				// Keep the original spacing between the leading field and message.
				if first, rest, ok := strings.Cut(line, "  "); ok && first != "" {
					return RichText(Props{Style: st}, S(first, NewStyle().FGColor(meta)), S("  "+rest))
				}
				return Text(line, st)
			}}))
})
