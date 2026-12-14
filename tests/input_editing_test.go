package matrix_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestInputCharLimit(t *testing.T) {
	var val string
	h := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus: true,
		CharLimit: 5,
		OnChange:  func(s string) { val = s },
	}), matrixtest.WithSize(30, 3))

	// Typing stops at 5 grapheme clusters (emoji counts as 1 cluster).
	h.Type("ab🚀cdXYZ")
	if val != "ab🚀cd" {
		t.Fatalf("typed value = %q, want %q", val, "ab🚀cd")
	}

	// Deletion still works at limit.
	h.Press("backspace")
	h.Press("backspace")
	if val != "ab🚀" {
		t.Fatalf("after backspace = %q, want %q", val, "ab🚀")
	}

	// Paste clamps to remaining grapheme budget (2 remaining).
	h.Press("left")
	h.Paste("12345")
	if val != "ab12🚀" {
		t.Fatalf("after clamped paste = %q, want %q", val, "ab12🚀")
	}

	// Paste when full is ignored.
	h.Paste("zzz")
	if val != "ab12🚀" {
		t.Fatalf("paste at full limit mutated value to %q", val)
	}

	// Suggestion acceptance also respects CharLimit.
	var sugVal string
	h2 := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus:   true,
		CharLimit:   5,
		Suggestions: []string{"kubernetes"},
		OnChange:    func(s string) { sugVal = s },
	}), matrixtest.WithSize(30, 3))
	h2.Type("ku")
	h2.Press("tab")
	if sugVal != "kuber" {
		t.Fatalf("suggestion acceptance with CharLimit = %q, want %q", sugVal, "kuber")
	}
}

func TestInputEchoNone(t *testing.T) {
	var submitted, current string
	h := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus:   true,
		EchoNone:    true,
		Placeholder: "Passphrase",
		OnChange:    func(s string) { current = s },
		OnSubmit:    func(s string) { submitted = s },
	}), matrixtest.WithSize(30, 3))

	h.ExpectText("Passphrase")
	h.Type("top-secret")
	if current != "top-secret" {
		t.Fatalf("current = %q, want %q", current, "top-secret")
	}
	screen := h.PlainText()
	if strings.Contains(screen, "top") || strings.Contains(screen, "•") || strings.Contains(screen, "Passphrase") {
		t.Fatalf("EchoNone leaked text or mask chars:\n%s", screen)
	}

	// Clicking inside EchoNone input must not panic or corrupt cursor.
	h.Click(5, 0)
	h.Press("backspace")
	h.Type("T")
	h.Press("enter")
	if submitted != "top-secreT" {
		t.Fatalf("submitted = %q, want %q", submitted, "top-secreT")
	}
}

func TestInputSuggestions(t *testing.T) {
	var val string
	h := matrixtest.Render(t, m.VStack(
		m.Input(m.InputProps{
			ID:          "cmd",
			AutoFocus:   true,
			Suggestions: []string{"Deploy", "Debug", "Destroy"},
			OnChange:    func(s string) { val = s },
		}),
		m.Button(m.ButtonProps{ID: "after", Label: "Next", Compact: true}),
	), matrixtest.WithSize(36, 5))

	// Case-insensitive prefix match shows inline dimmed ghost suffix.
	h.Type("de")
	h.ExpectText("deploy")
	x, y := locate(t, h, "ploy")
	if !h.Screen().At(x, y).Attrs.Has(m.AttrDim) {
		t.Fatalf("expected ghost suffix cell at (%d,%d) to have AttrDim, got %+v", x, y, h.Screen().At(x, y))
	}

	// Ctrl+N and Ctrl+P cycle across matches.
	h.Press("ctrl+n")
	h.ExpectText("debug")
	h.Press("ctrl+n")
	h.ExpectText("destroy")
	h.Press("ctrl+n")
	h.ExpectText("deploy")
	h.Press("ctrl+p")
	h.ExpectText("destroy")

	// Right arrow when NOT at end of line moves cursor without accepting.
	h.Press("left")
	h.Press("right")
	if val != "de" {
		t.Fatalf("Right mid-line unexpectedly accepted suggestion: %q", val)
	}
	// Right arrow at end of line accepts the active match ("Destroy").
	h.Press("right")
	if val != "Destroy" {
		t.Fatalf("Right at EOL = %q, want %q", val, "Destroy")
	}

	// Once fully matched, Tab advances focus normally instead of being trapped.
	h.Press("tab")
	if got := h.Root().ActiveFocusID(); got != "after" {
		t.Fatalf("Tab after accepted suggestion focused %q, want %q", got, "after")
	}

	// Focus back, edit to match "Deploy", and accept via Tab.
	h.Root().SetFocus("cmd")
	h.Flush()
	h.Press("ctrl+u")
	h.Type("DEP")
	h.Press("tab")
	if val != "Deploy" {
		t.Fatalf("Tab acceptance = %q, want %q", val, "Deploy")
	}

	// Suggestions are suppressed in Password and EchoNone modes.
	var pwVal string
	hPW := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus:   true,
		Password:    true,
		Suggestions: []string{"secret-pass"},
		OnChange:    func(s string) { pwVal = s },
	}), matrixtest.WithSize(30, 3))
	hPW.Type("sec")
	hPW.Press("right")
	if pwVal != "sec" || hPW.Contains("ret") {
		t.Fatalf("Password mode leaked or accepted suggestion: val=%q screen=\n%s", pwVal, hPW.PlainText())
	}
}

