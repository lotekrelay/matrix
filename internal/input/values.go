package input

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/keys"
)

// Package keys cannot import event, which uses it, so it has the values of its keys and modifiers again. This does not
// compile unless they are the same: any difference is an index outside of the array.
var (
	_ = [1]struct{}{}[keys.Unknown^uint16(event.KeyUnknown)]
	_ = [1]struct{}{}[keys.Rune^uint16(event.KeyRune)]
	_ = [1]struct{}{}[keys.Enter^uint16(event.KeyEnter)]
	_ = [1]struct{}{}[keys.Tab^uint16(event.KeyTab)]
	_ = [1]struct{}{}[keys.BackTab^uint16(event.KeyBackTab)]
	_ = [1]struct{}{}[keys.Backspace^uint16(event.KeyBackspace)]
	_ = [1]struct{}{}[keys.Escape^uint16(event.KeyEscape)]
	_ = [1]struct{}{}[keys.Space^uint16(event.KeySpace)]
	_ = [1]struct{}{}[keys.Up^uint16(event.KeyUp)]
	_ = [1]struct{}{}[keys.Down^uint16(event.KeyDown)]
	_ = [1]struct{}{}[keys.Left^uint16(event.KeyLeft)]
	_ = [1]struct{}{}[keys.Right^uint16(event.KeyRight)]
	_ = [1]struct{}{}[keys.Home^uint16(event.KeyHome)]
	_ = [1]struct{}{}[keys.End^uint16(event.KeyEnd)]
	_ = [1]struct{}{}[keys.PageUp^uint16(event.KeyPageUp)]
	_ = [1]struct{}{}[keys.PageDown^uint16(event.KeyPageDown)]
	_ = [1]struct{}{}[keys.Insert^uint16(event.KeyInsert)]
	_ = [1]struct{}{}[keys.Delete^uint16(event.KeyDelete)]
	_ = [1]struct{}{}[keys.Menu^uint16(event.KeyMenu)]
	_ = [1]struct{}{}[keys.F1^uint16(event.KeyF1)]
	_ = [1]struct{}{}[keys.F24^uint16(event.KeyF24)]

	_ = [1]struct{}{}[keys.Shift^uint8(event.ModShift)]
	_ = [1]struct{}{}[keys.Alt^uint8(event.ModAlt)]
	_ = [1]struct{}{}[keys.Ctrl^uint8(event.ModCtrl)]
	_ = [1]struct{}{}[keys.Super^uint8(event.ModSuper)]
)
