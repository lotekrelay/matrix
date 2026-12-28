package event

// MouseButton identifies a physical mouse button.
type MouseButton uint8

// Mouse button constants.
const (
	MouseNone MouseButton = iota
	MouseLeft
	MouseMiddle
	MouseRight
	MouseButton4
	MouseButton5
)

// MouseAction identifies the pointer gesture in a [MouseEvent].
type MouseAction uint8

// Mouse action constants.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMove
	MouseDrag
	MouseWheelUp
	MouseWheelDown
	MouseWheelLeft
	MouseWheelRight
)

// MouseEvent reports a pointer press, release, move, drag, or wheel action.
type MouseEvent struct {
	X      int         // 0-based viewport column.
	Y      int         // 0-based viewport row.
	LocalX int         // 0-based column relative to CurrentTarget.
	LocalY int         // 0-based row relative to CurrentTarget.
	Button MouseButton // Physical mouse button involved.
	Action MouseAction // Pointer gesture kind.
	Mod    ModMask     // Active modifier flags.
	Clicks int         // Consecutive click count on the same cell.
	Propagation
}

func (MouseEvent) isInputEvent() {}
