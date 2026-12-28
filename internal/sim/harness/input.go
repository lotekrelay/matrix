package harness

import (
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/keys"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Dispatch sends ev through the tree.
func (h *Harness) Dispatch(ev event.Event) {
	h.Helper()
	h.rt.Dispatch(ev)
	h.check()
}

// Type presses and releases the key for each character of text. A new line is Enter, and a tab is Tab.
func (h *Harness) Type(text string) {
	h.Helper()
	for state := -1; text != ""; {
		var character string
		character, text, _, state = uni.NextCluster(text, state)
		k := typed(character)
		h.key(k, false)
		h.key(k, true)
	}
}

// Press presses the key that pattern describes.
func (h *Harness) Press(pattern string) {
	h.Helper()
	h.key(h.parse(pattern), false)
}

// Release lets go of the key that pattern describes.
func (h *Harness) Release(pattern string) {
	h.Helper()
	h.key(h.parse(pattern), true)
}

// key sends k, unless that is nil.
func (h *Harness) key(k *event.KeyEvent, release bool) {
	h.Helper()
	if k == nil {
		return
	}
	ev := *k
	ev.TimeStamp = h.clock.Now()
	if release {
		ev.Release, ev.Text = true, "" // A key enters its text when it goes down.
	}
	h.Dispatch(&ev)
}

// parse returns the key that pattern describes. If there is none it fails the test, and returns nil.
func (h *Harness) parse(pattern string) *event.KeyEvent {
	h.Helper()
	k := keyOf(pattern)
	if k == nil {
		h.Fatalf("%q is not a key. Keys are written like %q, %q, %q, %q and %q",
			pattern, "enter", "ctrl+k", "shift+tab", "G", "?")
	}
	return k
}

// typed returns the key that enters a character.
func typed(character string) *event.KeyEvent {
	switch character {
	case "\n", "\r", "\r\n":
		return &event.KeyEvent{Key: event.KeyEnter}
	case "\t":
		return &event.KeyEvent{Key: event.KeyTab}
	}
	r, n := utf8.DecodeRuneInString(character)
	k := reported(event.KeyEvent{Key: event.KeyRune, Rune: r})
	if n < len(character) {
		k.Text = character
	}
	return k
}

// keyOf returns the key that pattern stands for, as a terminal reports it, or nil if it is no pattern.
func keyOf(pattern string) *event.KeyEvent {
	k, ok := keys.Parse(pattern)
	if !ok {
		return nil
	}
	return reported(event.KeyEvent{Key: event.Key(k.Code), Rune: k.Rune, Mod: event.ModMask(k.Mod)})
}

// reported returns k with all that a terminal tells about it.
func reported(k event.KeyEvent) *event.KeyEvent {
	switch {
	case k.Key == event.KeyTab && k.Mod.Has(event.ModShift):
		k.Key = event.KeyBackTab
	case k.Key == event.KeySpace || k.Key == event.KeyRune && k.Rune == ' ':
		k.Key, k.Rune, k.Text = event.KeySpace, ' ', " "
	case k.Key == event.KeyRune:
		lower, upper := unicode.ToLower(k.Rune), unicode.ToUpper(k.Rune)
		if lower != upper && unicode.ToUpper(lower) == k.Rune {
			k.Rune = lower
			k.Mod |= event.ModShift
		}
		if k.Mod.Has(event.ModShift) && lower != upper {
			k.ShiftedRune = upper
			k.Text = string(upper)
		} else if !k.Mod.Has(event.ModShift) {
			k.Text = string(k.Rune)
		}
	}
	if k.Mod&^event.ModShift != 0 {
		k.Text = "" // It is a shortcut.
	}
	return &k
}

// Click clicks in the middle of what shows of host.
func (h *Harness) Click(host *element.Host) {
	h.Helper()
	if host == nil {
		h.Fatalf("there is no element to click on: it is nil")
		return
	}
	layout := host.Layout()
	r := layout.Visible
	switch {
	case !r.Empty():
	case layout.Bounds.Empty():
		h.Fatalf("%s cannot be clicked, as it takes up no space on the screen", describe(host))
		return
	default:
		h.Fatalf("%s cannot be clicked, as nothing of it shows. Host.ScrollIntoView may bring it there", describe(host))
		return
	}
	h.ClickAt(style.Point{X: r.X + (r.W-1)/2, Y: r.Y + (r.H-1)/2})
}

// ClickAt clicks on a cell.
func (h *Harness) ClickAt(at style.Point) {
	h.Helper()
	h.mouse(at, event.MouseLeft, event.MousePress)
	h.mouse(at, event.MouseLeft, event.MouseRelease)
}

// MoveMouse moves the mouse to a cell.
func (h *Harness) MoveMouse(to style.Point) {
	h.Helper()
	h.mouse(to, event.MouseNone, event.MouseMove)
}

// Drag moves the mouse from one cell to another with the left button held, by way of the cells in between.
func (h *Harness) Drag(from, to style.Point) {
	h.Helper()
	h.mouse(from, event.MouseLeft, event.MousePress)
	dx, dy := to.X-from.X, to.Y-from.Y
	steps := max(dx, -dx, dy, -dy)
	for i := 1; i <= steps; i++ {
		h.mouse(from.Add(style.Point{X: dx * i / steps, Y: dy * i / steps}), event.MouseLeft, event.MouseMove)
	}
	h.mouse(to, event.MouseLeft, event.MouseRelease)
}

func (h *Harness) mouse(at style.Point, button event.MouseButton, action event.MouseAction) {
	h.Helper()
	h.Dispatch(&event.MouseEvent{Pointer: h.pointer(at, button), Action: action})
}

func (h *Harness) pointer(at style.Point, button event.MouseButton) event.Pointer {
	return event.Pointer{
		Point: at, Button: button, Propagation: event.Propagation{TimeStamp: h.clock.Now()},
	}
}

// Drop drops files from outside on a cell.
func (h *Harness) Drop(at style.Point, files ...event.File) {
	h.Helper()
	h.Dispatch(&event.DragEvent{Pointer: h.pointer(at, event.MouseNone), Files: files})
}

// Wheel turns the wheel over a cell, to scroll by delta.
func (h *Harness) Wheel(at, delta style.Point) {
	h.Helper()
	h.Dispatch(&event.WheelEvent{Pointer: h.pointer(at, event.MouseNone), Delta: delta})
}

// Paste pastes text.
func (h *Harness) Paste(text string) {
	h.Helper()
	h.Dispatch(&event.ClipboardEvent{Text: text, Propagation: event.Propagation{TimeStamp: h.clock.Now()}})
}
