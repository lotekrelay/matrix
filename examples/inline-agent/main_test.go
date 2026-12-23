package main

import (
	"strings"
	"testing"
	"time"

	m "github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
)

func TestInlineAgentFlow(t *testing.T) {
	h := matrixtest.Render(t, inlineAgent(),
		matrixtest.WithSize(100, 26),
		matrixtest.WithRootOptions(m.WithInline(), m.WithAutoTheme(darkTheme, lightTheme)),
	)
	h.ExpectText("agent")
	h.ExpectText("Ready")

	// Typing '/' opens the slash-command picker; Esc dismisses without quitting.
	h.Type("/")
	h.ExpectText("/fix")
	h.ExpectText("/review")
	h.ExpectText("/bench")
	h.Press("esc")
	h.ExpectText("Ready")

	// Input.Suggestions completes '/f' via Tab and submits '/fix' through planning to approval.
	_ = h.Terminal().TakeOutput()
	h.Type("/f")
	h.Press("tab")
	h.Press("enter")
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.ExpectText("Proposed Patch · diff.go")
	h.ExpectText("appendSGRFast")
	h.ExpectText("Approve & Test")
	h.ExpectText("Reject")

	// PrintAbove emits styled scrollback output with ANSI color codes above the live block.
	aboveOut := h.Terminal().TakeOutput()
	if !strings.Contains(aboveOut, "Optimize diff encoder allocations") || !strings.Contains(aboveOut, "\x1b[") {
		t.Fatalf("expected styled PrintAbove scrollback, got %q", aboveOut)
	}

	// Approve patch via Confirm's built-in 'y' key and run through verification back to Ready.
	h.Press("y")
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.ExpectText("Ready")
	h.ExpectText("1 turn")

	// Reject a second proposal via Confirm's built-in 'n' key without incrementing turns.
	h.Type("/review\n")
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.ExpectText("Proposed Patch · diff.go")
	h.Press("n")
	h.ExpectText("Ready")
	h.ExpectText("1 turn")

	// /help renders markdown scrollback, and /theme toggles Light mode cleanly.
	_ = h.Terminal().TakeOutput()
	h.Type("/help\n")
	if out := h.Terminal().TakeOutput(); !strings.Contains(out, "Slash commands") {
		t.Fatalf("expected /help PrintAbove output, got %q", out)
	}
	_ = h.Terminal().TakeOutput()
	h.Type("/theme\n")
	if out := h.Terminal().TakeOutput(); !strings.Contains(out, "Switched theme to") {
		t.Fatalf("expected /theme PrintAbove output, got %q", out)
	}
	if th := h.Root().Theme(); th.Mode != m.ModeLight || th.BG.Luminance() < 0.5 {
		t.Fatalf("expected light theme after /theme, got mode=%s bg=%s", th.Mode, th.BG.HexString())
	}
	// In inline mode, the outer canvas stays transparent while text and controls switch to light polarity.
	if fg := h.Screen().At(2, 0).FG; fg.Luminance() > 0.4 {
		t.Fatalf("light mode kept bright header ink %s", fg.HexString())
	}
}

func TestInlineAgentSlashPickerNavigation(t *testing.T) {
	h := matrixtest.Render(t, inlineAgent(),
		matrixtest.WithSize(100, 26),
		matrixtest.WithRootOptions(m.WithInline(), m.WithAutoTheme(darkTheme, lightTheme)),
	)

	// Bare '/' + Enter runs the first slash command (/fix), never literal "/".
	_ = h.Terminal().TakeOutput()
	h.Type("/")
	h.ExpectText("▸ /fix")
	h.Press("enter")
	h.ExpectText("Optimize diff encoder allocations")
	if out := h.Terminal().TakeOutput(); !strings.Contains(out, "Optimize diff encoder allocations") {
		t.Fatalf("expected bare '/' + Enter to run /fix, got %q", out)
	}
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.Press("n")
	h.ExpectText("Ready")

	// '/' + Down + Enter moves selection and runs the second command (/review), never literal "/".
	_ = h.Terminal().TakeOutput()
	h.Type("/")
	h.Press("down")
	h.ExpectText("▸ /review")
	h.Press("enter")
	h.ExpectText("Review staged layout & paint diffs")
	if out := h.Terminal().TakeOutput(); !strings.Contains(out, "Review staged layout & paint diffs") {
		t.Fatalf("expected '/' + Down + Enter to run /review, got %q", out)
	}
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.Press("n")
	h.ExpectText("Ready")

	// '/' + Down + Tab completes '/review' cleanly into the input.
	h.Type("/")
	h.Press("down")
	h.Press("tab")
	h.ExpectText("/review")
	h.Press("esc")
	h.ExpectText("Ready")

	// '/' + Shift+Tab + Down + Enter must NOT steal focus onto /help; focus stays on agent-prompt and submits /review.
	_ = h.Terminal().TakeOutput()
	h.Type("/")
	h.Press("shift+tab")
	if got := h.Root().ActiveFocusID(); got != "agent-prompt" {
		t.Fatalf("Shift+Tab with slash menu stole focus to %q, want agent-prompt", got)
	}
	h.Press("down")
	h.ExpectText("▸ /review")
	h.Press("enter")
	h.ExpectText("Review staged layout & paint diffs")
	out := h.Terminal().TakeOutput()
	if !strings.Contains(out, "Review staged layout & paint diffs") || strings.Contains(out, "Slash commands") {
		t.Fatalf("expected '/' + Shift+Tab + Down + Enter to run /review (not /help), got %q", out)
	}
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.Press("n")
	h.ExpectText("Ready")
}

func TestInlineAgentHistoryRecallCaretAtEnd(t *testing.T) {
	h := matrixtest.Render(t, inlineAgent(),
		matrixtest.WithSize(100, 26),
		matrixtest.WithRootOptions(m.WithInline(), m.WithAutoTheme(darkTheme, lightTheme)),
	)
	h.ExpectText("Ready")

	// Pressing Up recalls history ("/fix") with caret at the end (not 0), so Backspace deletes 'x' and typing appends.
	h.Press("up")
	h.ExpectText("/fix")
	h.Press("backspace")
	h.Type("z")
	h.ExpectText("/fiz")
	if h.Contains("z/fix") {
		t.Fatalf("history recall left caret at 0 instead of end:\n%s", h.PlainText())
	}
	_ = h.Terminal().TakeOutput()
	h.Press("enter")
	if out := h.Terminal().TakeOutput(); !strings.Contains(out, "/fiz") {
		t.Fatalf("expected edited history recall '/fiz' to submit, got %q", out)
	}
}
