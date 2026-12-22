package matrix

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

type cursorState struct {
	X, Y    int
	Visible bool
	Shape   CursorShape
	Blink   bool
	Color   Color
}

type paintResult struct {
	Cursor         cursorState
	PixelsOnly     bool
	cursorRequests int
}

func paintTree(root *HostNode, portals []*HostNode, buf *Buffer, baseBG, baseFG Color) paintResult {
	var res paintResult
	if !baseFG.IsSet() {
		baseFG = DefaultColor
	}
	if root == nil {
		buf.clear(baseBG)
		paintOverlays(nil, portals, buf, baseFG, &res)
		return res
	}

	fr := root.frame
	if fr == nil {
		fr = &paintFrame{}
		root.frame = fr
	}
	overlays := portals

	viewport := Rect{W: buf.Width, H: buf.Height}
	d := damageList{rects: fr.damage[:0]}
	d.collectTree(root, viewport)
	if !slices.Equal(fr.overlays, overlays) {
		for _, p := range fr.overlays {
			d.forget(p)
		}
	}
	for _, p := range overlays {
		d.collectTree(p, viewport)
	}
	fr.damage = d.rects

	retained := fr.buf == buf && buf.retained(fr.token) && !buf.externalDirty &&
		fr.w == buf.Width && fr.h == buf.Height && fr.baseBG == baseBG && fr.baseFG == baseFG &&
		fr.caps == buf.Caps
	if !retained {
		root.lastCompositeBuf = nil
	}
	incremental := retained && !root.style.Layer
	if incremental {
		pixelsOnly := !d.nonPixels && len(fr.damage) > 0
		incremental = paintDamage(root, overlays, buf, baseBG, baseFG, fr, pixelsOnly, &res)
		if !incremental {
			root.lastCompositeBuf = nil
		}
	}
	if incremental {
		root.lastCompositeBuf = nil
		root.lastOverlayRects = root.lastOverlayRects[:0]
		root.layerBuf = nil
	} else {
		res = paintResult{}
		paintFull(root, overlays, buf, baseBG, baseFG, &res)
	}

	fr.buf, fr.w, fr.h, fr.baseBG, fr.baseFG, fr.caps = buf, buf.Width, buf.Height, baseBG, baseFG, buf.Caps
	fr.cursor, fr.cursorRequests = res.Cursor, res.cursorRequests
	kept := len(fr.overlays)
	fr.overlays = append(fr.overlays[:0], overlays...)
	if len(fr.overlays) < kept {
		clear(fr.overlays[len(fr.overlays):kept])
	}
	fr.token = buf.retain()
	return res
}

func paintFull(root *HostNode, overlays []*HostNode, buf *Buffer, baseBG, baseFG Color, res *paintResult) {
	images := len(buf.images) > 0 || (root.layerBuf != nil && len(root.layerBuf.images) > 0)
	rootLayer := (root.style.Layer || (len(overlays) > 0 && images)) &&
		root.rect.W == buf.Width && root.rect.H == buf.Height && root.rect.X == 0 && root.rect.Y == 0
	if rootLayer {
		paintRootLayerSurface(root, buf, res, baseBG, baseFG)
	} else {
		root.lastCompositeBuf = nil
		root.lastOverlayRects = root.lastOverlayRects[:0]
		if !root.style.Layer {
			root.layerBuf = nil
		}
		buf.clear(baseBG)
		paintNode(root, buf, res, false, baseFG)
	}

	var curOverlays []Rect
	if rootLayer {
		curOverlays = root.lastOverlayRects[:0]
	}
	paintOverlays(&curOverlays, overlays, buf, baseFG, res)
	if rootLayer {
		root.lastOverlayRects = curOverlays
	}
}

func paintOverlays(bounds *[]Rect, overlays []*HostNode, buf *Buffer, baseFG Color, res *paintResult) {
	for _, p := range overlays {
		if len(buf.images) > 0 {
			occludeOverlayTree(buf, p)
		}
		paintNode(p, buf, res, false, baseFG)
		if bounds != nil {
			collectOverlayBounds(p, buf.clipRect(), Rect{}, bounds)
		}
	}
}

func paintClassicShadow(n *HostNode, buf *Buffer) {
	sc := n.style.ShadowColor
	if !sc.IsSet() {
		sc = n.theme.ShadowDark.Alpha(0.65)
	}
	buf.drawShadow(n.rect, sc)
}

