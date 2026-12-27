package matrix_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
)

func TestTerminalProtocolsProbeClipboardFocusAndKittyKeys(t *testing.T) {
	term := matrixtest.NewTerminal(100, 24)
	term.Respond(func(written []byte) []byte {
		s := string(written)
		var reply strings.Builder
		if strings.Contains(s, "\x1b[?2026$p") {
			reply.WriteString("\x1b[?2026;2$y")
		}
		if strings.Contains(s, "\x1b[?2027$p") {
			reply.WriteString("\x1b[?2027;1$y")
		}
		if strings.Contains(s, "\x1b[?2031$p") {
			reply.WriteString("\x1b[?2031;1$y")
		}
		if strings.Contains(s, "\x1b]10;?\x07") {
			reply.WriteString("\x1b]10;rgb:eeee/eeee/ffff\x07")
		}
		if strings.Contains(s, "\x1b]11;?\x07") {
			reply.WriteString("\x1b]11;rgb:f5f5/f5f5/f8f8\x07") // Light background -> AutoTheme selects Light!
		}
		if strings.Contains(s, "\x1b[?u") {
			reply.WriteString("\x1b[?1u")
		}
		if strings.Contains(s, "\x1b[16t") {
			reply.WriteString("\x1b[6;20;10t")
		}
		if strings.Contains(s, "\x1b[c") {
			reply.WriteString("\x1b[?62;4c")
		}
		if strings.Contains(s, "\x1b]52;c;?\x07") {
			b64 := base64.StdEncoding.EncodeToString([]byte("from-osc52-system"))
			reply.WriteString("\x1b]52;c;")
			reply.WriteString(b64)
			reply.WriteString("\x07")
		}
		if strings.Contains(s, "\x1b]52;p;?\x07") {
			b64 := base64.StdEncoding.EncodeToString([]byte("from-osc52-primary"))
			reply.WriteString("\x1b]52;p;")
			reply.WriteString(b64)
			reply.WriteString("\x07")
		}
		return []byte(reply.String())
	})

	var lastKey matrix.KeyEvent
	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		th := matrix.UseTheme(c)
		winFocus := matrix.UseWindowFocus(c)
		clip := matrix.UseClipboard(c)
		keyEv, setKeyEv := matrix.UseState(c, matrix.KeyEvent{})
		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			lastKey = *ev
			setKeyEv(*ev)
			if ev.Matches("r") {
				clip.RequestRead()
				clip.RequestRead(true)
			}
		})
		return matrix.Text(fmt.Sprintf("mode=%s focus=%v sys=%s pri=%s key=%s",
			th.Mode, winFocus, clip.Text, clip.Primary, keyEv.String()))
	})

	live := matrixtest.Run(t, app(), matrixtest.WithTerminal(term), matrixtest.WithProbe(), matrixtest.WithRootOptions(matrix.WithAutoTheme()))
	live.WaitText("mode=light")

	caps := live.Root().Capabilities()
	if !caps.Probed || !caps.UnicodeCore || !caps.Sixel || caps.CellWidthPx != 10 || caps.CellHeightPx != 20 || !caps.HasForeground {
		t.Fatalf("unexpected probed capabilities: %+v", caps)
	}

	// Window focus out (CSI O) and back in (CSI I).
	live.Input("\x1b[O")
	live.WaitText("focus=false")
	live.Input("\x1b[I")
	live.WaitText("focus=true")

	// Request OSC 52 system & primary clipboard reads.
	live.Input("r")
	live.WaitText("sys=from-osc52-system")
	live.WaitText("pri=from-osc52-primary")

	// Kitty keyboard: code:shifted:base (97:65:97 with Shift+Ctrl = mod 6) + functional F15 (57378u).
	live.Input("\x1b[97:65:97;6u")
	live.WaitText("key=ctrl+shift+a")
	if lastKey.ShiftedRune != 'A' || lastKey.BaseRune != 'a' {
		t.Fatalf("expected Kitty ShiftedRune='A' BaseRune='a', got %+v", lastKey)
	}
	live.Input("\x1b[57378u")
	live.WaitText("key=f15")
}

