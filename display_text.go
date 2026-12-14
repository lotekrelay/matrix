package matrix

import "strings"

// DisplayTextProps configures a [DisplayText] hero typography element.
type DisplayTextProps struct {
	// Scale sets the height in terminal rows (default 3, clamped to 2..6).
	Scale int
	// Suffix appends a smaller baseline-aligned unit (such as "%" or "ms").
	Suffix string
	// SuffixFG overrides the suffix ink color (defaults to theme FGSecondary).
	SuffixFG Color
	// FG overrides the display ink color (defaults to Role color or theme FG).
	FG Color
	// Role selects a semantic accent color when FG is unset.
	Role ColorRole
	// Align places the text inside its box: [TextLeft], [TextCenter] or [TextRight]. Left
	// unset, it follows Style.TextAlign, and is centered when that is unset too.
	Align TextAlign
	// Style applies layout overrides (width, margins, flex growth, etc.).
	Style Style
	ID    string
}

// DisplayText renders large display typography (hero numerals, focal metrics, headlines).
// In pixel mode it rasterizes crisp anti-aliased display typography with transparent
// compositing; in text mode it renders clean 2x2 geometric block typography that floats
// transparently over any underlying surface.
func DisplayText(text string, props ...DisplayTextProps) *Element {
	var p DisplayTextProps
	if len(props) > 0 {
		p = props[0]
	}
	return displayTextComp(displayTextArgs{Text: text, Props: p})
}

type displayTextArgs struct {
	Text  string
	Props DisplayTextProps
}

var displayTextComp = Component(func(c *Ctx, a displayTextArgs) Node {
	p := a.Props
	scale := p.Scale
	if scale <= 0 {
		scale = 3
	}
	scale = max(2, min(6, scale))

	st := p.Style
	if st.Height.IsAuto() {
		st.Height = Cells(scale)
	}
	if st.Width.IsAuto() {
		w := displayTextIntrinsicWidth(a.Text, scale)
		if p.Suffix != "" {
			w += len([]rune(p.Suffix)) + 1
		}
		st.Width = Cells(w)
	}

	align := p.Align
	if align == TextAuto {
		align = p.Style.TextAlign
	}
	return graphic(displayTextGraphic{
		Text:     a.Text,
		Suffix:   p.Suffix,
		SuffixFG: p.SuffixFG,
		Scale:    scale,
		FG:       p.FG,
		Role:     p.Role,
		Align:    align,
	}, Props{ID: p.ID, Style: st})
})

func displayTextIntrinsicWidth(text string, scale int) int {
	if text == "" {
		return 1
	}
	runes := []rune(text)
	if scale <= 2 {
		// Compact 2-row display digits: 3 cells per char + 1 cell gap.
		w := 0
		for i, r := range runes {
			if i > 0 {
				w++
			}
			w += displayGlyphCols2(r)
		}
		return max(2, w)
	}
	// 3-row geometric display digits: 4 cells per digit + 1 cell gap, scaling proportionally above 3.
	w := 0
	for i, r := range runes {
		if i > 0 {
			w++
		}
		w += displayGlyphCols3(r)
	}
	if scale > 3 {
		w = (w * scale) / 3
	}
	return max(3, w)
}

type displayTextGraphic struct {
	Text     string
	Suffix   string
	SuffixFG Color
	Scale    int
	FG       Color
	Role     ColorRole
	Align    TextAlign
}

// align is where the text sits in its box. Display text is centered unless told otherwise.
func (d displayTextGraphic) align() TextAlign {
	if d.Align == TextAuto {
		return TextCenter
	}
	return d.Align
}

func (d displayTextGraphic) resolveFG(th *Theme) Color {
	if d.FG.IsSet() && !d.FG.IsDefault() {
		return d.FG
	}
	if d.Role != RoleDefault {
		return th.RoleColor(d.Role)
	}
	return th.FG
}

func (d displayTextGraphic) resolveSuffixFG(th *Theme) Color {
	if d.SuffixFG.IsSet() && !d.SuffixFG.IsDefault() {
		return d.SuffixFG
	}
	return Mix(th.FG, th.BG, 0.48)
}

