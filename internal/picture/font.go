package picture

import (
	"image"
	"math"
	"os"
	"runtime"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Bounds of what a [glyphCache] keeps.
const (
	maxGlyphBytes = 4 << 20
	maxFaces      = 64
)

// glyphSize is what a glyph counts for in a [glyphCache] beside its pixels.
const glyphSize = 128

// glyphs are the characters that have been drawn. All pictures share them.
var glyphs = glyphCache{faces: make(map[faceKey]font.Face), glyphs: make(map[glyphKey]glyph)}

// glyphKey is what the look of a character depends on, but for its color and slant.
type glyphKey struct {
	r     rune
	bold  bool
	cell  image.Point // Size of a cell in pixels.
	width int         // Width of all the cells that the character has.
}

// glyph is the pixels that a character covers.
type glyph struct {
	alpha    []uint8 // How much of each it covers, row by row.
	w, h     int
	x, y     int // Its top left corner, from the left side of its cell and the baseline.
	baseline int // Pixels from the top of the cell to the baseline.
	capitals int // Height of capital letters.
}

type faceKey struct {
	font *sfnt.Font
	size float64
}

// glyphCache draws characters with fonts, and remembers them. The main font is JetBrains Mono where it is installed, so
// that a picture looks like the terminal that it stands for. Go Mono is part of the program and takes its place on a
// machine without it. Characters that the main font does not have are drawn with other fonts of the system.
type glyphCache struct {
	mu      sync.Mutex
	buf     sfnt.Buffer
	regular *sfnt.Font
	bold    *sfnt.Font
	advance float64 // Width of the characters of the main font, as a part of its size.
	height  float64 // Height of its lines.
	faces   map[faceKey]font.Face
	glyphs  map[glyphKey]glyph
	bytes   int
}

func (g *glyphCache) get(key glyphKey) glyph {
	g.mu.Lock()
	defer g.mu.Unlock()
	if found, ok := g.glyphs[key]; ok {
		return found
	}
	drawn := g.draw(key)
	size := glyphSize + len(drawn.alpha)
	if g.bytes+size > maxGlyphBytes {
		clear(g.glyphs)
		g.bytes = 0
	}
	g.bytes += size
	g.glyphs[key] = drawn
	return drawn
}

func (g *glyphCache) draw(key glyphKey) glyph {
	if g.regular == nil {
		g.loadMain()
	}
	main := g.regular
	if key.bold {
		main = g.bold
	}
	size := g.fittingSize(key.cell)
	metrics := g.face(main, size).Metrics()
	ascent, descent := metrics.Ascent.Round(), metrics.Descent.Round()
	out := glyph{baseline: (key.cell.Y + ascent - descent) / 2, capitals: metrics.CapHeight.Round()}

	f := g.fontFor(main, key)
	if f == nil {
		out.box(key, size)
		return out
	}
	if em := f.UnitsPerEm(); f != main {
		// A font that is not made for a grid may have characters that are too wide for theirs.
		index, _ := f.GlyphIndex(&g.buf, key.r)
		wide, err := f.GlyphAdvance(&g.buf, index, fixed.I(int(em)), font.HintingNone)
		if room := float64(key.width) + 1; err == nil && float64(wide)/64/float64(em)*size > room {
			size = math.Floor(room*float64(em)*64/float64(wide)*4) / 4
		}
	}
	bounds, mask, at, advance, ok := g.face(f, size).Glyph(fixed.Point26_6{}, key.r)
	if !ok || bounds.Empty() {
		return out
	}
	out.w, out.h = bounds.Dx(), bounds.Dy()
	out.x, out.y = bounds.Min.X+(key.width-advance.Round())/2, bounds.Min.Y
	if advance == 0 {
		out.x = bounds.Min.X + key.width // A mark is drawn from the end of the character that it belongs to.
	}
	out.alpha = make([]uint8, out.w*out.h)
	for y := range out.h {
		for x := range out.w {
			_, _, _, a := mask.At(at.X+x, at.Y+y).RGBA()
			out.alpha[y*out.w+x] = uint8(a >> 8)
		}
	}
	return out
}

// box makes g the frame that stands for a character that no font has, or nothing for one that shows as nothing.
func (g *glyph) box(key glyphKey, size float64) {
	if unicode.IsSpace(key.r) || unicode.In(key.r, unicode.C, unicode.M, unicode.Z) && !unicode.Is(unicode.Co, key.r) {
		return
	}
	g.w, g.h = max(3, key.width*3/5), max(5, int(size*0.7))
	g.x, g.y = (key.width-g.w)/2, -g.h
	g.alpha = make([]uint8, g.w*g.h)
	for i := range g.alpha {
		if x, y := i%g.w, i/g.w; x == 0 || x == g.w-1 || y == 0 || y == g.h-1 {
			g.alpha[i] = 255
		}
	}
}

// loadMain finds the main font in its two weights, and measures it.
func (g *glyphCache) loadMain() {
	for _, pair := range mainFonts() {
		if regular, bold := pair[0].load(), pair[1].load(); regular != nil && bold != nil {
			g.regular, g.bold = regular, bold
			break
		}
	}
	if g.regular == nil {
		g.regular, g.bold = mustParse(gomono.TTF), mustParse(gomonobold.TTF)
	}
	// The measures of Go Mono, which stand unless the font says otherwise.
	g.advance, g.height = 0.6, 1.168
	em := fixed.I(int(g.regular.UnitsPerEm()))
	if index, err := g.regular.GlyphIndex(&g.buf, 'M'); err == nil && index != 0 {
		if wide, err := g.regular.GlyphAdvance(&g.buf, index, em, font.HintingNone); err == nil && wide > 0 {
			g.advance = float64(wide) / float64(em)
		}
	}
	if m, err := g.regular.Metrics(&g.buf, em, font.HintingNone); err == nil && m.Ascent+m.Descent > 0 {
		g.height = float64(m.Ascent+m.Descent) / float64(em)
	}
}

// fittingSize returns the size at which the characters of the main font fill a cell.
func (g *glyphCache) fittingSize(cell image.Point) float64 {
	return max(4, min(float64(cell.X)/g.advance, float64(cell.Y)/g.height))
}

// face returns f at a size in pixels.
func (g *glyphCache) face(f *sfnt.Font, size float64) font.Face {
	key := faceKey{f, size}
	if face, ok := g.faces[key]; ok {
		return face
	}
	// It only fails for options that it does not know.
	face, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if len(g.faces) >= maxFaces {
		clear(g.faces)
	}
	g.faces[key] = face
	return face
}

// fontFor returns the first font that has the character of key, or nil.
func (g *glyphCache) fontFor(main *sfnt.Font, key glyphKey) *sfnt.Font {
	has := func(f *sfnt.Font) bool {
		index, err := f.GlyphIndex(&g.buf, key.r)
		return err == nil && index != 0
	}
	switch {
	case has(main):
		return main
	case has(g.regular):
		return g.regular
	}
	first, second := otherFonts, eastAsianFonts
	if isEastAsian(key.r) {
		first, second = second, first
	}
	for _, files := range [...][]*systemFont{first(), second()} {
		for _, file := range files {
			if f := file.load(); f != nil && has(f) {
				return f
			}
		}
	}
	return nil
}

func mustParse(ttf []byte) *sfnt.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	return f
}

