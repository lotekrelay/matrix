package matrix

import (
	"image"
	"os"
	"runtime"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type cachedGlyph struct {
	alpha []byte
	w, h  int
	ox    int // draw offset from cell left
	oy    int // draw offset from baseline
	adv   int
	ok    bool
}

type glyphKey struct {
	r    rune
	bold bool
	cjk  bool
	px   int
}

type fontAtlas struct {
	mu          sync.RWMutex
	regFont     *opentype.Font
	bldFont     *opentype.Font
	sansFont    *opentype.Font
	sansRegFont *opentype.Font
	symFont     *opentype.Font
	cjkFont     *opentype.Font
	faces       map[faceKey]font.Face
	metrics     map[faceKey]fontMetrics
	glyphs      map[glyphKey]cachedGlyph
}

type faceKey struct {
	bold bool
	sans bool
	sym  bool
	cjk  bool
	px   int
}

type fontMetrics struct {
	ascent  int
	descent int
}

var (
	sharedAtlasOnce sync.Once
	sharedAtlas     *fontAtlas
)

func getSharedFontAtlas() *fontAtlas {
	sharedAtlasOnce.Do(func() {
		sharedAtlas = newFontAtlas()
	})
	return sharedAtlas
}

func newFontAtlas() *fontAtlas {
	a := &fontAtlas{
		faces:   make(map[faceKey]font.Face),
		metrics: make(map[faceKey]fontMetrics),
		glyphs:  make(map[glyphKey]cachedGlyph, 512),
	}
	a.regFont = loadFirstFont(monoRegularCandidates())
	// With no system monospace font, fall back to the bundled Go Mono rather
	// than drawing no text at all.
	embedded := a.regFont == nil
	if embedded {
		a.regFont, _ = opentype.Parse(gomono.TTF)
	}
	a.bldFont = loadFirstFont(monoBoldCandidates())
	if a.bldFont == nil {
		a.bldFont = a.regFont
		if embedded {
			if f, err := opentype.Parse(gomonobold.TTF); err == nil {
				a.bldFont = f
			}
		}
	}
	a.sansFont = loadFirstFont(sansDisplayCandidates())
	if a.sansFont == nil {
		a.sansFont = a.bldFont
	}
	a.sansRegFont = loadFirstFont(sansRegularCandidates())
	if a.sansRegFont == nil {
		a.sansRegFont = a.sansFont
	}
	a.symFont = loadFirstFont(symbolFontCandidates())
	a.cjkFont = loadFirstFont(cjkFontCandidates())
	return a
}

func symbolFontCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts/Menlo.ttc",
			"/System/Library/Fonts/Apple Symbols.ttf",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\seguisym.ttf`,
			`C:\Windows\Fonts\DejaVuSansMono.ttf`,
		}
	default:
		return []string{
			"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
			"/usr/share/fonts/noto/NotoSansSymbols2-Regular.ttf",
			"/usr/share/fonts/noto/NotoSansSymbols-Regular.ttf",
		}
	}
}

func sansDisplayCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts/SFNS.ttf",
			"/System/Library/Fonts/HelveticaNeue.ttc",
			"/Library/Fonts/Inter-Bold.ttf",
			"/Library/Fonts/Inter-SemiBold.ttf",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\segoeuib.ttf`,
			`C:\Windows\Fonts\seguisb.ttf`,
			`C:\Windows\Fonts\arialbd.ttf`,
		}
	default:
		return []string{
			"/usr/share/fonts/TTF/Inter-Bold.ttf",
			"/usr/share/fonts/inter/Inter-Bold.ttf",
			"/usr/share/fonts/TTF/Inter-SemiBold.ttf",
			"/usr/share/fonts/noto/NotoSans-Bold.ttf",
			"/usr/share/fonts/noto/NotoSans-SemiBold.ttf",
			"/usr/share/fonts/TTF/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/liberation/LiberationSans-Bold.ttf",
			"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
		}
	}
}

func sansRegularCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts/SFNS.ttf",
			"/System/Library/Fonts/HelveticaNeue.ttc",
			"/Library/Fonts/Inter-Medium.ttf",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\segoeui.ttf`,
			`C:\Windows\Fonts\arial.ttf`,
		}
	default:
		return []string{
			"/usr/share/fonts/TTF/Inter-Medium.ttf",
			"/usr/share/fonts/TTF/Inter-Regular.ttf",
			"/usr/share/fonts/noto/NotoSans-Medium.ttf",
			"/usr/share/fonts/noto/NotoSans-Regular.ttf",
			"/usr/share/fonts/TTF/DejaVuSans.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
			"/usr/share/fonts/liberation/LiberationSans-Regular.ttf",
		}
	}
}

func monoRegularCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Library/Fonts/JetBrainsMono-Regular.ttf",
			"/System/Library/Fonts/SFNSMono.ttf",
			"/System/Library/Fonts/Menlo.ttc",
			"/System/Library/Fonts/Monaco.ttf",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\CascadiaMono.ttf`,
			`C:\Windows\Fonts\CascadiaCode.ttf`,
			`C:\Windows\Fonts\consola.ttf`,
			`C:\Windows\Fonts\lucon.ttf`,
		}
	default:
		return []string{
			"/usr/share/fonts/TTF/JetBrainsMonoNLNerdFont-Regular.ttf",
			"/usr/share/fonts/TTF/JetBrainsMono-Regular.ttf",
			"/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Regular.ttf",
			"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
			"/usr/share/fonts/noto/NotoSansMono-Regular.ttf",
			"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
			"/usr/share/fonts/liberation/LiberationMono-Regular.ttf",
		}
	}
}

func monoBoldCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Library/Fonts/JetBrainsMono-Bold.ttf",
			"/System/Library/Fonts/SFNSMono.ttf",
			"/System/Library/Fonts/Menlo.ttc",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\CascadiaMono.ttf`,
			`C:\Windows\Fonts\consolab.ttf`,
		}
	default:
		return []string{
			"/usr/share/fonts/TTF/JetBrainsMonoNLNerdFont-Bold.ttf",
			"/usr/share/fonts/TTF/JetBrainsMono-Bold.ttf",
			"/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Bold.ttf",
			"/usr/share/fonts/TTF/DejaVuSansMono-Bold.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf",
			"/usr/share/fonts/noto/NotoSansMono-Bold.ttf",
			"/usr/share/fonts/truetype/liberation/LiberationMono-Bold.ttf",
		}
	}
}

func cjkFontCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/AppleSDGothicNeo.ttc",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\YuGothM.ttc`,
			`C:\Windows\Fonts\meiryo.ttc`,
			`C:\Windows\Fonts\msgothic.ttc`,
		}
	default:
		return []string{
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
		}
	}
}

func loadFirstFont(paths []string) *opentype.Font {
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if f, err := opentype.Parse(data); err == nil {
			return f
		}
		if col, err := opentype.ParseCollection(data); err == nil && col.NumFonts() > 0 {
			if f, err := col.Font(0); err == nil {
				return f
			}
		}
	}
	return nil
}

func isCJKRune(r rune) bool {
	return (r >= 0x3040 && r <= 0x30FF) ||
		(r >= 0xFF60 && r <= 0xFF9F) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0xAC00 && r <= 0xD7AF)
}

func (a *fontAtlas) faceForLocked(k faceKey) (font.Face, fontMetrics) {
	if f, ok := a.faces[k]; ok {
		return f, a.metrics[k]
	}
	src := a.regFont
	if k.cjk && a.cjkFont != nil {
		src = a.cjkFont
	} else if k.sym && a.symFont != nil {
		src = a.symFont
	} else if k.sans && !k.bold && a.sansRegFont != nil {
		src = a.sansRegFont
	} else if k.sans && a.sansFont != nil {
		src = a.sansFont
	} else if k.bold && a.bldFont != nil {
		src = a.bldFont
	}
	if src == nil {
		return nil, fontMetrics{}
	}
	size := float64(k.px)
	if k.cjk {
		size *= 0.92
	}
	hint := font.HintingFull
	if k.sans {
		hint = font.HintingNone
	}
	face, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: hint,
	})
	if err != nil {
		return nil, fontMetrics{}
	}
	m := face.Metrics()
	fm := fontMetrics{
		ascent:  m.Ascent.Round(),
		descent: m.Descent.Round(),
	}
	a.faces[k] = face
	a.metrics[k] = fm
	return face, fm
}

