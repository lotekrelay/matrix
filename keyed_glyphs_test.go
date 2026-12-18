package matrix_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

// keyedCaps is a truecolor terminal that rasterizes a glyph for every pair of colors, as
// xterm.js does.
func keyedCaps() m.Capabilities {
	return m.Capabilities{ColorProfile: m.ProfileTrueColor, SyncOutput: true, MouseSGR: true, ColorKeyedGlyphs: true}
}

func TestColorKeyedGlyphsDetection(t *testing.T) {
	cases := []struct {
		name string
		env  []string
		want bool
	}{
		{"vscode", []string{"TERM=xterm-256color", "TERM_PROGRAM=vscode"}, true},
		{"vscode_fork_by_injection", []string{"TERM=xterm-256color", "VSCODE_INJECTION=1"}, true},
		{"hyper", []string{"TERM=xterm-256color", "TERM_PROGRAM=Hyper"}, true},
		{"tabby", []string{"TERM=xterm-256color", "TERM_PROGRAM=Tabby"}, true},
		{"xterm", []string{"TERM=xterm-256color"}, false},
		{"kitty", []string{"TERM=xterm-kitty", "KITTY_WINDOW_ID=1"}, false},
		{"ghostty", []string{"TERM=xterm-ghostty"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := m.DetectCapabilitiesEnv(tc.env).ColorKeyedGlyphs; got != tc.want {
				t.Fatalf("DetectCapabilitiesEnv(%v).ColorKeyedGlyphs = %v, want %v", tc.env, got, tc.want)
			}
		})
	}

	// A terminal that only names itself when asked is recognized from its XTVERSION reply.
	for name, want := range map[string]bool{"xterm.js(5.5.0)": true, "kitty(0.35.0)": false} {
		term := matrixtest.NewTerminal(40, 6)
		term.SetCapabilities(m.Capabilities{ColorProfile: m.ProfileTrueColor, MouseSGR: true, OSC8: true})
		term.Respond(func(written []byte) []byte {
			s := string(written)
			var r strings.Builder
			if strings.Contains(s, "\x1b[>0q") {
				r.WriteString("\x1bP>|")
				r.WriteString(name)
				r.WriteString("\x1b\\")
			}
			if strings.Contains(s, "\x1b[c") {
				r.WriteString("\x1b[?62c")
			}
			return []byte(r.String())
		})
		live := matrixtest.Run(t, m.Text("probed"), matrixtest.WithTerminal(term), matrixtest.WithProbe())
		live.WaitText("probed")
		if got := live.Root().Capabilities().ColorKeyedGlyphs; got != want {
			t.Fatalf("XTVERSION %q: ColorKeyedGlyphs = %v, want %v", name, got, want)
		}
		_ = live.Stop()
	}
}

// A printed space is looked up in a color-keyed glyph cache under its background and
// whichever foreground was current, so blanks are erased instead.
func TestKeyedTerminalErasesBlanksInsteadOfPrintingThem(t *testing.T) {
	const w, h = 24, 6
	flat := func(seed int) *m.Framebuffer {
		fb := m.NewFramebuffer(w, h*2)
		for y := range h {
			for x := range w {
				c := m.RGB(uint8(40+seed*17+x*7), uint8(60+y*23), uint8(200-seed*9))
				fb.SetPixel(x, y*2, c)
				fb.SetPixel(x, y*2+1, c)
			}
		}
		return fb
	}

	for _, keyed := range []bool{true, false} {
		caps := keyedCaps()
		caps.ColorKeyedGlyphs = keyed
		stage := matrixtest.NewStage(t, matrixtest.NewVT(w, h), matrixtest.WithCapabilities(caps))
		stage.Mode = m.GraphicsHalfBlock
		stage.Framebuffer = flat(0)
		stage.Frame()
		for seed := 1; seed <= 4; seed++ {
			stage.Framebuffer = flat(seed)
			out := stage.Frame()
			if diff := stage.Mismatch(0); diff != "" {
				t.Fatalf("keyed=%v frame %d: %s", keyed, seed, diff)
			}
			erased, printed := strings.Count(out, "\x1b[X"), strings.Count(out, " ")
			if keyed && (printed != 0 || erased != w*h) {
				t.Fatalf("frame %d printed %d spaces and erased %d cells, want 0 and %d:\n%q", seed, printed, erased, w*h, out)
			}
			if !keyed && (erased != 0 || printed != w*h) {
				t.Fatalf("frame %d erased %d cells and printed %d spaces on a terminal that shades glyphs itself, want 0 and %d", seed, erased, printed, w*h)
			}
		}
	}
}

