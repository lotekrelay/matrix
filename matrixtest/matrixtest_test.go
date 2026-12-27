package matrixtest_test

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
)

type recorderTB struct {
	failures []string
	cleanups []func()
}

func (r *recorderTB) Helper() {}

func (r *recorderTB) Fatalf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorderTB) Cleanup(fn func()) {
	r.cleanups = append(r.cleanups, fn)
}

func (r *recorderTB) runCleanups() {
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
	r.cleanups = nil
}

func TestAssertGoldenText(t *testing.T) {
	if flag.Lookup("update") != nil {
		t.Fatalf("expected matrixtest package not to register global -update flag")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "screen.golden")

	// Missing golden fails cleanly with UPDATE_GOLDEN hint.
	t.Setenv("UPDATE_GOLDEN", "")
	rec := &recorderTB{}
	matrixtest.AssertGoldenText(rec, path, "hello\nworld\n")
	if len(rec.failures) != 1 || !strings.Contains(rec.failures[0], "UPDATE_GOLDEN") {
		t.Fatalf("expected missing golden failure with UPDATE_GOLDEN hint, got %v", rec.failures)
	}

	// UPDATE_GOLDEN creates file and normalizes CRLF -> LF.
	t.Setenv("UPDATE_GOLDEN", "1")
	matrixtest.AssertGoldenText(t, path, "line1\r\nline2\r\nline3")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written golden: %v", err)
	}
	if string(raw) != "line1\nline2\nline3" {
		t.Fatalf("expected LF-normalized golden file, got %q", string(raw))
	}

	// Exact match passes even when input uses CRLF.
	t.Setenv("UPDATE_GOLDEN", "")
	matrixtest.AssertGoldenText(t, path, "line1\r\nline2\r\nline3")

	// Golden file containing CRLF on disk also normalizes cleanly.
	if err := os.WriteFile(path, []byte("line1\r\nline2\r\nline3"), 0o644); err != nil {
		t.Fatalf("write CRLF golden: %v", err)
	}
	matrixtest.AssertGoldenText(t, path, "line1\nline2\nline3")

	// Mismatch reports line-by-line diff.
	rec = &recorderTB{}
	matrixtest.AssertGoldenText(rec, path, "line1\nchanged\nline3")
	if len(rec.failures) != 1 {
		t.Fatalf("expected 1 failure, got %v", rec.failures)
	}
	msg := rec.failures[0]
	if !strings.Contains(msg, "-   2: line2") || !strings.Contains(msg, "+   2: changed") {
		t.Fatalf("expected line-by-line diff for line 2, got:\n%s", msg)
	}

	// Harness.AssertGolden round-trip.
	hPath := filepath.Join(dir, "harness.golden")
	t.Setenv("UPDATE_GOLDEN", "1")
	h := matrixtest.Render(t, matrix.Text("Golden Harness"), matrixtest.WithSize(24, 3))
	h.AssertGolden(hPath)

	t.Setenv("UPDATE_GOLDEN", "")
	h.AssertGolden(hPath)

	rec = &recorderTB{}
	h2 := matrixtest.Render(rec, matrix.Text("Different Text"), matrixtest.WithSize(24, 3))
	t.Cleanup(rec.runCleanups)
	h2.AssertGolden(hPath)
	if len(rec.failures) != 1 || !strings.Contains(rec.failures[0], "mismatch") {
		t.Fatalf("expected Harness.AssertGolden mismatch failure, got %v", rec.failures)
	}
}

