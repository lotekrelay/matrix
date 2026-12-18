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
	"unicode/utf8"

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

	// Regression: pressing Tab when already at CharLimit (so accepting suggestion changes nothing)
	// must NOT trap focus — focus moves to the next focusable widget.
	var trapVal string
	hTrap := matrixtest.Render(t, m.VStack(
		m.Input(m.InputProps{
			ID:          "limited-cmd",
			AutoFocus:   true,
			CharLimit:   5,
			Suggestions: []string{"kubernetes"},
			OnChange:    func(s string) { trapVal = s },
		}),
		m.Button(m.ButtonProps{ID: "after-limited", Label: "Next", Compact: true}),
	), matrixtest.WithSize(32, 5))
	hTrap.Type("kuber")
	if trapVal != "kuber" {
		t.Fatalf("typed value = %q, want %q", trapVal, "kuber")
	}
	hTrap.Press("tab")
	if got := hTrap.Root().ActiveFocusID(); got != "after-limited" {
		t.Fatalf("Tab at CharLimit trapped focus in %q, want after-limited", got)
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
	var typedVal string
	th := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, RenderMode: m.RenderText, DisableMotion: true})

	view := m.View(func(c *m.Ctx) m.Node {
		extErr, setErr := m.UseState(c, "")
		setExtErr = setErr
		return m.VStack(
			m.Input(m.InputProps{
				ID:           "validated-input",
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
				OnChange:   func(s string) { typedVal = s },
				OnValidate: func(err error) { lastErr = err },
			}),
			m.Button(m.ButtonProps{ID: "other-btn", Label: "Other", Compact: true}),
		)
	})

	h := matrixtest.Render(t, view(), matrixtest.WithSize(32, 7), matrixtest.WithRootOptions(m.WithTheme(th)))
	h.ExpectText("min 3 chars")
	if got := h.Root().ActiveFocusID(); got != "validated-input" {
		t.Fatalf("initial focus = %q, want validated-input", got)
	}
	if lastErr == nil || lastErr.Error() != "min 3 chars" {
		t.Fatalf("OnValidate initial = %v, want 'min 3 chars'", lastErr)
	}
	errX, errY := locate(t, h, "min 3 chars")
	if got := h.Screen().At(errX, errY).FG.HexString(); got != th.Error.HexString() {
		t.Fatalf("validation message FG = %s, want th.Error %s", got, th.Error.HexString())
	}
	invalidBorderFG := h.Screen().At(0, 0).FG.HexString()

	// Typing 'c' satisfies validation -> clears error message, restores border tint, keeps focus intact, and notifies OnValidate(nil).
	h.Type("c")
	if got := h.Root().ActiveFocusID(); got != "validated-input" {
		t.Fatalf("focus lost when validation error cleared: got %q, want validated-input", got)
	}
	if h.Contains("min 3 chars") {
		t.Fatalf("stale validation message still shown:\n%s", h.PlainText())
	}
	if lastErr != nil {
		t.Fatalf("OnValidate after fix = %v, want nil", lastErr)
	}
	if validBorderFG := h.Screen().At(0, 0).FG.HexString(); validBorderFG == invalidBorderFG {
		t.Fatalf("expected Danger border tint to differ from valid border (both %s)", validBorderFG)
	}

	// Regression: toggling external Error on/off must NOT unmount/remount Surface (focus stays intact)
	// and error message must be visible without clipping.
	h.Root().FlushSync(func() { setExtErr("server rejected") })
	if got := h.Root().ActiveFocusID(); got != "validated-input" {
		t.Fatalf("focus lost when external Error set: got %q, want validated-input", got)
	}
	h.ExpectText("server rejected")
	if lastErr == nil || lastErr.Error() != "server rejected" {
		t.Fatalf("OnValidate external override = %v", lastErr)
	}
	// Typing still works seamlessly while error is active (Surface was not remounted).
	h.Type("d")
	if typedVal != "abcd" {
		t.Fatalf("typing after Error toggle = %q, want abcd", typedVal)
	}

	h.Root().FlushSync(func() { setExtErr("") })
	if got := h.Root().ActiveFocusID(); got != "validated-input" {
		t.Fatalf("focus lost when external Error cleared: got %q, want validated-input", got)
	}
	if h.Contains("server rejected") || lastErr != nil {
		t.Fatalf("clearing external Error left message or err=%v:\n%s", lastErr, h.PlainText())
	}

	// Unframed Input also tints BG toward th.Error when invalid and shows error without clipping.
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

	// Ctrl+Left and Alt+B step backward by word boundary.
	h.Press("ctrl+left") // before "gamma"
	h.Press("alt+b")     // before "beta"
	h.Type("X")
	if val != "alpha/Xbeta gamma" {
		t.Fatalf("after Ctrl+Left/Alt+B insert = %q", val)
	}

	// Ctrl+Right and Alt+F step forward by word boundary.
	h.Press("ctrl+right") // after "Xbeta"
	h.Press("alt+f")      // after "gamma"
	h.Type("!")
	if val != "alpha/Xbeta gamma!" {
		t.Fatalf("after Ctrl+Right/Alt+F insert = %q", val)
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

	// Regression 1: buildVisualLines must NOT prematurely rewind before a space when the word
	// ending at availW is immediately followed by a space ("a bc def" at availW=4 -> "a bc" fits!).
	// Width 8: 2 frame + 2 pad -> availW = 4.
	hNoRewind := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         4,
		SoftWrap:     true,
		DefaultValue: "a bc def",
	}), matrixtest.WithSize(8, 6))
	hNoRewind.ExpectText("a bc")
	hNoRewind.ExpectText("def")

	// Regression 2: buildVisualLines must NOT drop leading indentation onto a blank visual line
	// when a long indented token exceeds availW ("    abcdefgh" at availW=8 -> "    abcd" / "efgh").
	// Width 12: 2 frame + 2 pad -> availW = 8.
	hIndent := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         4,
		SoftWrap:     true,
		DefaultValue: "    abcdefgh",
	}), matrixtest.WithSize(12, 6))
	hIndent.ExpectText("    abcd")
	hIndent.ExpectText("efgh")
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

	// Alt+A selects all (coherently separated from Ctrl+A = line start), Backspace clears entire editor.
	h.Press("alt+a")
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "alpha beta\n" {
		t.Fatalf("Alt+A + Ctrl+C clipboard = %q, want %q", got, "alpha beta\n")
	}
	h.Press("backspace")
	if val != "" {
		t.Fatalf("Alt+A + Backspace = %q, want empty", val)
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

	// Ctrl+Left and Alt+B step across words and across line break.
	h.Press("ctrl+left") // before "five"
	h.Press("alt+b")     // before "four"
	h.Press("ctrl+left") // before "three" on line 0
	h.Press("alt+d")     // delete "three"
	if val != "one two \nfour five" {
		t.Fatalf("after Ctrl+Left/Alt+B/Alt+D = %q", val)
	}

	// Ctrl+W deletes word left ("two ").
	h.Press("ctrl+w")
	if val != "one \nfour five" {
		t.Fatalf("after Ctrl+W = %q", val)
	}

	// Ctrl+Right crosses newline to end of "four"; Alt+F advances past "five".
	h.Press("ctrl+right")
	h.Press("alt+backspace") // deletes "four"
	if val != "one \n five" {
		t.Fatalf("after Ctrl+Right + Alt+Backspace = %q", val)
	}
	h.Press("alt+f") // end of "five"
	h.Type("!")
	if val != "one \n five!" {
		t.Fatalf("after Alt+F insert = %q", val)
	}

	// Ctrl+A moves to line start (NOT select-all); Ctrl+E moves to line end.
	h.Press("ctrl+a")
	h.Type(">")
	if val != "one \n> five!" {
		t.Fatalf("after Ctrl+A line-start insert = %q", val)
	}
	h.Press("ctrl+e")
	h.Type("<")
	if val != "one \n> five!<" {
		t.Fatalf("after Ctrl+E line-end insert = %q", val)
	}

	// Ctrl+A then Ctrl+K kills entire line 1.
	h.Press("ctrl+a")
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
	h.Press("alt+a")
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

	// Regression: controlled Undo/Redo must NOT corrupt history when parent rejects edits/undo/redo.
	reject := false
	var ctrlVal string
	ctrlView := m.View(func(c *m.Ctx) m.Node {
		v, setV := m.UseState(c, "a")
		ctrlVal = v
		return m.TextArea(m.TextAreaProps{
			AutoFocus: true,
			Rows:      3,
			Value:     &v,
			OnChange: func(next string) {
				if !reject {
					setV(next)
				}
			},
		})
	})
	hCtrl := matrixtest.Render(t, ctrlView(), matrixtest.WithSize(30, 5))
	hCtrl.Type("b")
	if ctrlVal != "ab" {
		t.Fatalf("controlled accepted edit = %q, want ab", ctrlVal)
	}
	// Reject an edit -> history must remain intact (no phantom "ab" snapshot pushed).
	reject = true
	hCtrl.Type("X")
	if ctrlVal != "ab" {
		t.Fatalf("controlled rejected edit mutated value to %q", ctrlVal)
	}
	// Reject Undo -> undo snapshot ("a") must remain available on the undo stack!
	hCtrl.Press("ctrl+z")
	if ctrlVal != "ab" {
		t.Fatalf("controlled rejected undo mutated value to %q", ctrlVal)
	}
	// Now accept Undo -> must restore "a" on the very first Ctrl+Z!
	reject = false
	hCtrl.Press("ctrl+z")
	if ctrlVal != "a" {
		t.Fatalf("controlled accepted undo = %q, want a", ctrlVal)
	}
	// Reject Redo -> redo snapshot ("ab") must remain available!
	reject = true
	hCtrl.Press("ctrl+y")
	if ctrlVal != "a" {
		t.Fatalf("controlled rejected redo mutated value to %q", ctrlVal)
	}
	// Now accept Redo -> must restore "ab"!
	reject = false
	hCtrl.Press("ctrl+y")
	if ctrlVal != "ab" {
		t.Fatalf("controlled accepted redo = %q, want ab", ctrlVal)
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
	h.Press("alt+a")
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
	pathRecord := filepath.Join(dir, "tmp-path.txt")
	script := filepath.Join(dir, "fake-editor.sh")
	body := fmt.Sprintf("#!/bin/sh\nprintf '%%s' \"$1\" > %q\nprintf 'edited\tby-ext\\r\\nline2' > \"$1\"\n", pathRecord)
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

	// Ctrl+G opens external editor synchronously via Exec, sanitizes tabs & CRLF, and cleans up temp file.
	h.Press("ctrl+g")
	if val != "edited by-ext\nline2" {
		t.Fatalf("after Ctrl+G ExternalEditor = %q, want %q", val, "edited by-ext\nline2")
	}
	h.ExpectText("edited by-ext")

	recordedBytes, err := os.ReadFile(pathRecord)
	if err != nil {
		t.Fatalf("failed reading recorded temp path: %v", err)
	}
	tmpPath := string(recordedBytes)
	if tmpPath == "" {
		t.Fatal("external editor did not receive temp file path")
	}
	if _, err := os.Stat(tmpPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("external editor temp file %q was not cleaned up (stat err=%v)", tmpPath, err)
	}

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
	if val != "edited by-ext\nline2" {
		t.Fatalf("Ctrl+X without selection = %q, want %q", val, "edited by-ext\nline2")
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

	// Limit=2 blocks selecting a 3rd item ("Python") and disables Alt+A.
	h.Press("down") // Python
	h.Press("space")
	if !slices.Equal(changed, []string{"go", "ts"}) {
		t.Fatalf("Limit=2 failed to cap selection: %v", changed)
	}
	h.Press("alt+a")
	if !slices.Equal(changed, []string{"go", "ts"}) {
		t.Fatalf("Alt+A should be ignored when Limit > 0: %v", changed)
	}

	// Enter now submits since len == MinSelect == 2.
	h.Press("enter")
	if !slices.Equal(submitted, []string{"go", "ts"}) {
		t.Fatalf("OnSubmit = %v, want [go ts]", submitted)
	}

	// Filter via '/' then type "go", press Enter to return to filtered list, then Space deselects "go".
	h.Press("/")
	h.Type("go")
	h.Press("enter")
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

	// Regression: Filterable MultiSelect accepts Space inside '/' filter query ("foo bar")
	// without toggling any item!
	var spaceSel []string
	hSpace := matrixtest.Render(t, m.MultiSelect(m.MultiSelectProps[string]{
		AutoFocus:  true,
		Filterable: true,
		Height:     4,
		Options: []m.Choice[string]{
			{Label: "alpha one", Value: "a"},
			{Label: "foo bar baz", Value: "fb"},
			{Label: "other item", Value: "o"},
		},
		OnChange: func(v []string) { spaceSel = v },
	}), matrixtest.WithSize(36, 8))
	hSpace.Press("/")
	hSpace.Type("foo bar")
	hSpace.ExpectText("foo bar baz")
	if hSpace.Contains("alpha one") || hSpace.Contains("other item") {
		t.Fatalf("filter 'foo bar' failed to narrow options:\n%s", hSpace.PlainText())
	}
	if len(spaceSel) != 0 {
		t.Fatalf("typing Space inside filter toggled item unexpectedly: %v", spaceSel)
	}

	// 2. Unlimited MultiSelect supports Alt+A toggle-all (NOT Ctrl+A) and mouse wheel scrolling.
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

	h2.Press("alt+a")
	if len(allSel) != 19 || slices.Contains(allSel, 5) {
		t.Fatalf("Alt+A select-all = %d items (contains disabled 5=%v)", len(allSel), slices.Contains(allSel, 5))
	}
	h2.Press("alt+a")
	if len(allSel) != 0 {
		t.Fatalf("second Alt+A should deselect all, got %v", allSel)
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

func TestInputWidgetsDoNotSwallowAltArrowSpatialNav(t *testing.T) {
	opts := []m.Choice[string]{
		{Label: "Alpha", Value: "a"},
		{Label: "Beta", Value: "b"},
	}

	cases := []struct {
		name   string
		id     string
		widget m.Node
	}{
		{
			name: "Input",
			id:   "w-input",
			widget: m.Input(m.InputProps{
				ID:           "w-input",
				AutoFocus:    true,
				DefaultValue: "hello world",
				Style:        m.NewStyle().W(24),
			}),
		},
		{
			name: "TextArea",
			id:   "w-ta",
			widget: m.TextArea(m.TextAreaProps{
				ID:           "w-ta",
				AutoFocus:    true,
				Rows:         3,
				DefaultValue: "line one\nline two",
				Style:        m.NewStyle().W(24),
			}),
		},
		{
			name: "Select",
			id:   "w-sel",
			widget: m.Select(m.SelectProps[string]{
				ID:        "w-sel",
				AutoFocus: true,
				Compact:   true,
				Options:   opts,
				Style:     m.NewStyle().W(20),
			}),
		},
		{
			name: "MultiSelect",
			id:   "w-ms",
			widget: m.MultiSelect(m.MultiSelectProps[string]{
				ID:        "w-ms",
				AutoFocus: true,
				Options:   opts,
				Height:    3,
				Style:     m.NewStyle().W(24),
			}),
		},
		{
			name: "Confirm",
			id:   "w-confirm",
			widget: m.Confirm(m.ConfirmProps{
				ID:        "w-confirm",
				AutoFocus: true,
				Inline:    true,
				Title:     "Proceed?",
			}),
		},
		{
			name: "Slider",
			id:   "w-slider",
			widget: m.Slider(m.SliderProps{
				ID:           "w-slider",
				AutoFocus:    true,
				Min:          0,
				Max:          100,
				DefaultValue: 50,
				Style:        m.NewStyle().W(24),
			}),
		},
		{
			name: "RadioGroup",
			id:   "w-radio",
			widget: m.RadioGroup(m.RadioGroupProps[string]{
				ID:           "w-radio",
				AutoFocus:    true,
				DefaultValue: "a",
				Options:      opts,
				Style:        m.NewStyle().W(20),
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := matrixtest.Render(t, m.HStack(
				tc.widget,
				m.Button(m.ButtonProps{ID: "neighbor", Label: "Next", Compact: true}),
			).Gap(2), matrixtest.WithSize(64, 10), matrixtest.WithRootOptions(m.WithSpatialNavigation()))

			if got := h.Root().ActiveFocusID(); got != tc.id {
				t.Fatalf("%s initial focus = %q, want %q", tc.name, got, tc.id)
			}
			h.Press("alt+right")
			if got := h.Root().ActiveFocusID(); got != "neighbor" {
				t.Fatalf("%s swallowed Alt+Right spatial navigation: focus stayed %q, want neighbor", tc.name, got)
			}
		})
	}
}

func TestDisabledWidgetsDoNotStealOrKeepFocus(t *testing.T) {
	opts := []m.Choice[string]{
		{Label: "One", Value: "1"},
		{Label: "Two", Value: "2"},
	}

	// 1. Disabled widgets mounted first must NOT steal initial focus — focus lands on first enabled widget.
	hInit := matrixtest.Render(t, m.VStack(
		m.Button(m.ButtonProps{ID: "dis-btn", Label: "DisBtn", Disabled: true, Compact: true}),
		m.Input(m.InputProps{ID: "dis-input", DefaultValue: "locked", Disabled: true}),
		m.TextArea(m.TextAreaProps{ID: "dis-ta", Rows: 2, DefaultValue: "locked", Disabled: true}),
		m.Select(m.SelectProps[string]{ID: "dis-sel", Options: opts, Disabled: true, Compact: true}),
		m.Checkbox(m.CheckboxProps{ID: "dis-chk", Label: "DisChk", Disabled: true}),
		m.Switch(m.SwitchProps{ID: "dis-sw", Label: "DisSw", Disabled: true}),
		m.Button(m.ButtonProps{ID: "first-enabled", Label: "Enabled", Compact: true}),
	), matrixtest.WithSize(40, 16))
	if got := hInit.Root().ActiveFocusID(); got != "first-enabled" {
		t.Fatalf("disabled widgets stole initial focus: got %q, want first-enabled", got)
	}

	// 2. Disabled: true with AutoFocus: true must NOT steal focus from an enabled widget.
	hAuto := matrixtest.Render(t, m.VStack(
		m.Button(m.ButtonProps{ID: "enabled-btn", Label: "Stay", Compact: true}),
		m.Button(m.ButtonProps{ID: "dis-auto-btn", Label: "NoSteal", Disabled: true, AutoFocus: true, Compact: true}),
		m.Input(m.InputProps{ID: "dis-auto-in", DefaultValue: "nope", Disabled: true, AutoFocus: true}),
		m.TextArea(m.TextAreaProps{ID: "dis-auto-ta", Rows: 2, Disabled: true, AutoFocus: true}),
	), matrixtest.WithSize(40, 12))
	if got := hAuto.Root().ActiveFocusID(); got != "enabled-btn" {
		t.Fatalf("Disabled+AutoFocus widget stole focus: got %q, want enabled-btn", got)
	}

	// 3. Flipping Disabled: false -> true on a focused control moves focus off it (Button and Input).
	for _, kind := range []string{"button", "input"} {
		t.Run("flip_disabled_"+kind, func(t *testing.T) {
			var setDisabled func(bool)
			view := m.View(func(c *m.Ctx) m.Node {
				dis, setDis := m.UseState(c, false)
				setDisabled = setDis
				var target m.Node
				if kind == "button" {
					target = m.Button(m.ButtonProps{ID: "target", Label: "Target", AutoFocus: true, Disabled: dis, Compact: true})
				} else {
					target = m.Input(m.InputProps{ID: "target", DefaultValue: "edit", AutoFocus: true, Disabled: dis})
				}
				return m.VStack(
					target,
					m.Button(m.ButtonProps{ID: "fallback", Label: "Fallback", Compact: true}),
				)
			})
			h := matrixtest.Render(t, view(), matrixtest.WithSize(40, 8))
			if got := h.Root().ActiveFocusID(); got != "target" {
				t.Fatalf("initial focus = %q, want target", got)
			}

			h.Root().FlushSync(func() { setDisabled(true) })
			if got := h.Root().ActiveFocusID(); got != "fallback" {
				t.Fatalf("after flipping %s Disabled=true, focus = %q, want fallback", kind, got)
			}

			// Tab must not re-focus the disabled target.
			h.Press("tab")
			if got := h.Root().ActiveFocusID(); got != "fallback" {
				t.Fatalf("Tab moved focus onto disabled %s: got %q, want fallback", kind, got)
			}
		})
	}
}

func TestSelectFilterableInsideModalDialogTabClosesCleanly(t *testing.T) {
	opts := []m.Choice[string]{
		{Label: "Alpha", Value: "a"},
		{Label: "Beta", Value: "b"},
		{Label: "Gamma", Value: "g"},
	}
	h := matrixtest.Render(t, m.Box(m.Props{Style: m.NewStyle().WPct(100).HPct(100)},
		m.Button(m.ButtonProps{ID: "bg-btn", Label: "BehindModal", Compact: true}),
		m.Dialog(m.DialogProps{
			Open:      true,
			Title:     "Settings",
			Width:     44,
			HideClose: true,
		},
			m.VStack(
				m.Button(m.ButtonProps{ID: "dlg-before", Label: "Before", Compact: true}),
				m.Select(m.SelectProps[string]{
					ID:                "dlg-select",
					Compact:           true,
					Filterable:        true,
					FilterPlaceholder: "Pick item…",
					Options:           opts,
				}),
				m.Button(m.ButtonProps{ID: "dlg-after", Label: "After", Compact: true}),
			).Gap(1),
		),
	), matrixtest.WithSize(64, 20))

	// Move focus inside modal onto dlg-select and open its filterable popup.
	h.Root().SetFocus("dlg-select")
	h.Flush()
	if got := h.Root().ActiveFocusID(); got != "dlg-select" {
		t.Fatalf("pre-open focus = %q, want dlg-select", got)
	}

	h.Press("enter")
	h.ExpectText("Pick item…")
	h.ExpectText("Gamma")

	// Pressing Tab inside the filterable popup closes it cleanly and returns focus
	// to dlg-select (NOT behind the modal to bg-btn and NOT to dlg-before/dlg-after).
	h.Press("tab")
	if h.Contains("Pick item…") {
		t.Fatalf("Select filter popup did not close on Tab:\n%s", h.PlainText())
	}
	if got := h.Root().ActiveFocusID(); got != "dlg-select" {
		t.Fatalf("after Tab closed Select popup inside Dialog, focus = %q, want dlg-select", got)
	}

	// Subsequent Tab cycles normally within the modal (to dlg-after) and never escapes to bg-btn.
	h.Press("tab")
	if got := h.Root().ActiveFocusID(); got != "dlg-after" {
		t.Fatalf("next Tab inside Dialog focused %q, want dlg-after", got)
	}
	h.Press("tab")
	if got := h.Root().ActiveFocusID(); got == "bg-btn" {
		t.Fatalf("Tab escaped modal Dialog onto bg-btn")
	}
}

func TestInputSuggestionsCharLimitCaseAndReadOnly(t *testing.T) {
	// 1. Input with Suggestions: ["APPLEPIE"], CharLimit: 5, Value: "apple" must NOT
	// trap Tab or overwrite "apple" -> "APPLE".
	val := "apple"
	onChangeCalls := 0
	hCase := matrixtest.Render(t, m.VStack(
		m.Input(m.InputProps{
			ID:          "case-limit",
			AutoFocus:   true,
			CharLimit:   5,
			Value:       &val,
			Suggestions: []string{"APPLEPIE"},
			OnChange: func(s string) {
				onChangeCalls++
				val = s
			},
		}),
		m.Button(m.ButtonProps{ID: "after-case", Label: "Next", Compact: true}),
	), matrixtest.WithSize(36, 5))

	// Right arrow at EOL must not overwrite "apple" -> "APPLE".
	hCase.Press("right")
	if val != "apple" || onChangeCalls != 0 {
		t.Fatalf("Right at CharLimit overwrote value: val=%q calls=%d", val, onChangeCalls)
	}

	// Tab must advance focus to after-case and leave val untouched as "apple".
	hCase.Press("tab")
	if got := hCase.Root().ActiveFocusID(); got != "after-case" {
		t.Fatalf("Tab at CharLimit with case-differing suggestion trapped focus in %q, want after-case", got)
	}
	if val != "apple" || onChangeCalls != 0 {
		t.Fatalf("Tab at CharLimit overwrote value: val=%q calls=%d", val, onChangeCalls)
	}

	// 2. ReadOnly: true disables suggestions and ignores Ctrl+N / Ctrl+P (propagates instead of swallowing).
	var roChanged bool
	var seenKeys []string
	roApp := m.View(func(c *m.Ctx) m.Node {
		m.UseKey(c, func(ev *m.KeyEvent) {
			seenKeys = append(seenKeys, ev.String())
		})
		return m.VStack(
			m.Input(m.InputProps{
				ID:           "ro-input",
				AutoFocus:    true,
				ReadOnly:     true,
				DefaultValue: "de",
				Suggestions:  []string{"Deploy", "Debug"},
				OnChange:     func(string) { roChanged = true },
			}),
			m.Button(m.ButtonProps{ID: "after-ro", Label: "After", Compact: true}),
		)
	})
	hRO := matrixtest.Render(t, roApp(), matrixtest.WithSize(36, 5))
	if hRO.Contains("ploy") || hRO.Contains("bug") {
		t.Fatalf("ReadOnly Input rendered ghost suggestion:\n%s", hRO.PlainText())
	}
	hRO.Press("ctrl+n")
	hRO.Press("ctrl+p")
	if roChanged {
		t.Fatal("ReadOnly Input fired OnChange on Ctrl+N/Ctrl+P")
	}
	if !slices.Contains(seenKeys, "ctrl+n") || !slices.Contains(seenKeys, "ctrl+p") {
		t.Fatalf("ReadOnly Input swallowed Ctrl+N/Ctrl+P: seen=%v", seenKeys)
	}
	hRO.Press("tab")
	if got := hRO.Root().ActiveFocusID(); got != "after-ro" {
		t.Fatalf("Tab on ReadOnly Input with suggestions focused %q, want after-ro", got)
	}
}

func TestInputInsideCSSGridColSpan(t *testing.T) {
	wideText := "0123456789abcdefghij0123456789"
	h := matrixtest.Render(t, m.Grid(m.Props{
		Style: m.NewStyle().W(40).Grid(m.Fr(1), m.Fr(1)),
	},
		m.Input(m.InputProps{
			DefaultValue: wideText,
			Style:        m.NewStyle().Span(2, 1),
		}),
		m.Text("left-col"),
		m.Text("right-col"),
	), matrixtest.WithSize(40, 5))

	// Spanning both 20-col tracks allows the full 30-char string to display without clipping.
	h.ExpectText(wideText)

	// Sibling grid cells sit on row 1 in columns 0 and 20 (Input occupied both columns of row 0).
	lx, ly := locate(t, h, "left-col")
	rx, ry := locate(t, h, "right-col")
	if ly != 1 || lx != 0 || ry != 1 || rx != 20 {
		t.Fatalf("Grid Span(2,1) sibling placement mismatch: left=(%d,%d) right=(%d,%d), want (0,1) and (20,1)\n%s",
			lx, ly, rx, ry, h.PlainText())
	}
}

func TestTextAreaTabsCursorXAndSoftWrap(t *testing.T) {
	// 1. Hardware cursor X aligns cleanly with 4-cell tab stops ("\tabc" and "a\tb").
	vt := matrixtest.NewVT(24, 6)
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         3,
		DefaultValue: "\tabc\na\tb",
	}), matrixtest.WithSize(24, 6))
	vt.Feed(h.Terminal().TakeOutput())

	// Line 0: "\tabc" -> '\t' occupies 4 cells before 'a'.
	// Line 1: "a\tb" -> 'a' at offset 0, '\t' pads 3 cells to stop 4, 'b' at offset 4.
	ax0, _ := locate(t, h, "abc")
	// Border (1) + PadX (1) = content starts at X=2, so 'a' after leading '\t' is at X=6.
	if ax0 != 6 {
		t.Fatalf("leading tab in TextArea placed 'abc' at X=%d, want 6 (contentStart 2 + tab 4):\n%s", ax0, h.PlainText())
	}
	lines := strings.Split(h.PlainText(), "\n")
	var row1 string
	for _, ln := range lines {
		if strings.Contains(ln, "a   b") {
			row1 = ln
			break
		}
	}
	if row1 == "" {
		t.Fatalf("expected mid-line tab in 'a\\tb' to expand to 3 spaces ('a   b'):\n%s", h.PlainText())
	}
	bx1 := m.StringWidth(row1[:strings.Index(row1, "b")])
	// Caret starts at end of "a\tb" -> hardware cursor X must be right after 'b' (bx1 + 1).
	if !vt.CursorVisible || vt.X != bx1+1 {
		t.Fatalf("hardware cursor after 'a\\tb' at X=%d (visible=%v), want X=%d", vt.X, vt.CursorVisible, bx1+1)
	}

	// Move to row 0, Home -> cursor at start of '\t' (X=2), Right -> jumps 4 cells to 'a' (X=6).
	h.Press("up")
	h.Press("home")
	vt.Feed(h.Terminal().TakeOutput())
	if vt.X != 2 {
		t.Fatalf("cursor at Home before '\\t' X=%d, want 2", vt.X)
	}
	h.Press("right")
	vt.Feed(h.Terminal().TakeOutput())
	if vt.X != ax0 {
		t.Fatalf("cursor after stepping right across '\\t' X=%d, want %d", vt.X, ax0)
	}

	// 2. SoftWrap with '\t' wraps at 4-cell tab stops ("\tabcdefgh" at availW=10 -> "    abcdef" / "gh").
	// Width 14: 2 frame + 2 pad -> availW = 10.
	var val string
	hWrap := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         4,
		SoftWrap:     true,
		DefaultValue: "\tabcdefgh",
		OnChange:     func(s string) { val = s },
	}), matrixtest.WithSize(14, 6))
	hWrap.ExpectText("    abcdef")
	hWrap.ExpectText("gh")
	// Verify 'gh' wrapped onto a separate row below '    abcdef'.
	_, yTop := locate(t, hWrap, "    abcdef")
	_, yBot := locate(t, hWrap, "gh")
	if yBot != yTop+1 {
		t.Fatalf("expected 'gh' on wrapped row %d, got row %d:\n%s", yTop+1, yBot, hWrap.PlainText())
	}

	// Moving up from end of "gh" (vx=2) onto "    abcdef" lands inside the tab/prefix cleanly and typing works.
	hWrap.Press("up")
	hWrap.Press("end")
	hWrap.Type("!")
	if !strings.Contains(val, "!") || !strings.HasPrefix(val, "\t") {
		t.Fatalf("editing after SoftWrap tab navigation produced unexpected value %q", val)
	}
}

