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
	fm    fontMetrics
	ok    bool
}

type glyphKey struct {
	r     rune
	bold  bool
	cjk   bool
	px    int
	cellW int
}

type fontAtlas struct {
	mu      sync.RWMutex
	regFont *opentype.Font
	bldFont *opentype.Font
	symFont *opentype.Font
	cjkFont *opentype.Font
	faces   map[faceKey]font.Face
	metrics map[faceKey]fontMetrics
	glyphs  map[glyphKey]cachedGlyph
}

type faceKey struct {
	bold bool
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
	a.regFont = loadFirstFont(fontPaths(fontMonoRegular))
	// With no system monospace font, fall back to the bundled Go Mono rather
	// than drawing no text at all.
	embedded := a.regFont == nil
	if embedded {
		a.regFont, _ = opentype.Parse(gomono.TTF)
	}
	a.bldFont = loadFirstFont(fontPaths(fontMonoBold))
	if a.bldFont == nil {
		a.bldFont = a.regFont
		if embedded {
			if f, err := opentype.Parse(gomonobold.TTF); err == nil {
				a.bldFont = f
			}
		}
	}
	a.symFont = loadFirstFont(fontPaths(fontSymbol))
	a.cjkFont = loadFirstFont(fontPaths(fontCJK))
	return a
}

type fontRole uint8

const (
	fontMonoRegular fontRole = iota
	fontMonoBold
	fontSymbol
	fontCJK
)

type osFontPaths struct {
	darwin  []string
	windows []string
	unix    []string
}

var fontCandidateTable = [...]osFontPaths{
	fontMonoRegular: {
		darwin:  []string{"/Library/Fonts/JetBrainsMono-Regular.ttf", "/System/Library/Fonts/SFNSMono.ttf", "/System/Library/Fonts/Menlo.ttc", "/System/Library/Fonts/Monaco.ttf"},
		windows: []string{`C:\Windows\Fonts\CascadiaMono.ttf`, `C:\Windows\Fonts\CascadiaCode.ttf`, `C:\Windows\Fonts\consola.ttf`, `C:\Windows\Fonts\lucon.ttf`},
		unix:    []string{"/usr/share/fonts/TTF/JetBrainsMonoNLNerdFont-Regular.ttf", "/usr/share/fonts/TTF/JetBrainsMono-Regular.ttf", "/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Regular.ttf", "/usr/share/fonts/TTF/DejaVuSansMono.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", "/usr/share/fonts/noto/NotoSansMono-Regular.ttf", "/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf", "/usr/share/fonts/liberation/LiberationMono-Regular.ttf"},
	},
	fontMonoBold: {
		darwin:  []string{"/Library/Fonts/JetBrainsMono-Bold.ttf", "/System/Library/Fonts/SFNSMono.ttf", "/System/Library/Fonts/Menlo.ttc"},
		windows: []string{`C:\Windows\Fonts\CascadiaMono.ttf`, `C:\Windows\Fonts\consolab.ttf`},
		unix:    []string{"/usr/share/fonts/TTF/JetBrainsMonoNLNerdFont-Bold.ttf", "/usr/share/fonts/TTF/JetBrainsMono-Bold.ttf", "/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Bold.ttf", "/usr/share/fonts/TTF/DejaVuSansMono-Bold.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf", "/usr/share/fonts/noto/NotoSansMono-Bold.ttf", "/usr/share/fonts/truetype/liberation/LiberationMono-Bold.ttf"},
	},
	fontSymbol: {
		darwin:  []string{"/System/Library/Fonts/Menlo.ttc", "/System/Library/Fonts/Apple Symbols.ttf"},
		windows: []string{`C:\Windows\Fonts\seguisym.ttf`, `C:\Windows\Fonts\DejaVuSansMono.ttf`},
		unix:    []string{"/usr/share/fonts/TTF/DejaVuSansMono.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", "/usr/share/fonts/noto/NotoSansSymbols2-Regular.ttf", "/usr/share/fonts/noto/NotoSansSymbols-Regular.ttf"},
	},
	fontCJK: {
		darwin:  []string{"/System/Library/Fonts/Hiragino Sans GB.ttc", "/System/Library/Fonts/AppleSDGothicNeo.ttc"},
		windows: []string{`C:\Windows\Fonts\YuGothM.ttc`, `C:\Windows\Fonts\meiryo.ttc`, `C:\Windows\Fonts\msgothic.ttc`},
		unix:    []string{"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc", "/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf"},
	},
}

func fontPaths(role fontRole) []string {
	entry := fontCandidateTable[role]
	switch runtime.GOOS {
	case "darwin":
		return entry.darwin
	case "windows":
		return entry.windows
	default:
		return entry.unix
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
	face, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, fontMetrics{}
	}
	m := face.Metrics()
	fm := fontMetrics{
		ascent:  m.Ascent.Round(),
		descent: m.Descent.Round(),
	}
	if len(a.faces) >= 128 {
		clear(a.faces)
		clear(a.metrics)
	}
	a.faces[k] = face
	a.metrics[k] = fm
	return face, fm
}

func copyAlphaMask(dr image.Rectangle, mask image.Image, maskp image.Point) []byte {
	gw, gh := dr.Dx(), dr.Dy()
	buf := make([]byte, gw*gh)
	if am, ok := mask.(*image.Alpha); ok {
		for y := range gh {
			srcOff := (maskp.Y+y-am.Rect.Min.Y)*am.Stride + (maskp.X - am.Rect.Min.X)
			copy(buf[y*gw:(y+1)*gw], am.Pix[srcOff:srcOff+gw])
		}
		return buf
	}
	for y := range gh {
		for x := range gw {
			_, _, _, av := mask.At(maskp.X+x, maskp.Y+y).RGBA()
			buf[y*gw+x] = uint8(av >> 8)
		}
	}
	return buf
}

func (a *fontAtlas) glyph(r rune, bold bool, cellW, cellH int) (cachedGlyph, fontMetrics) {
	px := max(8, int(float64(cellH)*0.72))
	cjk := isCJKRune(r) && a.cjkFont != nil
	gk := glyphKey{r: r, bold: bold && !cjk, cjk: cjk, px: px, cellW: cellW}
	fk := faceKey{bold: gk.bold, cjk: gk.cjk, px: px}

	a.mu.RLock()
	if g, ok := a.glyphs[gk]; ok {
		a.mu.RUnlock()
		return g, g.fm
	}
	a.mu.RUnlock()

	a.mu.Lock()
	defer a.mu.Unlock()
	if g, ok := a.glyphs[gk]; ok {
		return g, g.fm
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
	if len(a.glyphs) >= 4096 {
		clear(a.glyphs)
	}
	if !ok || mask == nil || dr.Empty() {
		cg := cachedGlyph{fm: fm, ok: false}
		a.glyphs[gk] = cg
		return cg, fm
	}

	advPx := adv.Round()
	cg := cachedGlyph{
		alpha: copyAlphaMask(dr, mask, maskp),
		w:     dr.Dx(),
		h:     dr.Dy(),
		ox:    dr.Min.X + (cellW-advPx)/2,
		oy:    dr.Min.Y,
		fm:    fm,
		ok:    true,
	}
	a.glyphs[gk] = cg
	return cg, fm
}