func collectOverlayBounds(n *HostNode, clip, covered Rect, out *[]Rect) {
	if n == nil || (n.rect.Empty() && !n.childOverflow) {
		return
	}
	if paintExtent(n).Intersect(clip).Empty() && !n.childOverflow {
		return
	}
	layer := isLayer(n)
	if layer || n.style.Morph || n.style.BG.IsSet() || !n.style.Border.IsZero() || n.style.Shadow || n.kind != kindBox {
		if vis := paintExtent(n).Intersect(clip); !vis.Empty() && vis.Intersect(covered) != vis {
			*out = append(*out, vis)
			covered = vis
		}
	}
	if layer || n.kind != kindBox {
		return
	}
	if clipsChildren(n) {
		clip = clip.Intersect(n.contentRect)
	}
	for _, ch := range n.children {
		collectOverlayBounds(ch, clip, covered, out)
	}
}

func paintRootLayerSurface(root *HostNode, buf *Buffer, res *paintResult, baseBG, baseFG Color) {
	if len(buf.images) > 0 {
		clear(buf.images)
		buf.images = buf.images[:0]
		buf.imgIdx.n = -1
	}

	valid := !root.paintDirty &&
		root.layerBuf != nil &&
		root.layerW == root.rect.W &&
		root.layerH == root.rect.H &&
		root.layerBuf.Caps == buf.Caps &&
		root.layerBaseBG == baseBG && root.layerFG == baseFG

	if valid && !buf.externalDirty && root.lastCompositeBuf == buf && len(root.layerBuf.images) == 0 &&
		len(buf.links) <= maxRetainedLinks && root.layerBuf.opaque {
		for _, r := range root.lastOverlayRects {
			buf.blitRect(root.layerBuf, r)
		}
		if root.layerCursor.Visible && buf.clipRect().Contains(root.layerCursor.X, root.layerCursor.Y) {
			res.Cursor = root.layerCursor
			res.cursorRequests++
		}
		return
	}

	paintLayerSurface(root, buf, res, true, baseBG, baseFG)
	buf.externalDirty = false
	root.lastCompositeBuf = buf
}

func occludeOverlayTree(buf *Buffer, n *HostNode) {
	if n == nil || len(buf.images) == 0 || (n.rect.Empty() && !n.childOverflow) {
		return
	}
	clip := n.clipRect.Intersect(buf.clipRect())
	vis := n.rect.Intersect(clip)
	extVis := paintExtent(n).Intersect(clip)
	if !extVis.Empty() {
		opaqueBG := n.style.BG.IsSet() && n.style.BG.IsOpaque()
		switch {
		case n.style.Morph:
			own, opaqueFill := morphOcclusionRect(buf, n.rect, n.style, n.theme)
			buf.occludeProtocolImagesMasked(extVis, opaqueFill.Intersect(vis), GraphicsSixel)
			if !vis.Empty() {
				if own = own.Intersect(vis); !own.Empty() {
					buf.occludeProtocolImagesMasked(own, opaqueFill.Intersect(own), GraphicsKitty)
				}
			}
		case !vis.Empty() && opaqueBG:
			buf.occludeImagesInOpaqueRect(vis)
		case !vis.Empty() && (n.kind == kindPixels || (n.kind == kindText && (n.text != "" || len(n.spans) > 0))):
			buf.occludeImagesInRect(vis)
		case !vis.Empty() && !n.style.Border.IsZero():
			occludeBorderEdges(buf, n.rect, n.style.BorderSides, vis)
		}
	}
	for _, ch := range n.children {
		occludeOverlayTree(buf, ch)
	}
}

func occludeBorderEdges(buf *Buffer, r Rect, sides BorderSides, clip Rect) {
	if buf == nil || len(buf.images) == 0 || r.Empty() {
		return
	}
	cut := func(e Rect) {
		if e = e.Intersect(clip); !e.Empty() {
			buf.occludeImagesInRect(e)
		}
	}
	x1, y1 := r.X+r.W-1, r.Y+r.H-1
	startY, endY := r.Y, y1
	if sides.HasTop() {
		cut(Rect{X: r.X, Y: r.Y, W: r.W, H: 1})
		startY++
	}
	if sides.HasBottom() {
		if y1 > r.Y {
			cut(Rect{X: r.X, Y: y1, W: r.W, H: 1})
		}
		endY--
	}
	if endY < startY {
		return
	}
	if sides.HasLeft() {
		cut(Rect{X: r.X, Y: startY, W: 1, H: endY - startY + 1})
	}
	if sides.HasRight() && x1 > r.X {
		cut(Rect{X: x1, Y: startY, W: 1, H: endY - startY + 1})
	}
}