func TestInputValidation(t *testing.T) {
	var lastErr error
	var setExtErr func(string)
	th := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, RenderMode: m.RenderText, DisableMotion: true})

	view := m.View(func(c *m.Ctx) m.Node {
		extErr, setErr := m.UseState(c, "")
		setExtErr = setErr
		return m.Input(m.InputProps{
			AutoFocus:    true,
			Framed:       true,
			DefaultValue: "ab",
			Error:        extErr,
			Validate: func(s string) error {
				if len(s) < 3 {
					return errors.New("min 3 chars")
				}
				return nil
			},
			OnValidate: func(err error) { lastErr = err },
		})
	})

	h := matrixtest.Render(t, view(), matrixtest.WithSize(32, 6), matrixtest.WithRootOptions(m.WithTheme(th)))
	h.ExpectText("min 3 chars")
	if lastErr == nil || lastErr.Error() != "min 3 chars" {
		t.Fatalf("OnValidate initial = %v, want 'min 3 chars'", lastErr)
	}
	errX, errY := locate(t, h, "min 3 chars")
	if got := h.Screen().At(errX, errY).FG.HexString(); got != th.Error.HexString() {
		t.Fatalf("validation message FG = %s, want th.Error %s", got, th.Error.HexString())
	}
	invalidBorderFG := h.Screen().At(0, 0).FG.HexString()

	// Typing 'c' satisfies validation -> clears error message, restores border tint, and notifies OnValidate(nil).
	h.Type("c")
	if h.Contains("min 3 chars") {
		t.Fatalf("stale validation message still shown:\n%s", h.PlainText())
	}
	if lastErr != nil {
		t.Fatalf("OnValidate after fix = %v, want nil", lastErr)
	}
	if validBorderFG := h.Screen().At(0, 0).FG.HexString(); validBorderFG == invalidBorderFG {
		t.Fatalf("expected Danger border tint to differ from valid border (both %s)", validBorderFG)
	}

	// External Error prop overrides valid input.
	h.Root().FlushSync(func() { setExtErr("server rejected") })
	h.ExpectText("server rejected")
	if lastErr == nil || lastErr.Error() != "server rejected" {
		t.Fatalf("OnValidate external override = %v", lastErr)
	}

	h.Root().FlushSync(func() { setExtErr("") })
	if h.Contains("server rejected") || lastErr != nil {
		t.Fatalf("clearing external Error left message or err=%v:\n%s", lastErr, h.PlainText())
	}

	// Unframed Input also tints BG toward th.Error when invalid.
	hUnframedValid := matrixtest.Render(t, m.Input(m.InputProps{DefaultValue: "ok"}),
		matrixtest.WithSize(20, 3), matrixtest.WithRootOptions(m.WithTheme(th)))
	hUnframedErr := matrixtest.Render(t, m.Input(m.InputProps{DefaultValue: "bad", Error: "invalid"}),
		matrixtest.WithSize(20, 3), matrixtest.WithRootOptions(m.WithTheme(th)))
	hUnframedErr.ExpectText("invalid")
	if hUnframedErr.Screen().At(2, 0).BG.HexString() == hUnframedValid.Screen().At(2, 0).BG.HexString() {
		t.Fatalf("unframed invalid Input did not tint background")
	}
}