func TestAssertGoldenPNG(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "img.png")

	makeFB := func(alpha byte) *matrix.Framebuffer {
		fb := matrix.NewFramebuffer(4, 3)
		for y := range fb.Height {
			for x := range fb.Width {
				off := (y*fb.Width + x) * 4
				fb.Pix[off+0] = byte(x * 60)
				fb.Pix[off+1] = byte(y * 80)
				fb.Pix[off+2] = 180
				fb.Pix[off+3] = alpha
			}
		}
		return fb
	}

	// Invalid framebuffer fails cleanly.
	t.Setenv("UPDATE_GOLDEN", "")
	rec := &recorderTB{}
	matrixtest.AssertGoldenPNG(rec, path, nil)
	if len(rec.failures) != 1 || !strings.Contains(rec.failures[0], "invalid framebuffer") {
		t.Fatalf("expected invalid framebuffer failure, got %v", rec.failures)
	}

	// Test both semi-transparent (NRGBA PNG) and fully opaque (RGB -> RGBA PNG) round-trips.
	for _, tc := range []struct {
		name  string
		alpha byte
	}{
		{name: "alpha", alpha: 200},
		{name: "opaque", alpha: 255},
	} {
		p := filepath.Join(dir, tc.name+".png")
		fb := makeFB(tc.alpha)

		t.Setenv("UPDATE_GOLDEN", "1")
		matrixtest.AssertGoldenPNG(t, p, fb)

		t.Setenv("UPDATE_GOLDEN", "")
		matrixtest.AssertGoldenPNG(t, p, fb)

		// Mutate 2 pixels and verify exact mismatch count and first differing (x, y).
		mutated := makeFB(tc.alpha)
		off1 := (1*4 + 2) * 4
		mutated.Pix[off1] ^= 0xff
		off2 := (2*4 + 3) * 4
		mutated.Pix[off2+1] ^= 0xff

		rec = &recorderTB{}
		matrixtest.AssertGoldenPNG(rec, p, mutated)
		if len(rec.failures) != 1 {
			t.Fatalf("%s: expected 1 failure, got %v", tc.name, rec.failures)
		}
		msg := rec.failures[0]
		if !strings.Contains(msg, "2/12 pixels differ") || !strings.Contains(msg, "first diff at (2,1)") {
			t.Fatalf("%s: unexpected pixel diff summary:\n%s", tc.name, msg)
		}

		// Size mismatch fails clearly.
		rec = &recorderTB{}
		matrixtest.AssertGoldenPNG(rec, p, matrix.NewFramebuffer(2, 2))
		if len(rec.failures) != 1 || !strings.Contains(rec.failures[0], "size mismatch") {
			t.Fatalf("%s: expected size mismatch failure, got %v", tc.name, rec.failures)
		}
	}

	// Harness.AssertGoldenPNG round-trip.
	hPath := filepath.Join(dir, "ui.png")
	t.Setenv("UPDATE_GOLDEN", "1")
	h := matrixtest.Render(t, matrix.Box(matrix.Props{
		Style: matrix.NewStyle().W(matrix.Cells(12)).H(matrix.Cells(3)).BGColor(matrix.Hex("#112233")),
	}, matrix.Text("PNG", matrix.NewStyle().FGColor(matrix.Hex("#ffcc00")))), matrixtest.WithSize(12, 3))
	h.AssertGoldenPNG(hPath, 8, 16)

	t.Setenv("UPDATE_GOLDEN", "")
	h.AssertGoldenPNG(hPath, 8, 16)
}