func (d displayTextGraphic) paintNative(fb *Framebuffer, th *Theme, _ Capabilities) {
	if fb == nil || d.Text == "" {
		return
	}
	fg := d.resolveFG(th)
	sfg := d.resolveSuffixFG(th)
	align := d.align()
	atlas := getSharedFontAtlas()
	if atlas == nil {
		return
	}
	var targetEm float64
	switch d.Scale {
	case 2:
		targetEm = 34.0
	case 3:
		targetEm = 45.0
	case 4:
		targetEm = 66.0
	default:
		targetEm = float64(fb.Height) * 0.82
	}
	atlas.renderDisplayStringInRect(fb, d.Text, fg, d.Suffix, sfg, align, 0, 0, fb.Width, fb.Height, targetEm)
}

func (d displayTextGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	if buf == nil || r.Empty() || d.Text == "" {
		return
	}
	fg := d.resolveFG(th)
	sfg := d.resolveSuffixFG(th)
	align := d.align()

	// Match text-mode numeral height to pixel-mode cap height (~0.70*em):
	// Scale <= 2 -> 2-row compact; Scale == 3 -> crisp 5-subpixel sleek digits (3 open bars, 55x50px);
	// Scale == 4 -> 3-row hero quadFont3 (85x60px); Scale >= 5 -> 4-row quadFont4.
	effScale := d.Scale
	if effScale <= 0 {
		effScale = 3
	}
	var bitmap [][]byte
	switch {
	case effScale <= 2 || r.H <= 2:
		bitmap = buildQuadrantBitmap2(d.Text)
	case effScale == 3:
		bitmap = buildQuadrantBitmap3Compact(d.Text)
	case effScale == 4 || r.H == 3:
		bitmap = buildQuadrantBitmap3(d.Text)
	default:
		bitmap = buildQuadrantBitmap4(d.Text)
	}
	if len(bitmap) == 0 {
		full := d.Text + d.Suffix
		free := max(0, r.W-StringWidth(full))
		tx := r.X + free/2
		switch align {
		case TextLeft:
			tx = r.X
		case TextRight:
			tx = r.X + free
		}
		ty := r.Y + r.H/2
		buf.DrawText(tx, ty, r.X+r.W-tx, full, fg, NoColor, NoColor, AttrBold, "")
		return
	}

	subH := len(bitmap)
	subW := len(bitmap[0])
	cellsW := (subW + 1) / 2
	cellsH := (subH + 1) / 2
	sufRunes := []rune(d.Suffix)
	totalW := cellsW + len(sufRunes)

	ox := r.X + (r.W-totalW)/2
	switch align {
	case TextLeft:
		ox = r.X
	case TextRight:
		ox = r.X + r.W - totalW
	}
	oy := r.Y + (r.H-cellsH)/2
	clip := buf.Clip()

	for cy := range cellsH {
		y := oy + cy
		if y < clip.Y || y >= clip.Y+clip.H {
			continue
		}
		sy0, sy1 := cy*2, cy*2+1
		for cx := range cellsW {
			x := ox + cx
			if x < clip.X || x >= clip.X+clip.W {
				continue
			}
			sx0, sx1 := cx*2, cx*2+1
			var mask uint8
			if sy0 < subH && sx0 < subW && bitmap[sy0][sx0] != 0 {
				mask |= 1
			}
			if sy0 < subH && sx1 < subW && bitmap[sy0][sx1] != 0 {
				mask |= 2
			}
			if sy1 < subH && sx0 < subW && bitmap[sy1][sx0] != 0 {
				mask |= 4
			}
			if sy1 < subH && sx1 < subW && bitmap[sy1][sx1] != 0 {
				mask |= 8
			}
			if mask == 0 {
				continue
			}
			outerBG := buf.At(x, y).BG
			buf.SetCell(x, y, Cell{
				Rune:  quadrantGlyphs[mask],
				Width: 1,
				FG:    fg,
				BG:    outerBG,
			})
		}
	}
	if len(sufRunes) > 0 {
		sy := oy + cellsH - 1
		if sy >= clip.Y && sy < clip.Y+clip.H {
			for i, sr := range sufRunes {
				sx := ox + cellsW + i
				if sx >= clip.X && sx < clip.X+clip.W {
					buf.SetCell(sx, sy, Cell{
						Rune:  sr,
						Width: 1,
						FG:    sfg,
						BG:    buf.At(sx, sy).BG,
					})
				}
			}
		}
	}
}

