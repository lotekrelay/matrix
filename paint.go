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
		buf.settleImages()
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

	buf.settleImages()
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
		len(buf.links) <= maxRetainedLinks {
		buf.backed = append(buf.backed[:0], root.layerBuf.backed...)
		for _, r := range root.lastOverlayRects {
			buf.blitRect(root.layerBuf, r)
		}
		if root.layerCursor.Visible && buf.clipRect().Contains(root.layerCursor.X, root.layerCursor.Y) {
			res.Cursor = root.layerCursor
			res.cursorRequests++
		}
		return
	}

	if !valid {
		if root.layerBuf == nil {
			root.layerBuf = newBuffer(root.rect.W, root.rect.H)
		} else if root.layerBuf.Width != root.rect.W || root.layerBuf.Height != root.rect.H {
			root.layerBuf.resize(root.rect.W, root.rect.H)
		}
		root.layerBuf.Caps = buf.Caps
		root.layerBuf.clear(baseBG)
		var layerRes paintResult
		paintNode(root, root.layerBuf, &layerRes, true, baseFG)
		root.layerW, root.layerH = root.rect.W, root.rect.H
		root.layerBaseBG, root.layerFG = baseBG, baseFG
		root.layerCursor = layerRes.Cursor
		root.paintDirty = false
	}
	copyRootLayerToBuf(buf, root.layerBuf)
	if root.layerCursor.Visible && buf.clipRect().Contains(root.layerCursor.X, root.layerCursor.Y) {
		res.Cursor = root.layerCursor
		res.cursorRequests++
	}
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
			buf.occludeImagesMasked(extVis, opaqueFill.Intersect(vis), GraphicsSixel)
			if !vis.Empty() {
				if own = own.Intersect(vis); !own.Empty() {
					buf.occludeImagesMasked(own, opaqueFill.Intersect(own), GraphicsKitty)
				}
			}
		case !vis.Empty() && opaqueBG:
			buf.occludeImagesInOpaqueRect(vis)
		case !vis.Empty() && (n.kind == kindPixels || (n.kind == kindText && (n.text != "" || len(n.spans) > 0))):
			buf.occludeImagesInRect(vis)
		case !vis.Empty() && !n.style.Border.IsZero():
			for _, edge := range frameStrips(n.rect, n.rect.Inset(n.style.borderInsets())) {
				buf.occludeImagesInRect(edge.Intersect(vis))
			}
		}
	}
	for _, ch := range n.children {
		occludeOverlayTree(buf, ch)
	}
}

// paintLayer paints n as [paintNode] does, clipped to its rect, or repeats what that did the last
// time if nothing it depends on has changed.
func paintLayer(n *HostNode, buf *Buffer, res *paintResult, inheritedFG Color) {
	if n.rect.Empty() || paintExtent(n).Intersect(buf.clipRect()).Empty() {
		return
	}
	if n.style.Shadow && !n.style.Morph {
		paintClassicShadow(n, buf)
	}
	if !buf.layering {
		// A repaint region grows to cover the whole layer, so that all of it can be kept. Until
		// it does, the cells outside the region are last frame's, so wait for the retry.
		buf.notePlacement(n.rect)
		if vis := n.rect.Intersect(Rect{W: buf.Width, H: buf.Height}); buf.regionActive && vis.Intersect(buf.region) != vis {
			return
		}
	}
	if n.rect.Intersect(buf.clipRect()).Empty() {
		return
	}
	if n.layer == nil {
		n.layer, n.paintDirty = &layerCache{}, true
	}
	if n.paintDirty || !n.layer.holds(buf, n.rect, inheritedFG) {
		var layerRes paintResult
		n.layer.begin(buf, n.rect, inheritedFG)
		paintNode(n, buf, &layerRes, true, inheritedFG)
		n.layer.end(buf, layerRes.Cursor)
		n.paintDirty = false
	} else {
		n.layer.replay(buf, n.rect)
	}

	if c := n.layer.cursor; c.Visible {
		c.X, c.Y = c.X+n.rect.X, c.Y+n.rect.Y
		if buf.clipRect().Contains(c.X, c.Y) {
			res.Cursor = c
			res.cursorRequests++
		}
	}
}