func TestInputControlledTransformPreservesCaretAndExternalReplaceMovesToEnd(t *testing.T) {
	// 1. Controlled Input with strings.ToUpper transform keeps caret mid-string (never teleports to EOL),
	//    verified under StrictMode (pure render, zero render-phase state mutation).
	var upperVal string
	upperView := m.View(func(c *m.Ctx) m.Node {
		v, setV := m.UseState(c, "ABCD")
		upperVal = v
		return m.Input(m.InputProps{
			AutoFocus: true,
			Value:     &v,
			OnChange: func(next string) {
				setV(strings.ToUpper(next))
			},
		})
	})
	hUpper := matrixtest.Render(t, upperView(), matrixtest.WithSize(30, 3), matrixtest.WithRootOptions(m.WithStrictMode()))
	hUpper.ExpectText("ABCD")

	// Move caret to index 2 ("AB|CD"), type 'x' -> "ABX|CD", then 'y' -> "ABXY|CD".
	hUpper.Press("left")
	hUpper.Press("left")
	hUpper.Type("x")
	if upperVal != "ABXCD" {
		t.Fatalf("after transformed 'x' = %q, want %q", upperVal, "ABXCD")
	}
	hUpper.Type("y")
	if upperVal != "ABXYCD" {
		t.Fatalf("after transformed 'y' = %q, want %q (caret teleported?)", upperVal, "ABXYCD")
	}

	// 2. Controlled Input external replacement (no user edit) moves caret to EOL,
	//    both from initial empty value and after a prior user edit.
	var extVal string
	var setExtVal func(string)
	extView := m.View(func(c *m.Ctx) m.Node {
		v, setV := m.UseState(c, "")
		extVal = v
		setExtVal = setV
		return m.Input(m.InputProps{
			AutoFocus: true,
			Value:     &v,
			OnChange:  setV,
		})
	})
	hExt := matrixtest.Render(t, extView(), matrixtest.WithSize(30, 3), matrixtest.WithRootOptions(m.WithStrictMode()))

	hExt.Root().FlushSync(func() { setExtVal("/fix") })
	hExt.ExpectText("/fix")
	hExt.Press("backspace")
	if extVal != "/fi" {
		t.Fatalf("after external replace '/fix' + Backspace = %q, want %q", extVal, "/fi")
	}

	// After a user edit, another external replacement also moves caret to EOL.
	hExt.Type("z")
	if extVal != "/fiz" {
		t.Fatalf("after typing 'z' = %q, want %q", extVal, "/fiz")
	}
	hExt.Root().FlushSync(func() { setExtVal("/review") })
	hExt.ExpectText("/review")
	hExt.Press("backspace")
	if extVal != "/revie" {
		t.Fatalf("after second external replace '/review' + Backspace = %q, want %q", extVal, "/revie")
	}

	// 3. Pure controlled rejection preserves caret.prev (does not advance caret on rejected edits).
	reject := true
	var rejVal string
	var lastProposed string
	rejView := m.View(func(c *m.Ctx) m.Node {
		v, setV := m.UseState(c, "ABCD")
		rejVal = v
		return m.Input(m.InputProps{
			AutoFocus: true,
			Value:     &v,
			OnChange: func(next string) {
				lastProposed = next
				if !reject {
					setV(next)
				}
			},
		})
	})
	hRej := matrixtest.Render(t, rejView(), matrixtest.WithSize(30, 3), matrixtest.WithRootOptions(m.WithStrictMode()))

	hRej.Press("home")
	hRej.Type("x")
	if rejVal != "ABCD" || lastProposed != "xABCD" {
		t.Fatalf("first rejected edit: val=%q proposed=%q, want 'ABCD' / 'xABCD'", rejVal, lastProposed)
	}
	hRej.Type("y")
	if rejVal != "ABCD" || lastProposed != "yABCD" {
		t.Fatalf("second rejected edit advanced caret: val=%q proposed=%q, want 'ABCD' / 'yABCD'", rejVal, lastProposed)
	}
	reject = false
	hRej.Type("z")
	if rejVal != "zABCD" {
		t.Fatalf("accepted edit after rejections = %q, want %q", rejVal, "zABCD")
	}

	// 4. Controlled rejection settles caret so a subsequent external Value replacement
	//    moves caret to EOL (Backspace deletes the last char, not index 0 or mid-string).
	t.Run("home_reject_then_external_replace_moves_to_eol", func(t *testing.T) {
		rejectEdit := true
		var curVal string
		var setVal func(string)
		view := m.View(func(c *m.Ctx) m.Node {
			v, setV := m.UseState(c, "ABCD")
			curVal = v
			setVal = setV
			return m.Input(m.InputProps{
				AutoFocus: true,
				Value:     &v,
				OnChange: func(next string) {
					if !rejectEdit {
						setV(next)
					}
				},
			})
		})
		h := matrixtest.Render(t, view(), matrixtest.WithSize(30, 3), matrixtest.WithRootOptions(m.WithStrictMode()))

		h.Press("home")
		h.Type("x") // rejected at index 0
		if curVal != "ABCD" {
			t.Fatalf("rejected edit mutated value to %q", curVal)
		}

		// External replacement while edits are now accepted -> caret must move to EOL.
		rejectEdit = false
		h.Root().FlushSync(func() { setVal("/review") })
		h.ExpectText("/review")
		h.Press("backspace")
		if curVal != "/revie" {
			t.Fatalf("after Home + reject + external replace '/review' + Backspace = %q, want %q", curVal, "/revie")
		}
	})

	t.Run("max_length_reject_then_external_replace_moves_to_eol", func(t *testing.T) {
		var curVal string
		var setVal func(string)
		var lastProp string
		view := m.View(func(c *m.Ctx) m.Node {
			v, setV := m.UseState(c, "ABCD")
			curVal = v
			setVal = setV
			return m.Input(m.InputProps{
				AutoFocus: true,
				Value:     &v,
				OnChange: func(next string) {
					lastProp = next
					if len(next) <= 4 {
						setV(next)
					}
				},
			})
		})
		h := matrixtest.Render(t, view(), matrixtest.WithSize(30, 3), matrixtest.WithRootOptions(m.WithStrictMode()))

		// Move caret mid-string ("AB|CD"), type 'x' -> rejected by parent max-length 4.
		h.Press("left")
		h.Press("left")
		h.Type("x")
		if curVal != "ABCD" || lastProp != "ABxCD" {
			t.Fatalf("max-length rejection: val=%q proposed=%q, want 'ABCD' / 'ABxCD'", curVal, lastProp)
		}
		// Another rejected keystroke stays at index 2 (did not drift to 3).
		h.Type("y")
		if curVal != "ABCD" || lastProp != "AByCD" {
			t.Fatalf("second max-length rejection: val=%q proposed=%q, want 'ABCD' / 'AByCD'", curVal, lastProp)
		}

		// External replacement to "WXYZ" -> caret must move to EOL (4), so Backspace deletes 'Z' -> "WXY".
		h.Root().FlushSync(func() { setVal("WXYZ") })
		h.ExpectText("WXYZ")
		h.Press("backspace")
		if curVal != "WXY" {
			t.Fatalf("after max-length reject + external replace 'WXYZ' + Backspace = %q, want %q", curVal, "WXY")
		}
	})
}

