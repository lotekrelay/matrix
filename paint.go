package matrix

import (
	"cmp"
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
	LayerHits      int
	LayerRepaints  int
	Incremental    bool
	PixelsOnly     bool
	CellsPainted   int
	cursorRequests int
}

func paintTree(root *HostNode, portals []*HostNode, buf *Buffer, baseBG, baseFG Color, highlight *Rect) paintResult {
	var res paintResult
	var hl Rect
	if highlight != nil {
		hl = *highlight
	}
	if !baseFG.IsSet() {
		baseFG = DefaultColor
	}
	if root == nil {
		buf.Clear(baseBG)
		paintOverlays(nil, orderPortals(nil, portals), buf, baseFG, &res)
		paintHighlight(buf, hl)
		return res
	}

	fr := root.frame
	if fr == nil {
		fr = &paintFrame{}
		root.frame = fr
	}
	fr.ordered = orderPortals(fr.ordered[:0], portals)
	overlays := fr.ordered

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
	if hl != fr.highlight {
		if d.add(fr.highlight) {
			d.nonPixels = true
		}
		if d.add(hl) {
			d.nonPixels = true
		}
	}
	fr.damage = d.rects

	incremental := fr.buf == buf && buf.retained(fr.token) && !buf.externalDirty &&
		fr.w == buf.Width && fr.h == buf.Height && fr.baseBG == baseBG && fr.baseFG == baseFG &&
		fr.caps == buf.Caps && !root.style.Layer
	if incremental {
		pixelsOnly := !d.nonPixels && len(fr.damage) > 0
		incremental = paintDamage(root, overlays, buf, baseBG, baseFG, hl, fr, pixelsOnly, &res)
	}
	if incremental {
		res.Incremental = true
		root.lastCompositeBuf = nil
		root.lastOverlayRects = root.lastOverlayRects[:0]
		root.layerBuf = nil
	} else {
		res = paintResult{CellsPainted: buf.Width * buf.Height}
		paintFull(root, overlays, buf, baseBG, baseFG, hl, &res)
	}

	fr.buf, fr.w, fr.h, fr.baseBG, fr.baseFG, fr.caps = buf, buf.Width, buf.Height, baseBG, baseFG, buf.Caps
	fr.cursor, fr.cursorRequests = res.Cursor, res.cursorRequests
	fr.highlight = hl
	kept := len(fr.overlays)
	fr.overlays = append(fr.overlays[:0], overlays...)
	if len(fr.overlays) < kept {
		clear(fr.overlays[len(fr.overlays):kept])
	}
	clear(fr.ordered)
	fr.token = buf.retain()
	return res
}

func paintFull(root *HostNode, overlays []*HostNode, buf *Buffer, baseBG, baseFG Color, highlight Rect, res *paintResult) {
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
		buf.Clear(baseBG)
		paintNode(root, buf, res, false, baseFG)
	}

	var curOverlays []Rect
	if rootLayer {
		curOverlays = root.lastOverlayRects[:0]
	}
	paintOverlays(&curOverlays, overlays, buf, baseFG, res)
	if !highlight.Empty() {
		paintHighlight(buf, highlight)
		curOverlays = append(curOverlays, highlight)
	}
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
			collectOverlayBounds(p, buf.Clip(), Rect{}, bounds)
		}
	}
}

func paintHighlight(buf *Buffer, r Rect) {
	if r.Empty() {
		return
	}
	hlBG := NeoBlueDark.Alpha(0.28)
	hlFG := NeoBlueDark
	buf.FillRect(r, hlBG, 0)
	occludeBorderEdges(buf, r, BorderAll, buf.Clip())
	buf.DrawBorder(r, BorderSingle, BorderAll, hlFG, NoColor, "", TextLeft, hlFG)
}

func collectOverlayBounds(n *HostNode, clip, covered Rect, out *[]Rect) {
	if n == nil || (n.rect.Empty() && !n.childOverflow) {
		return
	}
	if paintExtent(n).Intersect(clip).Empty() && !n.childOverflow {
		return
	}
	layer := n.style.Layer && (!n.style.BG.IsSet() || n.style.BG.IsOpaque())
	if layer || n.style.Morph || n.style.BG.IsSet() || n.style.Border != BorderNone || n.style.Shadow || n.kind != kindBox {
		if vis := paintExtent(n).Intersect(clip); !vis.Empty() && vis.Intersect(covered) != vis {
			*out = append(*out, vis)
			covered = vis
		}
	}
	if layer || n.kind != kindBox {
		return
	}
	if n.style.Overflow == OverflowHidden || n.style.Overflow == OverflowScroll {
		clip = clip.Intersect(n.contentRect)
	}
	for _, ch := range n.children {
		collectOverlayBounds(ch, clip, covered, out)
	}
}