func TestInputWordNavAndEditing(t *testing.T) {
	var val string
	h := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus:    true,
		DefaultValue: "alpha/beta gamma",
		OnChange:     func(s string) { val = s },
	}), matrixtest.WithSize(40, 3))

	// Alt+Left and Alt+B step by PrevWordBoundary.
	h.Press("alt+left") // before "gamma"
	h.Press("alt+b")    // before "beta"
	h.Type("X")
	if val != "alpha/Xbeta gamma" {
		t.Fatalf("after Alt+Left/Alt+B insert = %q", val)
	}

	// Alt+Right and Alt+F step by NextWordBoundary.
	h.Press("alt+right") // after "Xbeta"
	h.Press("alt+f")     // after "gamma"
	h.Type("!")
	if val != "alpha/Xbeta gamma!" {
		t.Fatalf("after Alt+Right/Alt+F insert = %q", val)
	}

	// Ctrl+W deletes punctuation boundary "!", then Alt+Backspace deletes "gamma".
	h.Press("ctrl+w")
	if val != "alpha/Xbeta gamma" {
		t.Fatalf("after Ctrl+W = %q", val)
	}
	h.Press("alt+backspace")
	if val != "alpha/Xbeta " {
		t.Fatalf("after Alt+Backspace = %q", val)
	}

	// Existing Ctrl+A, Ctrl+F, Ctrl+B, Ctrl+D, Alt+D, Ctrl+K, Ctrl+U.
	h.Press("ctrl+a") // start
	h.Press("alt+d")  // delete "alpha"
	if val != "/Xbeta " {
		t.Fatalf("after Ctrl+A + Alt+D = %q", val)
	}
	h.Press("ctrl+f") // past '/'
	h.Press("ctrl+d") // delete 'X'
	if val != "/beta " {
		t.Fatalf("after Ctrl+F + Ctrl+D = %q", val)
	}
	h.Press("ctrl+e") // end
	h.Press("ctrl+b") // before trailing space
	h.Press("ctrl+k") // kill to EOL
	if val != "/beta" {
		t.Fatalf("after Ctrl+E + Ctrl+B + Ctrl+K = %q", val)
	}
	h.Press("ctrl+u") // kill to start
	if val != "" {
		t.Fatalf("after Ctrl+U = %q, want empty", val)
	}
}

func TestTextAreaSoftWrap(t *testing.T) {
	var val string
	var setWrap func(bool)
	view := m.View(func(c *m.Ctx) m.Node {
		wrap, sw := m.UseState(c, true)
		setWrap = sw
		return m.TextArea(m.TextAreaProps{
			AutoFocus:       true,
			Rows:            4,
			SoftWrap:        wrap,
			ShowLineNumbers: true,
			DefaultValue:    "hello world again\nsecond",
			OnChange:        func(s string) { val = s },
		})
	})

	// Width 16: 2 frame + 2 pad = 12 inner; gutter "1  " = 3 -> availW = 9.
	// Logical line 0 "hello world again" wraps to:
	//   vis 0: "1  hello "
	//   vis 1: "   world "
	//   vis 2: "   again"
	//   vis 3: "2  second"
	h := matrixtest.Render(t, view(), matrixtest.WithSize(16, 6))
	h.ExpectText("hello")
	h.ExpectText("world")
	h.ExpectText("again")
	h.ExpectText("second")

	lines := strings.Split(h.PlainText(), "\n")
	// Verify continuation line has blank gutter (no "1" or "2" on "world" row).
	worldRow := -1
	for y, ln := range lines {
		if strings.Contains(ln, "world") {
			worldRow = y
			if strings.Contains(ln, "1") || strings.Contains(ln, "2") {
				t.Fatalf("wrapped continuation line should have blank gutter: %q", ln)
			}
		}
	}
	if worldRow < 0 {
		t.Fatalf("wrapped line 'world' not rendered:\n%s", h.PlainText())
	}

	// Caret starts at end of "second" (row 1, col 6 -> vis 3, vx=6).
	// Up moves to vis 2 ("again", len 5 -> col 17, vx=5), Up again moves to vis 1 ("world ", clamped before trailing space -> col 11).
	h.Press("up")
	h.Press("up")
	h.Type("*")
	if val != "hello world* again\nsecond" {
		t.Fatalf("Up navigation in SoftWrap = %q, want %q", val, "hello world* again\nsecond")
	}

	// Down returns to vis 2 ("again") and inserts '#'.
	h.Press("down")
	h.Type("#")
	if val != "hello world* again#\nsecond" {
		t.Fatalf("Down navigation in SoftWrap = %q, want %q", val, "hello world* again#\nsecond")
	}

	// Click directly on the 'w' of "world" on the wrapped visual continuation row and insert '!'.
	wx, wy := locate(t, h, "world")
	h.Click(wx, wy)
	h.Type("!")
	if !strings.Contains(val, "!world") {
		t.Fatalf("click on wrapped continuation row landed wrong: %q", val)
	}
	if strings.Count(val, "\n") != 1 {
		t.Fatalf("SoftWrap mutated logical newlines: %q", val)
	}

	// Toggling SoftWrap off dynamically must not violate hook order.
	h.Root().FlushSync(func() { setWrap(false) })
	h.ExpectText("second")
}