func TestSliderIgnoresRightMiddleAndUninitiatedDrags(t *testing.T) {
	var val float64
	calls := 0
	h := matrixtest.Render(t, m.Slider(m.SliderProps{
		Min:          0,
		Max:          100,
		DefaultValue: 50,
		OnChange: func(v float64) {
			val = v
			calls++
		},
	}), matrixtest.WithSize(21, 3))

	// Uninitiated left drag without a prior MousePress on the track must be ignored.
	h.Dispatch(m.MouseEvent{X: 18, Y: 0, Button: m.MouseLeft, Action: m.MouseDrag})
	if calls != 0 {
		t.Fatalf("uninitiated left MouseDrag fired OnChange: val=%v calls=%d", val, calls)
	}

	// Right-button and middle-button press/drag/release must not scrub.
	for _, btn := range []m.MouseButton{m.MouseRight, m.MouseMiddle} {
		h.Dispatch(m.MouseEvent{X: 2, Y: 0, Button: btn, Action: m.MousePress})
		h.Dispatch(m.MouseEvent{X: 18, Y: 0, Button: btn, Action: m.MouseDrag})
		h.Dispatch(m.MouseEvent{X: 18, Y: 0, Button: btn, Action: m.MouseRelease})
	}
	if calls != 0 {
		t.Fatalf("right/middle drag fired OnChange: val=%v calls=%d", val, calls)
	}

	// Normal left press + drag scrubs cleanly, ignores chorded non-left drags,
	// and keeps scrubbing when dragged past the track edges while captured.
	h.Dispatch(m.MouseEvent{X: 5, Y: 0, Button: m.MouseLeft, Action: m.MousePress})
	if calls != 1 || val != 25 {
		t.Fatalf("left press at x=5: val=%v calls=%d, want val=25 calls=1", val, calls)
	}
	h.Dispatch(m.MouseEvent{X: 16, Y: 0, Button: m.MouseRight, Action: m.MouseDrag})
	if calls != 1 || val != 25 {
		t.Fatalf("chorded right drag mutated slider: val=%v calls=%d, want val=25 calls=1", val, calls)
	}
	h.Dispatch(m.MouseEvent{X: 25, Y: 2, Button: m.MouseLeft, Action: m.MouseDrag})
	if calls != 2 || val != 100 {
		t.Fatalf("left drag past right edge: val=%v calls=%d, want val=100 calls=2", val, calls)
	}
	h.Dispatch(m.MouseEvent{X: -2, Y: 2, Button: m.MouseLeft, Action: m.MouseDrag})
	if calls != 3 || val != 0 {
		t.Fatalf("left drag past left edge: val=%v calls=%d, want val=0 calls=3", val, calls)
	}
	h.Dispatch(m.MouseEvent{X: -2, Y: 2, Button: m.MouseLeft, Action: m.MouseRelease})

	// After release, an uninitiated left drag must be ignored again.
	h.Dispatch(m.MouseEvent{X: 10, Y: 0, Button: m.MouseLeft, Action: m.MouseDrag})
	if calls != 3 || val != 0 {
		t.Fatalf("post-release uninitiated drag fired OnChange: val=%v calls=%d, want val=0 calls=3", val, calls)
	}
}