func (a *fontAtlas) glyph(r rune, bold bool, cellW, cellH int) (cachedGlyph, fontMetrics) {
	px := max(8, int(float64(cellH)*0.72))
	cjk := isCJKRune(r) && a.cjkFont != nil
	gk := glyphKey{r: r, bold: bold && !cjk, cjk: cjk, px: px}
	fk := faceKey{bold: gk.bold, cjk: gk.cjk, px: px}

	a.mu.RLock()
	if g, ok := a.glyphs[gk]; ok {
		fm := a.metrics[fk]
		a.mu.RUnlock()
		return g, fm
	}
	a.mu.RUnlock()

	a.mu.Lock()
	defer a.mu.Unlock()
	if g, ok := a.glyphs[gk]; ok {
		return g, a.metrics[fk]
	}

	face, fm := a.faceForLocked(fk)
	if face == nil {
		return cachedGlyph{}, fontMetrics{}
	}
	dr, mask, maskp, adv, ok := face.Glyph(fixed.P(0, 0), r)
	if !ok && cjk {
		fk.cjk = false
		face, fm = a.faceForLocked(fk)
		if face != nil {
			dr, mask, maskp, adv, ok = face.Glyph(fixed.P(0, 0), r)
		}
	}
	if (!ok || mask == nil || dr.Empty()) && r != ' ' && a.symFont != nil {
		sfk := faceKey{sym: true, px: px}
		if sface, sfm := a.faceForLocked(sfk); sface != nil {
			if sdr, smask, smaskp, sadv, sok := sface.Glyph(fixed.P(0, 0), r); sok && smask != nil && !sdr.Empty() {
				dr, mask, maskp, adv, ok, fm = sdr, smask, smaskp, sadv, sok, sfm
			}
		}
	}
	if !ok || mask == nil || dr.Empty() {
		cg := cachedGlyph{adv: adv.Round(), ok: false}
		a.glyphs[gk] = cg
		return cg, fm
	}

	gw, gh := dr.Dx(), dr.Dy()
	buf := make([]byte, gw*gh)
	if alpha, ok := mask.(*image.Alpha); ok {
		for y := range gh {
			srcOff := (maskp.Y+y-alpha.Rect.Min.Y)*alpha.Stride + (maskp.X - alpha.Rect.Min.X)
			copy(buf[y*gw:(y+1)*gw], alpha.Pix[srcOff:srcOff+gw])
		}
	} else {
		for y := range gh {
			for x := range gw {
				_, _, _, av := mask.At(maskp.X+x, maskp.Y+y).RGBA()
				buf[y*gw+x] = uint8(av >> 8)
			}
		}
	}

	advPx := adv.Round()
	ox := dr.Min.X + (cellW-advPx)/2
	cg := cachedGlyph{
		alpha: buf,
		w:     gw,
		h:     gh,
		ox:    ox,
		oy:    dr.Min.Y,
		adv:   advPx,
		ok:    true,
	}
	if len(a.glyphs) > 4096 {
		clear(a.glyphs)
	}
	a.glyphs[gk] = cg
	return cg, fm
}