// The renderer's two byte-saving tricks each cost a color-keyed cache a glyph: reprinting a
// short gap of blanks to reach the next change, and flipping a half block to reuse the
// colors of the cell before it.
func TestKeyedTerminalKeepsBlanksErasedAndHalfBlocksUpright(t *testing.T) {
	for _, keyed := range []bool{true, false} {
		caps := keyedCaps()
		caps.ColorKeyedGlyphs = keyed

		row := func(a, b string) m.Node {
			return m.Text(a+"   "+b, m.NewStyle().W(5).H(1).BGColor(m.RGB(20, 30, 40)).FGColor(m.RGB(200, 210, 220)))
		}
		stage := matrixtest.NewStage(t, matrixtest.NewVT(5, 1), matrixtest.WithCapabilities(caps))
		stage.Element = row("a", "b")
		stage.Frame()
		stage.Element = row("c", "d")
		out := stage.Frame()
		if diff := stage.Mismatch(0); diff != "" {
			t.Fatalf("keyed=%v: %s", keyed, diff)
		}
		if bridged := strings.Contains(out, "c   d"); bridged == keyed {
			t.Fatalf("keyed=%v: gap between two changed cells reprinted=%v in %q", keyed, bridged, out)
		}
		if keyed && strings.Contains(out, " ") {
			t.Fatalf("a color-keyed terminal was sent a space: %q", out)
		}

		fb := m.NewFramebuffer(2, 2)
		red, blue := m.RGB(220, 40, 40), m.RGB(40, 40, 220)
		fb.SetPixel(0, 0, red)
		fb.SetPixel(0, 1, blue)
		fb.SetPixel(1, 0, blue)
		fb.SetPixel(1, 1, red)
		img := matrixtest.NewStage(t, matrixtest.NewVT(2, 1), matrixtest.WithCapabilities(caps))
		img.Mode = m.GraphicsHalfBlock
		img.Framebuffer = fb
		out = img.Frame()
		if diff := img.Mismatch(0); diff != "" {
			t.Fatalf("keyed=%v: %s", keyed, diff)
		}
		if flipped := strings.Contains(out, "▄"); flipped == keyed {
			t.Fatalf("keyed=%v: half block flipped=%v in %q", keyed, flipped, out)
		}
	}
}

// Erased cells leave the cursor where it was, and a gap of them must not be reprinted to
// reach the next change. Text, wide glyphs, links and runs of blanks all share rows here.
func TestKeyedTerminalFramesMatchTheScreen(t *testing.T) {
	const w, h = 40, 10
	rng := rand.New(rand.NewPCG(7, 11))
	words := []string{"alpha", "βeta", "宽字", "ok", "x", "🚀", "long-ish word", ""}
	scene := func() m.Node {
		rows := make([]m.Node, h)
		for y := range rows {
			var spans []m.Span
			for x := 0; x < w; {
				word := words[rng.IntN(len(words))]
				pad := strings.Repeat(" ", 1+rng.IntN(5))
				st := m.NewStyle().BGColor(m.RGB(uint8(rng.IntN(4)*60), uint8(rng.IntN(3)*90), 80))
				if rng.IntN(3) == 0 {
					st = st.FGColor(m.RGB(250, uint8(rng.IntN(255)), 120))
				}
				if rng.IntN(9) == 0 {
					st = st.Link("https://example.com/" + word)
				}
				if rng.IntN(11) == 0 {
					st = st.Underline()
				}
				spans = append(spans, m.S(word+pad, st))
				x += m.StringWidth(word + pad)
			}
			rows[y] = m.RichText(m.Props{Style: m.NewStyle().W(w).H(1).NoWrapText()}, spans...)
		}
		return m.Col(m.Props{}, rows...)
	}

	stage := matrixtest.NewStage(t, matrixtest.NewVT(w, h), matrixtest.WithCapabilities(keyedCaps()))
	for frame := range 200 {
		stage.Element = scene()
		stage.Frame()
		if diff := stage.Mismatch(0); diff != "" {
			t.Fatalf("frame %d: %s", frame, diff)
		}
		if frame%50 == 49 {
			stage.Redraw()
			if diff := stage.Mismatch(0); diff != "" {
				t.Fatalf("redraw after frame %d: %s", frame, diff)
			}
		}
	}
}