func TestTextAreaEmptyAndControlOnlyPasteNoOp(t *testing.T) {
	var val string
	calls := 0
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         3,
		DefaultValue: "alpha beta",
		OnChange: func(s string) {
			val = s
			calls++
		},
	}), matrixtest.WithSize(30, 5))

	// Empty and control-only pastes without an active selection are no-ops.
	h.Paste("")
	h.Paste("\x07\x1b")
	h.Paste("\u009b")
	if calls != 0 {
		t.Fatalf("empty/control-only paste without selection fired OnChange: val=%q calls=%d", val, calls)
	}

	// Select "beta" at the end of line 0, then verify empty and control-only pastes
	// preserve the active selection and never invoke OnChange.
	for range 4 {
		h.Press("shift+left")
	}
	h.Paste("")
	h.Paste("\x07\x1b")
	h.Paste("\u009b")
	if calls != 0 {
		t.Fatalf("empty/control-only paste with active selection fired OnChange: val=%q calls=%d", val, calls)
	}

	// Selection must remain intact ("beta") for copy and subsequent replacement.
	h.Press("ctrl+c")
	if got := h.Terminal().Clipboard(); got != "beta" {
		t.Fatalf("selection after empty/control-only pastes = %q, want %q", got, "beta")
	}
	h.Paste("BETA")
	if val != "alpha BETA" || calls != 1 {
		t.Fatalf("replacement paste over preserved selection = %q (calls=%d), want %q / 1", val, calls, "alpha BETA")
	}
}