// renderDisplayStringInRect alpha-blends 2x supersampled sans-serif display typography
// (plus an optional smaller baseline-aligned suffix) inside the sub-rectangle (rx,ry,rw,rh) of fb.
func (a *fontAtlas) renderDisplayStringInRect(fb *Framebuffer, text string, fg Color, suffix string, suffixFG Color, align TextAlign, rx, ry, rw, rh int, targetEmPx float64) bool {
	if a == nil || fb == nil || rw <= 0 || rh <= 0 || text == "" {
		return false
	}
	type rasterPart struct {
		x, y, w, h int
		alpha      []byte
		isSuffix   bool
	}
	copyMask := func(dr image.Rectangle, mask image.Image, maskp image.Point) []byte {
		gw, gh := dr.Dx(), dr.Dy()
		buf := make([]byte, gw*gh)
		if am, ok := mask.(*image.Alpha); ok {
			for y := range gh {
				srcOff := (maskp.Y+y-am.Rect.Min.Y)*am.Stride + (maskp.X - am.Rect.Min.X)
				copy(buf[y*gw:(y+1)*gw], am.Pix[srcOff:srcOff+gw])
			}
		} else {
			for y := range gh {
				for x := range gw {
					_, _, _, av := mask.At(maskp.X+x, maskp.Y+y).RGBA()
					buf[y*gw+x] = uint8(av >> 8)
				}
			}
		}
		return buf
	}

	// 2x supersampling with HintingNone yields crisp, non-pixelated anti-aliased curves
	// even on 1x (10x20) cell framebuffers.
	const ss = 2
	hiW, hiH := rw*ss, rh*ss

	a.mu.Lock()
	px := max(24, int(targetEmPx*ss+0.5))
	var rparts []rasterPart
	var minX, minY, maxX, maxY int
	haveInk := false

	for attempt := 0; attempt < 3; attempt++ {
		fk := faceKey{sans: true, bold: true, px: px}
		face, _ := a.faceForLocked(fk)
		if face == nil {
			a.mu.Unlock()
			return false
		}
		rparts = rparts[:0]
		haveInk = false
		var pen fixed.Int26_6
		var prev rune
		trackDelta := fixed.Int26_6(float64(px) * 0.045 * 64.0)
		for i, r := range text {
			if i > 0 {
				pen += face.Kern(prev, r) - trackDelta
			}
			dr, mask, maskp, adv, ok := face.Glyph(fixed.Point26_6{X: pen, Y: 0}, r)
			if ok && mask != nil && !dr.Empty() {
				// Copy alpha mask immediately: opentype.Face reuses its internal alpha buffer per call.
				rparts = append(rparts, rasterPart{
					x: dr.Min.X, y: dr.Min.Y, w: dr.Dx(), h: dr.Dy(),
					alpha: copyMask(dr, mask, maskp),
				})
				if !haveInk {
					minX, minY, maxX, maxY = dr.Min.X, dr.Min.Y, dr.Max.X, dr.Max.Y
					haveInk = true
				} else {
					minX = min(minX, dr.Min.X)
					minY = min(minY, dr.Min.Y)
					maxX = max(maxX, dr.Max.X)
					maxY = max(maxY, dr.Max.Y)
				}
			}
			pen += adv
			prev = r
		}
		if !haveInk {
			a.mu.Unlock()
			return false
		}
		if suffix != "" {
			spx := max(14, int(float64(px)*0.34))
			sface, _ := a.faceForLocked(faceKey{sans: true, bold: false, px: spx})
			if sface != nil {
				spen := fixed.I(maxX + max(4, px/24))
				var sprev rune
				for i, r := range suffix {
					if i > 0 {
						spen += sface.Kern(sprev, r)
					}
					dr, mask, maskp, adv, ok := sface.Glyph(fixed.Point26_6{X: spen, Y: 0}, r)
					if ok && mask != nil && !dr.Empty() {
						rparts = append(rparts, rasterPart{
							x: dr.Min.X, y: dr.Min.Y, w: dr.Dx(), h: dr.Dy(),
							alpha:    copyMask(dr, mask, maskp),
							isSuffix: true,
						})
						minX = min(minX, dr.Min.X)
						minY = min(minY, dr.Min.Y)
						maxX = max(maxX, dr.Max.X)
						maxY = max(maxY, dr.Max.Y)
					}
					spen += adv
					sprev = r
				}
			}
		}

		inkW := maxX - minX
		inkH := maxY - minY
		if inkW <= hiW-4 && inkH <= hiH-4 {
			break
		}
		scaleW := float64(max(16, hiW-4)) / float64(max(1, inkW))
		scaleH := float64(max(16, hiH-4)) / float64(max(1, inkH))
		nextPx := max(16, int(float64(px)*min(scaleW, scaleH)*0.96))
		if nextPx >= px {
			break
		}
		px = nextPx
	}
	a.mu.Unlock()

	inkW := maxX - minX
	inkH := maxY - minY
	offX := (hiW-inkW)/2 - minX
	switch align {
	case TextLeft:
		offX = -minX
	case TextRight:
		offX = hiW - inkW - minX
	}
	offY := (hiH-inkH)/2 - minY

	// Rasterize primary and suffix masks into 2x buffers, then box-filter downsample 2x2 -> 1x.
	hiMain := make([]uint8, hiW*hiH)
	var hiSuf []uint8
	if suffix != "" {
		hiSuf = make([]uint8, hiW*hiH)
	}
	for _, p := range rparts {
		dst := hiMain
		if p.isSuffix {
			dst = hiSuf
		}
		for sy := range p.h {
			dy := p.y + offY + sy
			if dy < 0 || dy >= hiH {
				continue
			}
			srcRow := sy * p.w
			dstRow := dy * hiW
			for sx := range p.w {
				al := p.alpha[srcRow+sx]
				if al == 0 {
					continue
				}
				dx := p.x + offX + sx
				if dx < 0 || dx >= hiW {
					continue
				}
				if al > dst[dstRow+dx] {
					dst[dstRow+dx] = al
				}
			}
		}
	}

	fr, fgr, fbl := fg.ResolveRGB()
	sr, sgr, sbl := suffixFG.ResolveRGB()
	pix := fb.Pix
	stride := fb.Width * 4
	for y := range rh {
		dy := ry + y
		if dy < 0 || dy >= fb.Height {
			continue
		}
		r0 := (y * ss) * hiW
		r1 := (y*ss + 1) * hiW
		dstRow := dy * stride
		for x := range rw {
			dx := rx + x
			if dx < 0 || dx >= fb.Width {
				continue
			}
			x0, x1 := x*ss, x*ss+1
			ma := (int(hiMain[r0+x0]) + int(hiMain[r0+x1]) + int(hiMain[r1+x0]) + int(hiMain[r1+x1]) + 2) >> 2
			sa := 0
			if hiSuf != nil {
				sa = (int(hiSuf[r0+x0]) + int(hiSuf[r0+x1]) + int(hiSuf[r1+x0]) + int(hiSuf[r1+x1]) + 2) >> 2
			}
			if ma == 0 && sa == 0 {
				continue
			}
			var cr, cg, cb uint8
			var ca int
			if ma >= sa {
				cr, cg, cb, ca = fr, fgr, fbl, ma
			} else {
				cr, cg, cb, ca = sr, sgr, sbl, sa
			}
			off := dstRow + dx*4
			da := int(pix[off+3])
			if da == 0 {
				pix[off] = cr
				pix[off+1] = cg
				pix[off+2] = cb
				pix[off+3] = uint8(ca)
				continue
			}
			// Porter-Duff source-over straight alpha blend onto existing framebuffer content.
			outA := ca + (da*(255-ca)+127)/255
			if outA <= 0 {
				continue
			}
			inv := 255 - ca
			pix[off] = uint8((int(cr)*ca + int(pix[off])*da*inv/255 + outA/2) / outA)
			pix[off+1] = uint8((int(cg)*ca + int(pix[off+1])*da*inv/255 + outA/2) / outA)
			pix[off+2] = uint8((int(cb)*ca + int(pix[off+2])*da*inv/255 + outA/2) / outA)
			pix[off+3] = uint8(outA)
		}
	}
	return true
}