func TestDeclarativeWindowHoistingPrintAboveExecAndInterrupt(t *testing.T) {
	// 1. Declarative <Window> hoisting & unmount restoration (title, progress OSC 9;4, status OSC 7501, OSC 10/11/12).
	setShowModal := func(bool) {}
	winApp := matrix.View(func(c *matrix.Ctx) matrix.Node {
		open, setOpen := matrix.UseState(c, false)
		setShowModal = setOpen
		var modalWin matrix.Node
		if open {
			modalWin = matrix.Window(matrix.WindowProps{
				Title:      "Modal-Active",
				TerminalFG: matrix.Hex("#eeeeee"),
				TerminalBG: matrix.Hex("#112233"),
				Progress:   &matrix.ProgressBar{State: matrix.ProgressDefault, Value: 65},
				Status:     &matrix.ProgramStatus{State: matrix.StatusWorking, Message: "Building"},
			})
		}
		return matrix.Box(matrix.Props{
			Cursor: matrix.Cursor{Active: open, X: 1, Y: 0, Shape: matrix.CursorBlock, Blink: true, Color: matrix.Hex("#ff5500")},
		},
			matrix.Window(matrix.WindowProps{Title: "Base-App"}),
			modalWin,
			matrix.Text("Hello Window"),
		)
	})

	h := matrixtest.Render(t, winApp())
	if got := h.Terminal().Title(); got != "Base-App" {
		t.Fatalf("expected initial title 'Base-App', got %q", got)
	}

	h.Root().FlushSync(func() { setShowModal(true) })
	out := h.Terminal().TakeOutput()
	if got := h.Terminal().Title(); got != "Modal-Active" {
		t.Fatalf("expected overridden title 'Modal-Active', got %q", got)
	}
	for _, seq := range []string{"\x1b]9;4;1;65\x07", "\x1b]7501;state=working", "\x1b]10;#eeeeee\x07", "\x1b]11;#112233\x07", "\x1b]12;#ff5500\x07", "\x1b[1 q"} {
		if !strings.Contains(out, seq) {
			t.Fatalf("expected sequence %q in output, got %q", seq, out)
		}
	}

	// Unmounting the inner <Window> automatically restores Base-App title and resets OSC 10/11/12/9;4/7501!
	h.Root().FlushSync(func() { setShowModal(false) })
	outRestore := h.Terminal().TakeOutput()
	if got := h.Terminal().Title(); got != "Base-App" {
		t.Fatalf("expected title restored to 'Base-App', got %q", got)
	}
	for _, seq := range []string{"\x1b]9;4;0\x07", "\x1b]7501;state=clear\x07", "\x1b]110\x07", "\x1b]111\x07", "\x1b]112\x07"} {
		if !strings.Contains(outRestore, seq) {
			t.Fatalf("expected reset sequence %q on Window unmount, got %q", seq, outRestore)
		}
	}

	// 2. Inline mode + PrintAbove scrollback + dynamic Exec subprocess lifecycle.
	var resumed atomic.Int32
	var execRan atomic.Bool
	inlineApp := matrix.View(func(c *matrix.Ctx) matrix.Node {
		app := matrix.UseApp(c)
		count, setCount := matrix.UseState(c, 0)
		matrix.UseResume(c, func() {
			resumed.Add(1)
		})
		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			switch {
			case ev.Matches("p"):
				app.PrintAbove(matrix.Text(fmt.Sprintf("LogEntry-%d", count+1)))
				setCount(count + 1)
			case ev.Matches("e"):
				var stdout bytes.Buffer
				cmd := exec.Command("go", "version")
				cmd.Stdout = &stdout
				cmd.Stderr = &stdout
				if err := app.Exec(cmd); err == nil && strings.Contains(stdout.String(), "go version") {
					execRan.Store(true)
				}
			}
		})
		return matrix.Box(matrix.Props{Style: matrix.NewStyle().H(matrix.Cells(2))},
			matrix.Text(fmt.Sprintf("LiveInlineUI count=%d", count)),
		)
	})

	vt := matrixtest.NewVT(60, 12)
	termInline := matrixtest.NewTerminal(60, 12)
	hInline := matrixtest.Render(t, inlineApp(),
		matrixtest.WithTerminal(termInline),
		matrixtest.WithRootOptions(matrix.WithInline(), matrix.WithMouse(matrix.MouseModeAll)),
	)
	vt.Feed(termInline.TakeOutput())
	if vt.UsedAlt {
		t.Fatalf("expected inline mode to not enter alternate screen")
	}

	hInline.Press("p")
	vt.Feed(termInline.TakeOutput())
	allScreen := strings.Join(vt.History, "\n") + "\n" + vt.Text()
	if !strings.Contains(allScreen, "LogEntry-1") || !strings.Contains(vt.Text(), "LiveInlineUI count=1") {
		t.Fatalf("expected LogEntry-1 printed above LiveInlineUI:\n%s", allScreen)
	}

	hInline.Press("e")
	if !execRan.Load() || resumed.Load() == 0 {
		t.Fatalf("expected Exec subprocess to run and trigger UseResume (exec=%v resumed=%d)", execRan.Load(), resumed.Load())
	}

	// 3. UseBeforeQuit guard vetoes first Ctrl+C, then allows second Ctrl+C returning ErrInterrupted!
	guardApp := matrix.View(func(c *matrix.Ctx) matrix.Node {
		armed, setArmed := matrix.UseState(c, true)
		matrix.UseBeforeQuit(c, func() bool {
			if armed {
				setArmed(false)
				return false
			}
			return true
		})
		if armed {
			return matrix.Text("GuardArmed")
		}
		return matrix.Text("GuardConfirmQuit")
	})

	liveGuard := matrixtest.Run(t, guardApp())
	liveGuard.WaitText("GuardArmed")
	liveGuard.Input("\x03") // First Ctrl+C vetoed by UseBeforeQuit!
	liveGuard.WaitText("GuardConfirmQuit")
	liveGuard.Input("\x03") // Second Ctrl+C allowed -> returns ErrInterrupted
	err := liveGuard.Wait(2 * time.Second)
	if !errors.Is(err, matrix.ErrInterrupted) {
		t.Fatalf("expected ErrInterrupted on unhandled Ctrl+C, got %v", err)
	}

	// 4. WithIO(nil, out) + WithEnv suppresses terminal queries and renders cleanly.
	var ioOut bytes.Buffer
	ioRoot, err := matrix.CreateRoot(
		matrix.WithIO(nil, &ioOut),
		matrix.WithEnv([]string{"TERM=xterm-256color", "COLORTERM=truecolor"}),
	)
	if err != nil {
		t.Fatalf("CreateRoot WithIO(nil, out) failed: %v", err)
	}
	ioRoot.FlushSync(func() {
		ioRoot.Render(matrix.Text("PipeSafeOutput"))
	})
	ioRoot.Unmount()
	if !strings.Contains(ioOut.String(), "PipeSafeOutput") || strings.Contains(ioOut.String(), "\x1b[c") {
		t.Fatalf("expected PipeSafeOutput with zero DA1 queries on nil input, got %q", ioOut.String())
	}
}