func TestTextAreaSelectionAndClipboard(t *testing.T) {
	th := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, RenderMode: m.RenderText, DisableMotion: true})
	var val string
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         4,
		DefaultValue: "alpha beta\ngamma delta",
		OnChange:     func(s string) { val = s },
	}), matrixtest.WithSize(30, 6), matrixtest.WithRootOptions(m.WithTheme(th)))

	// Caret starts at end of line 1 ("delta"). Select "delta" backwards via Shift+Left x5.
	for range 5 {
		h.Press("shift+left")
	}

	// Verify visual highlight uses th.FGHighlightBG on the selected cells.
	dx, dy := locate(t, h, "delta")
	if got := h.Screen().At(dx, dy).BG.HexString(); got != th.FGHighlightBG.HexString() {
		t.Fatalf("selected cell BG = %s, want th.FGHighlightBG %s", got, th.FGHighlightBG.HexString())
	}

	// Ctrl+C copies selection without deleting text.
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "delta" {
		t.Fatalf("Ctrl+C clipboard = %q, want %q", got, "delta")
	}
	if val != "" && val != "alpha beta\ngamma delta" {
		t.Fatalf("Ctrl+C unexpectedly modified text: %q", val)
	}

	// Typing replaces active selection.
	h.Type("DELTA")
	if val != "alpha beta\ngamma DELTA" {
		t.Fatalf("typing over selection = %q, want %q", val, "alpha beta\ngamma DELTA")
	}

	// Shift+Up extends selection onto previous line; Shift+End extends to end of line.
	h.Press("home")
	h.Press("shift+right")
	h.Press("shift+end")
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "gamma DELTA" {
		t.Fatalf("Shift+Right+Shift+End clipboard = %q, want %q", got, "gamma DELTA")
	}
	h.Press("shift+up")
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "\ngamma DELTA" && !strings.Contains(got, "\n") {
		t.Fatalf("Shift+Up multi-line clipboard = %q", got)
	}
	// Reset to end of line 1, then Shift+Home selects entire line 1 and Ctrl+X cuts it to clipboard.
	h.Press("down")
	h.Press("end")
	h.Press("shift+home")
	h.Press("ctrl+x")
	if got := h.Terminal().Clipboard(); got != "gamma DELTA" {
		t.Fatalf("Ctrl+X clipboard = %q, want %q", got, "gamma DELTA")
	}
	if val != "alpha beta\n" {
		t.Fatalf("after Ctrl+X = %q, want %q", val, "alpha beta\n")
	}

	// Ctrl+C with NO active selection must propagate (not be swallowed).
	var propagatedCtrlC bool
	hProp := matrixtest.Render(t, m.View(func(c *m.Ctx) m.Node {
		m.UseKey(c, func(ev *m.KeyEvent) {
			if ev.Matches("ctrl+c") {
				propagatedCtrlC = true
				ev.StopPropagation()
			}
		})
		return m.TextArea(m.TextAreaProps{AutoFocus: true, Rows: 2, DefaultValue: "hi"})
	})(), matrixtest.WithSize(24, 5))
	hProp.Press("ctrl+c")
	if !propagatedCtrlC {
		t.Fatalf("Ctrl+C without selection was swallowed by TextArea")
	}

	// Ctrl+A selects all, Backspace clears entire editor.
	h.Press("ctrl+a")
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "alpha beta\n" {
		t.Fatalf("Ctrl+A + Ctrl+C clipboard = %q, want %q", got, "alpha beta\n")
	}
	h.Press("backspace")
	if val != "" {
		t.Fatalf("Ctrl+A + Backspace = %q, want empty", val)
	}

	// Mouse click-drag selection across two lines.
	h.Paste("hello world\nfoo bar")
	if val != "hello world\nfoo bar" {
		t.Fatalf("paste = %q", val)
	}
	hx, hy := locate(t, h, "world")
	fx, fy := locate(t, h, "bar")
	h.Dispatch(m.MouseEvent{X: hx, Y: hy, Button: m.MouseLeft, Action: m.MousePress})
	h.Dispatch(m.MouseEvent{X: fx, Y: fy, Button: m.MouseLeft, Action: m.MouseDrag})
	h.Dispatch(m.MouseEvent{X: fx, Y: fy, Button: m.MouseLeft, Action: m.MouseRelease})
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "world\nfoo " {
		t.Fatalf("mouse drag clipboard = %q, want %q", got, "world\nfoo ")
	}
	h.Press("delete")
	if val != "hello bar" {
		t.Fatalf("delete mouse selection = %q, want %q", val, "hello bar")
	}
}