func TestInputCtrlUAndCtrlKBoundaryNoSpuriousOnChange(t *testing.T) {
	var val string
	calls := 0
	h := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus:    true,
		DefaultValue: "hello",
		OnChange: func(s string) {
			val = s
			calls++
		},
	}), matrixtest.WithSize(30, 3))

	// Caret starts at EOL: Ctrl+K deletes nothing and must not fire OnChange.
	h.Press("ctrl+k")
	if calls != 0 {
		t.Fatalf("Ctrl+K at EOL fired OnChange: val=%q calls=%d", val, calls)
	}

	// Move to BOL: Ctrl+U deletes nothing and must not fire OnChange.
	h.Press("home")
	h.Press("ctrl+u")
	if calls != 0 {
		t.Fatalf("Ctrl+U at BOL fired OnChange: val=%q calls=%d", val, calls)
	}

	// Mid-line Ctrl+K and Ctrl+U still delete normally, then become no-ops at the new boundaries.
	h.Press("right")
	h.Press("right")
	h.Press("ctrl+k")
	if val != "he" || calls != 1 {
		t.Fatalf("mid-line Ctrl+K: val=%q calls=%d, want %q / 1", val, calls, "he")
	}
	h.Press("ctrl+k")
	if calls != 1 {
		t.Fatalf("second Ctrl+K at EOL fired OnChange: val=%q calls=%d", val, calls)
	}
	h.Press("ctrl+u")
	if val != "" || calls != 2 {
		t.Fatalf("Ctrl+U from EOL: val=%q calls=%d, want %q / 2", val, calls, "")
	}
	h.Press("ctrl+u")
	h.Press("ctrl+k")
	if calls != 2 {
		t.Fatalf("Ctrl+U/Ctrl+K on cleared Input fired OnChange: val=%q calls=%d", val, calls)
	}

	// Initially empty Input: both Ctrl+U and Ctrl+K are no-ops.
	emptyCalls := 0
	hEmpty := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus: true,
		OnChange:  func(string) { emptyCalls++ },
	}), matrixtest.WithSize(30, 3))
	hEmpty.Press("ctrl+u")
	hEmpty.Press("ctrl+k")
	if emptyCalls != 0 {
		t.Fatalf("Ctrl+U/Ctrl+K on empty Input fired OnChange %d times", emptyCalls)
	}
}