func paintLayerSurface(n *HostNode, buf *Buffer, res *paintResult, isRoot bool, baseBG, inheritedFG Color) {
	if n == nil || n.rect.Empty() {
		return
	}
	if !isRoot && paintExtent(n).Intersect(buf.clipRect()).Empty() {
		return
	}

	if !isRoot && n.style.Shadow && !n.style.Morph {
		paintClassicShadow(n, buf)
	}

	if !isRoot {
		// A layer's cells blend with what lies under it, so painting it reads
		// all of that; a repaint region grows to cover it. Until it does, the
		// cells outside the region are last frame's, so wait for the retry.
		buf.notePlacement(n.rect)
		if vis := n.rect.Intersect(Rect{W: buf.Width, H: buf.Height}); buf.regionActive && vis.Intersect(buf.region) != vis {
			return
		}
	}
	valid := !n.paintDirty &&
		n.layerBuf != nil &&
		n.layerW == n.rect.W &&
		n.layerH == n.rect.H &&
		n.layerBuf.Caps == buf.Caps &&
		n.layerFG == inheritedFG && (!isRoot || n.layerBaseBG == baseBG) &&
		(isRoot || n.layerBuf.paintedOver(buf, n.rect))

	if !valid {
		if n.layerBuf == nil {
			n.layerBuf = newBuffer(n.rect.W, n.rect.H)
		} else if n.layerBuf.Width != n.rect.W || n.layerBuf.Height != n.rect.H {
			n.layerBuf.resize(n.rect.W, n.rect.H)
		}
		n.layerBuf.Caps = buf.Caps
		if isRoot {
			n.layerBuf.clear(baseBG)
		} else {
			n.layerBuf.paintOver(buf, n.rect)
		}

		ox, oy := n.rect.X, n.rect.Y
		if ox != 0 || oy != 0 {
			offsetSubtreeGeometry(n, -ox, -oy)
		}
		var layerRes paintResult
		paintNode(n, n.layerBuf, &layerRes, true, inheritedFG)
		if ox != 0 || oy != 0 {
			offsetSubtreeGeometry(n, ox, oy)
		}
		if !isRoot {
			n.layerBuf.keepPainted()
		}

		n.layerW = n.rect.W
		n.layerH = n.rect.H
		n.layerBaseBG, n.layerFG = baseBG, inheritedFG
		n.layerCursor = layerRes.Cursor
		n.paintDirty = false
	}

	if isRoot {
		copyRootLayerToBuf(buf, n.layerBuf, n.rect.X, n.rect.Y, baseBG)
	} else {
		buf.blit(n.layerBuf, n.rect.X, n.rect.Y)
		buf.restoreContinuations(n.layerBuf, n.rect.X, n.rect.Y)
	}

	if n.layerCursor.Visible {
		cx := n.layerCursor.X + n.rect.X
		cy := n.layerCursor.Y + n.rect.Y
		if buf.clipRect().Contains(cx, cy) {
			c := n.layerCursor
			c.X, c.Y = cx, cy
			res.Cursor = c
			res.cursorRequests++
		}
	}
}

func copyRootLayerToBuf(buf, src *Buffer, dstX, dstY int, baseBG Color) {
	if src == nil {
		buf.clear(baseBG)
		return
	}
	if dstX == 0 && dstY == 0 && src.Width == buf.Width && src.Height == buf.Height {
		buf.resetFrame()
		copy(buf.Cells, src.Cells)
		buf.opaque = src.opaque
		if len(src.links) > 0 {
			for i := range buf.Cells {
				if id := buf.Cells[i].linkID; id != 0 {
					buf.Cells[i].linkID = buf.internLink(src.linkURL(id))
				}
			}
		}
		if len(src.images) > 0 {
			buf.images = append(buf.images[:0], src.images...)
		}
		return
	}
	buf.clear(baseBG)
	if !src.opaque {
		vis := Rect{X: dstX, Y: dstY, W: src.Width, H: src.Height}.Intersect(buf.clip)
		for y := vis.Y; y < vis.Y+vis.H; y++ {
			rowBase := y * buf.Width
			fillCells(buf.Cells[rowBase+vis.X:rowBase+vis.X+vis.W], transparentCell())
		}
	}
	buf.blit(src, dstX, dstY)
}