func TestVTWireOptimizations(t *testing.T) {
	// 1. BS (\b) moves left without recording an unknown control character, clamps at 0,
	//    and clears WrapPending at the right margin.
	vt := matrixtest.NewVT(6, 3)
	vt.Feed("ABCD\b\bXY")
	if got := vt.RowText(0); got != "ABXY" {
		t.Fatalf("BS overwrite: got %q, want %q", got, "ABXY")
	}
	if len(vt.Controls) != 0 {
		t.Fatalf("expected BS not recorded in Controls, got %q", vt.Controls)
	}
	vt.Feed("\r\b\bZ")
	if got := vt.RowText(0); got != "ZBXY" {
		t.Fatalf("BS clamp at col 0: got %q, want %q", got, "ZBXY")
	}
	vt.Feed("\x1b[2;1H123456\b!")
	if got := vt.RowText(1); got != "1234!6" || vt.WrapPending {
		t.Fatalf("BS after right margin wrap pending: row=%q wrap=%v", got, vt.WrapPending)
	}

	// 2. CUB (CSI n D): default 1, 0 -> 1, explicit n, and clamp at 0.
	vt = matrixtest.NewVT(10, 2)
	vt.Feed("0123456789")
	vt.Feed("\x1b[D") // at col 9 -> 8
	if vt.X != 8 {
		t.Fatalf("CUB default: got X=%d, want 8", vt.X)
	}
	vt.Feed("\x1b[0D") // 0 -> 1 -> 7
	if vt.X != 7 {
		t.Fatalf("CUB 0: got X=%d, want 7", vt.X)
	}
	vt.Feed("\x1b[3D*") // 7 -> 4, writes '*' at 4, X -> 5
	if got := vt.RowText(0); got != "0123*56789" || vt.X != 5 {
		t.Fatalf("CUB 3: row=%q X=%d", got, vt.X)
	}
	vt.Feed("\x1b[99D")
	if vt.X != 0 {
		t.Fatalf("CUB clamp: got X=%d, want 0", vt.X)
	}

	// 3. ECH (CSI n X): erases n cells at cursor with current BG without moving cursor,
	//    and clears both halves of a split wide glyph.
	vt = matrixtest.NewVT(10, 2)
	vt.Feed("ABCDEFGH")
	vt.Feed("\x1b[1;3H\x1b[48;2;10;20;30m\x1b[3X")
	if vt.X != 2 || vt.Y != 0 {
		t.Fatalf("ECH moved cursor to (%d,%d), want (2,0)", vt.X, vt.Y)
	}
	if got := vt.RowText(0); got != "AB   FGH" {
		t.Fatalf("ECH text: got %q, want %q", got, "AB   FGH")
	}
	wantBG := matrixtest.VTColor{Kind: 1, R: 10, G: 20, B: 30}
	for x := 2; x < 5; x++ {
		if vt.At(x, 0).BG != wantBG {
			t.Fatalf("ECH cell (%d,0) BG=%+v, want %+v", x, vt.At(x, 0).BG, wantBG)
		}
	}
	// Wide glyph split by ECH.
	vt.Feed("\x1b[2;1H\x1b[0m漢A\x1b[2;2H\x1b[X")
	if vt.At(0, 1).Str != " " || vt.At(1, 1).Str != " " || vt.At(2, 1).Str != "A" {
		t.Fatalf("ECH wide split: cells=%+v %+v %+v", vt.At(0, 1), vt.At(1, 1), vt.At(2, 1))
	}

	// 4. REP (CSI n b): no-op before first graphic char, repeats narrow & wide glyphs with pen.
	vt = matrixtest.NewVT(12, 2)
	vt.Feed("\x1b[4b") // no-op
	if vt.X != 0 || vt.RowText(0) != "" {
		t.Fatalf("REP before print mutated state: X=%d row=%q", vt.X, vt.RowText(0))
	}
	vt.Feed("\x1b[38;2;255;0;0m─\x1b[4b\x1b[b")
	if got := vt.RowText(0); got != "──────" || vt.X != 6 {
		t.Fatalf("REP narrow: row=%q X=%d", got, vt.X)
	}
	wantFG := matrixtest.VTColor{Kind: 1, R: 255, G: 0, B: 0}
	for x := range 6 {
		if vt.At(x, 0).FG != wantFG {
			t.Fatalf("REP cell (%d,0) FG=%+v, want %+v", x, vt.At(x, 0).FG, wantFG)
		}
	}
	vt.Feed("\x1b[2;1H\x1b[0m漢\x1b[2b")
	if got := vt.RowText(1); got != "漢漢漢" || vt.X != 6 {
		t.Fatalf("REP wide: row=%q X=%d", got, vt.X)
	}
}

