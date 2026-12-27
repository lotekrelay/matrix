package matrix

// focusAnchor tracks the focused box in unscrolled scrollport coordinates so
// keyboard actions and layout changes reveal it while deliberate wheel or page
// scrolls stay put, even while content outside the scrollport shifts.
type focusAnchor struct {
	node          *HostNode
	flow          Rect
	width, height int
}

// revealFocused runs on the layout thread after measurement has settled.
// Caching the mounted host pointer avoids walking the full tree on unrelated
// paints or caret movements.
func (e *Root) revealFocused() bool {
	fm := e.focus
	fm.mu.Lock()
	id, pointer, reveal := fm.activeID, fm.pointer, fm.reveal
	fm.reveal = false
	fm.mu.Unlock()
	if id == "" {
		fm.anchor = focusAnchor{}
		return false
	}
	root, portals := e.host.Root, e.host.Portals
	target := fm.anchor.node
	if target == nil || target.props.ID != id || !isNodeMounted(root, portals, target) {
		target = findFocusedNode(root, portals, id)
	}
	if target == nil || target.rect.Empty() {
		fm.anchor = focusAnchor{}
		return false
	}
	next := focusAnchor{node: target, flow: target.rect, width: root.rect.W, height: root.rect.H}
	var outer *HostNode
	for child, p := target, target.parent; p != nil; child, p = p, p.parent {
		if p.style.Overflow == OverflowScroll && child.style.Position != PositionAbsolute {
			outer = p
			next.flow.X += p.scrollX
			next.flow.Y += p.scrollY
			next.width = min(next.width, p.contentRect.W)
			next.height = min(next.height, p.contentRect.H)
		}
	}
	if outer != nil {
		next.flow.X -= outer.contentRect.X
		next.flow.Y -= outer.contentRect.Y
	}
	// Clicking a partially visible control must not move it under the
	// pointer. A subsequent resize should still keep that control visible.
	changed := next != fm.anchor && (!pointer || fm.anchor.node == target)
	fm.anchor = next
	if outer == nil || (!reveal && !changed) {
		return false
	}
	return e.revealThroughParents(target, target.rect)
}

// revealThroughParents projects goal, a part of the target, through pending scroll offsets from
// the inside out so nested controlled and uncontrolled scroll parents update in
// a single pass.
func (e *Root) revealThroughParents(target *HostNode, goal Rect) bool {
	caret := Rect{}
	caretSearched := false
	shiftX, shiftY := 0, 0
	changed := false
	for child, p := target, target.parent; p != nil && !goal.Empty(); child, p = p, p.parent {
		if p.style.Overflow == OverflowScroll && child.style.Position != PositionAbsolute {
			view := revealViewport(p, child, goal)
			if view.Empty() {
				return changed
			}
			// A large editor cannot fit in a small scrollport. Its active
			// cursor takes precedence on whichever axis is too large.
			if goal.W > view.W || goal.H > view.H {
				if !caretSearched {
					caret = activeCaret(target)
					caretSearched = true
				}
				if !caret.Empty() {
					if goal.W > view.W {
						goal.X, goal.W = caret.X+shiftX, 1
					}
					if goal.H > view.H {
						goal.Y, goal.H = caret.Y+shiftY, 1
					}
				}
			}
			maxX, maxY := p.ScrollBounds()
			x := revealOffset(p.scrollX, goal.X, goal.W, view.X, view.W, maxX)
			y := revealOffset(p.scrollY, goal.Y, goal.H, view.Y, view.H, maxY)
			dx, dy := p.scrollX-x, p.scrollY-y
			if (dx != 0 || dy != 0) && (p.props.Scroll == nil || p.props.OnScroll != nil) {
				if p.props.Scroll == nil {
					p.scrollX, p.scrollY = x, y
					p.markLayoutOnlyDirty()
					p.paintDirty = true
				}
				if fn := p.props.OnScroll; fn != nil {
					e.reconciler.RunWithUrgentLane(func() { fn(ScrollOffset{X: x, Y: y}) })
				}
				changed = true
				goal.X, goal.Y = goal.X+dx, goal.Y+dy
				shiftX, shiftY = shiftX+dx, shiftY+dy
			}
		}
		if clipsChildren(p) {
			goal = goal.Intersect(p.contentRect)
		}
	}
	return changed
}

func revealOffset(offset, pos, size, start, span, limit int) int {
	lo, hi := pos-start, pos+size-start-span
	delta := max(min(lo, hi), min(0, max(lo, hi)))
	return min(limit, max(0, offset+delta))
}

func activeCaret(n *HostNode) (caret Rect) {
	walk([]*HostNode{n}, func(n *HostNode) bool {
		if x, y := n.contentRect.X+n.props.Cursor.X, n.contentRect.Y+n.props.Cursor.Y; n.props.Cursor.Active && n.contentRect.Contains(x, y) {
			caret = Rect{X: x, Y: y, W: 1, H: 1}
		}
		return !caret.Empty()
	})
	return caret
}

// revealViewport reserves space occupied by sticky siblings of p without
// excluding the focused child itself when it is sticky.
func revealViewport(p, child *HostNode, goal Rect) Rect {
	view := p.contentRect
	var pad Edges
	for _, sibling := range p.children {
		if sibling == child || sibling.style.Position != PositionSticky {
			continue
		}
		st, r := &sibling.style, sibling.rect
		if r.X < goal.Right() && r.Right() > goal.X {
			if st.Top.Set && r.Y <= view.Y+st.Top.Val {
				pad.Top = max(pad.Top, r.Bottom()-view.Y)
			}
			if st.Bottom.Set && r.Bottom() >= view.Bottom()-st.Bottom.Val {
				pad.Bottom = max(pad.Bottom, view.Bottom()-r.Y)
			}
		}
		if r.Y < goal.Bottom() && r.Bottom() > goal.Y {
			if st.Left.Set && r.X <= view.X+st.Left.Val {
				pad.Left = max(pad.Left, r.Right()-view.X)
			}
			if st.Right.Set && r.Right() >= view.Right()-st.Right.Val {
				pad.Right = max(pad.Right, view.Right()-r.X)
			}
		}
	}
	return view.Inset(pad)
}