func TestKeyedBlitMergesAndRoundsCellColors(t *testing.T) {
	fb := m.NewFramebuffer(3, 2)
	fb.SetPixel(0, 0, m.RGB(100, 150, 200)) // halves too close to tell apart
	fb.SetPixel(0, 1, m.RGB(104, 152, 205))
	fb.SetPixel(1, 0, m.RGB(101, 150, 203)) // an edge
	fb.SetPixel(1, 1, m.RGB(30, 61, 90))
	fb.SetPixel(2, 0, m.RGB(9, 9, 9)) // one color
	fb.SetPixel(2, 1, m.RGB(9, 9, 9))

	screen := func(keyed bool, mode m.GraphicsMode) *m.Buffer {
		caps := keyedCaps()
		caps.ColorKeyedGlyphs = keyed
		return matrixtest.Render(t, m.Image(fb, mode, m.Props{Style: m.NewStyle().W(3).H(1)}),
			matrixtest.WithSize(3, 1), matrixtest.WithCapabilities(caps)).Screen()
	}

	plain := screen(false, m.GraphicsHalfBlock)
	if c := plain.At(0, 0); c.Rune != '▀' || c.FG != m.RGB(100, 150, 200) || c.BG != m.RGB(104, 152, 205) {
		t.Fatalf("a terminal that shades glyphs itself keeps both halves, got %q fg=%v bg=%v", c.Rune, c.FG, c.BG)
	}

	keyed := screen(true, m.GraphicsHalfBlock)
	if c := keyed.At(0, 0); c.Rune != ' ' || c.BG != m.RGB(102, 151, 203) {
		t.Fatalf("near-equal halves should draw as their mean on the background, got %q fg=%v bg=%v", c.Rune, c.FG, c.BG)
	}
	if c := keyed.At(1, 0); c.Rune != '▀' || c.FG != m.RGB(101, 150, 203) || c.BG != m.RGB(28, 60, 89) {
		t.Fatalf("an edge keeps two colors rounded to 6 bits, got %q fg=%v bg=%v", c.Rune, c.FG, c.BG)
	}
	if c := keyed.At(2, 0); c.Rune != ' ' || c.BG != m.RGB(9, 9, 9) {
		t.Fatalf("a single color is left exact, got %q bg=%v", c.Rune, c.BG)
	}

	// The 2xN blitters follow the same rule for the two colors they reduce a cell to.
	wide := m.NewFramebuffer(2, 2)
	wide.FillRect(0, 0, 1, 2, m.RGB(100, 150, 200))
	wide.FillRect(1, 0, 1, 2, m.RGB(104, 152, 205))
	cell := matrixtest.Render(t, m.Image(wide, m.GraphicsQuadrant, m.Props{Style: m.NewStyle().W(1).H(1)}),
		matrixtest.WithSize(1, 1), matrixtest.WithCapabilities(keyedCaps())).Screen().At(0, 0)
	if cell.Rune != ' ' || cell.BG != m.RGB(102, 151, 203) {
		t.Fatalf("a quadrant cell of two near-equal colors should be a blank in their mean, got %q fg=%v bg=%v", cell.Rune, cell.FG, cell.BG)
	}

	// Glyphs drawn over the cell's own background round their ink.
	ink := m.NewFramebuffer(2, 4)
	ink.Clear(m.RGB(103, 150, 203))
	for _, mode := range []m.GraphicsMode{m.GraphicsBraille, m.GraphicsASCII} {
		for _, keyed := range []bool{true, false} {
			caps := keyedCaps()
			caps.ColorKeyedGlyphs = keyed
			c := matrixtest.Render(t,
				m.Box(m.Props{Style: m.NewStyle().W(1).H(1).BGColor(m.RGB(10, 10, 10))},
					m.Image(ink, mode, m.Props{Style: m.NewStyle().W(1).H(1)})),
				matrixtest.WithSize(1, 1), matrixtest.WithCapabilities(caps)).Screen().At(0, 0)
			want := m.RGB(103, 150, 203)
			if keyed {
				want = m.RGB(101, 150, 203)
			}
			if c.Rune == ' ' || c.FG != want || c.BG != m.RGB(10, 10, 10) {
				t.Fatalf("%v keyed=%v: cell is %q fg=%v bg=%v, want ink %v on the box", mode, keyed, c.Rune, c.FG, c.BG, want)
			}
		}
	}
}