func paintExtent(n *HostNode) Rect {
	r := n.rect
	if r.Empty() {
		return r
	}
	if n.style.Morph {
		if halo := morphOuterHalo(n.style, r); halo > 0 {
			return Rect{X: r.X - halo, Y: r.Y - halo, W: r.W + 2*halo, H: r.H + 2*halo}
		}
		return r
	}
	if n.style.Shadow {
		r.W++
		r.H++
	}
	return r
}

func updateChildOverflow(n *HostNode) {
	n.childOverflow = false
	if clipsChildren(n) {
		return
	}
	for _, ch := range n.children {
		if ext := paintExtent(ch); ch.childOverflow || (!ext.Empty() && ext.Intersect(n.rect) != ext) {
			n.childOverflow = true
			return
		}
	}
}

func offsetSubtreeGeometry(n *HostNode, dx, dy int) {
	if n == nil {
		return
	}
	n.rect.X += dx
	n.rect.Y += dy
	n.contentRect.X += dx
	n.contentRect.Y += dy
	n.clipRect.X += dx
	n.clipRect.Y += dy
	for _, ch := range n.children {
		offsetSubtreeGeometry(ch, dx, dy)
	}
}

func paintNode(n *HostNode, buf *Buffer, res *paintResult, skipLayer bool, inheritedFG Color) {
	if n == nil {
		return
	}
	if n.rect.Empty() && !n.childOverflow {
		return
	}
	if !skipLayer && isLayer(n) {
		paintLayerSurface(n, buf, res, false, NoColor, inheritedFG)
		return
	}
	if paintExtent(n).Intersect(buf.clipRect()).Empty() && !n.childOverflow {
		return
	}

	fg := inheritedFG
	if n.style.FG.IsSet() {
		fg = n.style.FG
	}

	// Absolute text can overlap a native image earlier in the same tree.
	// Expose the underlying cells before painting the label's background.
	if n.kind == kindText && n.style.Position == PositionAbsolute && n.text != "" && len(buf.images) > 0 {
		buf.occludeImagesInRect(n.rect.Intersect(buf.clipRect()))
	}

	if n.style.Morph {
		asymRight := false
		if n.rect.H == 1 && n.style.JustifyContent == JustifyCenter && len(n.children) > 0 {
			minX, maxX := n.rect.X+n.rect.W, n.rect.X
			for _, ch := range n.children {
				if !ch.rect.Empty() {
					minX = min(minX, ch.rect.X)
					maxX = max(maxX, ch.rect.X+ch.rect.W)
				}
			}
			if maxX > minX {
				leftGap := minX - n.rect.X
				rightGap := (n.rect.X + n.rect.W) - maxX
				asymRight = rightGap == leftGap+1
			}
		}
		paintMorphSurface(buf, n.rect, n.style, n.theme, asymRight)
		if !n.style.FG.IsSet() {
			fg = surfaceTextColor(morphVisualFromStyle(n.style, n.theme), &n.theme)
		}
	} else {
		if n.style.Shadow && !skipLayer {
			paintClassicShadow(n, buf)
		}
		if n.style.BG.IsSet() {
			if !n.style.BG.IsOpaque() {
				buf.fillRect(n.rect, n.style.BG, 0)
			} else {
				buf.fillRect(n.rect, n.style.BG, ' ')
			}
		}
		if !n.style.Border.IsZero() {
			bfg := fg
			if !bfg.IsSet() {
				bfg = DefaultColor
			}
			titleFG := n.style.FG
			if !titleFG.IsSet() {
				if n.style.BorderColors[0].IsSet() {
					titleFG = n.style.BorderColors[0]
				} else {
					titleFG = bfg
				}
			}
			buf.drawBorder(n.rect, borderSpec{
				border:     n.style.Border,
				sides:      n.style.BorderSides,
				fg:         bfg,
				sideColors: n.style.BorderColors,
				gradient:   n.style.BorderGradient,
				gradOffset: n.style.BorderGradientOffset,
				title:      n.style.BorderTitle,
				titleAlign: n.style.BorderTitleAlign,
				titleDir:   n.style.Direction,
				titleFG:    titleFG,
			})
		}
	}

	if n.cursor.Active {
		cx := n.contentRect.X + n.cursor.X
		cy := n.contentRect.Y + n.cursor.Y
		if buf.clipRect().Contains(cx, cy) && n.contentRect.Contains(cx, cy) {
			res.Cursor = cursorState{
				X:       cx,
				Y:       cy,
				Visible: true,
				Shape:   n.cursor.Shape,
				Blink:   n.cursor.Blink,
				Color:   n.cursor.Color,
			}
			res.cursorRequests++
		}
	}

	pushedClip := false
	if clipsChildren(n) || n.kind != kindBox {
		buf.pushClip(n.contentRect)
		pushedClip = true
	}

	switch n.kind {
	case kindText:
		paintText(n, buf, fg)
	case kindPixels:
		paintPixels(n, buf)
	case kindBox:
		paintChildren(n, buf, res, fg)
	}

	if pushedClip {
		buf.popClip()
	}
}

