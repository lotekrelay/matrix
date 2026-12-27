package matrix

func applyStickyOffsets(scrollport *HostNode, lp *layoutPass) {
	if scrollport == nil || len(scrollport.children) == 0 {
		return
	}
	vp := scrollport.contentRect
	scrollContent := Rect{
		X: vp.X - scrollport.scrollX,
		Y: vp.Y - scrollport.scrollY,
		W: max(vp.W, scrollport.contentW),
		H: max(vp.H, scrollport.contentH),
	}
	walkSticky(scrollport, scrollport, vp, scrollContent, lp)
}

func walkSticky(cur, scrollport *HostNode, vp, scrollContent Rect, lp *layoutPass) {
	for _, ch := range cur.children {
		if ch == nil {
			continue
		}
		if ch.style.Position == PositionSticky {
			clampStickyNode(ch, scrollport, vp, scrollContent, lp)
		}
		if clipsChildren(ch) {
			continue
		}
		if len(ch.children) > 0 {
			walkSticky(ch, scrollport, vp, scrollContent, lp)
		}
	}
}

func clampStickyNode(n, scrollport *HostNode, vp, scrollContent Rect, lp *layoutPass) {
	flowX := n.rect.X - n.stickyOffX
	flowY := n.rect.Y - n.stickyOffY
	w := n.rect.W
	h := n.rect.H

	var cb Rect
	if n.parent == nil || n.parent == scrollport {
		cb = scrollContent
	} else {
		cb = n.parent.contentRect
	}

	targetX := clampStickyAxis(flowX, w, vp.X, vp.W, cb.X, cb.W, n.style.Left, n.style.Right)
	targetY := clampStickyAxis(flowY, h, vp.Y, vp.H, cb.Y, cb.H, n.style.Top, n.style.Bottom)

	newOffX := targetX - flowX
	newOffY := targetY - flowY
	dx := newOffX - n.stickyOffX
	dy := newOffY - n.stickyOffY
	if dx == 0 && dy == 0 {
		return
	}

	n.stickyOffX = newOffX
	n.stickyOffY = newOffY
	invalidateAncestorLayers(n)
	translateSubtree(n, dx, dy, n.lastClip, lp)
	updateAncestorOverflow(n, scrollport)
}

func clampStickyAxis(target, size, vpStart, vpSize, cbStart, cbSize int, startOff, endOff OptInt) int {
	if startOff.Set {
		if minPos := vpStart + startOff.Val; target < minPos {
			target = max(target, min(minPos, cbStart+cbSize-size))
		}
	}
	if endOff.Set {
		maxPos := vpStart + vpSize - size - endOff.Val
		if startOff.Set {
			maxPos = max(maxPos, vpStart+startOff.Val)
		}
		if target > maxPos {
			target = min(target, max(maxPos, cbStart))
		}
	}
	return target
}

func invalidateAncestorLayers(n *HostNode) {
	for p := n.parent; p != nil; p = p.parent {
		p.paintDirty = true
		p.paintPending = true
	}
}

func updateAncestorOverflow(n, scrollport *HostNode) {
	for p := n.parent; p != nil && p != scrollport; p = p.parent {
		updateChildOverflow(p)
	}
}

func unshiftStickyChildren(n *HostNode, lp *layoutPass) {
	if n.stickyOffX == 0 && n.stickyOffY == 0 {
		return
	}
	invalidateAncestorLayers(n)
	for _, ch := range n.children {
		if ch != nil {
			translateSubtree(ch, -n.stickyOffX, -n.stickyOffY, ch.lastClip, lp)
		}
	}
	n.stickyOffX = 0
	n.stickyOffY = 0
}

func resetStickyOffsets(scrollport *HostNode, lp *layoutPass) {
	for _, ch := range scrollport.children {
		resetStickyWalk(ch, scrollport, lp)
	}
}

func resetStickyWalk(n, scrollport *HostNode, lp *layoutPass) {
	if n == nil {
		return
	}
	if n.style.Position == PositionSticky && (n.stickyOffX != 0 || n.stickyOffY != 0) {
		invalidateAncestorLayers(n)
		translateSubtree(n, -n.stickyOffX, -n.stickyOffY, n.lastClip, lp)
		n.stickyOffX = 0
		n.stickyOffY = 0
		updateAncestorOverflow(n, scrollport)
	}
	if clipsChildren(n) {
		return
	}
	for _, ch := range n.children {
		resetStickyWalk(ch, scrollport, lp)
	}
}

func translateSubtree(n *HostNode, dx, dy int, parentClip Rect, lp *layoutPass) {
	if n == nil {
		return
	}
	n.rect.X += dx
	n.rect.Y += dy
	n.contentRect.X += dx
	n.contentRect.Y += dy
	n.clipRect = n.rect.Intersect(parentClip)
	n.paintPending = true

	childClip := parentClip
	if clipsChildren(n) {
		childClip = n.contentRect.Intersect(parentClip)
	}
	for _, ch := range n.children {
		translateSubtree(ch, dx, dy, childClip, lp)
	}
	lp.notify(n)
}