func TestTextAreaWordNavAndKill(t *testing.T) {
	var val string
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         4,
		DefaultValue: "one two three\nfour five",
		OnChange:     func(s string) { val = s },
	}), matrixtest.WithSize(40, 6))

	// Alt+Left across words and across line break.
	h.Press("alt+left") // before "five"
	h.Press("alt+b")    // before "four"
	h.Press("alt+left") // before "three" on line 0
	h.Press("alt+d")    // delete "three"
	if val != "one two \nfour five" {
		t.Fatalf("after Alt+Left/Alt+B/Alt+D = %q", val)
	}

	// Ctrl+W deletes word left ("two ").
	h.Press("ctrl+w")
	if val != "one \nfour five" {
		t.Fatalf("after Ctrl+W = %q", val)
	}

	// Alt+Right crosses newline to end of "four".
	h.Press("alt+right")
	h.Press("alt+backspace") // deletes "four"
	if val != "one \n five" {
		t.Fatalf("after Alt+Right + Alt+Backspace = %q", val)
	}

	// Ctrl+K kills to EOL.
	h.Press("ctrl+k")
	if val != "one \n" {
		t.Fatalf("after Ctrl+K = %q", val)
	}

	// Move to end of line 0, Ctrl+U kills to start of line 0.
	h.Press("up")
	h.Press("ctrl+e")
	h.Press("ctrl+u")
	if val != "\n" {
		t.Fatalf("after Ctrl+U = %q", val)
	}
}

func TestTextAreaUndoRedo(t *testing.T) {
	var val string
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus: true,
		Rows:      4,
		OnChange:  func(s string) { val = s },
	}), matrixtest.WithSize(30, 6))

	h.Type("abc")
	if val != "abc" {
		t.Fatalf("typed = %q", val)
	}
	h.Press("ctrl+z")
	if val != "ab" {
		t.Fatalf("undo 1 = %q, want %q", val, "ab")
	}
	h.Press("ctrl+z")
	if val != "a" {
		t.Fatalf("undo 2 = %q, want %q", val, "a")
	}
	// Redo via Ctrl+Y and Ctrl+Shift+Z.
	h.Press("ctrl+y")
	if val != "ab" {
		t.Fatalf("redo Ctrl+Y = %q, want %q", val, "ab")
	}
	h.Press("ctrl+shift+z")
	if val != "abc" {
		t.Fatalf("redo Ctrl+Shift+Z = %q, want %q", val, "abc")
	}

	// New edit clears redo history.
	h.Press("ctrl+z")
	h.Type("Z")
	if val != "abZ" {
		t.Fatalf("branch edit = %q", val)
	}
	h.Press("ctrl+y")
	if val != "abZ" {
		t.Fatalf("redo should be cleared after new edit, got %q", val)
	}

	// Bounded history (128 snapshots): 140 edits -> at most 128 undos.
	h.Press("ctrl+a")
	h.Press("backspace")
	for i := range 140 {
		h.Type(string(rune('a' + i%26)))
	}
	if len(val) != 140 {
		t.Fatalf("len(val) = %d, want 140", len(val))
	}
	for range 150 {
		h.Press("ctrl+z")
	}
	if len(val) != 140-128 {
		t.Fatalf("bounded undo stopped at len %d, want %d", len(val), 140-128)
	}
}

func TestTextAreaCharLimitAndMaxLines(t *testing.T) {
	var val string
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus: true,
		Rows:      4,
		CharLimit: 8,
		MaxLines:  2,
		OnChange:  func(s string) { val = s },
	}), matrixtest.WithSize(30, 6))

	h.Type("abc")
	h.Press("enter")
	h.Type("de")
	// At 6 graphemes ("abc\nde") and 2 lines -> another Enter must be blocked by MaxLines.
	h.Press("enter")
	if val != "abc\nde" {
		t.Fatalf("MaxLines failed to block 3rd line: %q", val)
	}

	// Typing up to CharLimit (8 graphemes total including '\n').
	h.Type("🚀zEXTRA")
	if val != "abc\nde🚀z" {
		t.Fatalf("CharLimit on typing = %q, want %q", val, "abc\nde🚀z")
	}

	// Replacing selection frees budget and clamps multi-line paste to MaxLines & CharLimit.
	h.Press("ctrl+a")
	h.Paste("12\n34\n56\n78")
	if val != "12\n34" {
		t.Fatalf("Paste with MaxLines=2 = %q, want %q", val, "12\n34")
	}
}

