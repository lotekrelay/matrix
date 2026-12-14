package matrix

// RenderFramebuffer composites the current mounted UI tree directly into a
// HiDPI RGBA [Framebuffer] using Matrix's unified pixel renderer, regardless
// of the host terminal's display capabilities.
func (e *Root) RenderFramebuffer(cellW, cellH int) *Framebuffer {
	if e == nil {
		return nil
	}
	e.flushSync()
	e.mu.Lock()
	w, h := e.width, e.height
	th := e.theme
	e.mu.Unlock()
	if cellW <= 0 {
		cellW = 10
	}
	if cellH <= 0 {
		cellH = 20
	}
	if e.compositor == nil {
		e.compositor = newPixelCompositor(cellW, cellH)
	} else {
		e.compositor.SetCellSize(cellW, cellH)
	}
	baseBG := DefaultColor
	baseFG := DefaultColor
	if th.initialized {
		if th.FG.IsSet() {
			baseFG = th.FG
		}
		if th.BG.IsSet() {
			baseBG = th.BG
		}
	}
	fb, _ := e.compositor.CompositeTree(e.host.Root, e.host.Portals, w, h, baseBG, baseFG, nil)
	return fb
}

// shouldUseFullPixelFrame reports whether the whole screen is drawn as one image.
//
// That replaces the terminal's own text with a picture of text: it cannot be selected,
// searched or read by a screen reader, it is set in a font found on the machine the program
// runs on rather than the user's, every frame costs a full image, and a terminal that turns
// out not to draw the image shows nothing at all. So it is never chosen for the application:
// only [RenderPixels] asks for it, and only where the terminal has no way to put pixels
// under its text. Kitty graphics always can, so it never needs it.
func shouldUseFullPixelFrame(inline bool, mode SurfaceRenderMode, caps Capabilities, root *HostNode, portals []*HostNode) bool {
	if inline || mode != RenderPixels || caps.KittyGraphics {
		return false
	}
	if caps.ITerm2Graphics {
		return true
	}
	return caps.Sixel && treeHasMorphSurface(root, portals)
}

func fullPixelCellSize(caps Capabilities, cols int) (int, int) {
	cw, ch := caps.CellWidthPx, caps.CellHeightPx
	if cw <= 0 {
		cw = 10
	}
	if ch <= 0 {
		ch = 20
	}
	if caps.ITerm2Graphics && cols > 0 && cols*cw <= 1100 && cw <= 12 {
		cw *= 2
		ch *= 2
	}
	return cw, ch
}

func nodeHasMorphSurface(n *HostNode) bool {
	if n == nil {
		return false
	}
	if n.style.Morph {
		return true
	}
	for _, c := range n.children {
		if nodeHasMorphSurface(c) {
			return true
		}
	}
	return false
}

func treeHasMorphSurface(root *HostNode, portals []*HostNode) bool {
	if nodeHasMorphSurface(root) {
		return true
	}
	for _, p := range portals {
		if nodeHasMorphSurface(p) {
			return true
		}
	}
	return false
}

func mirrorBufferCells(dst, src *Buffer) {
	if dst == nil || src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
	if dst.Width != src.Width || dst.Height != src.Height {
		dst.Resize(src.Width, src.Height)
	}
	copy(dst.Cells, src.Cells)
}