func paintRootLayerSurface(root *HostNode, buf *Buffer, res *paintResult, baseBG, baseFG Color) bool {
	if len(buf.images) > 0 {
		clear(buf.images)
		buf.images = buf.images[:0]
	}

	valid := !root.paintDirty &&
		root.layerBuf != nil &&
		root.layerW == root.rect.W &&
		root.layerH == root.rect.H &&
		root.layerBuf.Caps == buf.Caps &&
		root.layerBaseBG == baseBG && root.layerFG == baseFG

	if valid && !buf.externalDirty && root.lastCompositeBuf == buf && len(root.layerBuf.images) == 0 {
		res.LayerHits++
		for _, r := range root.lastOverlayRects {
			buf.BlitRect(root.layerBuf, r)
		}
		if root.layerCursor.Visible && buf.Clip().Contains(root.layerCursor.X, root.layerCursor.Y) {
			res.Cursor = root.layerCursor
			res.cursorRequests++
		}
		return true
	}

	paintLayerSurface(root, buf, res, true, baseBG, baseFG)
	buf.externalDirty = false
	root.lastCompositeBuf = buf
	return true
}

func occludeOverlayTree(buf *Buffer, n *HostNode) {
	if n == nil || len(buf.images) == 0 || (n.rect.Empty() && !n.childOverflow) {
		return
	}
	vis := n.rect.Intersect(n.clipRect).Intersect(buf.Clip())
	if !vis.Empty() {
		opaqueBG := n.style.BG.IsSet() && n.style.BG.IsOpaque()
		switch {
		case n.style.Morph:
			own := morphOcclusionRect(buf, n.rect, n.style, n.theme).Intersect(vis)
			buf.occludeProtocolImagesInRect(vis, GraphicsSixel)
			if !own.Empty() {
				buf.occludeProtocolImagesInRect(own, GraphicsKitty)
			}
		case opaqueBG || n.kind == kindPixels || (n.kind == kindText && (n.text != "" || len(n.spans) > 0)):
			buf.occludeImagesInRect(vis)
		case n.style.Border != BorderNone:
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
	if !isRoot && paintExtent(n).Intersect(buf.Clip()).Empty() {
		return
	}

	if !isRoot && n.style.Shadow && !n.style.Morph {
		sc := n.style.ShadowColor
		if !sc.IsSet() {
			sc = n.theme.ShadowDark.Alpha(0.65)
		}
		buf.DrawShadow(n.rect, sc)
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

	if valid {
		res.LayerHits++
	} else {
		res.LayerRepaints++
		if n.layerBuf == nil {
			n.layerBuf = NewBuffer(n.rect.W, n.rect.H)
		} else if n.layerBuf.Width != n.rect.W || n.layerBuf.Height != n.rect.H {
			n.layerBuf.Resize(n.rect.W, n.rect.H)
		}
		n.layerBuf.Caps = buf.Caps
		if isRoot {
			n.layerBuf.Clear(baseBG)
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
		res.LayerHits += layerRes.LayerHits
		res.LayerRepaints += layerRes.LayerRepaints

		n.layerW = n.rect.W
		n.layerH = n.rect.H
		n.layerBaseBG, n.layerFG = baseBG, inheritedFG
		n.layerCursor = layerRes.Cursor
		n.paintDirty = false
	}

	buf.Blit(n.layerBuf, n.rect.X, n.rect.Y)
	if !isRoot {
		buf.restoreContinuations(n.layerBuf, n.rect.X, n.rect.Y)
	}

	if n.layerCursor.Visible {
		cx := n.layerCursor.X + n.rect.X
		cy := n.layerCursor.Y + n.rect.Y
		if buf.Clip().Contains(cx, cy) {
			c := n.layerCursor
			c.X, c.Y = cx, cy
			res.Cursor = c
			res.cursorRequests++
		}
	}
}

func paintExtent(n *HostNode) Rect {
	r := n.rect
	if n.style.Shadow && !n.style.Morph && !r.Empty() {
		r.W++
		r.H++
	}
	return r
}

func updateChildOverflow(n *HostNode) {
	n.childOverflow = false
	if n.style.Overflow == OverflowHidden || n.style.Overflow == OverflowScroll {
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
	if !skipLayer && n.style.Layer && (!n.style.BG.IsSet() || n.style.BG.IsOpaque()) {
		paintLayerSurface(n, buf, res, false, NoColor, inheritedFG)
		return
	}
	if paintExtent(n).Intersect(buf.Clip()).Empty() && !n.childOverflow {
		return
	}

	fg := inheritedFG
	if n.style.FG.IsSet() {
		fg = n.style.FG
	}

	// Absolute text can overlap a native image earlier in the same tree.
	// Expose the underlying cells before painting the label's background.
	if n.kind == kindText && n.style.Position == PositionAbsolute && n.text != "" && len(buf.images) > 0 {
		buf.occludeImagesInRect(n.rect.Intersect(buf.Clip()))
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
			sc := n.style.ShadowColor
			if !sc.IsSet() {
				sc = n.theme.ShadowDark.Alpha(0.65)
			}
			buf.DrawShadow(n.rect, sc)
		}
		if n.style.BG.IsSet() {
			if !n.style.BG.IsOpaque() {
				buf.FillRect(n.rect, n.style.BG, 0)
			} else {
				buf.FillRect(n.rect, n.style.BG, ' ')
			}
		}
		if n.style.Border != BorderNone {
			bfg := n.style.BorderColor
			if !bfg.IsSet() {
				bfg = fg
			}
			if !bfg.IsSet() {
				bfg = DefaultColor
			}
			titleFG := n.style.FG
			if !titleFG.IsSet() {
				titleFG = bfg
			}
			buf.DrawBorder(
				n.rect,
				n.style.Border,
				n.style.BorderSides,
				bfg,
				NoColor,
				n.style.BorderTitle,
				n.style.BorderTitleAlign,
				titleFG,
			)
		}
	}

	if n.cursor.Active {
		cx := n.contentRect.X + n.cursor.X
		cy := n.contentRect.Y + n.cursor.Y
		if buf.Clip().Contains(cx, cy) && n.contentRect.Contains(cx, cy) {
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
	if n.style.Overflow == OverflowHidden || n.style.Overflow == OverflowScroll || n.kind != kindBox {
		buf.PushClip(n.contentRect)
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
		buf.PopClip()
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
	return &Element{kind: kindHostPixels, key: props.Key, typeID: "graphic", name: "Graphic",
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
		bg := buf.At(cr.X, cr.Y).BG
		if !bg.IsSet() || bg.IsDefault() {
			bg = n.theme.BG
		}
		if bg != n.pixelsBG {
			n.pixelsBG = bg
			n.pixelsDirty = true
		}
	}
	subW, subH := subcellDimensions(resolved, buf.Caps)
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
		n.pixelsHash = n.pixelsFB.ContentHash()
		n.pixelsDirty = false
	}
	placementID := sanitizePlacementID(uint32(n.id*16777619) ^ 0x504958)
	buf.drawImagePrehashed(placementID, cr, n.pixelsFB, n.pixelsHash, resolved)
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

	lineX := func(width int) int {
		free := max(0, cr.W-width)
		switch n.style.TextAlign {
		case TextCenter:
			return cr.X + free/2
		case TextRight:
			return cr.X + free
		default:
			return cr.X
		}
	}
	if len(n.spans) > 0 {
		if n.singleLineSpans {
			n.truncated = n.spanWidth > cr.W
			buf.drawSpansLine(lineX(n.spanWidth), cr.Y, cr.W, n.spans, &n.style, fg, NoColor)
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
			buf.DrawSpansLine(lineX(ln.width), y, cr.W, ln.spans, fg, NoColor)
		}
		return
	}

	if n.text == "" {
		return
	}
	text := n.displayText()
	hasGrad := n.style.GradientFrom.IsSet() && n.style.GradientTo.IsSet()

	drawLine := func(y int, line string, lw int) {
		x := lineX(lw)
		if hasGrad {
			buf.DrawGradientText(x, y, cr.W, line, n.style.GradientFrom, n.style.GradientTo, NoColor, n.style.UnderlineColor, n.style.Attrs, n.style.LinkURL)
		} else {
			buf.DrawText(x, y, cr.W, line, fg, NoColor, n.style.UnderlineColor, n.style.Attrs, n.style.LinkURL)
		}
	}

	if !strings.ContainsRune(text, '\n') {
		tw := StringWidth(text)
		if tw <= cr.W {
			drawLine(cr.Y, text, tw)
			return
		}
		if n.style.TextWrap == WrapNone {
			n.truncated = true
			drawLine(cr.Y, text, tw)
			return
		}
		if n.style.TextWrap == WrapTruncate {
			n.truncated = true
			line := Truncate(text, cr.W, "…")
			drawLine(cr.Y, line, StringWidth(line))
			return
		}
	}

	if (n.style.TextWrap == WrapNone || n.style.TextWrap == WrapTruncate) && widestLine(text) > cr.W {
		n.truncated = true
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
		drawLine(y, line, StringWidth(line))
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