// edges is an image whose every cell is an edge between two colors no other cell pairs,
// spaced so that they stay apart once rounded. Each seed below 144 gives a new set of pairs.
func edges(w, h, seed int) *m.Framebuffer {
	fb := m.NewFramebuffer(w, h*2)
	for y := range h {
		for x := range w {
			fb.SetPixel(x, y*2, m.RGB(uint8(64+x%24*8), uint8(64+y%24*8), uint8(160+seed%12*8)))
			fb.SetPixel(x, y*2+1, m.RGB(uint8(x/24*8), uint8(y/24*8), uint8(seed/12%12*8)))
		}
	}
	return fb
}

type colorPair struct{ top, bottom matrixtest.VTColor }

// pairsOnScreen collects the two-color cells of the screen.
func pairsOnScreen(vt *matrixtest.VT) map[colorPair]int {
	pairs := map[colorPair]int{}
	for _, c := range vt.Cells {
		if c.Str == "▀" {
			pairs[colorPair{c.FG, c.BG}]++
		}
	}
	return pairs
}

func nearVTColor(a matrixtest.VTColor, b m.Color) bool {
	if a.Kind != 1 {
		return false
	}
	br, bg, bb := b.ResolveRGB()
	d := func(p, q uint8) bool { return int(p)-int(q) <= 2 && int(q)-int(p) <= 2 }
	return d(a.R, br) && d(a.G, bg) && d(a.B, bb)
}

func allSettled(vt *matrixtest.VT, want *m.Framebuffer) bool {
	for y := range vt.H {
		for x := range vt.W {
			c := vt.At(x, y)
			if c.Str != "▀" || !nearVTColor(c.FG, want.Pixel(x, y*2)) || !nearVTColor(c.BG, want.Pixel(x, y*2+1)) {
				return false
			}
		}
	}
	return true
}

func nearRGB(a, b m.Color) bool {
	ar, ag, ab := a.ResolveRGB()
	br, bg, bb := b.ResolveRGB()
	d := func(p, q uint8) bool { return int(p)-int(q) <= 2 && int(q)-int(p) <= 2 }
	return d(ar, br) && d(ag, bg) && d(ab, bb)
}