func TestInputControlsRejectControlRunesAndSanitizeRawC1Paste(t *testing.T) {
	// 1. Input rejects control KeyRunes ('\u009b', '\n') and normalizes raw 8-bit C1 paste ("\x9b31mhi")
	//    without raw 0x9b bytes or width/cursor desync.
	var inVal string
	inCalls := 0
	vt := matrixtest.NewVT(30, 3)
	hIn := matrixtest.Render(t, m.Input(m.InputProps{
		AutoFocus: true,
		OnChange: func(s string) {
			inVal = s
			inCalls++
		},
	}), matrixtest.WithSize(30, 3))
	vt.Feed(hIn.Terminal().TakeOutput())
	startX := vt.X

	hIn.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\u009b'})
	hIn.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\n'})
	if inCalls != 0 {
		t.Fatalf("Input accepted control KeyRune: val=%q calls=%d", inVal, inCalls)
	}

	hIn.Paste("\x9b31mhi")
	vt.Feed(hIn.Terminal().TakeOutput())
	if inCalls != 1 {
		t.Fatalf("Input raw C1 paste calls = %d, want 1", inCalls)
	}
	if strings.Contains(inVal, "\x9b") || !utf8.ValidString(inVal) || inVal != "\uFFFD31mhi" {
		t.Fatalf("Input raw C1 paste = %q, want %q", inVal, "\uFFFD31mhi")
	}
	hIn.ExpectText("31mhi")
	hx, _ := locate(t, hIn, "31mhi")
	wantX := startX + m.StringWidth(inVal)
	if !vt.CursorVisible || vt.X != wantX || vt.X != hx+len("31mhi") {
		t.Fatalf("Input cursor desync after raw C1 paste: visible=%v vt.X=%d wantX=%d hx+5=%d screen=\n%s",
			vt.CursorVisible, vt.X, wantX, hx+len("31mhi"), hIn.PlainText())
	}

	// 2. TextArea (MaxLines: 1) rejects control KeyRunes ('\u009b', '\n') and sanitizes raw C1 paste.
	var taVal string
	taCalls := 0
	hTA := matrixtest.Render(t, m.TextArea(m.TextAreaProps{
		AutoFocus:    true,
		Rows:         2,
		MaxLines:     1,
		DefaultValue: "one",
		OnChange: func(s string) {
			taVal = s
			taCalls++
		},
	}), matrixtest.WithSize(30, 4))

	hTA.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\u009b'})
	hTA.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\n'})
	if taCalls != 0 {
		t.Fatalf("TextArea(MaxLines:1) accepted control KeyRune: val=%q calls=%d", taVal, taCalls)
	}

	hTA.Paste("\x9b31mhi")
	if taCalls != 1 || strings.Contains(taVal, "\x9b") || !utf8.ValidString(taVal) || taVal != "one\uFFFD31mhi" {
		t.Fatalf("TextArea raw C1 paste = %q (calls=%d), want %q", taVal, taCalls, "one\uFFFD31mhi")
	}
	hTA.ExpectText("one\uFFFD31mhi")

	// 3. MultiSelect filter (direct-type and open filter Input) rejects control KeyRunes.
	hMS := matrixtest.Render(t, m.MultiSelect(m.MultiSelectProps[string]{
		ID:         "ms-ctl",
		AutoFocus:  true,
		Filterable: true,
		Height:     3,
		Options: []m.Choice[string]{
			{Label: "Alpha", Value: "a"},
			{Label: "Beta", Value: "b"},
		},
	}), matrixtest.WithSize(30, 6))

	hMS.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\u009b'})
	hMS.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\n'})
	if got := hMS.Root().ActiveFocusID(); got != "ms-ctl" {
		t.Fatalf("control KeyRune opened MultiSelect filter bar (focus=%q)", got)
	}
	hMS.ExpectText("Alpha")
	hMS.ExpectText("Beta")

	hMS.Press("/")
	hMS.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\u009b'})
	hMS.Dispatch(m.KeyEvent{Key: m.KeyRune, Rune: '\n'})
	hMS.ExpectText("Alpha")
	hMS.ExpectText("Beta")
	hMS.Type("al")
	hMS.ExpectText("Alpha")
	if hMS.Contains("Beta") {
		t.Fatalf("normal MultiSelect filter failed after control KeyRune:\n%s", hMS.PlainText())
	}
}