func TestLinuxPTYRawModeRoundTrip(t *testing.T) {
	pty, ok := matrixtest.OpenPTY(t)
	if !ok || pty.Slave == nil {
		t.Skip("PTY unavailable in sandbox")
	}
	pty.SetSize(80, 24, 800, 480)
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
	w, h, err := tty.Size()
	if err != nil || w != 80 || h != 24 {
		t.Fatalf("expected PTY size 80x24, got %dx%d (err=%v)", w, h, err)
	}
	if err := tty.Restore(); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if pty.Raw() {
		t.Fatalf("expected PTY cooked mode restored after Restore")
	}
}

func FuzzInputParser(f *testing.F) {
	seeds := [][]byte{
		[]byte("hello world"),
		[]byte("\x1b[A\x1b[1;5C\x1b[Z"),
		[]byte("\x1b[<0;12;8M\x1b[<0;12;8m"),
		[]byte("\x1b[200~pasted text\x1b[201~"),
		[]byte("\x1b[97:65:97;6:1;65u\x1b[57376u"),
		[]byte("\x1b]52;c;aGVsbG8=\x07"),
		[]byte("\x1b]11;rgb:1a1a/1b1b/2626\x07"),
		[]byte("\x1bP>|kitty(0.35)\x1b\\"),
		[]byte("\x1b_Gi=31;OK\x1b\\"),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		term := matrixtest.NewTerminal(40, 12)
		root, err := matrix.CreateRoot(matrix.WithTerminal(term), matrix.WithProbeTimeout(-1), matrix.Without(matrix.FeatureSignals))
		if err != nil {
			t.Fatal(err)
		}
		root.Render(matrix.Text("fuzz"))
		term.PushInput(data)
		_ = term.Close()
		_ = root.Run(context.Background())
	})
}

func FuzzDiffRenderer(f *testing.F) {
	f.Add("Hello Matrix 🌍", "Updated 🚀", uint8(120), uint8(200))
	f.Fuzz(func(t *testing.T, a, b string, r, g uint8) {
		vt := matrixtest.NewVT(32, 8)
		st := matrixtest.NewStage(t, vt)
		st.Element = matrix.Box(matrix.Props{
			Style: matrix.NewStyle().W(matrix.Cells(32)).H(matrix.Cells(8)).BGColor(matrix.RGB(r, g, 90)),
		}, matrix.Text(a, matrix.NewStyle().FGColor(matrix.RGB(255-r, 255-g, 180))))
		st.Frame()
		if diff := st.Mismatch(0); diff != "" {
			t.Fatalf("frame 1 mismatch:\n%s", diff)
		}

		st.Element = matrix.Box(matrix.Props{
			Style: matrix.NewStyle().W(matrix.Cells(32)).H(matrix.Cells(8)).BGColor(matrix.RGB(g, r, 40)),
		}, matrix.Text(b, matrix.NewStyle().Bold()))
		st.Frame()
		if diff := st.Mismatch(0); diff != "" {
			t.Fatalf("frame 2 mismatch:\n%s", diff)
		}
	})
}