// 3-row (8x6 sub-pixel = 4x3 cells, 10px uniform stroke weight, 5px rounded corners) geometric glyphs.
var quadFont3 = map[rune][]string{
	'0': {
		".######.",
		"##....##",
		"##....##",
		"##....##",
		"##....##",
		".######.",
	},
	'1': {
		"..##..",
		".###..",
		"..##..",
		"..##..",
		"..##..",
		"######",
	},
	'2': {
		".######.",
		"##....##",
		"....###.",
		"..###...",
		"##......",
		"########",
	},
	'3': {
		".######.",
		"......##",
		"..#####.",
		"......##",
		"##....##",
		".######.",
	},
	'4': {
		"##....##",
		"##....##",
		"########",
		"......##",
		"......##",
		"......##",
	},
	'5': {
		"########",
		"##......",
		"#######.",
		"......##",
		"##....##",
		".######.",
	},
	'6': {
		".######.",
		"##......",
		"#######.",
		"##....##",
		"##....##",
		".######.",
	},
	'7': {
		"########",
		"......##",
		"....##..",
		"...##...",
		"..##....",
		"..##....",
	},
	'8': {
		".######.",
		"##....##",
		".######.",
		"##....##",
		"##....##",
		".######.",
	},
	'9': {
		".######.",
		"##....##",
		".#######",
		"......##",
		"##....##",
		".######.",
	},
	'%': {
		"##...##.",
		"....##..",
		"...##...",
		"..##....",
		".##...##",
		"........",
	},
	'.': {
		"..",
		"..",
		"..",
		"..",
		"..",
		"##",
	},
	':': {
		"..",
		"##",
		"..",
		"..",
		"##",
		"..",
	},
	'-': {
		"......",
		"......",
		"######",
		"......",
		"......",
		"......",
	},
	'−': {
		"......",
		"......",
		"######",
		"......",
		"......",
		"......",
	},
	'+': {
		"......",
		"..##..",
		"######",
		"..##..",
		"......",
		"......",
	},
	' ': {
		"....",
		"....",
		"....",
		"....",
		"....",
		"....",
	},
}

// 2-row (5x4 sub-pixel = 2.5x2 cells -> compact ~55x40px geometric digits matching 46px web typography).
var quadFont2 = map[rune][]string{
	'0': {".###.", "##.##", "##.##", ".###."},
	'1': {".##.", "###.", ".##.", "####"},
	'2': {".###.", "...##", ".##..", "#####"},
	'3': {".###.", "..##.", "...##", ".###."},
	'4': {"##.##", "#####", "...##", "...##"},
	'5': {"#####", "####.", "...##", "####."},
	'6': {".###.", "####.", "##.##", ".###."},
	'7': {"#####", "...##", "..##.", "..##."},
	'8': {".###.", ".###.", "##.##", ".###."},
	'9': {".###.", ".####", "...##", ".###."},
	'%': {"##..#", "..##.", ".##..", "#..##"},
	'.': {"..", "..", "..", "##"},
	'-': {"....", "####", "....", "...."},
	'−': {"....", "####", "....", "...."},
	'+': {".##.", "####", ".##.", "...."},
	' ': {"..", "..", "..", ".."},
}

func displayGlyphCols3(r rune) int {
	if g, ok := quadFont3[r]; ok && len(g) > 0 {
		return (len(g[0]) + 1) / 2
	}
	return 3
}

func displayGlyphCols2(r rune) int {
	if g, ok := quadFont2[r]; ok && len(g) > 0 {
		return (len(g[0]) + 1) / 2
	}
	return 2
}

func buildQuadrantBitmap(text string, table map[rune][]string, rows, gapSub int) [][]byte {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var glyphs [][]string
	totalW := 0
	for i, r := range text {
		g, ok := table[r]
		if !ok {
			return nil
		}
		if i > 0 {
			totalW += gapSub
		}
		totalW += len(g[0])
		glyphs = append(glyphs, g)
	}
	out := make([][]byte, rows)
	for y := range rows {
		out[y] = make([]byte, totalW)
	}
	x := 0
	for i, g := range glyphs {
		if i > 0 {
			x += gapSub
		}
		gw := len(g[0])
		for y := range min(rows, len(g)) {
			row := g[y]
			for sx := 0; sx < gw && sx < len(row); sx++ {
				if row[sx] != '.' && row[sx] != ' ' {
					out[y][x+sx] = 1
				}
			}
		}
		x += gw
	}
	return out
}

func buildQuadrantBitmap4(text string) [][]byte {
	return buildQuadrantBitmap(text, quadFont4, 8, 2)
}