func TestTextAreaExternalEditor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script helper")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-editor.sh")
	body := "#!/bin/sh\nprintf 'edited-by-ext\\nline2' > \"$1\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", script)

	var val string
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:      true,
		Rows:           4,
		ExternalEditor: true,
		DefaultValue:   "initial",
		OnChange:       func(s string) { val = s },
	}), matrixtest.WithSize(32, 6))

	// Ctrl+G opens external editor and applies edited file contents.
	h.Press("ctrl+g")
	if val != "edited-by-ext\nline2" {
		t.Fatalf("after Ctrl+G ExternalEditor = %q, want %q", val, "edited-by-ext\nline2")
	}
	h.ExpectText("edited-by-ext")

	// Undo reverses external editor update cleanly.
	h.Press("ctrl+z")
	if val != "initial" {
		t.Fatalf("undo after ExternalEditor = %q, want %q", val, "initial")
	}

	// Ctrl+X with active selection cuts instead of opening editor.
	h.Press("shift+left")
	h.Press("shift+left")
	h.Press("ctrl+x")
	if val != "initi" || h.Terminal().Clipboard() != "al" {
		t.Fatalf("Ctrl+X with selection = %q (clip=%q), want 'initi' / 'al'", val, h.Terminal().Clipboard())
	}

	// Ctrl+X with NO selection launches external editor when ExternalEditor is enabled.
	h.Press("ctrl+x")
	if val != "edited-by-ext\nline2" {
		t.Fatalf("Ctrl+X without selection = %q, want %q", val, "edited-by-ext\nline2")
	}
}

func TestSelectFilterable(t *testing.T) {
	th := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, RenderMode: m.RenderText, DisableMotion: true})
	var chosen string
	opts := []m.Choice[string]{
		{Label: "Alpha Service", Value: "alpha"},
		{Label: "Beta Worker", Value: "beta"},
		{Label: "Gamma Gateway", Value: "gamma"},
		{Label: "Disabled Node", Value: "disabled", Disabled: true},
	}
	h := matrixtest.Render(t, m.Select(m.SelectProps[string]{
		AutoFocus:         true,
		Compact:           true,
		Filterable:        true,
		FilterPlaceholder: "Search services…",
		Options:           opts,
		OnChange:          func(v string) { chosen = v },
	}), matrixtest.WithSize(34, 12), matrixtest.WithRootOptions(m.WithTheme(th)))

	// Open popup -> filter placeholder appears.
	h.Press("enter")
	h.ExpectText("Search services…")
	h.ExpectText("Alpha Service")

	// Type fuzzy query "gg" -> filters to "Gamma Gateway" and highlights matched runes with underline.
	h.Type("gg")
	h.ExpectText("Gamma Gateway")
	if h.Contains("Alpha Service") || h.Contains("Beta Worker") {
		t.Fatalf("unmatched options still visible:\n%s", h.PlainText())
	}
	gx, gy := locate(t, h, "Gamma")
	if cell := h.Screen().At(gx, gy); !cell.Attrs.Has(m.AttrUnderline) || cell.FG.HexString() != th.Primary.HexString() {
		t.Fatalf("expected fuzzy-matched rune 'G' highlighted (underline + %s), got %+v", th.Primary.HexString(), cell)
	}

	// Backspace edits filter; unmatched query shows "No matches" without panicking.
	h.Type("zzz")
	h.ExpectText("No matches")
	h.Press("down")
	h.Press("enter")
	for range 5 {
		h.Press("backspace")
	}
	h.ExpectText("Alpha Service")

	// First Escape clears active filter while keeping popup open; second Escape closes popup.
	h.Type("bet")
	h.ExpectText("Beta Worker")
	h.Press("esc")
	h.ExpectText("Alpha Service") // popup still open, filter cleared
	h.Press("esc")
	if h.Contains("Beta Worker") {
		t.Fatalf("second Escape did not close popup:\n%s", h.PlainText())
	}

	// Re-open, filter to "bet", and commit with Enter -> maps back to original "beta" value.
	h.Press("enter")
	h.Type("bet")
	h.Press("enter")
	if chosen != "beta" {
		t.Fatalf("committed filtered choice = %q, want %q", chosen, "beta")
	}

	// Re-open, filter to "gam", and commit via mouse click.
	h.Press("enter")
	h.Type("gam")
	cx, cy := locate(t, h, "Gamma Gateway")
	h.Click(cx, cy)
	if chosen != "gamma" {
		t.Fatalf("clicked filtered choice = %q, want %q", chosen, "gamma")
	}
}

