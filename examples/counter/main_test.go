package main

import (
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/tests/utils"
)

func TestCounter(t *testing.T) {
	h := utils.Render(t, appView(),
		utils.WithSize(80, 24),
		utils.WithRootOptions(m.WithAutoTheme(darkTheme, lightTheme)),
	)
	h.ExpectText("Counter")
	h.ExpectText("50%")

	for range 6 {
		h.Press("+")
	}
	h.Advance(600 * time.Millisecond)
	h.ExpectText("80%")

	h.Press("r")
	h.Advance(600 * time.Millisecond)
	h.ExpectText("50%")

	// Toggle to light mode and verify background actually becomes bright.
	h.Press("m")
	if bg := h.Screen().At(0, 0).BG; bg.Luminance() < 0.5 {
		t.Fatalf("light mode kept dark background %s", bg.HexString())
	}
}