// Built-in graphics use the same host, clipping, damage and image cache as
// Pixels. Their cell representation paints at the final layout size, without
// feeding the measured size back into the component tree.
type cellGraphic interface {
	paintCells(*Buffer, Rect, *Theme)
}

type nativeGraphic interface {
	paintNative(*Framebuffer, *Theme, Capabilities)
}

func graphic(data cellGraphic, props Props) *Element {
	return &Element{tag: tagHostPixels, key: props.Key, typeID: "graphic", name: "Graphic",
		props: hostPixelsPayload{props: props, data: data}}
}

func paintPixels(n *HostNode, buf *Buffer) {
	cr := n.contentRect
	if cr.Empty() {
		return
	}
	resolved := resolveGraphicsMode(n.pixelsMode, buf.Caps)
	var native nativeGraphic
	if n.pixelsDraw == nil {
		art, ok := n.pixelsData.(cellGraphic)
		if !ok {
			return
		}
		var supported bool
		resolved, supported = isNativePixelProto(n.theme.RenderMode, buf.Caps)
		native, _ = art.(nativeGraphic)
		if !supported || native == nil {
			art.paintCells(buf, cr, &n.theme)
			return
		}
		// Native controls include their backing color in the raster. Repaint
		// when an ancestor changes the surface under an otherwise static child.
		if bg := buf.bgOr(cr.X, cr.Y, n.theme.BG); bg != n.pixelsBG {
			n.pixelsBG = bg
			n.pixelsDirty = true
		}
	}
	subW, subH := subcellDimensions(resolved, buf.Caps)
	if resolved == GraphicsKitty && native == nil && !n.pixelsStatic {
		subW, subH = kittyCanvasSubcell(cr.W, cr.H, subW, subH)
	}
	fbW, fbH := cr.W*subW, cr.H*subH
	if fbW <= 0 || fbH <= 0 {
		return
	}
	if n.pixelsFB == nil || n.pixelsFB.Width != fbW || n.pixelsFB.Height != fbH || n.pixelsDirty {
		if n.pixelsFB == nil {
			n.pixelsFB = NewFramebuffer(fbW, fbH)
		} else {
			n.pixelsFB.Resize(fbW, fbH)
		}
		if native != nil {
			th := n.theme
			th.BG = n.pixelsBG
			native.paintNative(n.pixelsFB, &th, buf.Caps)
		} else {
			n.pixelsDraw(n.pixelsFB, n.pixelsData)
		}
		n.pixelsHash, n.pixelsOpaque = n.pixelsFB.contentHashAndOpacity()
		n.pixelsDirty = false
	}
	placementID := sanitizePlacementID(uint32(n.id*16777619) ^ 0x504958)
	prevImages := len(buf.images)
	buf.drawImage(placementID, cr, n.pixelsFB, n.pixelsHash, n.pixelsOpaque, resolved)
	if native != nil && len(buf.images) > prevImages {
		buf.images[len(buf.images)-1].control = n
	}
}