func TestKeyedGlyphBudgetRationsNewPairsAndSettles(t *testing.T) {
	const w, h = 120, 100 // 12000 cells, each a pair of its own
	clk := matrixtest.NewClock(time.Time{})
	stage := matrixtest.NewStage(t, matrixtest.NewVT(w, h), matrixtest.WithCapabilities(keyedCaps()), matrixtest.WithClock(clk))
	stage.Mode = m.GraphicsHalfBlock
	stage.Framebuffer = edges(w, h, 0)

	seen := map[colorPair]bool{}
	fresh := func() int {
		n := 0
		for p := range pairsOnScreen(stage.VT) {
			if !seen[p] {
				seen[p] = true
				n++
			}
		}
		return n
	}

	stage.Frame()
	if diff := stage.Mismatch(0); diff != "" {
		t.Fatalf("first frame: %s", diff)
	}
	sent := fresh()
	if sent < 4000 || sent > 8000 {
		t.Fatalf("the first frame of an image sent %d new pairs, want a burst of at most 8000", sent)
	}

	// Every cell shows something at once: its two halves, or their mean.
	want := edges(w, h, 0)
	blank := 0
	for y := range h {
		for x := range w {
			c := stage.Harness.Screen().At(x, y)
			if c.Rune == '▀' {
				continue
			}
			blank++
			tr, tg, tb := want.Pixel(x, y*2).ResolveRGB()
			br, bg, bb := want.Pixel(x, y*2+1).ResolveRGB()
			r, g, b := c.BG.ResolveRGB()
			near := func(p, q, got uint8) bool { d := (int(p)+int(q))/2 - int(got); return d >= -3 && d <= 3 }
			if c.Rune != ' ' || !near(tr, br, r) || !near(tg, bg, g) || !near(tb, bb, b) {
				t.Fatalf("cell (%d,%d) waits as %q bg=%v, want a blank in the mean of %v and %v", x, y, c.Rune, c.BG, want.Pixel(x, y*2), want.Pixel(x, y*2+1))
			}
		}
	}
	if blank != w*h-sent {
		t.Fatalf("first frame sent %d new pairs and left %d blank cells of %d", sent, blank, w*h)
	}

	// With nothing else changing, later frames send the rest at the steady rate and stop.
	const step = 20 * time.Millisecond
	settled := -1
	for frame := range 400 {
		clk.Advance(step)
		stage.Harness.Flush()
		stage.Sync()
		if diff := stage.Mismatch(0); diff != "" {
			t.Fatalf("frame %d: %s", frame, diff)
		}
		sent += fresh()
		if limit := 8000 + 4000*(frame+1)*int(step)/int(time.Second) + frame + 1; sent > limit {
			t.Fatalf("by frame %d the terminal was sent %d new pairs, over the budget of %d", frame, sent, limit)
		}
		if allSettled(stage.VT, want) {
			settled = frame
			break
		}
	}
	if settled < 0 {
		t.Fatalf("the image never settled; only %d of %d pairs on screen", len(pairsOnScreen(stage.VT)), w*h)
	}
	for y := range h {
		for x := range w {
			c := stage.Harness.Screen().At(x, y)
			if c.Rune != '▀' || !nearRGB(c.FG, want.Pixel(x, y*2)) || !nearRGB(c.BG, want.Pixel(x, y*2+1)) {
				t.Fatalf("settled cell (%d,%d) is %q %v over %v, want the image's %v over %v", x, y, c.Rune, c.FG, c.BG, want.Pixel(x, y*2), want.Pixel(x, y*2+1))
			}
		}
	}

	// A settled screen costs nothing further.
	clk.Advance(step)
	stage.Harness.Flush()
	if out := stage.Sync(); out != "" {
		t.Fatalf("a settled image wrote %d more bytes", len(out))
	}

	// Pairs already on the terminal are never rationed, wherever they move to.
	moved := m.NewFramebuffer(w, h*2)
	for y := range h * 2 {
		for x := range w {
			moved.SetPixel(x, y, want.Pixel((x+1)%w, y))
		}
	}
	stage.Framebuffer = moved
	stage.Frame()
	if got := len(pairsOnScreen(stage.VT)); got != w*h {
		t.Fatalf("moving known pairs left only %d of %d pairs on screen", got, w*h)
	}
	if n := fresh(); n != 0 {
		t.Fatalf("moving known pairs sent %d new ones", n)
	}
}