// copyRootLayerToBuf makes buf a copy of src, the layer of a root that fills it.
func copyRootLayerToBuf(buf, src *Buffer) {
	buf.resetFrame()
	copy(buf.Cells, src.Cells)
	if len(src.links) > 0 {
		for i := range buf.Cells {
			if id := buf.Cells[i].linkID; id != 0 {
				buf.Cells[i].linkID = buf.internLink(src.linkURL(id))
			}
		}
	}
	buf.images = append(buf.images, src.images...)
	buf.backed = append(buf.backed, src.backed...)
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

func paintNode(n *HostNode, buf *Buffer, res *paintResult, skipLayer bool, inheritedFG Color) {
	if n == nil {
		return
	}
	if n.rect.Empty() && !n.childOverflow {
		return
	}
	if !skipLayer && isLayer(n) {
		paintLayer(n, buf, res, inheritedFG)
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
		st := n.style.drawnWith(buf.Caps.defaultColors())
		paintMorphSurface(buf, n.rect, n.clipRect, st, n.theme, asymRight)
		if !st.FG.IsSet() {
			fg = surfaceTextColor(morphVisualFromStyle(st, n.theme), n.theme)
		}
	} else {
		if n.style.Shadow && !skipLayer {
			paintClassicShadow(n, buf)
		}
		fill := n.rect
		if !n.style.Border.IsZero() {
			fill = classicBorderFillRect(n.rect, n.style.Border, n.style.BorderSides)
		}
		if n.style.BG.IsSet() && !fill.Empty() {
			if !n.style.BG.IsOpaque() {
				buf.fillRect(fill, n.style.BG, 0)
			} else {
				buf.fillRect(fill, n.style.BG, ' ')
			}
		}
		if !n.style.Border.IsZero() {
			bfg := fg
			if !bfg.IsSet() {
				bfg = DefaultColor
			}
			buf.drawBoxBorder(n.rect, &n.style, bfg)
		}
	}

	if n.props.Cursor.Active {
		cx := n.contentRect.X + n.props.Cursor.X
		cy := n.contentRect.Y + n.props.Cursor.Y
		if buf.clipRect().Contains(cx, cy) && n.contentRect.Contains(cx, cy) {
			res.Cursor = cursorState{
				X:       cx,
				Y:       cy,
				Visible: true,
				Shape:   n.props.Cursor.Shape,
				Blink:   n.props.Cursor.Blink,
				Color:   n.props.Cursor.Color,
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
		props: &hostPixelsPayload{props: props, data: data}}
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
			art.paintCells(buf, cr, n.theme)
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
			th := *n.theme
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
	buf.drawImage(placementID, cr, n.pixelsFB, n.pixelsHash, n.pixelsOpaque, resolved, false)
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

	dir, wrap := n.style.Direction, n.style.TextWrap
	if n.singleLineSpans && dir != DirRTL && len(n.levels) == 0 && !containsRTL(n.text) {
		n.truncated = n.spanWidth > cr.W
		if n.truncated && wrap == WrapTruncate {
			buf.drawTruncatedNarrowSpans(cr.X, cr.Y, cr.W, n.spans, &n.style, fg, "…")
			return
		}
		ln := textLine{width: n.spanWidth}
		buf.drawSpansLine(cr.X+ln.indent(cr.W, n.style.TextAlign), cr.Y, 0, min(ln.width, cr.W), n.spans, &n.style, fg)
		return
	}
	var few [2]textLine
	lines := few[:0]
	switch {
	case len(n.spans) > 0:
		lines = n.textLines()
	case n.text != "":
		for para, rest, more := "", n.displayText(), true; more && len(lines) <= cr.H; {
			para, rest, more = strings.Cut(rest, "\n")
			width := StringWidth(para)
			switch {
			case dir == DirRTL || width < len(para) && containsRTL(para): // ASCII is as wide as it is long.
				lines = append(lines, wrapSpans([]Span{{Text: para}}, dir, cr.W, wrap, false)...)
			case width <= cr.W || wrap == WrapNone:
				lines = append(lines, textLine{text: para, width: width})
			default:
				for _, text := range WrapText(para, cr.W, wrap) {
					lines = append(lines, textLine{text: text, width: StringWidth(text), cut: wrap == WrapTruncate})
				}
			}
		}
	}

	n.truncated = len(lines) > cr.H
	if n.truncated {
		lines = lines[:cr.H]
		if wrap != WrapNone {
			lines[cr.H-1].ellipsize(cr.W)
		}
	}
	pen := textPen{
		fg:        &fg,
		bg:        &NoColor,
		underline: &n.style.UnderlineColor,
		from:      &n.style.GradientFrom,
		to:        &n.style.GradientTo,
		attrs:     n.style.Attrs,
		linkID:    buf.internLink(n.style.LinkURL),
	}
	for i := range lines {
		ln := &lines[i]
		n.truncated = n.truncated || ln.cut || ln.width > cr.W
		x, width := cr.X+ln.indent(cr.W, n.style.TextAlign), min(ln.width, cr.W)
		if ln.toks != nil {
			buf.drawSpansLine(x, cr.Y+i, 0, width, ln.visual(), &n.style, fg)
		} else {
			pen.fadeW = width
			buf.drawText(x, cr.Y+i, width, ln.text, &pen)
		}
	}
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

// classicBorderFillRect returns the area filled by a classic box's BG color.
// Flush top/bottom edge blocks (▁/▔) and open horizontal rules (BorderTop/BorderBottom
// without enclosing left+right edges) stay on the parent background so the interior
// fill never bleeds above or below the hairline, while flush vertical bars (▎/▕) and
// four-sided classic frames retain the box background.
func classicBorderFillRect(r Rect, b Border, sides BorderSides) Rect {
	hasTop := sides.HasTop()
	hasBot := sides.HasBottom()
	hasLeft := sides.HasLeft()
	hasRight := sides.HasRight()
	horizOnly := !(hasLeft && hasRight)
	var inset Edges
	if hasTop && (b.Top == '▁' || b.Top == '▄' || horizOnly) {
		inset.Top = 1
	}
	if hasBot && (b.Bottom == '▔' || b.Bottom == '▀' || horizOnly) {
		inset.Bottom = 1
	}
	return r.Inset(inset)
}