func buildQuadrantBitmap3(text string) [][]byte {
	return buildQuadrantBitmap(text, quadFont3, 6, 2)
}

func buildQuadrantBitmap3Compact(text string) [][]byte {
	return buildQuadrantBitmap(text, quadFont3Compact, 6, 1)
}

func buildQuadrantBitmap2(text string) [][]byte {
	return buildQuadrantBitmap(text, quadFont2, 4, 1)
}

// 3-row compact (5x5 active sub-pixels inside 6 rows = ~25x50px per digit):
// preserves 3 distinct horizontal bars and 2 open gaps (clean 2/3/5/6/8/9) at compact scale.
var quadFont3Compact = map[rune][]string{
	'0': {".....", ".###.", "#...#", "#...#", "#...#", ".###."},
	'1': {".....", "..#..", ".##..", "..#..", "..#..", "#####"},
	'2': {".....", ".###.", "#...#", "..##.", ".#...", "#####"},
	'3': {".....", ".###.", "....#", ".###.", "....#", ".###."},
	'4': {".....", "#...#", "#...#", "#####", "....#", "....#"},
	'5': {".....", "#####", "#....", "####.", "....#", "####."},
	'6': {".....", ".###.", "#....", "####.", "#...#", ".###."},
	'7': {".....", "#####", "....#", "...#.", "..#..", "..#.."},
	'8': {".....", ".###.", "#...#", ".###.", "#...#", ".###."},
	'9': {".....", ".###.", "#...#", ".####", "....#", ".###."},
	'%': {".....", "#..#.", "..#..", ".#...", "#..#.", "....."},
	'.': {"..", "..", "..", "..", "..", "##"},
	':': {"..", "..", "##", "..", "##", ".."},
	'-': {"....", "....", "....", "####", "....", "...."},
	'−': {"....", "....", "....", "####", "....", "...."},
	'+': {"...", "...", ".#.", "###", ".#.", "..."},
	' ': {"...", "...", "...", "...", "...", "..."},
}

// 4-row (10x8 sub-pixel = 5x4 cells) hero geometric glyphs for Scale >= 4.
var quadFont4 = map[rune][]string{
	'0': {
		".########.",
		"###....###",
		"##......##",
		"##......##",
		"##......##",
		"##......##",
		"###....###",
		".########.",
	},
	'1': {
		"...##...",
		"..###...",
		".####...",
		"...##...",
		"...##...",
		"...##...",
		"...##...",
		"########",
	},
	'2': {
		".########.",
		"##......##",
		"........##",
		".....####.",
		"...####...",
		".###......",
		"##........",
		"##########",
	},
	'3': {
		".########.",
		"##......##",
		"........##",
		"...######.",
		"........##",
		"........##",
		"##......##",
		".########.",
	},
	'4': {
		"##......##",
		"##......##",
		"##......##",
		"##########",
		"........##",
		"........##",
		"........##",
		"........##",
	},
	'5': {
		"##########",
		"##........",
		"##........",
		"########..",
		"........##",
		"........##",
		"##......##",
		".########.",
	},
	'6': {
		".########.",
		"##......##",
		"##........",
		"########..",
		"##......##",
		"##......##",
		"##......##",
		".########.",
	},
	'7': {
		"##########",
		"........##",
		".......##.",
		"......##..",
		".....##...",
		"....##....",
		"....##....",
		"....##....",
	},
	'8': {
		".########.",
		"##......##",
		"##......##",
		".########.",
		"##......##",
		"##......##",
		"##......##",
		".########.",
	},
	'9': {
		".########.",
		"##......##",
		"##......##",
		".#########",
		"........##",
		"........##",
		"##......##",
		".########.",
	},
	'%': {
		"##.....##.",
		"##....##..",
		".....##...",
		"....##....",
		"...##.....",
		"..##......",
		".##....##.",
		".......##.",
	},
	'.': {"..", "..", "..", "..", "..", "..", "##", "##"},
	':': {"..", "..", "##", "..", "..", "##", "..", ".."},
	'-': {"........", "........", "........", "########", "########", "........", "........", "........"},
	'−': {"........", "........", "........", "########", "########", "........", "........", "........"},
	'+': {"........", "...##...", "...##...", "########", "########", "...##...", "...##...", "........"},
	' ': {"....", "....", "....", "....", "....", "....", "....", "...."},
}