func TestVTDamageAndScrollback(t *testing.T) {
	vt := matrixtest.NewVT(20, 4)
	if !vt.DamageRect().Empty() {
		t.Fatalf("fresh VT should have empty damage, got %+v", vt.DamageRect())
	}
	if sb := vt.Scrollback(); len(sb) != 0 {
		t.Fatalf("fresh VT should have empty scrollback, got %v", sb)
	}

	// Cursor moves & SGR without writes must not accumulate damage.
	vt.Feed("\x1b[2;5H\x1b[31m\x1b[2D\b")
	if !vt.DamageRect().Empty() {
		t.Fatalf("cursor/SGR only should not mark damage, got %+v", vt.DamageRect())
	}

	// Accumulate damage across multiple Feed calls.
	vt.Feed("\x1b[2;5HX")
	if got, want := vt.DamageRect(), (matrix.Rect{X: 4, Y: 1, W: 1, H: 1}); got != want {
		t.Fatalf("damage after first write: got %+v, want %+v", got, want)
	}
	vt.Feed("\x1b[3;9HY")
	if got, want := vt.DamageRect(), (matrix.Rect{X: 4, Y: 1, W: 5, H: 2}); got != want {
		t.Fatalf("accumulated damage: got %+v, want %+v", got, want)
	}

	// ResetDamage clears accumulated rect; ECH marks erased span.
	vt.ResetDamage()
	if !vt.DamageRect().Empty() {
		t.Fatalf("expected empty damage after ResetDamage, got %+v", vt.DamageRect())
	}
	vt.Feed("\x1b[1;3H\x1b[4X")
	if got, want := vt.DamageRect(), (matrix.Rect{X: 2, Y: 0, W: 4, H: 1}); got != want {
		t.Fatalf("ECH damage: got %+v, want %+v", got, want)
	}

	// Scrollback collects scrolled rows and returns an isolated copy.
	vt = matrixtest.NewVT(20, 4)
	for i := 1; i <= 6; i++ {
		vt.TypeLine(fmt.Sprintf("row-%d", i))
	}
	sb := vt.Scrollback()
	wantSB := []string{"row-1", "row-2", "row-3"}
	if !slices.Equal(sb, wantSB) {
		t.Fatalf("Scrollback: got %v, want %v", sb, wantSB)
	}
	sb[0] = "mutated"
	if vt.Scrollback()[0] != "row-1" {
		t.Fatalf("Scrollback returned aliased slice")
	}
	if got, want := vt.DamageRect(), (matrix.Rect{X: 0, Y: 0, W: 20, H: 4}); got != want {
		t.Fatalf("scroll damage: got %+v, want %+v", got, want)
	}
}

func TestClockDeterministicScheduling(t *testing.T) {
	clk := matrixtest.NewClock(time.Time{})
	if !clk.Now().Equal(matrixtest.DefaultEpoch) {
		t.Fatalf("zero start should use DefaultEpoch, got %v", clk.Now())
	}

	var log []string
	clk.AfterFunc(30*time.Millisecond, func() { log = append(log, "late") })
	clk.AfterFunc(10*time.Millisecond, func() { log = append(log, "early") })
	cancelMid := clk.AfterFunc(20*time.Millisecond, func() { log = append(log, "canceled") })
	cancelMid()

	ticks := 0
	stopEvery := clk.Every(15*time.Millisecond, func() {
		ticks++
		log = append(log, fmt.Sprintf("tick-%d", ticks))
	})

	if got := clk.PendingCount(); got != 3 {
		t.Fatalf("PendingCount: got %d, want 3", got)
	}
	next, ok := clk.NextDeadline()
	if !ok || !next.Equal(matrixtest.DefaultEpoch.Add(10*time.Millisecond)) {
		t.Fatalf("NextDeadline: got (%v, %v)", next, ok)
	}

	clk.Advance(35 * time.Millisecond)
	stopEvery()
	clk.Advance(30 * time.Millisecond)

	want := []string{"early", "tick-1", "late", "tick-2"}
	if !slices.Equal(log, want) {
		t.Fatalf("clock event order: got %v, want %v", log, want)
	}
	if got := clk.PendingCount(); got != 0 {
		t.Fatalf("PendingCount after completion: got %d, want 0", got)
	}
}

