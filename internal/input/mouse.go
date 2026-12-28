package input

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Bits of the number that a report of the mouse begins with. The lowest two are the button.
const (
	mouseShift = 1 << 2
	mouseAlt   = 1 << 3
	mouseCtrl  = 1 << 4
	mouseMoved = 1 << 5
	mouseWheel = 1 << 6
	mouseExtra = 1 << 7 // Buttons past the wheel.
)

// parseSGRMouse parses the "code;column;row" of a report in mode 1006.
func parseSGRMouse(params string, release bool) any {
	v, ok := numbers(params, 3)
	if !ok {
		return nil
	}
	button := [...]event.MouseButton{event.MouseLeft, event.MouseMiddle, event.MouseRight, event.MouseNone}[v[0]&3]
	return mouse(v[0], v[1]-1, v[2]-1, button, release)
}

// x10Mouse returns a report in the original form, which does not tell what button was released.
func x10Mouse(code, x, y int) any {
	button := [...]event.MouseButton{event.MouseLeft, event.MouseMiddle, event.MouseRight, event.MouseNone}[code&3]
	return mouse(code, x, y, button, button == event.MouseNone)
}

// mouse returns the event for a report, or nil if it is none.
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
			return nil // A notch is over as soon as it is reported.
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