func TestParseCSIKeyKittyEventTypes(t *testing.T) {
	var (
		mu       sync.Mutex
		downEvs  []matrix.KeyEvent
		upEvs    []matrix.KeyEvent
		useEvs   []matrix.KeyEvent
		doneFlag atomic.Bool
	)

	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		focus := matrix.UseFocus(c, matrix.FocusOpts{ID: "csi-target", AutoFocus: true})
		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			if ev.Key == matrix.KeyRune && ev.Rune == '!' {
				doneFlag.Store(true)
				return
			}
			mu.Lock()
			useEvs = append(useEvs, *ev)
			mu.Unlock()
		})
		return matrix.Box(matrix.Props{
			ID:        focus.ID,
			Focusable: true,
			AutoFocus: true,
			OnKeyDown: func(ev *matrix.KeyEvent) {
				if ev.Key == matrix.KeyRune && ev.Rune == '!' {
					return
				}
				mu.Lock()
				downEvs = append(downEvs, *ev)
				mu.Unlock()
			},
			OnKeyUp: func(ev *matrix.KeyEvent) {
				mu.Lock()
				upEvs = append(upEvs, *ev)
				mu.Unlock()
			},
		}, matrix.Text(fmt.Sprintf("focused=%v", focus.Focused)))
	})

	live := matrixtest.Run(t, app())
	live.WaitText("focused=true")

	seqs := []string{
		"\x1b[B",          // Down press
		"\x1b[1;1:2B",     // Down repeat
		"\x1b[1;1:3B",     // Down release
		"\x1b[1;2:3A",     // Shift+Up release
		"\x1b[3;1:3~",     // Delete release
		"\x1b[5;1:2~",     // PageUp repeat
		"\x1b[1;1:3H",     // Home release
		"\x1b[1;1:3F",     // End release
		"\x1b[1;1:3P",     // F1 release
		"\x1b[1;1:3R",     // F3 release (colon disambiguates from CPR)
		"\x1b[27;5:3;13~", // Ctrl+Enter release via modifyOtherKeys
		"\x1b[10;5R",      // CPR row=10 col=5 — must NOT parse as F3
		"!",               // Sentinel to flush preceding events
	}
	for _, s := range seqs {
		live.Input(s)
	}
	live.WaitFor(doneFlag.Load, 2*time.Second)

	mu.Lock()
	gotDown := append([]matrix.KeyEvent(nil), downEvs...)
	gotUp := append([]matrix.KeyEvent(nil), upEvs...)
	gotUse := append([]matrix.KeyEvent(nil), useEvs...)
	mu.Unlock()

	type wantKey struct {
		key     matrix.Key
		mod     matrix.ModMask
		repeat  bool
		release bool
	}
	checkEvents := func(name string, got []matrix.KeyEvent, want []wantKey) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %d events %+v, want %d events %+v", name, len(got), got, len(want), want)
		}
		for i, w := range want {
			g := got[i]
			if g.Key != w.key || g.Mod != w.mod || g.Repeat != w.repeat || g.Release != w.release {
				t.Fatalf("%s[%d]: got {Key:%v Mod:%v Repeat:%v Release:%v}, want %+v",
					name, i, g.Key, g.Mod, g.Repeat, g.Release, w)
			}
		}
	}

	wantDown := []wantKey{
		{key: matrix.KeyDown, mod: matrix.ModNone, repeat: false, release: false},
		{key: matrix.KeyDown, mod: matrix.ModNone, repeat: true, release: false},
		{key: matrix.KeyPageUp, mod: matrix.ModNone, repeat: true, release: false},
	}
	wantUp := []wantKey{
		{key: matrix.KeyDown, mod: matrix.ModNone, repeat: false, release: true},
		{key: matrix.KeyUp, mod: matrix.ModShift, repeat: false, release: true},
		{key: matrix.KeyDelete, mod: matrix.ModNone, repeat: false, release: true},
		{key: matrix.KeyHome, mod: matrix.ModNone, repeat: false, release: true},
		{key: matrix.KeyEnd, mod: matrix.ModNone, repeat: false, release: true},
		{key: matrix.KeyF1, mod: matrix.ModNone, repeat: false, release: true},
		{key: matrix.KeyF3, mod: matrix.ModNone, repeat: false, release: true},
		{key: matrix.KeyEnter, mod: matrix.ModCtrl, repeat: false, release: true},
	}

	checkEvents("OnKeyDown", gotDown, wantDown)
	checkEvents("UseKey", gotUse, wantDown)
	checkEvents("OnKeyUp", gotUp, wantUp)
}