func TestMultiSelect(t *testing.T) {
	var changed, submitted []string
	opts := []m.Choice[string]{
		{Label: "Go", Value: "go"},
		{Label: "Rust", Value: "rust"},
		{Label: "Zig", Value: "zig", Disabled: true},
		{Label: "TypeScript", Value: "ts"},
		{Label: "Python", Value: "py"},
	}

	// 1. Limit, MinSelect, keyboard nav, filtering (/ and direct typing), and mouse click.
	h := matrixtest.Render(t, m.MultiSelect(m.MultiSelectProps[string]{
		AutoFocus:  true,
		Options:    opts,
		Limit:      2,
		MinSelect:  2,
		Height:     3,
		Filterable: true,
		OnChange:   func(v []string) { changed = v },
		OnSubmit:   func(v []string) { submitted = v },
	}), matrixtest.WithSize(36, 8))

	h.ExpectText("Go")
	h.ExpectText("Rust")

	// Toggle "Go" with Space; MinSelect=2 prevents submit yet.
	h.Press("space")
	if !slices.Equal(changed, []string{"go"}) {
		t.Fatalf("after 1st space = %v", changed)
	}
	h.Press("enter")
	if submitted != nil {
		t.Fatalf("OnSubmit fired below MinSelect: %v", submitted)
	}

	// Down skips disabled "Zig" when moving from "Rust" -> "TypeScript".
	h.Press("down") // Rust
	h.Press("down") // skips Zig -> TypeScript
	h.Press("space")
	if !slices.Equal(changed, []string{"go", "ts"}) {
		t.Fatalf("after skipping disabled and toggling = %v", changed)
	}

	// Limit=2 blocks selecting a 3rd item ("Python") and disables Ctrl+A.
	h.Press("down") // Python
	h.Press("space")
	if !slices.Equal(changed, []string{"go", "ts"}) {
		t.Fatalf("Limit=2 failed to cap selection: %v", changed)
	}
	h.Press("ctrl+a")
	if !slices.Equal(changed, []string{"go", "ts"}) {
		t.Fatalf("Ctrl+A should be ignored when Limit > 0: %v", changed)
	}

	// Enter now submits since len == MinSelect == 2.
	h.Press("enter")
	if !slices.Equal(submitted, []string{"go", "ts"}) {
		t.Fatalf("OnSubmit = %v, want [go ts]", submitted)
	}

	// Filter via '/' then type "ru", Space toggles Rust? First deselect Go via direct filter "go" + Space.
	h.Press("/")
	h.Type("go")
	h.Press("space") // deselect "go"
	if !slices.Equal(changed, []string{"ts"}) {
		t.Fatalf("deselect via filter = %v, want [ts]", changed)
	}
	h.Press("esc") // clear filter
	h.ExpectText("Rust")

	// Direct typing without '/' also filters live; mouse click toggles filtered row.
	h.Type("py")
	h.ExpectText("Python")
	px, py := locate(t, h, "Python")
	h.Click(px, py)
	if !slices.Equal(changed, []string{"ts", "py"}) {
		t.Fatalf("mouse click on filtered row = %v, want [ts py]", changed)
	}

	// 2. Unlimited MultiSelect supports Ctrl+A toggle-all and mouse wheel scrolling.
	many := make([]m.Choice[int], 20)
	for i := range many {
		many[i] = m.Choice[int]{Label: fmt.Sprintf("Item %02d", i), Value: i, Disabled: i == 5}
	}
	var allSel []int
	h2 := matrixtest.Render(t, m.MultiSelect(m.MultiSelectProps[int]{
		AutoFocus: true,
		Options:   many,
		Height:    4,
		OnChange:  func(v []int) { allSel = v },
	}), matrixtest.WithSize(30, 8))

	h2.Press("ctrl+a")
	if len(allSel) != 19 || slices.Contains(allSel, 5) {
		t.Fatalf("Ctrl+A select-all = %d items (contains disabled 5=%v)", len(allSel), slices.Contains(allSel, 5))
	}
	h2.Press("ctrl+a")
	if len(allSel) != 0 {
		t.Fatalf("second Ctrl+A should deselect all, got %v", allSel)
	}
	h2.Wheel(4, 2, m.MouseWheelDown)
	h2.ExpectText("Item 03")
	h2.Press("pgdown")
	h2.Press("end")
	h2.ExpectText("Item 19")
	h2.Press("home")
	h2.ExpectText("Item 00")

	// 3. Controlled mode and Disabled mode.
	ctrlSel := []string{"rust"}
	var ctrlProposed []string
	h3 := matrixtest.Render(t, m.MultiSelect(m.MultiSelectProps[string]{
		AutoFocus: true,
		Options:   opts,
		Value:     &ctrlSel,
		OnChange:  func(v []string) { ctrlProposed = v },
	}), matrixtest.WithSize(30, 8))
	h3.Press("space") // proposes adding "go"
	if !slices.Equal(ctrlProposed, []string{"rust", "go"}) {
		t.Fatalf("controlled MultiSelect proposed %v", ctrlProposed)
	}
	var disChanged bool
	h4 := matrixtest.Render(t, m.MultiSelect(m.MultiSelectProps[string]{
		Options:  opts,
		Disabled: true,
		OnChange: func([]string) { disChanged = true },
	}), matrixtest.WithSize(30, 8))
	gx, gy := locate(t, h4, "Go")
	h4.Click(gx, gy)
	if disChanged {
		t.Fatalf("disabled MultiSelect fired OnChange")
	}
}

