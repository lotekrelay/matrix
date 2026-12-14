package main

import (
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestInlineAgentFlow(t *testing.T) {
	h := matrixtest.Render(t, agentRoot(),
		matrixtest.WithSize(100, 26),
		matrixtest.WithRootOptions(m.WithInline()),
	)
	h.ExpectText("agent")
	h.ExpectText("Ready")

	// Typing '/' opens the contextual slash-command picker; Esc dismisses without quitting.
	h.Type("/")
	h.ExpectText("/fix")
	h.ExpectText("/review")
	h.ExpectText("/bench")
	h.Press("esc")
	h.ExpectText("Ready")

	// Submit /fix and advance through planning to the interactive diff approval gate.
	h.Type("/fix\n")
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.ExpectText("Proposed Patch · diff.go")
	h.ExpectText("Approve & Test")

	// Approve patch and run through verification back to Ready.
	h.Press("y")
	for range 5 {
		h.Advance(350 * time.Millisecond)
	}
	h.ExpectText("Ready")
	h.ExpectText("1 turn ·")

	// Toggle theme via /theme and confirm Light mode swaps background cleanly.
	h.Type("/theme\n")
	if bg := h.Screen().At(0, 0).BG; bg.Luminance() < 0.5 {
		t.Fatalf("light mode kept dark background %s", bg.HexString())
	}
}