func TestKeyedGlyphBudgetKeepsAnimationWithinTheRate(t *testing.T) {
	const w, h = 100, 40
	clk := matrixtest.NewClock(time.Time{})
	stage := matrixtest.NewStage(t, matrixtest.NewVT(w, h), matrixtest.WithCapabilities(keyedCaps()), matrixtest.WithClock(clk))
	stage.Mode = m.GraphicsHalfBlock

	seen := map[colorPair]bool{}
	const step = 16 * time.Millisecond
	sent, twoColor := 0, 0
	for frame := range 120 {
		stage.Framebuffer = edges(w, h, frame) // every pair is new in every frame
		clk.Advance(step)
		stage.Frame()
		if diff := stage.Mismatch(0); diff != "" {
			t.Fatalf("frame %d: %s", frame, diff)
		}
		for p, cells := range pairsOnScreen(stage.VT) {
			twoColor += cells
			if !seen[p] {
				seen[p] = true
				sent++
			}
		}
		if limit := 8000 + 4000*(frame+1)*int(step)/int(time.Second) + frame + 1; sent > limit {
			t.Fatalf("by frame %d the terminal was sent %d new pairs, over the budget of %d", frame, sent, limit)
		}
	}
	if floor := 8000 + 4000*100*int(step)/int(time.Second); sent < floor {
		t.Fatalf("animation sent only %d new pairs in 120 frames, under %d; the budget is going unused", sent, floor)
	}
	// Rounded pairs recur, so most cells keep their edge even though few are sent exact.
	if avg := twoColor / 120; avg < w*h/2 {
		t.Fatalf("on average only %d of %d cells kept two colors", avg, w*h)
	}
}

// The running loop comes back for deferred cells by itself, at its frame rate, and goes idle
// once they are sent.
func TestKeyedGlyphBudgetSettlesInTheLiveLoop(t *testing.T) {
	const w, h = 120, 100
	img := edges(w, h, 0)
	var frames atomic.Int64
	term := matrixtest.NewTerminal(w, h)
	term.Respond(func(written []byte) []byte {
		if bytes.Contains(written, []byte("\x1b[?2026h")) {
			frames.Add(1)
		}
		return nil
	})
	live := matrixtest.Run(t,
		m.Image(img, m.GraphicsHalfBlock, m.Props{Style: m.NewStyle().W(w).H(h)}),
		matrixtest.WithTerminal(term), matrixtest.WithSize(w, h), matrixtest.WithCapabilities(keyedCaps()),
		matrixtest.WithRootOptions(m.WithoutSignals()),
	)
	start := time.Now()
	live.WaitFor(func() bool { return frames.Load() > 1 && allSettled(live.Screen(), img) }, 10*time.Second)
	took, n := time.Since(start), frames.Load()
	if got := len(pairsOnScreen(live.Screen())); got != w*h {
		t.Fatalf("settled screen shows %d pairs, want %d", got, w*h)
	}
	// 12000 pairs less a burst of 8000 leaves a second's worth at 4000 a second.
	if took < 700*time.Millisecond {
		t.Fatalf("12000 new pairs were sent in %v, faster than the budget allows", took)
	}
	if perSecond := float64(n) / took.Seconds(); perSecond > 75 {
		t.Fatalf("the loop ran %d frames in %v while settling, faster than its frame rate", n, took)
	}
	time.Sleep(100 * time.Millisecond)
	if extra := frames.Load() - n; extra != 0 {
		t.Fatalf("the loop wrote %d more frames after the image settled", extra)
	}
}

func TestGlyphBudgetIsOnlyForColorKeyedTerminals(t *testing.T) {
	const w, h = 120, 100
	caps := keyedCaps()
	caps.ColorKeyedGlyphs = false
	stage := matrixtest.NewStage(t, matrixtest.NewVT(w, h), matrixtest.WithCapabilities(caps))
	stage.Mode = m.GraphicsHalfBlock
	stage.Framebuffer = edges(w, h, 0)
	stage.Frame()
	if got := len(pairsOnScreen(stage.VT)); got != w*h {
		t.Fatalf("screen shows %d pairs, want all %d at once", got, w*h)
	}
	want := edges(w, h, 0)
	for _, at := range [][2]int{{0, 0}, {w - 1, h - 1}, {17, 43}} {
		c := stage.Harness.Screen().At(at[0], at[1])
		if c.FG != want.Pixel(at[0], at[1]*2) || c.BG != want.Pixel(at[0], at[1]*2+1) {
			t.Fatalf("cell %v is %v over %v, want the image's own colors", at, c.FG, c.BG)
		}
	}
}

func ExampleCapabilities_colorKeyedGlyphs() {
	caps := m.DetectCapabilitiesEnv([]string{"TERM=xterm-256color", "TERM_PROGRAM=vscode"})
	fmt.Println(caps.ColorKeyedGlyphs)
	// Output: true
}