func TestHarnessInteractionAndClock(t *testing.T) {
	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		count, updateCount := matrix.UseUpdater(c, 0)
		label, setLabel := matrix.UseState(c, "idle")
		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			switch {
			case ev.Matches("ctrl+u"):
				updateCount(func(n int) int { return n + 10 })
			case ev.Key == matrix.KeyRune && ev.Rune == '+':
				updateCount(func(n int) int { return n + 1 })
			}
		})
		matrix.UseTimeout(c, 50*time.Millisecond, func() {
			setLabel("ready")
		})
		return matrix.Text(fmt.Sprintf("count=%d status=%s", count, label))
	})

	h := matrixtest.Render(t, app(), matrixtest.WithSize(40, 4))
	h.ExpectText("count=0 status=idle")

	h.Type("++")
	h.Press("ctrl+u")
	h.ExpectText("count=12 status=idle")

	h.Advance(60 * time.Millisecond)
	h.ExpectText("count=12 status=ready")

	h.Resize(50, 6)
	if w, hgt, _ := h.Terminal().Size(); w != 50 || hgt != 6 {
		t.Fatalf("Resize: got %dx%d, want 50x6", w, hgt)
	}
}

func TestPTYOpenAndRoundTrip(t *testing.T) {
	pty, ok := matrixtest.OpenPTY(t)
	if !ok {
		t.Skip("PTY unavailable in sandbox")
	}
	pty.SetSize(80, 24, 800, 480)

	if pty.Slave == nil {
		// Windows ConPTY does not expose an in-process slave file handle.
		pty.Type("hello")
		return
	}

	tty, err := matrix.OpenTTY(pty.Slave, pty.Slave)
	if err != nil {
		t.Fatalf("OpenTTY failed: %v", err)
	}
	defer tty.Close()

	if err := tty.EnterRaw(); err != nil {
		t.Fatalf("EnterRaw failed: %v", err)
	}
	if !pty.Raw() {
		t.Fatalf("expected PTY in raw mode after EnterRaw")
	}
	if _, err := pty.Slave.WriteString("matrix-pty-ok"); err != nil {
		t.Fatalf("write to PTY slave: %v", err)
	}
	pty.WaitOutput("matrix-pty-ok")

	if err := tty.Restore(); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if pty.Raw() {
		t.Fatalf("expected PTY cooked mode restored after Restore")
	}
}

func TestPTYCloseRaceSafety(t *testing.T) {
	for range 8 {
		rec := &recorderTB{}
		pty, ok := matrixtest.OpenPTY(rec)
		if !ok {
			t.Skip("PTY unavailable in sandbox")
		}
		var wg sync.WaitGroup
		if pty.Slave != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 32 {
					if _, err := pty.Slave.WriteString("chunk\n"); err != nil {
						return
					}
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 32 {
				_ = pty.Output()
			}
		}()

		if c, ok := any(pty).(io.Closer); ok {
			_ = c.Close()
			_ = c.Close()
		}
		rec.runCleanups()
		wg.Wait()
		_ = pty.Output()
	}
}

func TestDetectCapabilitiesWTNoKittyKeyboard(t *testing.T) {
	wtCaps := matrix.DetectCapabilities([]string{"WT_SESSION=test-session-id"})
	if wtCaps.KittyKeyboard {
		t.Fatalf("Windows Terminal (WT_SESSION) must not assume KittyKeyboard=true")
	}
	if wtCaps.ColorProfile != matrix.ProfileTrueColor {
		t.Fatalf("WT_SESSION ColorProfile = %v, want ProfileTrueColor", wtCaps.ColorProfile)
	}
	if !wtCaps.RoundedCaps {
		t.Fatalf("WT_SESSION RoundedCaps = false, want true")
	}

	kittyCaps := matrix.DetectCapabilities([]string{"KITTY_WINDOW_ID=1"})
	if !kittyCaps.KittyKeyboard {
		t.Fatalf("KITTY_WINDOW_ID should set KittyKeyboard=true")
	}
}
