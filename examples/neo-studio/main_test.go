package main

import (
	"testing"
	"time"

	"github.com/nickheyer/matrix/matrixtest"
)

func TestNeoStudio(t *testing.T) {
	h := matrixtest.Render(t, studio(), matrixtest.WithSize(120, 36))
	for _, size := range [][2]int{{80, 26}, {100, 30}, {120, 36}, {160, 46}} {
		h.Resize(size[0], size[1])
		h.Advance(600 * time.Millisecond)
		for _, label := range []string{"Neo Studio", "Deep", "High", "Controls", "65%"} {
			h.ExpectText(label)
		}
	}

	// Cycle OKLCH seed, toggle Light mode, rotate directional light, trigger FLIP Motion reorder.
	h.Press("c")
	h.ExpectText("Deep Cobalt")
	h.Press("m")
	h.ExpectText("light")
	h.Press("l")
	h.ExpectText("top-right")
	h.Press("o")
	h.Advance(250 * time.Millisecond)
	h.ExpectText("Inset")

	// Switch to Palette & Island tab.
	h.Press("2")
	h.ExpectText("Derived Palette")
	h.ExpectText("Dark Island")

	// Switch to Forms tab.
	h.Press("3")
	h.ExpectText("Editor")
	h.ExpectText("Semantic Badges")

	// Open Command Palette via Ctrl+K and confirm Esc dismisses without quitting.
	h.Press("ctrl+k")
	h.ExpectText("Toggle Dark / Light")
	h.Press("esc")
	h.ExpectText("Neo Studio")
}