// systemFont is a font that may be installed. It is not read before a character is looked for in it.
type systemFont struct {
	path   string
	font   *sfnt.Font
	loaded bool
}

// load returns the font, or nil if there is none. The glyph cache is locked for it.
func (s *systemFont) load() *sfnt.Font {
	if s.loaded {
		return s.font
	}
	s.loaded = true
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil
	}
	if s.font, err = opentype.Parse(data); err == nil {
		return s.font
	}
	if all, err := opentype.ParseCollection(data); err == nil && all.NumFonts() > 0 {
		s.font, _ = all.Font(0)
	}
	return s.font
}

func systemFonts(darwin, windows, unix []string) func() []*systemFont {
	return sync.OnceValue(func() (fonts []*systemFont) {
		paths := unix
		switch runtime.GOOS {
		case "darwin":
			paths = darwin
		case "windows":
			paths = windows
		}
		for _, path := range paths {
			fonts = append(fonts, &systemFont{path: path})
		}
		return fonts
	})
}

// mainFonts returns where JetBrains Mono may be installed, in regular and in bold. It is the font that the pictures of
// Matrix are made with, and that of most terminals whose font was chosen. With and without ligatures and the icons of
// Nerd Fonts it draws text the same.
var mainFonts = sync.OnceValue(func() (pairs [][2]*systemFont) {
	home, _ := os.UserHomeDir()
	var dirs []string
	switch runtime.GOOS {
	case "darwin":
		dirs = []string{"/Library/Fonts/", home + "/Library/Fonts/"}
	case "windows":
		dirs = []string{`C:\Windows\Fonts\`, home + `\AppData\Local\Microsoft\Windows\Fonts\`}
	default:
		dirs = []string{
			"/usr/share/fonts/TTF/", "/usr/share/fonts/truetype/jetbrains-mono/", "/usr/share/fonts/jetbrains-mono/",
			"/usr/share/fonts/jetbrains-mono-fonts/", home + "/.local/share/fonts/", home + "/.fonts/",
		}
	}
	names := [...]string{"JetBrainsMono", "JetBrainsMonoNL", "JetBrainsMonoNerdFont", "JetBrainsMonoNLNerdFont"}
	for _, dir := range dirs {
		for _, name := range names {
			pairs = append(pairs, [2]*systemFont{{path: dir + name + "-Regular.ttf"}, {path: dir + name + "-Bold.ttf"}})
		}
	}
	return pairs
})

var otherFonts = systemFonts(
	[]string{
		"/System/Library/Fonts/Menlo.ttc",
		"/System/Library/Fonts/Apple Symbols.ttf",
		"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
	},
	[]string{
		`C:\Windows\Fonts\DejaVuSansMono.ttf`,
		`C:\Windows\Fonts\seguisym.ttf`,
		`C:\Windows\Fonts\arial.ttf`,
	},
	[]string{
		"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
		"/usr/share/fonts/dejavu-sans-mono-fonts/DejaVuSansMono.ttf",
		"/usr/share/fonts/TTF/JetBrainsMonoNLNerdFont-Regular.ttf",
		"/usr/share/fonts/noto/NotoSansSymbols2-Regular.ttf",
		"/usr/share/fonts/noto/NotoSansSymbols-Regular.ttf",
		"/usr/share/fonts/truetype/noto/NotoSansSymbols2-Regular.ttf",
		"/usr/share/fonts/truetype/noto/NotoSansSymbols-Regular.ttf",
		"/usr/share/fonts/noto/NotoSansHebrew-Regular.ttf",
		"/usr/share/fonts/truetype/noto/NotoSansHebrew-Regular.ttf",
		"/usr/share/fonts/noto/NotoSansArabic-Regular.ttf",
		"/usr/share/fonts/truetype/noto/NotoSansArabic-Regular.ttf",
	},
)

var eastAsianFonts = systemFonts(
	[]string{
		"/System/Library/Fonts/Hiragino Sans GB.ttc",
		"/System/Library/Fonts/AppleSDGothicNeo.ttc",
	},
	[]string{
		`C:\Windows\Fonts\YuGothM.ttc`,
		`C:\Windows\Fonts\meiryo.ttc`,
		`C:\Windows\Fonts\msgothic.ttc`,
	},
	[]string{
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
	},
)

// eastAsian are the scripts of East Asia, their punctuation, and their full-width and half-width forms, which a font
// for them draws in one style.
var eastAsian = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x1100, Hi: 0x11FF, Stride: 1}, // Jamo.
		{Lo: 0x2E80, Hi: 0x9FFF, Stride: 1}, // Radicals, punctuation, kana and ideographs.
		{Lo: 0xA960, Hi: 0xA97F, Stride: 1}, // More jamo.
		{Lo: 0xAC00, Hi: 0xD7FF, Stride: 1}, // Hangul.
		{Lo: 0xF900, Hi: 0xFAFF, Stride: 1}, // Ideographs for compatibility.
		{Lo: 0xFE30, Hi: 0xFE4F, Stride: 1}, // Vertical forms.
		{Lo: 0xFF00, Hi: 0xFFEF, Stride: 1}, // Full-width and half-width forms.
	},
	R32: []unicode.Range32{{Lo: 0x20000, Hi: 0x3FFFF, Stride: 1}}, // Rare ideographs.
}

func isEastAsian(r rune) bool {
	return unicode.Is(eastAsian, r)
}

// isMark reports whether r is drawn onto the character before it.
func isMark(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me)
}
