package main

import (
	"testing"
	"time"

	"github.com/nickheyer/matrix/tests/utils"
)

func TestWorkbench(t *testing.T) {
	h := utils.Render(t, workbench())
	for _, size := range [][2]int{{80, 24}, {120, 36}, {160, 48}} {
		h.Resize(size[0], size[1])

		h.ExpectText("ORBIT")
		h.ExpectText("events")
		h.ExpectText("P95 latency")
		h.ExpectText("Quit")
	}
	h.Press("down")
	h.Press("enter")
	h.Advance(time.Second)
	h.ExpectText("Service details")
	h.Press("esc")
	h.Advance(time.Second)
	h.Press("ctrl+k")
	h.Type("logs\n")
	h.ExpectText("49999")
}
