package main

import (
	"testing"

	"github.com/nickheyer/matrix/tests/utils"
)

func TestStudio(t *testing.T) {
	h := utils.Render(t, studio())
	for _, size := range [][2]int{{80, 24}, {120, 36}, {160, 48}} {
		h.Resize(size[0], size[1])

		for _, label := range []string{"STUDIO", "Convex", "Red", "65%", "Renderer", "Quit"} {
			h.ExpectText(label)
		}
	}
	h.Press("c")
	h.Press("m")
	h.Press("l")
	h.ExpectText("Cobalt   /   light   /   top-right")
}