const maxKittyDynamicPixels = 640_000

// kittyCanvasSubcell caps procedural Kitty Pixels canvases to an interactive ~640K-pixel budget
// using integer per-cell subpixel dimensions that preserve cell aspect ratio and exact subSourceRect
// occlusion cropping while letting the terminal GPU bilinearly scale placements to c=<cols>,r=<rows>.
func kittyCanvasSubcell(cols, rows, subW, subH int) (int, int) {
	if cols <= 0 || rows <= 0 || subW <= 4 || subH <= 8 {
		return subW, subH
	}
	total := cols * subW * rows * subH
	if total <= maxKittyDynamicPixels {
		return subW, subH
	}
	scale := math.Sqrt(float64(maxKittyDynamicPixels) / float64(total))
	nw := max(4, min(subW, int(math.Floor(float64(subW)*scale))))
	nh := max(8, min(subH, (nw*subH+subW/2)/subW))
	return nw, nh
}

func paintText(n *HostNode, buf *Buffer, inheritedFG Color) {
	n.truncated = false
	cr := n.contentRect
	if cr.Empty() {
		return
	}
	fg := n.style.FG
	if !fg.IsSet() {
		fg = inheritedFG
	}
	if !fg.IsSet() {
		fg = DefaultColor
	}

	lineX := func(width int, resolved TextDirection) int {
		free := max(0, cr.W-width)
		switch n.style.TextAlign {
		case TextCenter:
			return cr.X + free/2
		case TextRight:
			return cr.X + free
		case TextLeft:
			return cr.X
		default:
			if resolved == DirRTL {
				return cr.X + free
			}
			return cr.X
		}
	}
	if len(n.spans) > 0 {
		if n.singleLineSpans {
			n.truncated = n.spanWidth > cr.W
			if n.truncated && n.style.TextWrap == WrapTruncate {
				if n.style.Direction == DirRTL {
					lines := wrapStyledSpans(n.spans, n.style, cr.W, WrapTruncate)
					if len(lines) > 0 {
						vis, resolved := ReorderBidiSpans(lines[0].spans, lines[0].dir)
						buf.drawSpansLine(lineX(lines[0].width, resolved), cr.Y, cr.W, vis, nil, fg, NoColor)
					}
					return
				}
				buf.drawTruncatedNarrowSpans(cr.X, cr.Y, cr.W, n.spans, &n.style, fg, "…")
				return
			}
			vis, resolved := ReorderBidiSpans(n.spans, n.style.Direction)
			buf.drawSpansLine(lineX(n.spanWidth, resolved), cr.Y, cr.W, vis, &n.style, fg, NoColor)
			return
		}
		lines := wrapStyledSpans(n.spans, n.style, cr.W, n.style.TextWrap)
		if len(lines) > cr.H {
			n.truncated = true
		}
		for i, ln := range lines {
			y := cr.Y + i
			if y >= cr.Y+cr.H {
				break
			}
			if ln.width > cr.W {
				n.truncated = true
			}
			vis, resolved := ReorderBidiSpans(ln.spans, ln.dir)
			buf.drawSpansLine(lineX(ln.width, resolved), y, cr.W, vis, nil, fg, NoColor)
		}
		return
	}

	if n.text == "" {
		return
	}
	text := n.displayText()
	hasGrad := n.style.GradientFrom.IsSet() && n.style.GradientTo.IsSet()
	dir := n.style.Direction

	drawLine := func(y int, line string, lw int, lineDir TextDirection) {
		visual, resolved := ReorderBidi(line, lineDir)
		x := lineX(lw, resolved)
		if hasGrad {
			buf.drawGradientText(x, y, cr.W, visual, n.style.GradientFrom, n.style.GradientTo, NoColor, n.style.UnderlineColor, n.style.Attrs, n.style.LinkURL)
		} else {
			buf.drawText(x, y, cr.W, visual, fg, NoColor, n.style.UnderlineColor, n.style.Attrs, n.style.LinkURL)
		}
	}

	if !strings.ContainsRune(text, '\n') {
		paraDir := dir
		if paraDir == DirAuto {
			paraDir = DetectDirection(text)
		}
		tw := StringWidth(text)
		if tw <= cr.W {
			drawLine(cr.Y, text, tw, paraDir)
			return
		}
		if n.style.TextWrap == WrapNone {
			n.truncated = true
			drawLine(cr.Y, text, tw, paraDir)
			return
		}
		if n.style.TextWrap == WrapTruncate {
			n.truncated = true
			line := Truncate(text, cr.W, "…")
			drawLine(cr.Y, line, StringWidth(line), paraDir)
			return
		}
		lines := WrapText(text, cr.W, n.style.TextWrap)
		vertClipped := len(lines) > cr.H
		if vertClipped {
			n.truncated = true
		}
		for i, line := range lines {
			y := cr.Y + i
			if y >= cr.Y+cr.H {
				break
			}
			if vertClipped && i == cr.H-1 && n.style.TextWrap != WrapNone {
				line = appendEllipsis(line, cr.W)
			}
			drawLine(y, line, StringWidth(line), paraDir)
		}
		return
	}

	if (n.style.TextWrap == WrapNone || n.style.TextWrap == WrapTruncate) && widestLine(text) > cr.W {
		n.truncated = true
	}

	if dir == DirAuto {
		type directedLine struct {
			text string
			dir  TextDirection
		}
		rawParas := strings.Split(text, "\n")
		var dlines []directedLine
		for _, rp := range rawParas {
			pDir := DetectDirection(rp)
			for _, wl := range WrapText(rp, cr.W, n.style.TextWrap) {
				dlines = append(dlines, directedLine{text: wl, dir: pDir})
			}
		}
		vertClipped := len(dlines) > cr.H
		if vertClipped {
			n.truncated = true
		}
		for i, dl := range dlines {
			y := cr.Y + i
			if y >= cr.Y+cr.H {
				break
			}
			line := dl.text
			if vertClipped && i == cr.H-1 && n.style.TextWrap != WrapNone {
				line = appendEllipsis(line, cr.W)
			}
			drawLine(y, line, StringWidth(line), dl.dir)
		}
		return
	}

	lines := WrapText(text, cr.W, n.style.TextWrap)
	vertClipped := len(lines) > cr.H
	if vertClipped {
		n.truncated = true
	}
	for i, line := range lines {
		y := cr.Y + i
		if y >= cr.Y+cr.H {
			break
		}
		if vertClipped && i == cr.H-1 && n.style.TextWrap != WrapNone {
			line = appendEllipsis(line, cr.W)
		}
		drawLine(y, line, StringWidth(line), dir)
	}
}