func TestConfirm(t *testing.T) {
	var cur, submitted bool
	var submitCount int
	h := matrixtest.Render(t, m.Confirm(m.ConfirmProps{
		AutoFocus:    true,
		Title:        "Ship release to production?",
		Description:  "This updates live traffic.",
		Affirmative:  "Deploy",
		Negative:     "Cancel",
		DefaultValue: false,
		Role:         m.RoleDanger,
		OnChange:     func(v bool) { cur = v },
		OnSubmit:     func(v bool) { submitted = v; submitCount++ },
	}), matrixtest.WithSize(44, 8))

	h.ExpectText("Ship release to production?")
	h.ExpectText("This updates live traffic.")
	h.ExpectText("Deploy")
	h.ExpectText("Cancel")

	// Left, Right, Tab, h, l all toggle choice without submitting.
	for _, key := range []string{"left", "right", "tab", "h", "l"} {
		before := cur
		h.Press(key)
		if cur == before || submitCount != 0 {
			t.Fatalf("after %s: cur=%v (was %v), submitCount=%d", key, cur, before, submitCount)
		}
	}
	// After 5 toggles from false -> cur is true. Enter submits current choice.
	h.Press("enter")
	if !submitted || submitCount != 1 {
		t.Fatalf("Enter submit: submitted=%v count=%d", submitted, submitCount)
	}

	// Single-key 'n'/'N' selects false & submits; 'y'/'Y' selects true & submits.
	h.Press("n")
	if cur || submitted || submitCount != 2 {
		t.Fatalf("after 'n': cur=%v submitted=%v count=%d", cur, submitted, submitCount)
	}
	h.Press("Y")
	if !cur || !submitted || submitCount != 3 {
		t.Fatalf("after 'Y': cur=%v submitted=%v count=%d", cur, submitted, submitCount)
	}
	h.Press("N")
	if cur || submitted || submitCount != 4 {
		t.Fatalf("after 'N': cur=%v submitted=%v count=%d", cur, submitted, submitCount)
	}
	h.Press("y")
	if !cur || !submitted || submitCount != 5 {
		t.Fatalf("after 'y': cur=%v submitted=%v count=%d", cur, submitted, submitCount)
	}
	h.Press("space")
	if !submitted || submitCount != 6 {
		t.Fatalf("after Space: submitted=%v count=%d", submitted, submitCount)
	}

	// Clickable buttons select and submit.
	cx, cy := locate(t, h, "Cancel")
	h.Click(cx, cy)
	if cur || submitted || submitCount != 7 {
		t.Fatalf("after clicking Negative: cur=%v submitted=%v count=%d", cur, submitted, submitCount)
	}
	dx, dy := locate(t, h, "Deploy")
	h.Click(dx, dy)
	if !cur || !submitted || submitCount != 8 {
		t.Fatalf("after clicking Affirmative: cur=%v submitted=%v count=%d", cur, submitted, submitCount)
	}

	// Controlled mode delegates ownership to parent.
	ctrlVal := false
	var ctrlChanged, ctrlSubmitted bool
	hCtrl := matrixtest.Render(t, m.Confirm(m.ConfirmProps{
		AutoFocus: true,
		Title:     "Controlled?",
		Value:     &ctrlVal,
		OnChange:  func(v bool) { ctrlChanged = v },
		OnSubmit:  func(v bool) { ctrlSubmitted = v },
	}), matrixtest.WithSize(36, 6))
	hCtrl.Press("y")
	if !ctrlChanged || !ctrlSubmitted {
		t.Fatalf("controlled Confirm: changed=%v submitted=%v", ctrlChanged, ctrlSubmitted)
	}

	// Inline layout with default Yes/No labels & Disabled state.
	var inlineSub bool
	hInline := matrixtest.Render(t, m.Confirm(m.ConfirmProps{
		AutoFocus: true,
		Inline:    true,
		Title:     "Continue?",
		OnSubmit:  func(v bool) { inlineSub = v },
	}), matrixtest.WithSize(40, 2))
	hInline.ExpectText("Continue?")
	hInline.ExpectText("Yes")
	hInline.ExpectText("No")
	hInline.Press("y")
	if !inlineSub {
		t.Fatalf("inline Confirm did not submit true on 'y'")
	}

	// Disabled ignores keys and clicks.
	var disHit bool
	hDis := matrixtest.Render(t, m.Confirm(m.ConfirmProps{
		Title:    "Locked",
		Disabled: true,
		OnSubmit: func(bool) { disHit = true },
	}), matrixtest.WithSize(30, 6))
	yx, yy := locate(t, hDis, "Yes")
	hDis.Click(yx, yy)
	hDis.Press("y")
	if disHit {
		t.Fatalf("disabled Confirm triggered OnSubmit")
	}
}
