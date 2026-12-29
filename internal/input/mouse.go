package input

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Flag bits in the mouse event button code; the low two bits encode the button.
const (
	mouseShift = 1 << 2
	mouseAlt   = 1 << 3
	mouseCtrl  = 1 << 4
	mouseMoved = 1 << 5
	mouseWheel = 1 << 6
	mouseExtra = 1 << 7 // Extra buttons (Button4, Button5).
)

// parseSGRMouse parses an SGR (mode 1006) mouse report ("code;column;row").
func parseSGRMouse(params string, release bool) any {
	v, ok := numbers(params, 3)
	if !ok {
		return nil
	}
	button := [...]event.MouseButton{event.MouseLeft, event.MouseMiddle, event.MouseRight, event.MouseNone}[v[0]&3]
	return mouse(v[0], v[1]-1, v[2]-1, button, release)
}

// x10Mouse decodes an X10 mouse report, which encodes releases as button 3 without identifying the released button.
func x10Mouse(code, x, y int) any {
	button := [...]event.MouseButton{event.MouseLeft, event.MouseMiddle, event.MouseRight, event.MouseNone}[code&3]
	return mouse(code, x, y, button, button == event.MouseNone)
}

// mouse builds a MouseEvent or WheelEvent from decoded coordinates and flags, returning nil if invalid.
func mouse(code, x, y int, button event.MouseButton, release bool) any {
	if code < 0 || code&(mouseWheel|mouseExtra) == mouseWheel|mouseExtra {
		return nil
	}
	at := event.Pointer{Point: style.Point{X: x, Y: y}, Button: button}
	if code&mouseShift != 0 {
		at.Mod |= event.ModShift
	}
	if code&mouseAlt != 0 {
		at.Mod |= event.ModAlt
	}
	if code&mouseCtrl != 0 {
		at.Mod |= event.ModCtrl
	}
	switch {
	case code&mouseWheel != 0:
		if release {
			return nil // Ignore wheel release reports; each notch is discrete.
		}
		at.Button = event.MouseNone
		return &event.WheelEvent{Pointer: at, Delta: [...]style.Point{{Y: -1}, {Y: 1}, {X: -1}, {X: 1}}[code&3]}
	case code&mouseExtra != 0:
		if code&3 > 1 {
			return nil
		}
		at.Button = event.MouseButton4 + event.MouseButton(code&3)
		release = release && code&mouseMoved == 0
	}
	action := event.MousePress
	switch {
	case code&mouseMoved != 0:
		action = event.MouseMove
	case release:
		action = event.MouseRelease
	}
	return &event.MouseEvent{Pointer: at, Action: action}
}
