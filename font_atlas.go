package matrix

import (
	"image"
	"os"
	"runtime"
	"slices"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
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
	px    int
	cellW int
}

type fontAtlas struct {
	mu      sync.RWMutex
	fonts   [4]*opentype.Font // By fontRole, nil if there is none.
	lookup  sfnt.Buffer
	faces   map[faceKey]font.Face
	metrics map[faceKey]fontMetrics
	glyphs  map[glyphKey]cachedGlyph
}

type faceKey struct {
	role fontRole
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
	for role := range a.fonts {
		a.fonts[role] = loadFirstFont(fontPaths(fontRole(role)))
	}
	// With no system monospace font, fall back to the bundled Go Mono rather
	// than drawing no text at all.
	if a.fonts[fontMonoRegular] == nil {
		a.fonts[fontMonoRegular], _ = opentype.Parse(gomono.TTF)
		if a.fonts[fontMonoBold] == nil {
			a.fonts[fontMonoBold], _ = opentype.Parse(gomonobold.TTF)
		}
	}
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

// isCJKRune reports whether r belongs to the scripts of East Asia, their punctuation and their full-width
// and half-width forms, which a CJK font draws in one style.
func isCJKRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x11FF) || // Hangul Jamo
		(r >= 0x2E80 && r <= 0x9FFF) || // Radicals, punctuation, kana, Bopomofo, ideographs
		(r >= 0xA960 && r <= 0xA97F) || (r >= 0xAC00 && r <= 0xD7FF) || // Hangul
		(r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFE30 && r <= 0xFE4F) || // Compatibility forms
		(r >= 0xFF00 && r <= 0xFFEF) || // Full-width and half-width forms
		(r >= 0x20000 && r <= 0x3FFFF) // Rare ideographs
}

func (a *fontAtlas) faceForLocked(k faceKey) (font.Face, fontMetrics) {
	if f, ok := a.faces[k]; ok {
		return f, a.metrics[k]
	}
	src := a.fonts[k.role]
	if src == nil {
		return nil, fontMetrics{}
	}
	size := float64(k.px)
	if k.role == fontCJK {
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

// missingGlyph is the box drawn for a rune that no font has, or nothing if the rune has no look of its own.
func missingGlyph(r rune, fm fontMetrics, cellW, px int) cachedGlyph {
	if unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf, unicode.M, unicode.Z) {
		return cachedGlyph{}
	}
	w, h := max(3, cellW*3/5), max(5, px*3/4)
	box := cachedGlyph{alpha: make([]byte, w*h), w: w, h: h, ox: (cellW - w) / 2, oy: -h, fm: fm, ok: true}
	for i := range box.alpha {
		if x, y := i%w, i/w; x == 0 || x == w-1 || y == 0 || y == h-1 {
			box.alpha[i] = 255
		}
	}
	return box
}

// glyph returns r drawn in the first font that has it.
func (a *fontAtlas) glyph(r rune, bold bool, cellW, cellH int) cachedGlyph {
	px := max(8, int(float64(cellH)*0.72))
	gk := glyphKey{r: r, bold: bold, px: px, cellW: cellW}

	a.mu.RLock()
	if g, ok := a.glyphs[gk]; ok {
		a.mu.RUnlock()
		return g
	}
	a.mu.RUnlock()

	a.mu.Lock()
	defer a.mu.Unlock()
	if g, ok := a.glyphs[gk]; ok {
		return g
	}

	order := []fontRole{fontMonoRegular, fontSymbol, fontCJK}
	if bold {
		order = slices.Insert(order, 0, fontMonoBold)
	}
	if isCJKRune(r) {
		order = slices.Insert(order, 0, fontCJK)
	}
	if len(a.glyphs) >= 4096 {
		clear(a.glyphs)
	}
	for _, role := range order {
		if a.fonts[role] == nil {
			continue
		}
		if id, err := a.fonts[role].GlyphIndex(&a.lookup, r); err != nil || id == 0 {
			continue
		}
		face, fm := a.faceForLocked(faceKey{role, px})
		if face == nil {
			continue
		}
		dr, mask, maskp, adv, ok := face.Glyph(fixed.P(0, 0), r)
		if !ok {
			continue
		}
		cg := cachedGlyph{fm: fm}
		if !dr.Empty() {
			cg = cachedGlyph{
				alpha: copyAlphaMask(dr, mask, maskp),
				w:     dr.Dx(),
				h:     dr.Dy(),
				ox:    dr.Min.X + (cellW-adv.Round())/2,
				oy:    dr.Min.Y,
				fm:    fm,
				ok:    true,
			}
		}
		a.glyphs[gk] = cg
		return cg
	}
	_, fm := a.faceForLocked(faceKey{fontMonoRegular, px})
	a.glyphs[gk] = missingGlyph(r, fm, cellW, px)
	return a.glyphs[gk]
}