func appendEllipsis(line string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if maxW == 1 {
		return "…"
	}
	if StringWidth(line)+1 <= maxW {
		return line + "…"
	}
	return Truncate(line, maxW-1, "") + "…"
}

func paintChildren(parent *HostNode, buf *Buffer, res *paintResult, inheritedFG Color) {
	if len(parent.children) == 0 {
		return
	}
	if !needsStackOrder(parent.children) {
		for _, ch := range parent.children {
			paintNode(ch, buf, res, false, inheritedFG)
		}
		return
	}
	var backing [stackOrderInline]*HostNode
	for _, ch := range stackOrdered(parent.children, &backing) {
		paintNode(ch, buf, res, false, inheritedFG)
	}
}

func needsStackOrder(children []*HostNode) bool {
	for _, ch := range children {
		if ch.style.ZIndex != 0 || ch.style.Position == PositionSticky {
			return true
		}
	}
	return false
}

const stackOrderInline = 16

func stackOrdered(children []*HostNode, backing *[stackOrderInline]*HostNode) []*HostNode {
	if len(children) > len(backing) {
		ordered := make([]*HostNode, len(children))
		copy(ordered, children)
		slices.SortStableFunc(ordered, compareStackOrder)
		return ordered
	}
	ordered := backing[:len(children)]
	for i, ch := range children {
		j := i
		for j > 0 && compareStackOrder(ordered[j-1], ch) > 0 {
			ordered[j] = ordered[j-1]
			j--
		}
		ordered[j] = ch
	}
	return ordered
}

func compareStackOrder(a, b *HostNode) int {
	if c := cmp.Compare(a.style.ZIndex, b.style.ZIndex); c != 0 {
		return c
	}
	sa, sb := 0, 0
	if a.style.Position == PositionSticky {
		sa = 1
	}
	if b.style.Position == PositionSticky {
		sb = 1
	}
	return sa - sb
}
